//go:build linux

package filesink

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
)

const boundedStorageEnv = "GO_FILESINK_C5_BOUNDED_TMPFS"
const boundedStoragePrivateAckEnv = "GO_FILESINK_C5_BOUNDED_TMPFS_PRIVATE_ACK"
const boundedStorageInodesEnv = "GO_FILESINK_C5_BOUNDED_TMPFS_INODES"
const boundedStoragePrivateAck = "private-disposable-verified"
const maxC5TmpfsBytes = 64 << 20
const maxC5TmpfsInodes = 1024
const tmpfsMagic = 0x01021994

// Set boundedStorageEnv and boundedStoragePrivateAckEnv only after the test
// operator verifies that the tmpfs is private to this disposable test
// container. A small or empty filesystem alone does not establish isolation.
func TestBoundedStorageExhaustion(t *testing.T) {
	configuredRoot := os.Getenv(boundedStorageEnv)
	if configuredRoot == "" {
		t.Skipf("requires an explicitly verified private bounded tmpfs via %s", boundedStorageEnv)
	}
	var root string
	switch configuredRoot {
	case "/dev/shm":
		root = "/dev/shm"
	case "/bounded":
		root = "/bounded"
	default:
		t.Fatalf("bounded storage root %q is unsupported; use a reviewed private mount path", configuredRoot)
	}
	if os.Getenv(boundedStoragePrivateAckEnv) != boundedStoragePrivateAck {
		t.Fatalf("set %s=%s only after verifying the tmpfs mount is private and disposable", boundedStoragePrivateAckEnv, boundedStoragePrivateAck)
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
	t.Logf("bounded storage: tmpfs path=%q total=%d free=%d bytes inodes=%d free_inodes=%d", root, total, free, stat.Files, stat.Ffree)
	compressionPayloadSize := min(uint64(8<<20), total/4)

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
		t.Logf("native append ENOSPC accepted positive prefix: %d of %d bytes", n, len(payload))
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

	t.Run("record append rollback under space exhaustion", func(t *testing.T) {
		dir := newBoundedTestDir(t, root)
		path := filepath.Join(dir, "active")
		initial := []byte("previous-complete-record\n")
		if err := os.WriteFile(path, initial, 0o600); err != nil {
			t.Fatal(err)
		}
		sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		})
		observed := &writeCountActiveFile{activeFile: sink.file}
		sink.activeMu.Lock()
		sink.file = observed
		sink.activeMu.Unlock()
		filler := fillTmpfsTo(t, dir, 512<<10)
		payload := bytes.Repeat([]byte("new-complete-record\n"), (2<<20)/20)
		n, writeErr := sink.Write(payload)
		if !errors.Is(writeErr, syscall.ENOSPC) {
			t.Fatalf("record-mode Write error = %v, want native ENOSPC", writeErr)
		}
		if n != 0 || errors.Is(writeErr, ErrFailed) {
			t.Fatalf("record-mode Write = (%d, %v), want successful rollback and recoverable ENOSPC", n, writeErr)
		}
		if observed.lastWrite > 0 {
			t.Logf("native record append accepted a %d-byte prefix before verified rollback", observed.lastWrite)
		} else {
			t.Log("native record append accepted zero bytes before ENOSPC; partial-write rollback was not exercised")
		}
		assertContents(t, dir, "active", string(initial))
		filler.release(t)
		if n, err := sink.Write(payload); n != len(payload) || err != nil {
			t.Fatalf("record retry after releasing space = (%d, %v), want %d bytes", n, err, len(payload))
		}
		assertContents(t, dir, "active", string(append(initial, payload...)))
	})

	t.Run("buffered stream retains exact suffix across native partial ENOSPC", func(t *testing.T) {
		dir := newBoundedTestDir(t, root)
		path := filepath.Join(dir, "active")
		const payloadSize = 2 << 20
		sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: payloadSize}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		})
		observed := &writeCountActiveFile{activeFile: sink.file}
		sink.activeMu.Lock()
		sink.file = observed
		sink.activeMu.Unlock()

		filler := fillTmpfsTo(t, dir, 512<<10)
		unit := []byte("buffered-native-enospc-")
		payload := bytes.Repeat(unit, payloadSize/len(unit))
		payload = append(payload, unit[:payloadSize-len(payload)]...)
		if n, err := sink.Write(payload); n != len(payload) || err != nil {
			t.Fatalf("buffered Write = (%d, %v), want %d acknowledged bytes", n, err, len(payload))
		}
		flushErr := sink.Flush()
		if !errors.Is(flushErr, syscall.ENOSPC) {
			t.Fatalf("Flush error = %v, want native ENOSPC", flushErr)
		}
		written := observed.lastWrite
		if written <= 0 || written >= len(payload) {
			t.Fatalf("native buffered Write accepted %d of %d bytes; want a positive partial write", written, len(payload))
		}
		t.Logf("native buffered Flush ENOSPC accepted file prefix: %d of %d bytes; retained suffix: %d bytes", written, len(payload), len(payload)-written)
		if errors.Is(flushErr, ErrFailed) {
			t.Fatalf("buffered stream exhaustion became terminal: %v", flushErr)
		}
		if got := sink.DeliveryDiagnostics().Count; got != 1 {
			t.Fatalf("failed buffered delivery count = %d, want 1", got)
		}
		if !sink.pendingPartial || !bytes.Equal(sink.buffer, payload[written:]) {
			t.Fatalf("pending suffix state = (%t, %d bytes), want partial %d-byte suffix", sink.pendingPartial, len(sink.buffer), len(payload)-written)
		}
		assertContents(t, dir, "active", string(payload[:written]))

		filler.release(t)
		if err := sink.Flush(); err != nil {
			t.Fatalf("Flush after releasing owned filler: %v", err)
		}
		if got := sink.DeliveryDiagnostics().Count; got != 1 {
			t.Fatalf("delivery history after successful retry = %d, want retained count 1", got)
		}
		assertContents(t, dir, "active", string(payload))
		if err := sink.Rotate(); err != nil {
			t.Fatalf("Rotate after buffered recovery: %v", err)
		}
		segments := consumerArchiveDirs(t, archiveDir(path))
		if len(segments) != 1 {
			t.Fatalf("archive segments after buffered recovery and rotation = %d, want 1", len(segments))
		}
		assertContents(t, segments[0], rawArchive, string(payload))
		assertContents(t, dir, "active", "")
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
		// #nosec G115 -- the value is bounded by the validated 64 MiB tmpfs size.
		payload := deterministicNoise(int(compressionPayloadSize))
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

	t.Run("rotation allocation inode exhaustion preserves active and retries", func(t *testing.T) {
		limitText := os.Getenv(boundedStorageInodesEnv)
		if limitText == "" {
			t.Skipf("requires an explicitly configured small tmpfs inode limit via %s", boundedStorageInodesEnv)
		}
		limit, err := strconv.ParseUint(limitText, 10, 64)
		if err != nil || limit == 0 || limit > maxC5TmpfsInodes {
			t.Fatalf("bounded tmpfs inode limit %q must be between 1 and %d", limitText, maxC5TmpfsInodes)
		}
		before := boundedTmpfsStat(t, root)
		if before.Files != limit || before.Ffree != limit-1 {
			t.Fatalf("tmpfs inode boundary before fixture = total %d free %d, want total %d with only mount-root inode allocated", before.Files, before.Ffree, limit)
		}

		dir := newBoundedTestDir(t, root)
		path := filepath.Join(dir, "active")
		sink, err := Open(Config{Filename: path, MaxBytes: 32})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		})
		if _, err := sink.Write([]byte("seed archive")); err != nil {
			t.Fatal(err)
		}
		if err := sink.Rotate(); err != nil {
			t.Fatalf("prepare existing archive before exhaustion: %v", err)
		}
		active := []byte("rotation-payload")
		if _, err := sink.Write(active); err != nil {
			t.Fatal(err)
		}
		beforeID, err := entryIdentity(path, 0)
		if err != nil {
			t.Fatal(err)
		}
		rootPath := archiveDir(path)
		beforeInventory := archiveInventory(t, rootPath)
		segmentDirs := consumerArchiveDirs(t, rootPath)
		if len(segmentDirs) != 1 {
			t.Fatalf("archive segments before exhaustion = %d, want one", len(segmentDirs))
		}
		assertContents(t, segmentDirs[0], rawArchive, "seed archive")

		fillerDir := filepath.Join(dir, "metadata-filler")
		// #nosec G703 -- fillerDir is a fixed child of a unique test-owned directory.
		if err := os.Mkdir(fillerDir, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			// #nosec G703 -- fillerDir is created above inside the unique test directory.
			if err := os.Remove(fillerDir); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Error(err)
			}
		})
		filler := fillTmpfsInodes(t, fillerDir, limit)
		if free := boundedTmpfsStat(t, root).Ffree; free != 0 {
			t.Fatalf("free tmpfs inodes before rotation = %d, want zero", free)
		}

		rotateErr := sink.Rotate()
		if !errors.Is(rotateErr, syscall.ENOSPC) || errors.Is(rotateErr, ErrFailed) {
			t.Fatalf("Rotate at exhausted inode boundary = %v, want recoverable native ENOSPC", rotateErr)
		}
		assertActiveIdentityAndBytes(t, path, beforeID, string(active))
		if got := archiveInventory(t, rootPath); !slices.Equal(got, beforeInventory) {
			t.Fatalf("archive inventory after failed rotation = %v, want %v", got, beforeInventory)
		}
		assertContents(t, segmentDirs[0], rawArchive, "seed archive")

		thresholdPayload := bytes.Repeat([]byte("x"), 20)
		if n, err := sink.Write(thresholdPayload); n != 0 || !errors.Is(err, syscall.ENOSPC) || errors.Is(err, ErrFailed) {
			t.Fatalf("threshold write under inode exhaustion = (%d, %v), want (0, recoverable ENOSPC)", n, err)
		}
		assertActiveIdentityAndBytes(t, path, beforeID, string(active))
		if got := archiveInventory(t, rootPath); !slices.Equal(got, beforeInventory) {
			t.Fatalf("archive inventory after failed threshold rotation = %v, want %v", got, beforeInventory)
		}

		if n, err := sink.Write([]byte("+live")); n != len("+live") || err != nil {
			t.Fatalf("append after pre-mutation rotation failure = (%d, %v)", n, err)
		}
		wantSecond := string(active) + "+live"
		assertActiveIdentityAndBytes(t, path, beforeID, wantSecond)
		filler.release(t)
		if err := sink.Rotate(); err != nil {
			t.Fatalf("retry rotation after releasing metadata fillers: %v", err)
		}
		if err := sink.Maintain(); err != nil {
			t.Fatalf("Maintain after retry: %v", err)
		}
		if err := sink.Close(); err != nil {
			t.Fatalf("Close after retry: %v", err)
		}
		reopened, err := Open(Config{Filename: path, MaxBytes: 32})
		if err != nil {
			t.Fatalf("reopen after retry: %v", err)
		}
		if err := reopened.Maintain(); err != nil {
			t.Fatalf("reopen Maintain: %v", err)
		}
		if err := reopened.Close(); err != nil {
			t.Fatalf("reopen Close: %v", err)
		}
		assertArchives(t, dir, "seed archive", wantSecond)
		assertContents(t, dir, "active", "")
		finalSegments := consumerArchiveDirs(t, rootPath)
		if len(finalSegments) != 2 {
			t.Fatalf("archive segment count after retry and reopening = %d, want 2", len(finalSegments))
		}
		for _, segment := range finalSegments {
			if got := archiveInventory(t, segment); !slices.Equal(got, []string{"./", rawArchive}) {
				t.Fatalf("archive inventory at %s = %v, want one raw archive", segment, got)
			}
		}
	})
}

type writeCountActiveFile struct {
	activeFile
	lastWrite int
}

func (f *writeCountActiveFile) Write(p []byte) (int, error) {
	n, err := f.activeFile.Write(p)
	f.lastWrite = n
	return n, err
}

func (f *writeCountActiveFile) Truncate(size int64) error {
	truncater, ok := f.activeFile.(activeFileTruncater)
	if !ok {
		return errors.New("underlying active file cannot truncate")
	}
	return truncater.Truncate(size)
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

func fillTmpfsInodes(t *testing.T, dir string, inodeLimit uint64) *tmpfsInodeFiller {
	t.Helper()
	filler := &tmpfsInodeFiller{dir: dir}
	t.Cleanup(func() { filler.cleanup(t) })
	for index := uint64(0); index < inodeLimit; index++ {
		stat := boundedTmpfsStat(t, dir)
		if stat.Ffree == 0 {
			break
		}
		path := filepath.Join(dir, fmt.Sprintf("inode-%04d", index))
		// #nosec G304,G703 -- path is a fixed child of an explicitly verified bounded test directory.
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			if errors.Is(err, syscall.ENOSPC) {
				break
			}
			t.Fatalf("create bounded inode filler: %v", err)
		}
		filler.paths = append(filler.paths, path)
		if err := file.Close(); err != nil {
			t.Fatalf("close bounded inode filler: %v", err)
		}
	}
	if stat := boundedTmpfsStat(t, dir); stat.Ffree != 0 {
		t.Fatalf("inode filler stopped with %d of %d inodes free", stat.Ffree, inodeLimit)
	}
	t.Logf("bounded tmpfs inode exhaustion: total inodes=%d, test-owned fillers=%d", inodeLimit, len(filler.paths))
	return filler
}

type tmpfsInodeFiller struct {
	dir   string
	paths []string
}

func (f *tmpfsInodeFiller) release(t *testing.T) {
	t.Helper()
	f.cleanup(t)
	stat := boundedTmpfsStat(t, f.dir)
	t.Logf("bounded tmpfs after inode release: free=%d/%d", stat.Ffree, stat.Files)
}

func (f *tmpfsInodeFiller) cleanup(t *testing.T) {
	t.Helper()
	for _, path := range f.paths {
		// #nosec G703 -- paths are fixed filenames created inside the verified bounded test directory.
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	}
	f.paths = nil
}

func assertActiveIdentityAndBytes(t *testing.T, path string, expected fs.FileInfo, want string) {
	t.Helper()
	info, err := entryIdentity(path, 0)
	if err != nil {
		t.Fatalf("active identity %s: %v", path, err)
	}
	if !os.SameFile(expected, info) {
		t.Fatalf("active file identity changed at %s", path)
	}
	// #nosec G304 -- path is the sink's owned active file below the verified tmpfs test directory.
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read active file %s: %v", path, err)
	}
	if string(contents) != want {
		t.Fatalf("active bytes = %q, want %q", contents, want)
	}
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
