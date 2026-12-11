package filesink

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func seededSink(t *testing.T) (*Sink, string) {
	t.Helper()
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	if n, err := sink.Write([]byte("original")); n != 8 || err != nil {
		t.Fatalf("seed write = (%d, %v)", n, err)
	}
	return sink, dir
}

func TestRotateLinkFailureLeavesSinkWritable(t *testing.T) {
	sink, dir := seededSink(t)
	fault := errors.New("hard links unavailable")
	ops := filesystemRotation()
	ops.link = func(_, _ string) error { return fault }
	if err := sink.rotateLocked(ops); !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want recoverable link failure", err)
	}
	if _, err := sink.Write([]byte("+suffix")); err != nil {
		t.Fatal(err)
	}
	assertArchives(t, dir)
	assertContents(t, dir, "active", "original+suffix")
}

func TestRotateOccupiedArchiveDoesNotReplaceIt(t *testing.T) {
	sink, dir := seededSink(t)
	ops := filesystemRotation()
	ops.link = func(active, raw string) error {
		if err := os.WriteFile(raw, []byte("occupant"), 0o600); err != nil {
			t.Fatal(err)
		}
		return os.Link(active, raw)
	}
	err := sink.rotateLocked(ops)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("rotation = %v, want collision", err)
	}
	assertFailedSink(t, sink, fs.ErrExist)
	assertArchives(t, dir, "occupant")
	assertContents(t, dir, "active", "original")
}

func TestRotateFailedUnlinkRecoveredByOpen(t *testing.T) {
	sink, dir := seededSink(t)
	fault := errors.New("active unlink denied")
	ops := filesystemRotation()
	ops.remove = func(path string) error {
		if path == sink.path {
			return fault
		}
		return os.Remove(path)
	}
	if err := sink.rotateLocked(ops); !errors.Is(err, fault) || !errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want terminal unlink failure", err)
	}
	handler := slog.NewJSONHandler(sink, nil)
	record := slog.NewRecord(time.Time{}, slog.LevelInfo, "rejected event", 0)
	if err := handler.Handle(t.Context(), record); !errors.Is(err, ErrFailed) || !errors.Is(err, fault) {
		t.Fatalf("Handle on failed sink = %v, want ErrFailed and original cause", err)
	}
	assertFailedSink(t, sink, fault)
	if err := handler.Handle(t.Context(), record); !errors.Is(err, fs.ErrClosed) || errors.Is(err, ErrFailed) {
		t.Fatalf("Handle after Close = %v, want fs.ErrClosed", err)
	}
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

func TestRotateExclusiveReplacementConflict(t *testing.T) {
	sink, dir := seededSink(t)
	ops := filesystemRotation()
	ops.open = func(path string, flags int, mode fs.FileMode) (activeFile, error) {
		if err := os.WriteFile(path, []byte("unexpected"), 0o600); err != nil {
			t.Fatal(err)
		}
		return openOSFile(path, flags, mode)
	}
	if err := sink.rotateLocked(ops); !errors.Is(err, fs.ErrExist) || !errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want terminal replacement conflict", err)
	}
	assertFailedSink(t, sink, fs.ErrExist)
	assertArchives(t, dir, "original")
	assertContents(t, dir, "active", "unexpected")
}

func TestRotateSyncAndCloseFailures(t *testing.T) {
	for _, step := range []string{"sync", "close"} {
		t.Run(step, func(t *testing.T) {
			sink, dir := seededSink(t)
			fault := errors.New(step + " failed")
			cleanupFault := errors.New("reservation cleanup failed")
			handle := &rotationFaultFile{activeFile: sink.file}
			if step == "sync" {
				handle.syncErr = fault
			} else {
				handle.closeErr = fault
			}
			sink.file = handle
			ops := filesystemRotation()
			ops.remove = func(string) error { return cleanupFault }
			err := sink.rotateLocked(ops)
			if !errors.Is(err, fault) || !errors.Is(err, cleanupFault) {
				t.Fatalf("rotation = %v, want operation and cleanup errors", err)
			}
			if step == "close" {
				assertFailedSink(t, sink, fault)
			} else if errors.Is(err, ErrFailed) {
				t.Fatalf("sync failure invalidated append handle: %v", err)
			}
			assertContents(t, dir, "active", "original")
		})
	}
}

type rotationFaultFile struct {
	activeFile
	syncErr, closeErr error
}

func (f *rotationFaultFile) Sync() error {
	if f.syncErr != nil {
		return f.syncErr
	}
	return f.activeFile.Sync()
}

func (f *rotationFaultFile) Close() error {
	return errors.Join(f.closeErr, f.activeFile.Close())
}

func assertFailedSink(t *testing.T, sink *Sink, cause error) {
	t.Helper()
	if n, err := sink.Write([]byte("reject")); n != 0 || !errors.Is(err, ErrFailed) || !errors.Is(err, cause) {
		t.Fatalf("failed write = (%d, %v)", n, err)
	}
	for _, call := range []func() error{sink.Sync, sink.Rotate, sink.Maintain} {
		if err := call(); !errors.Is(err, ErrFailed) || !errors.Is(err, cause) {
			t.Fatalf("failed operation = %v", err)
		}
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	checkClosed(t, sink)
}

func TestWriteDoesNotAcceptBytesWhenPreRotationFails(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sink.Write([]byte("seed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(archiveDir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if n, err := sink.Write([]byte("blocked")); n != 0 || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("write = (%d, %v), want no accepted bytes", n, err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "seed")
}

func TestReserveBoundsCollisionRetries(t *testing.T) {
	sink, dir := seededSink(t)
	ops := filesystemRotation()
	attempts := 0
	ops.mkdir = func(path string, mode fs.FileMode) error {
		if path == archiveDir(sink.path) {
			return os.Mkdir(path, mode)
		}
		attempts++
		return fs.ErrExist
	}
	if err := sink.rotateLocked(ops); !errors.Is(err, fs.ErrInvalid) || attempts != segmentRetries {
		t.Fatalf("rotation = %v, mkdir attempts = %d", err, attempts)
	}
	assertArchives(t, dir)
	assertContents(t, dir, "active", "original")
}

func TestArchiveLimitAndSequenceExhaustion(t *testing.T) {
	for _, scenario := range []string{"full", "sequence exhausted"} {
		t.Run(scenario, func(t *testing.T) {
			sink, dir := seededSink(t)
			root := archiveDir(sink.path)
			if err := createArchiveRoot(root, sink.path, os.Mkdir); err != nil {
				t.Fatal(err)
			}
			if scenario == "full" {
				// Unknown root entries count toward the bound and stay in place.
				for i := 1; i < archiveLimit; i++ {
					name := filepath.Join(root, strconv.Itoa(i))
					if err := os.WriteFile(name, nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				if err := os.Mkdir(filepath.Join(root, "18446744073709551615-20261211T000000.000000000Z"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := sink.Rotate(); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
				t.Fatalf("rotation = %v, want a recoverable archive limit error", err)
			}
			assertContents(t, dir, "active", "original")
			if scenario == "full" {
				entries, err := os.ReadDir(root)
				if err != nil || len(entries) != archiveLimit {
					t.Fatalf("entries = %d, error = %v", len(entries), err)
				}
			}
		})
	}
}

func TestRotateLinkFailureAndReopenFailureKeepOriginal(t *testing.T) {
	sink, dir := seededSink(t)
	linkFault := errors.New("link failed")
	reopenFault := errors.New("append handle unavailable")
	ops := filesystemRotation()
	ops.link = func(_, _ string) error { return linkFault }
	ops.open = func(string, int, fs.FileMode) (activeFile, error) {
		return nil, reopenFault
	}
	err := sink.rotateLocked(ops)
	if !errors.Is(err, linkFault) || !errors.Is(err, reopenFault) || !errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want both failures", err)
	}
	assertFailedSink(t, sink, reopenFault)
	assertArchives(t, dir)
	assertContents(t, dir, "active", "original")
}

func TestRotateChecksPublishedIdentityBeforeUnlink(t *testing.T) {
	sink, dir := seededSink(t)
	ops := filesystemRotation()
	ops.link = func(_, destination string) error {
		// Report publication success with an unexpected identity at the destination.
		return os.WriteFile(destination, []byte("unrelated"), 0o600)
	}
	err := sink.rotateLocked(ops)
	if !errors.Is(err, fs.ErrInvalid) || !errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want a terminal identity mismatch", err)
	}
	assertFailedSink(t, sink, fs.ErrInvalid)
	assertArchives(t, dir, "unrelated")
	assertContents(t, dir, "active", "original")
}

func TestRotateReservationFailureKeepsActive(t *testing.T) {
	sink, dir := seededSink(t)
	ops := filesystemRotation()
	ops.mkdir = func(path string, mode fs.FileMode) error {
		if path == archiveDir(sink.path) {
			return os.Mkdir(path, mode)
		}
		return fs.ErrPermission
	}
	if err := sink.rotateLocked(ops); !errors.Is(err, fs.ErrPermission) || errors.Is(err, ErrFailed) {
		t.Fatalf("rotation = %v, want recoverable reservation failure", err)
	}
	if _, err := sink.Write([]byte("+suffix")); err != nil {
		t.Fatal(err)
	}
	assertArchives(t, dir)
	assertContents(t, dir, "active", "original+suffix")
}
