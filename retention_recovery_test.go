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

func TestRetentionRecoversAfterProcessInterruption(t *testing.T) {
	const envKey = "FILESINK_RETENTION_TEST_STAGE"
	if stage := os.Getenv(envKey); stage != "" {
		interruptRetention(t, stage)
		return
	}
	for _, stage := range []string{"file removed", "directory removed"} {
		t.Run(stage, func(t *testing.T) {
			policy := RetentionPolicy{MaxBackups: 1}
			sink, dir, root := retentionFixture(t, policy)
			first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "first"})
			second := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "second"})
			third := retentionSegment(t, root, 3, time.Now(), map[string]string{rawArchive: "third"})
			if err := os.WriteFile(filepath.Join(root, "unrelated"), []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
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
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestRetentionRecoversAfterProcessInterruption$")
			cmd.Dir = dir
			cmd.Env = append(cmd.Environ(), envKey+"="+stage)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 37 {
				t.Fatalf("child did not reach %q: %v\n%s", stage, err, out)
			}
			if stage == "file removed" {
				entries, err := os.ReadDir(first)
				if err != nil || len(entries) != 0 {
					t.Fatalf("interrupted segment = %v, %v", entries, err)
				}
			} else if _, err := os.Stat(first); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("segment after directory removal: %v", err)
			}
			assertContents(t, second, rawArchive, "second")
			assertContents(t, third, rawArchive, "third")

			var inventory []string
			for reopen := range 2 {
				recovered, err := Open(Config{Filename: sink.path, Retention: policy})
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
				assertContents(t, root, "unrelated", "keep")
				assertArchives(t, dir, "third")
				latest := archiveInventory(t, root)
				if reopen == 1 && !slices.Equal(latest, inventory) {
					t.Fatalf("repeat recovery changed the store: %v, want %v", latest, inventory)
				}
				inventory = latest
			}
		})
	}
}

func interruptRetention(t *testing.T, stage string) {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Retention: RetentionPolicy{MaxBackups: 1}})
	if err != nil {
		t.Fatal(err)
	}
	err = sink.maintainLocked(time.Now(), func(path string) error {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		if (info.IsDir() && stage == "directory removed") || (!info.IsDir() && stage == "file removed") {
			os.Exit(37)
		}
		return nil
	})
	t.Fatalf("expected interruption, maintenance returned %v", err)
}
