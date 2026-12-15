package filesink

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func BenchmarkDeliveryPaths(b *testing.B) {
	for _, size := range []int{128, 1024, 4096} {
		record := benchmarkDeliveryRecord(size)
		for _, tc := range []struct {
			name     string
			mode     WriteMode
			buffered bool
			external bool
			ackOnly  bool
		}{
			{name: "Direct"},
			{name: "RecordRollback", mode: WriteModeRecord},
			{name: "ByteBufferAck", external: true, ackOnly: true},
			{name: "ByteBufferComplete", external: true},
			{name: "NativeBufferAck", buffered: true, ackOnly: true},
			{name: "NativeBufferComplete", buffered: true},
			{name: "NativeRecordBufferComplete", mode: WriteModeRecord, buffered: true},
		} {
			b.Run(fmt.Sprintf("%dB/%s", size, tc.name), func(b *testing.B) {
				benchmarkDeliveryPath(b, record, tc.mode, tc.buffered, tc.external, tc.ackOnly)
			})
		}
	}
}

func BenchmarkDeliveryConcurrent(b *testing.B) {
	record := benchmarkDeliveryRecord(1024)
	for _, writers := range []int{1, 4, 16} {
		for _, tc := range []struct {
			name     string
			mode     WriteMode
			buffered bool
			ackOnly  bool
		}{
			{name: "Direct"},
			{name: "RecordRollback", mode: WriteModeRecord},
			{name: "NativeBufferAck", buffered: true, ackOnly: true},
			{name: "NativeBufferComplete", buffered: true},
			{name: "NativeRecordBufferComplete", mode: WriteModeRecord, buffered: true},
		} {
			b.Run(fmt.Sprintf("%dWriters/%s", writers, tc.name), func(b *testing.B) {
				benchmarkConcurrentDelivery(b, record, writers, tc.mode, tc.buffered, tc.ackOnly)
			})
		}
	}
}

func BenchmarkJSONDeliveryPaths(b *testing.B) {
	for _, tc := range []struct {
		name     string
		mode     WriteMode
		buffered bool
		ackOnly  bool
	}{
		{name: "Direct"},
		{name: "RecordRollback", mode: WriteModeRecord},
		{name: "NativeBufferAck", buffered: true, ackOnly: true},
		{name: "NativeBufferComplete", buffered: true},
		{name: "NativeRecordBufferComplete", mode: WriteModeRecord, buffered: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			config := Config{Filename: benchmarkPath(b), MaxBytes: 64 << 20, WriteMode: tc.mode}
			if tc.buffered {
				config.Buffer = BufferPolicy{MaxBytes: 8 << 10}
			}
			sink := benchmarkOpen(b, config)
			b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
			handler := slog.NewJSONHandler(sink, nil)
			record := slog.NewRecord(time.Time{}, slog.LevelInfo, "delivery benchmark", 0)
			record.AddAttrs(slog.Int("id", 42), slog.Bool("ok", true))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				benchmarkOK(b, handler.Handle(b.Context(), record))
			}
			switch {
			case tc.ackOnly:
				b.StopTimer()
				benchmarkOK(b, sink.Flush())
			case tc.buffered:
				b.StartTimer()
				benchmarkOK(b, sink.Flush())
				b.StopTimer()
			default:
				b.StopTimer()
			}
			if got, want := benchmarkStoredBytes(b, sink.path), int64(b.N*len(benchmarkJSONBytes())); got != want {
				b.Fatalf("stored JSON bytes = %d, want %d", got, want)
			}
		})
	}
}

func BenchmarkSegmentAwareRotation(b *testing.B) {
	const threshold = 16 << 10
	record := benchmarkDeliveryRecord(512)
	for _, buffered := range []bool{false, true} {
		name := "Direct"
		config := Config{MaxBytes: threshold}
		if buffered {
			name = "NativeBuffer"
			config.Buffer = BufferPolicy{MaxBytes: 8 << 10}
		}
		b.Run(name, func(b *testing.B) {
			config.Filename = benchmarkPath(b)
			sink := benchmarkOpen(b, config)
			b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
			b.SetBytes(int64(len(record)))
			b.ResetTimer()
			for b.Loop() {
				benchmarkWrite(b, sink, record)
			}
			if buffered {
				b.StartTimer()
				benchmarkOK(b, sink.Flush())
				b.StopTimer()
			} else {
				b.StopTimer()
			}
			if got, want := benchmarkStoredBytes(b, sink.path), int64(b.N*len(record)); got != want {
				b.Fatalf("rotated bytes = %d, want %d", got, want)
			}
			sizes := benchmarkSegmentSizes(b, sink.path)
			for _, size := range sizes {
				if size%int64(len(record)) != 0 || size > threshold {
					b.Fatalf("segment size %d violates complete-unit or threshold contract", size)
				}
			}
			var stored int64
			for _, size := range sizes {
				stored += size
			}
			if len(sizes) > 0 {
				b.ReportMetric(float64(len(sizes))/float64(b.N), "segments/op")
				b.ReportMetric(100*float64(stored)/(float64(len(sizes))*threshold), "segment-fill-%")
			}
		})
	}
}

// BenchmarkPartialBufferCompaction isolates the bounded but potentially
// quadratic work when a pending batch is consumed one byte at a time. This is
// a fault-path upper bound, not a normal successful-write workload.
func BenchmarkPartialBufferCompaction(b *testing.B) {
	for _, units := range []int{128, 1024, 8192} {
		b.Run(fmt.Sprintf("%dOneByteUnits", units), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(units))
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				sink := Sink{
					buffer:     bytes.Repeat([]byte{'x'}, units),
					bufferEnds: make([]int, units),
				}
				for j := range sink.bufferEnds {
					sink.bufferEnds[j] = j + 1
				}
				b.StartTimer()
				for len(sink.buffer) != 0 {
					sink.consumeBufferedPrefix(1, false)
				}
			}
		})
	}
}

func benchmarkDeliveryPath(b *testing.B, record []byte, mode WriteMode, buffered, external, ackOnly bool) {
	b.Helper()
	config := Config{Filename: benchmarkPath(b), MaxBytes: 64 << 20, WriteMode: mode}
	if buffered {
		config.Buffer = BufferPolicy{MaxBytes: 8 << 10}
	}
	sink := benchmarkOpen(b, config)
	b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
	var writer io.Writer = sink
	var byteBuffer *bufio.Writer
	if external {
		byteBuffer = bufio.NewWriterSize(sink, 8<<10)
		writer = byteBuffer
	}
	b.SetBytes(int64(len(record)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchmarkWrite(b, writer, record)
	}
	if ackOnly {
		b.StopTimer()
		if byteBuffer != nil {
			benchmarkOK(b, byteBuffer.Flush())
		} else if buffered {
			benchmarkOK(b, sink.Flush())
		}
	} else {
		b.StartTimer()
		if byteBuffer != nil {
			benchmarkOK(b, byteBuffer.Flush())
		} else if buffered {
			benchmarkOK(b, sink.Flush())
		}
		b.StopTimer()
	}
	if got, want := benchmarkStoredBytes(b, sink.path), int64(b.N*len(record)); got != want {
		b.Fatalf("delivered bytes = %d, want %d", got, want)
	}
}

func benchmarkConcurrentDelivery(b *testing.B, record []byte, writers int, mode WriteMode, buffered, ackOnly bool) {
	b.Helper()
	config := Config{Filename: benchmarkPath(b), MaxBytes: 64 << 20, WriteMode: mode}
	if buffered {
		config.Buffer = BufferPolicy{MaxBytes: 8 << 10}
	}
	sink := benchmarkOpen(b, config)
	b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
	b.SetBytes(int64(len(record)))
	b.ReportAllocs()
	start := make(chan struct{})
	errs := make(chan error, writers)
	var group sync.WaitGroup
	group.Add(writers)
	for worker := 0; worker < writers; worker++ {
		go func(worker int) {
			defer group.Done()
			<-start
			for i := worker; i < b.N; i += writers {
				n, err := sink.Write(record)
				if err != nil || n != len(record) {
					if err == nil {
						err = io.ErrShortWrite
					}
					errs <- fmt.Errorf("Write = (%d): %w", n, err)
					return
				}
			}
		}(worker)
	}
	b.ResetTimer()
	close(start)
	group.Wait()
	close(errs)
	for err := range errs {
		b.Error(err)
	}
	if ackOnly {
		b.StopTimer()
	}
	if buffered {
		benchmarkOK(b, sink.Flush())
	}
	if !ackOnly {
		b.StopTimer()
	}
	if got, want := benchmarkStoredBytes(b, sink.path), int64(b.N*len(record)); got != want {
		b.Fatalf("concurrent delivered bytes = %d, want %d", got, want)
	}
}

func benchmarkStoredBytes(b *testing.B, path string) int64 {
	b.Helper()
	var total int64
	add := func(name string) {
		info, err := os.Stat(name)
		if err != nil {
			b.Fatal(err)
		}
		total += info.Size()
	}
	add(path)
	dirs, err := os.ReadDir(archiveDir(path))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		b.Fatal(err)
	}
	for _, entry := range dirs {
		if entry.IsDir() {
			add(filepath.Join(archiveDir(path), entry.Name(), rawArchive))
		}
	}
	return total
}

func benchmarkSegmentSizes(b *testing.B, path string) []int64 {
	b.Helper()
	var sizes []int64
	active, err := os.Stat(path)
	benchmarkOK(b, err)
	sizes = append(sizes, active.Size())
	root := archiveDir(path)
	dirs, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return sizes
	}
	benchmarkOK(b, err)
	for _, entry := range dirs {
		if !entry.IsDir() {
			continue
		}
		archive, err := os.Stat(filepath.Join(root, entry.Name(), rawArchive))
		benchmarkOK(b, err)
		sizes = append(sizes, archive.Size())
	}
	return sizes
}

func benchmarkDeliveryRecord(size int) []byte {
	if size < 2 {
		panic("benchmark record size must be at least two bytes")
	}
	record := make([]byte, size)
	for i := range record {
		record[i] = 'x'
	}
	record[len(record)-1] = '\n'
	return record
}
