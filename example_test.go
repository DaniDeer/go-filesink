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
