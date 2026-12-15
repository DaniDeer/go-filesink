package filesink_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/DaniDeer/go-filesink"
)

func ExampleOpen() {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	temp, err := os.MkdirTemp("", "filesink-example-")
	must(err)
	defer func() { must(os.RemoveAll(temp)) }()
	dir, err := filepath.EvalSymlinks(temp)
	must(err)

	sink, err := filesink.Open(filesink.Config{Filename: filepath.Join(dir, "events.jsonl")})
	must(err)
	defer func() { must(sink.Close()) }()
	var output io.Writer = sink
	handler := slog.NewJSONHandler(output, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return attr
		},
	})
	record := slog.NewRecord(time.Time{}, slog.LevelInfo, "job finished", 0)
	record.AddAttrs(slog.Int("id", 42))
	must(handler.Handle(context.Background(), record))
	must(sink.Sync())

	root, err := os.OpenRoot(dir)
	must(err)
	data, err := root.ReadFile("events.jsonl")
	must(errors.Join(err, root.Close()))
	fmt.Print(string(data))
	// Output:
	// {"level":"INFO","msg":"job finished","id":42}
}

func ExampleWriteModeRecord() {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	temp, err := os.MkdirTemp("", "filesink-record-example-")
	must(err)
	defer func() { must(os.RemoveAll(temp)) }()
	dir, err := filepath.EvalSymlinks(temp)
	must(err)
	path := filepath.Join(dir, "events.log")
	sink, err := filesink.Open(filesink.Config{Filename: path, WriteMode: filesink.WriteModeRecord})
	must(err)
	defer func() { must(sink.Close()) }()
	record := []byte("event complete\n")
	n, err := sink.Write(record)
	must(err)
	if n != len(record) {
		panic(io.ErrShortWrite)
	}
	must(sink.Close())
	data, err := os.ReadFile(path)
	must(err)
	fmt.Print(string(data))
	// Output:
	// event complete
}

func ExampleSink_Flush() {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	temp, err := os.MkdirTemp("", "filesink-buffer-example-")
	must(err)
	defer func() { must(os.RemoveAll(temp)) }()
	dir, err := filepath.EvalSymlinks(temp)
	must(err)
	path := filepath.Join(dir, "events.log")
	sink, err := filesink.Open(filesink.Config{
		Filename: path,
		Buffer:   filesink.BufferPolicy{MaxBytes: 32},
	})
	must(err)
	defer func() { must(sink.Close()) }()
	unit := []byte("buffered event\n")
	n, err := sink.Write(unit)
	must(err)
	if n != len(unit) {
		panic(io.ErrShortWrite)
	}
	for i := range unit {
		unit[i] = 'x'
	}
	must(sink.Flush())
	must(sink.Close())
	data, err := os.ReadFile(path)
	must(err)
	fmt.Print(string(data))
	// Output:
	// buffered event
}

func ExampleOpenManaged() {
	temp, err := os.MkdirTemp("", "filesink-managed-example-")
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := os.RemoveAll(temp); err != nil {
			panic(err)
		}
	}()
	dir, err := filepath.EvalSymlinks(temp)
	if err != nil {
		panic(err)
	}
	path := filepath.Join(dir, "events.jsonl")
	sink, err := filesink.OpenManaged(filesink.Config{
		Filename:  path,
		WriteMode: filesink.WriteModeRecord,
		Buffer:    filesink.BufferPolicy{MaxBytes: 8 << 10, MaxDelay: 250 * time.Millisecond},
		Gzip:      true,
	}, time.Minute)
	if err != nil {
		panic(err)
	}
	closeAndInspect := func(cause error) error {
		closeErr := sink.Close()
		delivery := sink.DeliveryDiagnostics()
		maintenance := sink.MaintenanceDiagnostics()
		var observed error
		if delivery.Count != 0 {
			observed = errors.Join(observed, delivery.Last)
		}
		if maintenance.Count != 0 {
			observed = errors.Join(observed, maintenance.Last)
		}
		return errors.Join(cause, closeErr, observed)
	}

	handler := slog.NewJSONHandler(sink, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return attr
		},
	})
	logger := slog.New(handler).With("component", "worker")
	// Logger convenience methods do not return Handler errors. Call Flush and
	// inspect DeliveryDiagnostics when delivery evidence is required.
	logger.Info("job finished", "id", 42)
	if err := sink.Flush(); err != nil {
		panic(closeAndInspect(err))
	}
	if err := sink.Sync(); err != nil {
		panic(closeAndInspect(err))
	}
	if err := sink.Close(); err != nil {
		panic(errors.Join(err, sink.DeliveryDiagnostics().Last, sink.MaintenanceDiagnostics().Last))
	}
	delivery := sink.DeliveryDiagnostics()
	maintenance := sink.MaintenanceDiagnostics()
	if delivery.Count != 0 || maintenance.Count != 0 {
		panic(errors.Join(delivery.Last, maintenance.Last))
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	fmt.Print(string(contents))
	// Output:
	// {"level":"INFO","msg":"job finished","component":"worker","id":42}
}
