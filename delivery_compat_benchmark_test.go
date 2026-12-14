package filesink

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// BenchmarkCompatDelivery is deliberately limited to APIs available in
// published v0.2.0 so the exact same test file can be copied into an isolated
// v0.2.0 source checkout for a controlled direct-delivery comparison.
func BenchmarkCompatDelivery(b *testing.B) {
	for _, size := range []int{128, 1024, 4096} {
		record := compatDeliveryRecord(size)
		for _, tc := range []struct {
			name     string
			external bool
			ackOnly  bool
		}{
			{name: "Direct"},
			{name: "ByteBufferAck", external: true, ackOnly: true},
			{name: "ByteBufferComplete", external: true},
		} {
			b.Run(fmt.Sprintf("%dB/%s", size, tc.name), func(b *testing.B) {
				compatBenchmarkPath(b, record, tc.external, tc.ackOnly)
			})
		}
	}
}

func BenchmarkCompatConcurrentDirect(b *testing.B) {
	record := compatDeliveryRecord(1024)
	for _, writers := range []int{1, 4, 16} {
		b.Run(fmt.Sprintf("%dWriters", writers), func(b *testing.B) {
			sink := benchmarkOpen(b, Config{Filename: benchmarkPath(b), MaxBytes: 64 << 20})
			b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
			b.SetBytes(int64(len(record)))
			var accepted atomic.Int64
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
						accepted.Add(int64(n))
					}
				}(worker)
			}
			b.ResetTimer()
			close(start)
			group.Wait()
			b.StopTimer()
			close(errs)
			for err := range errs {
				b.Error(err)
			}
			if got := compatStoredBytes(b, sink.path); got != accepted.Load() {
				b.Fatalf("stored %d bytes, accepted %d", got, accepted.Load())
			}
		})
	}
}

func BenchmarkCompatJSONDirect(b *testing.B) {
	for _, external := range []bool{false, true} {
		name := "Direct"
		if external {
			name = "ByteBufferComplete"
		}
		b.Run(name, func(b *testing.B) {
			path := benchmarkPath(b)
			sink := benchmarkOpen(b, Config{Filename: path, MaxBytes: 64 << 20})
			b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
			var writer io.Writer = sink
			var buffer *bufio.Writer
			if external {
				buffer = bufio.NewWriterSize(sink, 8<<10)
				writer = buffer
			}
			handler := slog.NewJSONHandler(writer, nil)
			record := slog.NewRecord(time.Time{}, slog.LevelInfo, "delivery benchmark", 0)
			record.AddAttrs(slog.Int("id", 42), slog.Bool("ok", true))
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				benchmarkOK(b, handler.Handle(b.Context(), record))
			}
			if buffer != nil {
				b.StartTimer()
				benchmarkOK(b, buffer.Flush())
			}
			b.StopTimer()
			if got, want := compatStoredBytes(b, path), int64(b.N)*int64(len(benchmarkJSONBytes())); got != want {
				b.Fatalf("stored JSON bytes = %d, want %d", got, want)
			}
		})
	}
}

func compatBenchmarkPath(b *testing.B, record []byte, external, ackOnly bool) {
	b.Helper()
	path := benchmarkPath(b)
	sink := benchmarkOpen(b, Config{Filename: path, MaxBytes: 64 << 20})
	b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
	var writer io.Writer = sink
	var buffer *bufio.Writer
	if external {
		buffer = bufio.NewWriterSize(sink, 8<<10)
		writer = buffer
	}
	b.SetBytes(int64(len(record)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchmarkWrite(b, writer, record)
	}
	if ackOnly {
		b.StopTimer()
	}
	if buffer != nil {
		if !ackOnly {
			b.StartTimer()
		}
		benchmarkOK(b, buffer.Flush())
	}
	if !ackOnly {
		b.StopTimer()
	}
	if got, want := compatStoredBytes(b, path), int64(b.N*len(record)); got != want {
		b.Fatalf("stored bytes = %d, want %d", got, want)
	}
}

func compatStoredBytes(b *testing.B, path string) int64 {
	b.Helper()
	info, err := os.Stat(path)
	benchmarkOK(b, err)
	total := info.Size()
	archiveRoot := archiveDir(path)
	dirs, err := os.ReadDir(archiveRoot)
	if os.IsNotExist(err) {
		return total
	}
	benchmarkOK(b, err)
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		archive, err := os.Stat(filepath.Join(archiveRoot, dir.Name(), rawArchive))
		benchmarkOK(b, err)
		total += archive.Size()
	}
	return total
}

func benchmarkJSONBytes() []byte {
	var output bytes.Buffer
	handler := slog.NewJSONHandler(&output, nil)
	record := slog.NewRecord(time.Time{}, slog.LevelInfo, "delivery benchmark", 0)
	record.AddAttrs(slog.Int("id", 42), slog.Bool("ok", true))
	if err := handler.Handle(context.Background(), record); err != nil {
		panic(errors.Join(errors.New("encode benchmark JSON"), err))
	}
	return output.Bytes()
}

func compatDeliveryRecord(size int) []byte {
	record := make([]byte, size)
	for i := range record {
		record[i] = 'x'
	}
	record[len(record)-1] = '\n'
	return record
}
