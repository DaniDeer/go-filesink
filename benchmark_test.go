package filesink

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func BenchmarkFilesink(b *testing.B) {
	record := make([]byte, 512)
	b.Run("Write/File", func(b *testing.B) {
		path := benchmarkPath(b)
		file, err := openOSFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0o600)
		benchmarkOK(b, err)
		b.Cleanup(func() { benchmarkOK(b, file.Close()) })
		benchmarkAppend(b, file, record)
	})
	b.Run("Write/Sink", func(b *testing.B) {
		sink := benchmarkOpen(b, Config{Filename: benchmarkPath(b)})
		b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
		benchmarkAppend(b, sink, record)
	})
	b.Run("Write/Parallel", func(b *testing.B) {
		sink := benchmarkOpen(b, Config{Filename: benchmarkPath(b)})
		b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
		b.SetBytes(int64(len(record)))
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				n, err := sink.Write(record)
				if err != nil || n != len(record) {
					b.Errorf("write = (%d, %v)", n, err)
					return
				}
			}
		})
	})
	b.Run("JSON", func(b *testing.B) {
		sink := benchmarkOpen(b, Config{Filename: benchmarkPath(b)})
		b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
		handler := slog.NewJSONHandler(sink, nil)
		event := slog.NewRecord(time.Time{}, slog.LevelInfo, "job finished", 0)
		event.AddAttrs(slog.Int("id", 42), slog.Bool("ok", true))
		b.SetBytes(int64(len(`{"level":"INFO","msg":"job finished","id":42,"ok":true}` + "\n")))
		ctx := b.Context()
		for b.Loop() {
			benchmarkOK(b, handler.Handle(ctx, event))
		}
	})
	b.Run("Sync", func(b *testing.B) {
		sink := benchmarkOpen(b, Config{Filename: benchmarkPath(b)})
		b.Cleanup(func() { benchmarkOK(b, sink.Close()) })
		for b.Loop() {
			b.StopTimer()
			benchmarkWrite(b, sink, record)
			b.StartTimer()
			benchmarkOK(b, sink.Sync())
		}
	})
	b.Run("Rotate/Manual", func(b *testing.B) { benchmarkRotate(b, false, record) })
	b.Run("Rotate/Automatic", func(b *testing.B) { benchmarkRotate(b, true, record) })
	b.Run("Retention", benchmarkRetention)
	for _, size := range []int{64 << 10, 1 << 20, 8 << 20} {
		label := fmt.Sprintf("%dKiB", size>>10)
		b.Run("Gzip/"+label, func(b *testing.B) { benchmarkCompression(b, size, false) })
		b.Run("Recovery/"+label, func(b *testing.B) { benchmarkCompression(b, size, true) })
	}
	b.Run("Contention", func(b *testing.B) { benchmarkContention(b, record) })
}

func benchmarkPath(b *testing.B) string {
	b.Helper()
	dir, err := filepath.EvalSymlinks(b.TempDir())
	benchmarkOK(b, err)
	return filepath.Join(dir, "active")
}

func benchmarkOK(b *testing.B, err error) {
	if err != nil {
		b.Helper()
		b.Fatal(err)
	}
}

func benchmarkOpen(b *testing.B, config Config) *Sink {
	b.Helper()
	sink, err := Open(config)
	benchmarkOK(b, err)
	return sink
}

func benchmarkWrite(b *testing.B, dest io.Writer, record []byte) {
	n, err := dest.Write(record)
	if n != len(record) || err != nil {
		b.Helper()
		b.Fatalf("write = (%d, %v), want %d bytes", n, err, len(record))
	}
}

func benchmarkAppend(b *testing.B, dest io.Writer, record []byte) {
	b.SetBytes(int64(len(record)))
	for b.Loop() {
		benchmarkWrite(b, dest, record)
	}
}

func benchmarkRotate(b *testing.B, automatic bool, record []byte) {
	const segmentSize = 4096
	path := benchmarkPath(b)
	config := Config{Filename: path}
	if automatic {
		config.MaxBytes = segmentSize
	}
	seed := make([]byte, segmentSize)
	b.SetBytes(segmentSize)
	for b.Loop() {
		b.StopTimer()
		sink := benchmarkOpen(b, config)
		benchmarkWrite(b, sink, seed)
		b.StartTimer()
		if automatic {
			benchmarkWrite(b, sink, record)
		} else {
			benchmarkOK(b, sink.Rotate())
		}
		b.StopTimer()
		resetBenchmarkStore(b, sink)
		b.StartTimer()
	}
}

func benchmarkRetention(b *testing.B) {
	const archives = 32
	path := benchmarkPath(b)
	for b.Loop() {
		b.StopTimer()
		sink := benchmarkOpen(b, Config{Filename: path, Retention: RetentionPolicy{MaxBackups: 8}})
		root := archiveDir(path)
		benchmarkOK(b, createArchiveRoot(root, path, os.Mkdir))
		for index := 1; index <= archives; index++ {
			seedBenchmarkArchive(b, root, index, 1024, false)
		}
		b.StartTimer()
		benchmarkOK(b, sink.Maintain())
		b.StopTimer()
		resetBenchmarkStore(b, sink)
		b.StartTimer()
	}
}

func benchmarkCompression(b *testing.B, size int, recovery bool) {
	path := benchmarkPath(b)
	b.SetBytes(int64(size))
	var publishedSize int64
	for b.Loop() {
		b.StopTimer()
		sink := benchmarkOpen(b, Config{Filename: path, Gzip: !recovery})
		root := archiveDir(path)
		benchmarkOK(b, createArchiveRoot(root, path, os.Mkdir))
		archive := seedBenchmarkArchive(b, root, 1, size, recovery)
		b.StartTimer()
		benchmarkOK(b, sink.Maintain())
		b.StopTimer()
		info, err := os.Stat(filepath.Join(archive, gzipArchive))
		benchmarkOK(b, err)
		publishedSize = info.Size()
		resetBenchmarkStore(b, sink)
		b.StartTimer()
	}
	b.ReportMetric(float64(publishedSize), "gzip-B")
}

func seedBenchmarkArchive(b *testing.B, root string, index, size int, recovery bool) string {
	b.Helper()
	stamp := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC).Format(segmentTime)
	dir := filepath.Join(root, fmt.Sprintf("%020d-%s", index, stamp))
	benchmarkOK(b, os.Mkdir(dir, 0o700))
	benchmarkOK(b, fillBenchmarkFile(filepath.Join(dir, rawArchive), size, false))
	if recovery {
		benchmarkOK(b, fillBenchmarkFile(filepath.Join(dir, gzipArchive), size, true))
	}
	return dir
}

func fillBenchmarkFile(path string, size int, compressed bool) error {
	file, err := openOSFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	// A fixed seed makes each independently streamed fixture reproducible.
	input := rand.NewChaCha8([32]byte{})
	var dest io.WriteCloser = file
	if compressed {
		dest = gzip.NewWriter(file)
	}
	_, copyErr := io.CopyN(dest, input, int64(size))
	closeErr := dest.Close()
	if compressed {
		closeErr = errors.Join(closeErr, file.Close())
	}
	return errors.Join(copyErr, closeErr)
}

func benchmarkContention(b *testing.B, record []byte) {
	const size = 1 << 20
	path := benchmarkPath(b)
	b.SetBytes(int64(len(record)))
	for b.Loop() {
		b.StopTimer()
		root := archiveDir(path)
		benchmarkOK(b, createArchiveRoot(root, path, os.Mkdir))
		sink := benchmarkOpen(b, Config{Filename: path, Gzip: true})
		seedBenchmarkArchive(b, root, 1, size, false)
		staged := make(chan struct{})
		proceed := make(chan struct{})
		result := make(chan error, 1)
		ops := filesystemCompression()
		create := ops.create
		ops.create = func(path string) (activeFile, error) {
			file, err := create(path)
			if err == nil {
				close(staged)
				<-proceed
			}
			return file, err
		}
		go func() {
			sink.activeMu.Lock()
			sink.storeMu.Lock()
			err := sink.maintainArchives(time.Now(), ops)
			sink.storeMu.Unlock()
			sink.activeMu.Unlock()
			result <- err
		}()
		select {
		case <-staged:
		case err := <-result:
			b.Fatalf("maintenance ended before staging: %v", err)
		}
		b.StartTimer()
		close(proceed)
		n, writeErr := sink.Write(record)
		b.StopTimer()
		benchmarkOK(b, errors.Join(writeErr, <-result))
		if n != len(record) {
			b.Fatalf("write accepted %d bytes, want %d", n, len(record))
		}
		resetBenchmarkStore(b, sink)
		b.StartTimer()
	}
}

func resetBenchmarkStore(b *testing.B, sink *Sink) {
	b.Helper()
	benchmarkOK(b, sink.Close())
	benchmarkOK(b, os.Remove(sink.path))
	benchmarkOK(b, os.RemoveAll(archiveDir(sink.path)))
}
