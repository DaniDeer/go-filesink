package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestWindowsCompressionSharingDenialPreservesRaw(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "original"})
	ops := filesystemCompression()
	ops.remove = func(path string) error {
		if filepath.Base(path) != rawArchive {
			return os.Remove(path)
		}
		name, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		handle, err := syscall.CreateFile(name, syscall.GENERIC_READ,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		return errors.Join(os.Remove(path), syscall.CloseHandle(handle))
	}
	const sharingViolation syscall.Errno = 32
	if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, sharingViolation) || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance = %v, want sharing violation", err)
	}
	assertContents(t, segment, rawArchive, "original")
	assertDecoded(t, segment, []byte("original"))
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(segment, rawArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("raw after recovery: %v", err)
	}
	assertDecoded(t, segment, []byte("original"))
	assertContents(t, dir, "active", "active bytes")
}

func TestWindowsCompressionPreservesReadOnlyRaw(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "read-only"})
	raw := filepath.Join(segment, rawArchive)
	if err := os.Chmod(raw, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(raw, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	})
	if err := sink.Maintain(); !errors.Is(err, fs.ErrPermission) || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance = %v, want read-only removal error", err)
	}
	info, err := os.Stat(raw)
	if err != nil || info.Mode().Perm()&0o222 != 0 {
		t.Fatalf("read-only attribute changed: %v, %v", info, err)
	}
	assertContents(t, segment, rawArchive, "read-only")
	assertDecoded(t, segment, []byte("read-only"))
}
