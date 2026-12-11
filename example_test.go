package filesink_test

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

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
	var output io.Writer = sink
	handler := slog.NewJSONHandler(output, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return attr
		},
	})
	slog.New(handler).Info("job finished", "id", 42)
	must(errors.Join(sink.Sync(), sink.Close()))

	root, err := os.OpenRoot(dir)
	must(err)
	data, err := root.ReadFile("events.jsonl")
	must(errors.Join(err, root.Close()))
	fmt.Print(string(data))
	// Output:
	// {"level":"INFO","msg":"job finished","id":42}
}
