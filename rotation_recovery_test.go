package filesink

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRotationRecoversAfterProcessInterruption(t *testing.T) {
	const envKey = "FILESINK_ROTATION_TEST_STAGE"
	if stage := os.Getenv(envKey); stage != "" {
		interruptRotation(t, stage)
		return
	}
	for _, stage := range []string{"unmarked root", "reserved", "linked", "unlinked", "created"} {
		t.Run(stage, func(t *testing.T) {
			dir := testDir(t)
			path := filepath.Join(dir, "active")
			if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			// #nosec G204 -- os.Executable returns this test binary and the child test is fixed.
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestRotationRecoversAfterProcessInterruption$")
			cmd.Dir = dir
			cmd.Env = append(cmd.Environ(), envKey+"="+stage)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 17 {
				t.Fatalf("child did not reach %q: %v\n%s", stage, err, out)
			}
			sink, err := Open(Config{Filename: path})
			if stage == "unmarked root" {
				if sink != nil || !errors.Is(err, fs.ErrInvalid) {
					t.Fatalf("open unmarked store = (%v, %v)", sink, err)
				}
				assertArchives(t, dir)
				assertContents(t, dir, "active", "original")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			writeAndClose(t, sink, "+after")
			if stage == "reserved" || stage == "linked" {
				assertArchives(t, dir)
				assertContents(t, dir, "active", "original+after")
			} else {
				assertArchives(t, dir, "original")
				assertContents(t, dir, "active", "+after")
			}
			// Once resolved, reopening leaves the same state.
			again, err := Open(Config{Filename: path})
			if err != nil {
				t.Fatal(err)
			}
			if err := again.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func interruptRotation(t *testing.T, stage string) {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	// Some systems expose TempDir through a symlink.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: active})
	if err != nil {
		t.Fatal(err)
	}
	interrupt := func(step string, err error) error {
		if err == nil && stage == step {
			os.Exit(17)
		}
		return err
	}
	ops := filesystemRotation()
	ops.mkdir = func(path string, mode fs.FileMode) error {
		step := "reserved"
		if path == archiveDir(active) {
			step = "unmarked root"
		}
		return interrupt(step, os.Mkdir(path, mode))
	}
	ops.link = func(from, to string) error {
		return interrupt("linked", os.Link(from, to))
	}
	ops.remove = func(path string) error {
		err := os.Remove(path)
		if path == active {
			return interrupt("unlinked", err)
		}
		return err
	}
	ops.open = func(path string, flags int, mode fs.FileMode) (activeFile, error) {
		file, err := openOSFile(path, flags, mode)
		return file, interrupt("created", err)
	}
	t.Fatalf("expected interruption, rotation returned %v", sink.rotateLocked(ops))
}

func TestRecoveryRejectsAmbiguousAliasesWithoutRemovingThem(t *testing.T) {
	sink, dir := seededSink(t)
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	root := archiveDir(sink.path)
	if err := createArchiveRoot(root, sink.path, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"00000000000000000001-20261211T000000.000000000Z",
		"00000000000000000002-20261211T000000.000000000Z",
	} {
		segment := filepath.Join(root, name)
		if err := os.Mkdir(segment, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(sink.path, filepath.Join(segment, rawArchive)); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(Config{Filename: sink.path})
	if reopened != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("open = (%v, %v), want ambiguity error", reopened, err)
	}
	assertArchives(t, dir, "original", "original")
	assertContents(t, dir, "active", "original")
}

func TestRecoveryValidatesWholeStoreBeforeRemovingAliases(t *testing.T) {
	sink, dir := seededSink(t)
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	reservation, err := reserveArchive(sink.path, nil, filesystemRotation())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(sink.path, filepath.Join(reservation.path, rawArchive)); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(archiveDir(sink.path), "00000000000000000002-20261211T000000.000000000Z")
	if err := os.Mkdir(sibling, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sibling, "unrelated"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(Config{Filename: sink.path})
	if reopened != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("open = (%v, %v), want unexpected segment entry error", reopened, err)
	}
	assertContents(t, dir, "active", "original")
	assertContents(t, reservation.path, rawArchive, "original")
	assertContents(t, sibling, "unrelated", "keep")
}

func TestRecoveryRejectsInvalidOwnershipMarker(t *testing.T) {
	sink, dir := seededSink(t)
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	root := archiveDir(sink.path)
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	foreign := "outside the archive format"
	if err := os.WriteFile(filepath.Join(root, archiveMarker), []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(Config{Filename: sink.path})
	if reopened != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("open = (%v, %v), want an invalid marker error", reopened, err)
	}
	assertContents(t, dir, "active", "original")
	assertContents(t, root, archiveMarker, foreign)
}

func TestRecoveryRejectsAliasesBetweenArchives(t *testing.T) {
	sink, dir := seededSink(t)
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	root := archiveDir(sink.path)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var raw string
	for _, entry := range entries {
		if entry.IsDir() {
			raw = filepath.Join(root, entry.Name(), rawArchive)
		}
	}
	other := filepath.Join(root, "00000000000000000002-20261211T000000.000000000Z")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(raw, filepath.Join(other, rawArchive)); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(Config{Filename: sink.path})
	if reopened != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("open = (%v, %v), want an archive alias error", reopened, err)
	}
	assertArchives(t, dir, "original", "original")
	assertContents(t, dir, "active", "")
}
