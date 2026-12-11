package filesink_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/DaniDeer/go-filesink"
)

// TestHardLinkPublication exercises the native filesystem prerequisite in
// the runner's temporary directory. The sink itself is still to be implemented.
func TestHardLinkPublication(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	active := filepath.Join(dir, "active")
	archive := filepath.Join(dir, "archive")
	conflict := filepath.Join(dir, "conflict")
	const original = "active data"
	const unrelated = "unrelated data"

	if err := os.WriteFile(active, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conflict, []byte(unrelated), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(active, conflict); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("link to occupied destination = %v, want an already-exists error", err)
	}
	assertFileContents(t, root, "conflict", unrelated)

	if err := os.Link(active, archive); err != nil {
		t.Fatalf("link on runner filesystem: %v", err)
	}
	activeInfo, err := os.Stat(active)
	if err != nil {
		t.Fatal(err)
	}
	archiveInfo, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(activeInfo, archiveInfo) {
		t.Fatal("archive and active paths refer to different files")
	}
	if err := os.Remove(active); err != nil {
		t.Fatal(err)
	}
	assertFileContents(t, root, "archive", original)
}

func assertFileContents(t *testing.T, root *os.Root, name, want string) {
	t.Helper()
	data, err := root.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("%s contains %q, want %q", name, data, want)
	}
}
