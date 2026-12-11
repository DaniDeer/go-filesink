//go:build linux || darwin

package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func symlinksUnavailable(error) bool { return false }

func TestAcquireRejectsFIFO(t *testing.T) {
	path := filepath.Join(testDir(t), "fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	file, _, _, err := acquire(Config{Filename: path}, nil)
	if file != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("acquire = (%v, %v), want FIFO rejected before opening", file, err)
	}
}

func TestAcquireUnixPermissions(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	file, _, _, err := acquire(Config{Filename: path}, openOSFile)
	if err != nil {
		t.Fatal(err)
	}
	info, statErr := file.Stat()
	if err := errors.Join(statErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&^0o600 != 0 {
		t.Fatalf("creation permissions = %o", info.Mode().Perm())
	}
	if err := os.Chmod(path, 0o200); err != nil {
		t.Fatal(err)
	}
	file, _, _, err = acquire(Config{Filename: path}, openOSFile)
	if err != nil {
		t.Fatal(err)
	}
	info, statErr = file.Stat()
	if err := errors.Join(statErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o200 {
		t.Fatalf("existing permissions changed to %o", info.Mode().Perm())
	}
}
