package filesink

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRotationThreshold(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"12", "34", "5", "oversized", "z"} {
		if n, err := sink.Write([]byte(data)); n != len(data) || err != nil {
			t.Fatalf("write %q = (%d, %v)", data, n, err)
		}
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	assertArchives(t, dir, "1234", "5", "oversized")
	assertContents(t, dir, "active", "z")
}

func TestManualRotationAndEmptyFile(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".active.filesink")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("empty rotation affected archive path: %v", err)
	}
	if _, err := sink.Write([]byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	if err := sink.Rotate(); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("closed rotation: %v", err)
	}
	assertArchives(t, dir, "original")
	assertContents(t, dir, "active", "")
}

func assertArchives(t *testing.T, dir string, want ...string) {
	t.Helper()
	root := filepath.Join(dir, ".active.filesink")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var segments []string
	for _, entry := range entries {
		if entry.IsDir() {
			segments = append(segments, entry.Name())
		}
	}
	if len(segments) != len(want) {
		t.Fatalf("segments = %v, want %d", segments, len(want))
	}
	for i := 0; i < len(segments) && i < len(want); i++ {
		assertContents(t, filepath.Join(root, segments[i]), "raw", want[i])
	}
}

func TestConcurrentWritesAndRotation(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 16})
	if err != nil {
		t.Fatal(err)
	}
	const records = 32
	var group sync.WaitGroup
	for i := range records {
		group.Go(func() {
			data := fmt.Sprintf("%03d\n", i)
			if n, err := sink.Write([]byte(data)); n != len(data) || err != nil {
				t.Errorf("write = (%d, %v)", n, err)
			}
		})
	}
	group.Go(func() {
		for range 3 {
			if err := sink.Rotate(); err != nil {
				t.Error(err)
			}
		}
	})
	group.Wait()
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]int)
	readRecords := func(dir, file string) {
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := root.ReadFile(file)
		if err := errors.Join(readErr, root.Close()); err != nil {
			t.Fatal(err)
		}
		if len(data)%4 != 0 || (len(data) != 0 && data[len(data)-1] != '\n') {
			t.Fatalf("invalid record boundaries in %q: %q", dir, data)
		}
		for _, record := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			if record != "" {
				counts[record]++
			}
		}
	}
	root := archiveDir(path)
	archives, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range archives {
		if entry.IsDir() {
			readRecords(filepath.Join(root, entry.Name()), rawArchive)
		}
	}
	readRecords(dir, "active")
	for i := range records {
		record := fmt.Sprintf("%03d", i)
		if counts[record] != 1 {
			t.Errorf("record %q occurs %d times", record, counts[record])
		}
		delete(counts, record)
	}
	if len(counts) != 0 {
		t.Errorf("unexpected records: %v", counts)
	}
}

func TestWriteRotatesExistingOversizedFile(t *testing.T) {
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	if err := os.WriteFile(active, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	sink, err := Open(Config{Filename: active, MaxBytes: 2})
	if err != nil {
		t.Fatal(err)
	}
	writeAndClose(t, sink, "x")
	assertArchives(t, dir, "existing")
	assertContents(t, dir, "active", "x")
}
