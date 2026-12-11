package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWindowsRotationSharingDenialPreservesBothLinks(t *testing.T) {
	sink, dir := seededSink(t)
	ops := filesystemRotation()
	ops.remove = func(path string) error {
		if path != sink.path {
			return os.Remove(path)
		}
		name, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		// Hold a real reader without FILE_SHARE_DELETE across the unlink.
		handle, err := syscall.CreateFile(name, syscall.GENERIC_READ,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		return errors.Join(os.Remove(path), syscall.CloseHandle(handle))
	}
	const sharingViolation syscall.Errno = 32
	if err := sink.rotateLocked(ops); !errors.Is(err, sharingViolation) || !errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want Windows sharing violation", err)
	}
	assertFailedSink(t, sink, sharingViolation)
	assertArchives(t, dir, "original")
	assertContents(t, dir, "active", "original")
	reopened, err := Open(Config{Filename: sink.path})
	if err != nil {
		t.Fatal(err)
	}
	writeAndClose(t, reopened, "+suffix")
	assertArchives(t, dir)
	assertContents(t, dir, "active", "original+suffix")
}

func TestWindowsRecoveryPreservesReadOnlyAlias(t *testing.T) {
	sink, dir := seededSink(t)
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	reservation, err := reserveArchive(sink.path, nil, filesystemRotation())
	if err != nil {
		t.Fatal(err)
	}
	raw := filepath.Join(reservation.path, rawArchive)
	if err := os.Link(sink.path, raw); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sink.path, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(sink.path, 0o600); err != nil {
			t.Error(err)
		}
	})
	reopened, err := Open(Config{Filename: sink.path})
	if reopened != nil || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("open = (%v, %v), want read-only recovery rejection", reopened, err)
	}
	info, err := os.Stat(sink.path)
	if err != nil || info.Mode().Perm()&0o222 != 0 {
		t.Fatalf("read-only attribute changed: %v, %v", info, err)
	}
	assertArchives(t, dir, "original")
	assertContents(t, dir, "active", "original")
}
