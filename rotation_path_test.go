package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestRotationWithUnrepresentableArchivePath(t *testing.T) {
	for _, tc := range []struct {
		name     string
		maxBytes int64
	}{
		{name: "append only"},
		{name: "automatic rotation", maxBytes: 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testDir(t)
			name := longestComponent(t, dir)
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte("seed"), 0o600); err != nil {
				t.Fatal(err)
			}
			before := fileIdentity(t, path)
			var pathErr *fs.PathError
			probeErr := os.Mkdir(archiveDir(path), 0o700)
			if !errors.As(probeErr, &pathErr) || !componentLimitError(pathErr.Err) {
				t.Fatalf("archive directory probe = %v, want native component limit error", probeErr)
			}

			sink, err := Open(Config{Filename: path, MaxBytes: tc.maxBytes})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := sink.Close(); err != nil {
					t.Error(err)
				}
			})
			if tc.maxBytes == 0 {
				err = sink.Rotate()
			} else {
				var n int
				n, err = sink.Write([]byte("would cross threshold"))
				if n != 0 {
					t.Errorf("failed pre-write rotation accepted %d bytes", n)
				}
			}
			var rotationErr *fs.PathError
			if !errors.As(err, &rotationErr) || rotationErr.Path != archiveDir(path) ||
				!componentLimitError(rotationErr.Err) || errors.Is(err, ErrFailed) {
				t.Fatalf("rotation = %v, want recoverable archive name error", err)
			}
			assertContents(t, dir, name, "seed")
			if !os.SameFile(before, fileIdentity(t, path)) {
				t.Fatal("failed rotation replaced the active file")
			}
			if n, err := sink.Write([]byte("+ok")); n != 3 || err != nil {
				t.Fatalf("append after failed rotation = (%d, %v)", n, err)
			}
			if err := errors.Join(sink.Sync(), sink.Close()); err != nil {
				t.Fatal(err)
			}
			assertContents(t, dir, name, "seed+ok")
			if !os.SameFile(before, fileIdentity(t, path)) {
				t.Fatal("appending changed the active file identity")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != name {
				t.Fatalf("directory contents changed: %v, %v", entries, err)
			}
			checkClosed(t, sink)
			if err := sink.Rotate(); !errors.Is(err, fs.ErrClosed) {
				t.Fatalf("closed rotation = %v", err)
			}
		})
	}
}

// Use a bounded search against the actual filesystem rather than assuming a
// component limit. Each pathname is an ASCII basename in the same parent.
func longestComponent(t *testing.T, dir string) string {
	t.Helper()
	fits := func(n int) bool {
		path := filepath.Join(dir, strings.Repeat("x", n))
		err := os.Mkdir(path, 0o700)
		if componentLimitError(err) {
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return true
	}

	low, high := 0, 32
	for fits(high) {
		low, high = high, high*2
		if high > 32768 {
			t.Skip("could not locate the filesystem limit within the fixture bound")
		}
	}
	for low+1 < high {
		mid := low + (high-low)/2
		if fits(mid) {
			low = mid
		} else {
			high = mid
		}
	}
	if low == 0 {
		t.Fatal("could not create any filename limit fixture")
	}
	return strings.Repeat("x", low)
}

func componentLimitError(err error) bool {
	if errors.Is(err, syscall.ENAMETOOLONG) {
		return true
	}
	// The fixture parent exists and the ASCII candidates have no invalid
	// characters. Windows can report invalid name for an overlong name.
	return runtime.GOOS == "windows" &&
		(archivePathLengthError(err) || errors.Is(err, fs.ErrNotExist))
}

func fileIdentity(t *testing.T, path string) fs.FileInfo {
	t.Helper()
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	info, statErr := file.Stat()
	if err := errors.Join(statErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	return info
}

func TestArchiveLookupLengthErrorIsPreservedForRepresentableComponent(t *testing.T) {
	root := filepath.Join(testDir(t), ".active.filesink")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	// The relative lookup can still find the store, so a full-path length
	// error alone is insufficient to bypass recovery.
	fullPathErr := &fs.PathError{Op: "lstat", Path: root, Err: syscall.ENAMETOOLONG}
	if err := checkArchiveComponent(root, fullPathErr); !errors.Is(err, fullPathErr) {
		t.Fatalf("component verification = %v, want original lookup error", err)
	}
}
