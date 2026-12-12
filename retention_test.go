package filesink

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func retentionFixture(t *testing.T, policy RetentionPolicy) (*Sink, string, string) {
	t.Helper()
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	root := archiveDir(active)
	if err := createArchiveRoot(root, active, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	sink, err := Open(Config{Filename: active, Retention: policy})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := sink.Write([]byte("active bytes")); err != nil {
		t.Fatal(err)
	}
	return sink, dir, root
}

func retentionSegment(t *testing.T, root string, seq int, stamp time.Time, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(root, fmt.Sprintf("%020d-%s", seq, stamp.UTC().Format(segmentTime)))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, payload := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRetentionAgeThenSequenceCountAndBytes(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{
		MaxAge: time.Hour, MaxBackups: 3, MaxTotalBytes: 5,
	})
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	before, err := activeIdentity(sink.path)
	if err != nil {
		t.Fatal(err)
	}
	future := retentionSegment(t, root, 1, now.Add(time.Hour), map[string]string{rawArchive: "first"})
	second := retentionSegment(t, root, 2, now.Add(-time.Minute), map[string]string{rawArchive: "22"})
	expired := retentionSegment(t, root, 3, now.Add(-time.Hour), map[string]string{rawArchive: "old"})
	fourth := retentionSegment(t, root, 4, now, map[string]string{gzipArchive: "four"})
	fifth := retentionSegment(t, root, 5, now, map[string]string{rawArchive: "5"})
	if err := os.WriteFile(filepath.Join(root, "unrelated"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var removed []string
	err = sink.maintainLocked(now, func(path string) error {
		removed = append(removed, path)
		return os.Remove(path)
	})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, path := range []string{expired, future, second} {
		want = append(want, filepath.Join(path, rawArchive), path)
	}
	if !slices.Equal(removed, want) {
		t.Fatalf("deletion order = %v, want %v", removed, want)
	}

	assertContents(t, dir, "active", "active bytes")
	if _, err := verifyIdentity(sink.path, before); err != nil {
		t.Fatal(err)
	}
	assertContents(t, fourth, gzipArchive, "four")
	assertContents(t, fifth, rawArchive, "5")
	assertContents(t, root, "unrelated", "keep")
	inventory := archiveInventory(t, root)
	if err := sink.maintainLocked(now, os.Remove); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(archiveInventory(t, root), inventory) {
		t.Fatal("repeated maintenance changed inventory")
	}
}

func TestRetentionCountAndAgeBoundaries(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	t.Run("age boundary and clock rollback", func(t *testing.T) {
		sink, _, root := retentionFixture(t, RetentionPolicy{MaxAge: time.Hour})
		retentionSegment(t, root, 1, now.Add(-time.Hour), map[string]string{rawArchive: "boundary"})
		young := retentionSegment(t, root, 2, now.Add(-time.Hour+time.Nanosecond), map[string]string{rawArchive: "young"})
		future := retentionSegment(t, root, 3, now.Add(time.Hour), map[string]string{rawArchive: "future"})
		if err := sink.maintainLocked(now, os.Remove); err != nil {
			t.Fatal(err)
		}
		if err := sink.maintainLocked(now.Add(-2*time.Hour), os.Remove); err != nil {
			t.Fatal(err)
		}
		assertContents(t, young, rawArchive, "young")
		assertContents(t, future, rawArchive, "future")
		if _, err := os.Stat(filepath.Join(root, fmt.Sprintf("%020d-%s", 1, now.Add(-time.Hour).Format(segmentTime)))); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("expired segment still present: %v", err)
		}
	})
	t.Run("count alone", func(t *testing.T) {
		sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
		older := retentionSegment(t, root, 1, now, map[string]string{rawArchive: "one"})
		// Sequence governs capacity ordering even when the clock goes backward.
		newer := retentionSegment(t, root, 2, now.Add(-time.Hour), map[string]string{rawArchive: "two"})
		if err := sink.Maintain(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(older); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("oldest sequence still present: %v", err)
		}
		assertContents(t, newer, rawArchive, "two")
		if err := sink.Close(); err != nil {
			t.Fatal(err)
		}
		if err := sink.Maintain(); !errors.Is(err, fs.ErrClosed) {
			t.Fatalf("closed maintenance = %v", err)
		}
	})
}

func TestRetentionStopsOnFirstFailureAndRecoversEmptySegment(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	oldest := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "oldest"})
	middle := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "middle"})
	newest := retentionSegment(t, root, 3, time.Now(), map[string]string{rawArchive: "newest"})
	fault := errors.New("directory removal denied")
	err := sink.maintainLocked(time.Now(), func(path string) error {
		if path == oldest {
			return &fs.PathError{Op: "remove", Path: path, Err: fault}
		}
		return os.Remove(path)
	})
	if !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance = %v", err)
	}
	entries, err := os.ReadDir(oldest)
	if err != nil || len(entries) != 0 {
		t.Fatalf("partial progress left %v, %v", entries, err)
	}
	assertContents(t, middle, rawArchive, "middle")
	assertContents(t, newest, rawArchive, "newest")
	if n, err := sink.Write([]byte("+after")); err != nil || n != 6 {
		t.Fatalf("append after maintenance failure = (%d, %v)", n, err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertArchives(t, dir, "newest")
	assertContents(t, dir, "active", "active bytes+after")
}

func TestRetentionAtArchiveCapacityFreesRotationSlot(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "first"})
	second := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "second"})
	for i := 3; i < archiveLimit; i++ {
		name := filepath.Join(root, fmt.Sprintf("foreign-%d", i))
		if err := os.WriteFile(name, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := sink.Rotate(); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
		t.Fatalf("rotation at capacity = %v", err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("oldest archive after maintenance: %v", err)
	}
	assertContents(t, second, rawArchive, "second")
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	assertArchives(t, dir, "second", "active bytes")
	assertContents(t, root, "foreign-3", "keep")
	assertContents(t, dir, "active", "")
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != archiveLimit {
		t.Fatalf("entries after rotation = %d, %v", len(entries), err)
	}
	if err := os.WriteFile(filepath.Join(root, "over-limit"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance above capacity = %v", err)
	}
	assertArchives(t, dir, "second", "active bytes")
	assertContents(t, root, "over-limit", "keep")
}

func TestRetentionRefusesAmbiguousStore(t *testing.T) {
	for _, scenario := range []string{"active alias", "unfinished compression", "foreign child", "invalid marker", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
			old := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "old"})
			bad := retentionSegment(t, root, 2, time.Now(), nil)
			switch scenario {
			case "active alias":
				if err := os.Link(sink.path, filepath.Join(bad, rawArchive)); err != nil {
					t.Fatal(err)
				}
			case "unfinished compression":
				for _, name := range []string{rawArchive, gzipStage, gzipArchive} {
					if err := os.WriteFile(filepath.Join(bad, name), []byte("preserve"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			case "foreign child":
				if err := os.WriteFile(filepath.Join(bad, "unrelated"), []byte("preserve"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "invalid marker":
				if err := os.WriteFile(filepath.Join(root, archiveMarker), []byte("foreign marker"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(sink.path, filepath.Join(bad, rawArchive)); err != nil {
					if symlinksUnavailable(err) {
						t.Skipf("symlink fixture unavailable: %v", err)
					}
					t.Fatal(err)
				}
			}
			inventory := archiveInventory(t, root)
			err := sink.maintainLocked(time.Now(), func(path string) error {
				t.Errorf("attempted removal despite unsafe layout: %s", path)
				return fs.ErrPermission
			})
			if !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
				t.Fatalf("maintenance = %v, want recoverable invalid-store error", err)
			}
			if !slices.Equal(archiveInventory(t, root), inventory) {
				t.Fatal("maintenance changed an unsafe store")
			}
			assertContents(t, old, rawArchive, "old")
			assertContents(t, dir, "active", "active bytes")
		})
	}
}

func TestRetentionRevalidatesReplacementBeforePruning(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "first"})
	second := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "second"})
	third := retentionSegment(t, root, 3, time.Now(), map[string]string{rawArchive: "third"})
	err := sink.maintainLocked(time.Now(), func(path string) error {
		if path == first {
			raw := filepath.Join(second, rawArchive)
			if err := os.Rename(raw, filepath.Join(root, "saved")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(raw, []byte("replacement"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return os.Remove(path)
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("maintenance = %v, want archive replacement rejected", err)
	}
	assertContents(t, second, rawArchive, "replacement")
	assertContents(t, root, "saved", "second")
	assertContents(t, third, rawArchive, "third")
	assertContents(t, dir, "active", "active bytes")
}

func TestRetentionPreservesUnexpectedFileAfterUnlink(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "first"})
	second := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "second"})
	third := retentionSegment(t, root, 3, time.Now(), map[string]string{rawArchive: "third"})
	err := sink.maintainLocked(time.Now(), func(path string) error {
		if err := os.Remove(path); err != nil {
			return err
		}
		if path == filepath.Join(first, rawArchive) {
			return os.WriteFile(filepath.Join(first, "unexpected"), []byte("keep"), 0o600)
		}
		return nil
	})
	if err == nil || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance = %v, want a recoverable directory removal failure", err)
	}
	assertContents(t, first, "unexpected", "keep")
	assertContents(t, second, rawArchive, "second")
	assertContents(t, third, rawArchive, "third")
	assertContents(t, dir, "active", "active bytes")
}

type sizedFile struct {
	fs.FileInfo
	size int64
}

func (f sizedFile) Size() int64 { return f.size }

func TestRetentionByteBudgetAvoidsOverflow(t *testing.T) {
	archives := []storedArchive{
		{file: archiveEntry{info: sizedFile{size: math.MaxInt64}}},
		{file: archiveEntry{info: sizedFile{size: math.MaxInt64 - 1}}},
		{file: archiveEntry{info: sizedFile{size: 1}}},
	}
	if cutoff := retentionCutoff(archives, RetentionPolicy{MaxTotalBytes: math.MaxInt64}); cutoff != 1 {
		t.Fatalf("cutoff = %d, want exact-budget suffix", cutoff)
	}
	if cutoff := retentionCutoff(archives, RetentionPolicy{MaxTotalBytes: math.MaxInt64 - 1}); cutoff != 2 {
		t.Fatalf("cutoff = %d, want newest-only suffix", cutoff)
	}
	if cutoff := retentionCutoff(archives[:1], RetentionPolicy{MaxTotalBytes: 1}); cutoff != 1 {
		t.Fatalf("cutoff = %d, want oversized archive removed", cutoff)
	}
}

func TestRetentionDisabledAndAbsentStore(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	raw := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "keep"})
	inventory := archiveInventory(t, root)
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(archiveInventory(t, root), inventory) {
		t.Fatal("disabled policy changed the archive store")
	}
	assertContents(t, raw, rawArchive, "keep")

	active := filepath.Join(testDir(t), "active")
	sink, err := Open(Config{Filename: active, Retention: RetentionPolicy{MaxBackups: 1}})
	if err != nil {
		t.Fatal(err)
	}
	maintainErr := sink.Maintain()
	if err := errors.Join(maintainErr, sink.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(archiveDir(active)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("maintenance changed the missing archive store: %v", err)
	}
}

func TestRetentionUnlinkFailureKeepsInventory(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "first"})
	second := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "second"})
	inventory := archiveInventory(t, root)
	fault := errors.New("unlink denied")
	err := sink.maintainLocked(time.Now(), func(path string) error {
		if path != filepath.Join(first, rawArchive) {
			t.Errorf("unexpected removal of %s", path)
		}
		return fault
	})
	if !errors.Is(err, fault) || errors.Is(err, ErrFailed) || errors.Is(err, ErrRetentionUnsatisfied) || !slices.Equal(archiveInventory(t, root), inventory) {
		t.Fatalf("maintenance = %v, want failure without filesystem changes", err)
	}
	assertContents(t, first, rawArchive, "first")
	assertContents(t, second, rawArchive, "second")
	assertContents(t, dir, "active", "active bytes")
}

func TestRetentionSerializesWithWrite(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "old"})
	retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "new"})
	const writes = 16
	var group sync.WaitGroup
	group.Go(func() {
		for range writes {
			if _, err := sink.Write([]byte("x")); err != nil {
				t.Error(err)
			}
		}
	})
	group.Go(func() {
		for range writes {
			if err := sink.Maintain(); err != nil {
				t.Error(err)
			}
		}
	})
	group.Wait()
	assertContents(t, dir, "active", "active bytes"+strings.Repeat("x", writes))
	assertArchives(t, dir, "new")
}
