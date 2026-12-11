package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsRetentionPreservesReadOnlyArchive(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	old := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "read-only"})
	newer := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "newer"})
	raw := filepath.Join(old, rawArchive)
	if err := os.Chmod(raw, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(raw, 0o600); err != nil {
			t.Error(err)
		}
	})
	if err := sink.Maintain(); !errors.Is(err, fs.ErrPermission) || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance = %v, want the read-only removal error", err)
	}
	info, err := os.Stat(raw)
	if err != nil || info.Mode().Perm()&0o222 != 0 {
		t.Fatalf("read-only attribute changed: %v, %v", info, err)
	}
	assertContents(t, old, rawArchive, "read-only")
	assertContents(t, newer, rawArchive, "newer")
	assertContents(t, dir, "active", "active bytes")
}
