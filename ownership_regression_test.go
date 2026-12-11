package filesink

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestArchiveRefusesActiveFileAliasingMarker(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	root := archiveDir(path)
	if err := createArchiveRoot(root, path, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, archiveMarker)
	if err := os.Link(marker, path); err != nil {
		t.Fatal(err)
	}
	if sink, err := Open(Config{Filename: path}); sink != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Open = (%v, %v), want an invalid archive layout", sink, err)
	}
	assertContents(t, dir, "active", string(markerContents(path)))
	assertContents(t, root, archiveMarker, string(markerContents(path)))
	info, err := entryIdentity(marker, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyIdentity(path, info); err != nil {
		t.Fatal(err)
	}
}

func TestRetentionPreservesDuplicateSequencesAndOverfullSegments(t *testing.T) {
	for _, scenario := range []string{"duplicate sequence", "overfull segment"} {
		t.Run(scenario, func(t *testing.T) {
			sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
			stamp := time.Now().UTC()
			first := retentionSegment(t, root, 1, stamp, map[string]string{rawArchive: "first"})
			second := retentionSegment(t, root, 2, stamp, map[string]string{rawArchive: "second"})
			var foreign string
			if scenario == "duplicate sequence" {
				foreign = retentionSegment(t, root, 1, stamp.Add(time.Second), map[string]string{rawArchive: "duplicate"})
			} else {
				for _, name := range []string{gzipArchive, gzipStage, "unrelated"} {
					if err := os.WriteFile(filepath.Join(second, name), []byte(name), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			want := archiveInventory(t, root)
			if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
				t.Fatalf("Maintain = %v, want recoverable invalid archive layout", err)
			}
			if got := archiveInventory(t, root); !slices.Equal(got, want) {
				t.Fatalf("inventory = %v, want %v", got, want)
			}
			assertContents(t, first, rawArchive, "first")
			assertContents(t, second, rawArchive, "second")
			if scenario == "duplicate sequence" {
				assertContents(t, foreign, rawArchive, "duplicate")
			} else {
				for _, name := range []string{gzipArchive, gzipStage, "unrelated"} {
					assertContents(t, second, name, name)
				}
			}
			assertContents(t, dir, "active", "active bytes")
		})
	}
}

func TestCompressionRefusesRawReplacedBeforeOpen(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "original"})
	ops := filesystemCompression()
	open := ops.open
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		if err := os.Rename(path, filepath.Join(dir, "original")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("replaced"), 0o600); err != nil {
			t.Fatal(err)
		}
		return open(path, expected)
	}
	if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("maintenance = %v, want raw identity mismatch", err)
	}
	if want, got := []string{"./", rawArchive}, archiveInventory(t, segment); !slices.Equal(got, want) {
		t.Fatalf("archive inventory = %v, want %v", got, want)
	}
	assertContents(t, dir, "original", "original")
	assertContents(t, segment, rawArchive, "replaced")
	assertContents(t, dir, "active", "active bytes")
}

func TestRecoveryRefusesStoreReplacedBeforeRawUnlink(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	const raw = "source to preserve"
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: raw, gzipArchive: string(gzipBytes(t, []byte(raw))),
	})
	if err := os.Link(filepath.Join(segment, gzipArchive), filepath.Join(segment, gzipStage)); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(dir, "original-store")
	ops := filesystemCompression()
	ops.remove = func(name string) error {
		if filepath.Base(name) != gzipStage {
			t.Fatalf("unexpected unlink attempt: %s", name)
		}
		if err := os.Remove(name); err != nil {
			return err
		}
		if err := os.Rename(root, moved); err != nil {
			return err
		}
		if err := createArchiveRoot(root, sink.path, os.Mkdir); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(root, "unrelated"), []byte("preserve"), 0o600)
	}
	if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("maintenance = %v, want archive store identity mismatch", err)
	}
	assertContents(t, filepath.Join(moved, filepath.Base(segment)), rawArchive, raw)
	assertDecoded(t, filepath.Join(moved, filepath.Base(segment)), []byte(raw))
	assertContents(t, root, "unrelated", "preserve")
	assertContents(t, dir, "active", "active bytes")
}
