package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func symlinksUnavailable(err error) bool {
	const (
		errorNotSupported     syscall.Errno = 50
		errorPrivilegeNotHeld syscall.Errno = 1314
	)
	return errors.Is(err, errorPrivilegeNotHeld) || errors.Is(err, errorNotSupported)
}

func TestAcquireRejectsWindowsAliases(t *testing.T) {
	dir := testDir(t)
	for _, name := range []string{"NUL", "active:stream", "active.", "active "} {
		file, _, _, err := acquire(Config{Filename: dir + string(filepath.Separator) + name}, nil)
		if file != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("acquire(%q) = (%v, %v), want invalid Windows path", name, file, err)
		}
	}
}

func TestAcquireWindowsCaseAlias(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	if err := os.WriteFile(path, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "ACTIVE")
	if _, err := os.Stat(alias); errors.Is(err, fs.ErrNotExist) {
		t.Skip("test directory is case-sensitive")
	} else if err != nil {
		t.Fatal(err)
	}
	file, _, _, err := acquire(Config{Filename: alias}, openOSFile)
	if err != nil {
		t.Fatal(err)
	}
	writeAndClose(t, file, "+second")
	assertContents(t, dir, "active", "first+second")
}
