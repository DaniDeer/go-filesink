//go:build linux

package filesink

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const boundedStorageEnv = "GO_FILESINK_C5_BOUNDED_TMPFS"
const maxC5TmpfsBytes = 64 << 20
const tmpfsMagic = 0x01021994

func TestBoundedStorageExhaustion(t *testing.T) {
	root := os.Getenv(boundedStorageEnv)
	if root == "" {
		t.Skipf("requires an explicitly verified private bounded tmpfs via %s", boundedStorageEnv)
	}
	if filepath.Clean(root) != "/dev/shm" {
		t.Fatalf("bounded storage root = %q, want the verified container-private /dev/shm", root)
	}
	stat := boundedTmpfsStat(t, root)
	total := tmpfsBytes(t, stat.Bsize, stat.Blocks)
	free := tmpfsBytes(t, stat.Bsize, stat.Bavail)
	if total == 0 || total > maxC5TmpfsBytes || total < 8<<20 {
		t.Fatalf("tmpfs capacity = %d bytes; require 8..64 MiB", total)
	}
	if free != total {
		t.Skipf("bounded tmpfs is not empty before test: free=%d total=%d", free, total)
	}
	t.Logf("bounded storage: tmpfs total=%d free=%d bytes", total, free)

	t.Run("partial active append and recovery after space release", func(t *testing.T) {
		dir := newBoundedTestDir(t, root)
		path := filepath.Join(dir, "active")
		sink, err := Open(Config{Filename: path})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		})
		filler := fillTmpfsTo(t, dir, 512<<10)
		payload := bytes.Repeat([]byte("append-boundary-record-"), (2<<20)/23)
		n, writeErr := sink.Write(payload)
		if !errors.Is(writeErr, syscall.ENOSPC) {
			t.Fatalf("Write error = %v, want native ENOSPC", writeErr)
		}
		if n < 0 || n >= len(payload) {
			t.Fatalf("Write accepted %d of %d bytes; expect a valid bounded partial write", n, len(payload))
		}
		if errors.Is(writeErr, ErrFailed) {
			t.Fatalf("ordinary append exhaustion became terminal: %v", writeErr)
		}
		assertContents(t, dir, "active", string(payload[:n]))
		filler.release(t)
		if n2, err := sink.Write(payload[n:]); err != nil || n2 != len(payload)-n {
			t.Fatalf("Write after space release = (%d, %v), want %d bytes", n2, err, len(payload)-n)
		}
		assertContents(t, dir, "active", string(payload))
	})

	t.Run("compression stage exhaustion preserves raw and retries", func(t *testing.T) {
		dir := newBoundedTestDir(t, root)
		path := filepath.Join(dir, "active")
		sink, err := Open(Config{Filename: path, Gzip: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		})
		payload := deterministicNoise(8 << 20)
		if _, err := sink.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := sink.Rotate(); err != nil {
			t.Fatal(err)
		}
		segments := consumerArchiveDirs(t, archiveDir(path))
		if len(segments) != 1 {
			t.Fatalf("archive segments before exhaustion = %d, want 1", len(segments))
		}
		segment := segments[0]
		filler := fillTmpfsTo(t, dir, 512<<10)
		maintainErr := sink.Maintain()
		if !errors.Is(maintainErr, syscall.ENOSPC) {
			t.Fatalf("Maintain error = %v, want native ENOSPC", maintainErr)
		}
		if errors.Is(maintainErr, ErrFailed) {
			t.Fatalf("stage exhaustion became terminal: %v", maintainErr)
		}
		assertContents(t, segment, rawArchive, string(payload))
		if _, err := os.Lstat(filepath.Join(segment, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("published gzip after exhausted stage = %v, want absent", err)
		}
		assertNoLiveReservations(t, sink)
		filler.release(t)
		if err := sink.Maintain(); err != nil {
			t.Fatalf("Maintain retry after space release = %v", err)
		}
		assertDecoded(t, segment, payload)
		if got := archiveInventory(t, segment); len(got) != 2 || got[1] != gzipArchive {
			t.Fatalf("archive inventory after retry = %v, want raw-free published gzip", got)
		}
	})
}

func boundedTmpfsStat(t *testing.T, path string) syscall.Statfs_t {
	t.Helper()
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		t.Fatal(err)
	}
	if stat.Type != tmpfsMagic {
		t.Fatalf("bounded storage filesystem type = %#x, want tmpfs %#x", stat.Type, tmpfsMagic)
	}
	return stat
}

func newBoundedTestDir(t *testing.T, root string) string {
	t.Helper()
	dir, err := os.MkdirTemp(root, "go-filesink-c5-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// #nosec G703 -- dir is returned by MkdirTemp beneath the verified private /dev/shm.
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove isolated tmpfs test directory: %v", err)
		}
	})
	return dir
}

type tmpfsFiller struct {
	path string
	file *os.File
}

func fillTmpfsTo(t *testing.T, dir string, leaveBytes uint64) *tmpfsFiller {
	t.Helper()
	path := filepath.Join(dir, "bounded-storage-filler")
	// #nosec G304,G703 -- path is a fixed child of a unique test-owned temporary directory.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	filler := &tmpfsFiller{path: path, file: f}
	t.Cleanup(func() { filler.cleanup(t) })
	chunk := bytes.Repeat([]byte{0xa5}, 256<<10)
	for {
		stat := boundedTmpfsStat(t, dir)
		free := tmpfsBytes(t, stat.Bsize, stat.Bavail)
		if free <= leaveBytes {
			break
		}
		writeSize := min(uint64(len(chunk)), free-leaveBytes)
		n, writeErr := f.Write(chunk[:writeSize])
		if writeErr != nil {
			if errors.Is(writeErr, syscall.ENOSPC) {
				break
			}
			t.Fatalf("write bounded synthetic filler: %v", writeErr)
		}
		if n == 0 {
			t.Fatal("bounded filler write made no progress")
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	filler.file = nil
	stat := boundedTmpfsStat(t, dir)
	free := tmpfsBytes(t, stat.Bsize, stat.Bavail)
	if free > leaveBytes+uint64(len(chunk)) {
		t.Fatalf("tmpfs free space after fill = %d, target <= %d", free, leaveBytes+uint64(len(chunk)))
	}
	t.Logf("bounded tmpfs before operation: total=%d free=%d bytes", tmpfsBytes(t, stat.Bsize, stat.Blocks), free)
	return filler
}

func (f *tmpfsFiller) release(t *testing.T) {
	t.Helper()
	f.cleanup(t)
	stat := boundedTmpfsStat(t, filepath.Dir(f.path))
	t.Logf("bounded tmpfs after filler removal: free=%d bytes", tmpfsBytes(t, stat.Bsize, stat.Bavail))
}

func tmpfsBytes(t *testing.T, blockSize int64, blocks uint64) uint64 {
	t.Helper()
	if blockSize <= 0 {
		t.Fatalf("invalid statfs block size/count: %d/%d", blockSize, blocks)
	}
	// #nosec G115 -- statfs reports a positive block size; checked before conversion.
	unit := uint64(blockSize)
	if blocks > ^uint64(0)/unit {
		t.Fatal("statfs byte count overflows uint64")
	}
	return unit * blocks
}

func deterministicNoise(size int) []byte {
	data := make([]byte, size)
	state := uint64(0x9e3779b97f4a7c15)
	for index := range data {
		state ^= state >> 12
		state ^= state << 25
		state ^= state >> 27
		data[index] = byte(state * 0x2545f4914f6cdd1d >> 56)
	}
	return data
}

func (f *tmpfsFiller) cleanup(t *testing.T) {
	t.Helper()
	if f.file != nil {
		if err := f.file.Close(); err != nil {
			t.Error(err)
		}
		f.file = nil
	}
	if err := os.Remove(f.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}
