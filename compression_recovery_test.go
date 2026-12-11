package filesink

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestCompressionRecoversAfterProcessInterruption(t *testing.T) {
	const envKey = "FILESINK_GZIP_TEST_STAGE"
	if stage := os.Getenv(envKey); stage != "" {
		interruptCompression(t, stage)
		return
	}
	for _, tc := range []struct {
		stage string
		files []string
	}{
		{"created", []string{"./", rawArchive, gzipStage}},
		{"finished", []string{"./", rawArchive, gzipStage}},
		{"linked", []string{"./", rawArchive, gzipArchive, gzipStage}},
		{"stage removed", []string{"./", rawArchive, gzipArchive}},
		{"raw removed", []string{"./", gzipArchive}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			const raw = "source\x00archive\xFF\n"
			sink, dir, root := retentionFixture(t, RetentionPolicy{})
			segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: raw})
			identity, err := activeIdentity(sink.path)
			if err != nil {
				t.Fatal(err)
			}
			if err := sink.Close(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			// #nosec G204 -- os.Executable returns this test binary and the child test is fixed.
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestCompressionRecoversAfterProcessInterruption$")
			cmd.Dir = dir
			cmd.Env = append(cmd.Environ(), envKey+"="+tc.stage)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 47 {
				t.Fatalf("child did not reach %q: %v\n%s", tc.stage, err, out)
			}
			if got := archiveInventory(t, segment); !slices.Equal(got, tc.files) {
				t.Fatalf("interrupted inventory = %v, want %v", got, tc.files)
			}
			if slices.Contains(tc.files, rawArchive) {
				assertContents(t, segment, rawArchive, raw)
			}
			if slices.Contains(tc.files, gzipArchive) {
				assertDecoded(t, segment, []byte(raw))
			}
			var published fs.FileInfo
			for range 2 {
				recovered, err := Open(Config{Filename: sink.path, Gzip: true})
				if err != nil {
					t.Fatal(err)
				}
				if err := errors.Join(recovered.Maintain(), recovered.Close()); err != nil {
					t.Fatal(err)
				}
				if _, err := verifyIdentity(sink.path, identity); err != nil {
					t.Fatal(err)
				}
				assertContents(t, dir, "active", "active bytes")
				assertDecoded(t, segment, []byte(raw))
				if got := archiveInventory(t, segment); !slices.Equal(got, []string{"./", gzipArchive}) {
					t.Fatalf("recovered inventory = %v", got)
				}
				info, err := entryIdentity(filepath.Join(segment, gzipArchive), 0)
				if err != nil {
					t.Fatal(err)
				}
				if published != nil && !os.SameFile(published, info) {
					t.Fatal("repeat recovery replaced the published archive")
				}
				published = info
			}
		})
	}
}

func interruptCompression(t *testing.T, stage string) {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Gzip: true})
	if err != nil {
		t.Fatal(err)
	}
	interrupt := func(step string, err error) error {
		if err == nil && stage == step {
			os.Exit(47)
		}
		return err
	}
	ops := filesystemCompression()
	create := ops.create
	ops.create = func(path string) (activeFile, error) {
		file, err := create(path)
		return file, interrupt("created", err)
	}
	ops.link = func(stage, final string) error {
		if err := interrupt("finished", nil); err != nil {
			return err
		}
		return interrupt("linked", os.Link(stage, final))
	}
	ops.remove = func(path string) error {
		step := "stage removed"
		if filepath.Base(path) == rawArchive {
			step = "raw removed"
		}
		return interrupt(step, os.Remove(path))
	}
	t.Fatalf("expected interruption, maintenance returned %v", sink.maintainArchives(time.Now(), ops))
}
