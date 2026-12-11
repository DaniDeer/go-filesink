package filesink

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestJSONHandlerDeliversWholeRecordsThroughMaintenance(t *testing.T) {
	dir := testDir(t)
	active := filepath.Join(dir, "events.jsonl")
	root := archiveDir(active)
	recordSize := len(wantConsumerRecord(0))
	config := Config{Filename: active, MaxBytes: int64(3 * recordSize), Gzip: true}
	sink, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	batch := func(start int) func() error {
		// Independent handlers exercise Sink serialization across writers.
		handler := slog.NewJSONHandler(sink, nil)
		return func() error {
			for id := start; id < start+3; id++ {
				if err := handler.Handle(t.Context(), consumerRecord(id)); err != nil {
					return err
				}
			}
			return nil
		}
	}
	runConsumerOperations(t, batch(0), batch(3), batch(6), batch(9))
	raw := consumerArchiveDirs(t, root)
	if len(raw) != 3 {
		t.Fatalf("automatic rotation created %d archives, want 3", len(raw))
	}
	var firstPass [][]byte
	for _, path := range raw {
		want := []string{"./", rawArchive}
		if got := archiveInventory(t, path); !slices.Equal(got, want) {
			t.Fatalf("archive before explicit maintenance = %v, want %v", got, want)
		}
		firstPass = append(firstPass, readConsumerFile(t, filepath.Join(path, rawArchive)))
	}
	firstPass = append(firstPass, readConsumerFile(t, active))
	for _, segment := range firstPass {
		if len(segment) != 3*recordSize {
			t.Fatalf("segment at exact threshold has %d bytes, want %d", len(segment), 3*recordSize)
		}
	}
	assertConsumerRecords(t, firstPass, 12)

	runConsumerOperations(t, batch(12), batch(15), sink.Rotate, sink.Sync, sink.Maintain)
	if err := errors.Join(sink.Maintain(), sink.Sync()); err != nil {
		t.Fatal(err)
	}
	archiveDirs := consumerArchiveDirs(t, root)
	published := make([][]byte, 0, len(archiveDirs)+1)
	for _, path := range archiveDirs {
		want := []string{"./", gzipArchive}
		if got := archiveInventory(t, path); !slices.Equal(got, want) {
			t.Fatalf("archive after explicit maintenance = %v, want %v", got, want)
		}
		published = append(published, readGzipArchive(t, path, int64(3*recordSize+1)))
	}
	activeBytes := readConsumerFile(t, active)
	assertConsumerRecords(t, append(published, activeBytes), 18)
	for i, path := range raw {
		assertDecoded(t, path, firstPass[i])
	}
	activeID, err := entryIdentity(active, 0)
	if err != nil {
		t.Fatal(err)
	}
	runConsumerOperations(t, sink.Close, sink.Close)
	checkClosed(t, sink)

	// A new owner can keep a smaller archive history while preserving the
	// active file and the exact records in the newest completed segments.
	config.Retention.MaxBackups = 2
	reopened, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(reopened.Maintain(), reopened.Close()); err != nil {
		t.Fatal(err)
	}
	keep := len(archiveDirs) - config.Retention.MaxBackups
	if got := consumerArchiveDirs(t, root); !slices.Equal(got, archiveDirs[keep:]) {
		t.Fatalf("retention kept %v, want newest %v", got, archiveDirs[keep:])
	}
	for i := keep; i < len(archiveDirs); i++ {
		assertDecoded(t, archiveDirs[i], published[i])
	}
	if _, err := verifyIdentity(active, activeID); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, filepath.Base(active), string(activeBytes))
}

func TestJSONHandlerObservesWriteAndLifecycleErrors(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "events.jsonl")
	config := Config{Filename: path, MaxBytes: int64(len(wantConsumerRecord(0)))}
	sink, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	handler := slog.NewJSONHandler(sink, nil)
	record := consumerRecord(0)
	if err := handler.Handle(t.Context(), record); err != nil {
		t.Fatal(err)
	}
	root := archiveDir(path)
	// The caller observes a maintenance error separately from the already
	// accepted record. The unowned store also prevents the next rollover.
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "unrelated"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var pathErr *fs.PathError
	if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) || !errors.As(err, &pathErr) || pathErr.Op != "maintain" || errors.Is(err, ErrFailed) {
		t.Fatalf("Maintain = %v, want a recoverable, wrapped maintenance error", err)
	}
	if err := handler.Handle(t.Context(), record); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
		t.Fatalf("Handle with blocked rollover = %v, want a recoverable archive error", err)
	}
	if err := sink.Sync(); err != nil {
		t.Fatalf("Sync after failed rollover: %v", err)
	}
	runConsumerOperations(t, sink.Close, sink.Close)
	if err := handler.Handle(t.Context(), record); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Handle after Close = %v, want fs.ErrClosed", err)
	}
	if failed, err := Open(config); failed != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Open with an unowned archive store = (%v, %v)", failed, err)
	}
	assertContents(t, root, "unrelated", "keep")
	assertContents(t, dir, filepath.Base(path), wantConsumerRecord(0))
}

func consumerRecord(id int) slog.Record {
	record := slog.NewRecord(time.Time{}, slog.LevelInfo, "job\nfinished", 0)
	record.AddAttrs(slog.Group("job", slog.String("id", fmt.Sprintf("%03d", id)), slog.Bool("ok", true)))
	return record
}

func wantConsumerRecord(id int) string {
	return fmt.Sprintf(`{"level":"INFO","msg":"job\nfinished","job":{"id":"%03d","ok":true}}`+"\n", id)
}

func runConsumerOperations(t *testing.T, operations ...func() error) {
	t.Helper()
	start := make(chan struct{})
	results := make(chan error, len(operations))
	for _, operation := range operations {
		go func() {
			<-start
			results <- operation()
		}()
	}
	close(start)
	var err error
	for range operations {
		err = errors.Join(err, <-results)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func consumerArchiveDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(root, entry.Name()))
		} else if entry.Name() != archiveMarker {
			t.Fatalf("unexpected archive store entry %s", entry.Name())
		}
	}
	return dirs
}

func readConsumerFile(t *testing.T, path string) []byte {
	t.Helper()
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	data, err := root.ReadFile(filepath.Base(path))
	if err := errors.Join(err, root.Close()); err != nil {
		t.Fatal(err)
	}
	return data
}

func assertConsumerRecords(t *testing.T, segments [][]byte, count int) {
	t.Helper()
	want := make(map[string]bool, count)
	for id := range count {
		want[wantConsumerRecord(id)] = true
	}
	for _, segment := range segments {
		if len(segment) != 0 && segment[len(segment)-1] != '\n' {
			t.Fatalf("segment ends with a partial record: %q", segment)
		}
		for line := range bytes.SplitAfterSeq(segment, []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			if !want[string(line)] {
				t.Fatalf("duplicate, split or unexpected record %q", line)
			}
			delete(want, string(line))
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing records %v", want)
	}
}
