package filesink

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

func assertTimerDelay(t *testing.T, got, want time.Duration) {
	t.Helper()
	// The deadline is absolute and may already be close or expired if the test
	// process is descheduled. Assert only the scheduling invariant, not elapsed
	// wall-clock time; controlled timer events drive delivery in these tests.
	if got < 0 || got > want {
		t.Fatalf("timer delay = %s, want a remaining delay in [0,%s]", got, want)
	}
}

func TestBufferedWriteOwnsBytesAndFlushSyncRotateClose(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 8, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	first := []byte("abc\n")
	if n, err := sink.Write(first); n != len(first) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	copy(first, "xxxx")
	assertContents(t, dir, "active", "")
	if err := sink.Sync(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "abc\n")
	if n, err := sink.Write([]byte("de\n")); n != 3 || err != nil {
		t.Fatalf("second buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	archives := consumerArchiveDirs(t, archiveDir(path))
	if len(archives) != 1 {
		t.Fatalf("archives after Rotate = %d, want 1", len(archives))
	}
	assertContents(t, archives[0], rawArchive, "abc\nde\n")
	if n, err := sink.Write([]byte("last\n")); n != 5 || err != nil {
		t.Fatalf("final buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	if cap(sink.buffer) != 0 || cap(sink.bufferEnds) != 0 {
		t.Fatalf("Close retained delivery storage: buffer=%d boundary=%d", cap(sink.buffer), cap(sink.bufferEnds))
	}
	assertContents(t, dir, "active", "last\n")
}

func TestBufferedSegmentsMatchDirectWriteUnits(t *testing.T) {
	records := [][]byte{[]byte("aa\n"), []byte("bbbbb"), []byte("c\n"), []byte("oversized\n"), []byte("z")}
	directDir, bufferedDir := testDir(t), testDir(t)
	directPath := filepath.Join(directDir, "active")
	bufferedPath := filepath.Join(bufferedDir, "active")
	direct, err := Open(Config{Filename: directPath, MaxBytes: 8})
	if err != nil {
		t.Fatal(err)
	}
	buffered, err := Open(Config{Filename: bufferedPath, MaxBytes: 8, Buffer: BufferPolicy{MaxBytes: 64}})
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if n, err := direct.Write(record); n != len(record) || err != nil {
			t.Fatalf("direct Write = (%d, %v)", n, err)
		}
		if n, err := buffered.Write(record); n != len(record) || err != nil {
			t.Fatalf("buffered Write = (%d, %v)", n, err)
		}
	}
	if err := buffered.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(direct.Close(), buffered.Close()); err != nil {
		t.Fatal(err)
	}
	if got, want := readSegments(t, directPath), readSegments(t, bufferedPath); !slices.EqualFunc(got, want, func(a, b []byte) bool { return string(a) == string(b) }) {
		t.Fatalf("buffered segments = %q, want direct segments %q", got, want)
	}
}

func TestBufferedPartialStreamRetainsOnlyUnwrittenSuffix(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	for _, p := range [][]byte{[]byte("one\n"), []byte("two\n")} {
		if n, err := sink.Write(p); n != len(p) || err != nil {
			t.Fatalf("buffered Write = (%d, %v)", n, err)
		}
	}
	fault := errors.New("partial batch write")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 5, err: fault}
	sink.activeMu.Unlock()
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("Flush = %v, want injected cause", err)
	}
	assertContents(t, dir, "active", "one\nt")
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.First, fault) || !errors.Is(got.Last, fault) {
		t.Fatalf("delivery diagnostics after failure = %+v", got)
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "one\ntwo\n")
	if got := sink.DeliveryDiagnostics(); got.Count != 1 {
		t.Fatalf("successful retry cleared or duplicated diagnostics: %+v", got)
	}
}

func TestBufferedPartialUnitSurvivesZeroByteRetryInSameSegment(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 4, Buffer: BufferPolicy{MaxBytes: 16}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	unit := []byte("abcdefgh")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("partial buffered write")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &sequenceWriteActiveFile{activeFile: file, counts: []int{2, 1, 0, 0}, err: fault}
	sink.activeMu.Unlock()
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("first Flush = %v, want injected partial-write error", err)
	}
	assertContents(t, dir, "active", "ab")
	if !sink.pendingPartial {
		t.Fatal("partial unit marker was not set after positive prefix")
	}
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("second partial retry Flush = %v, want injected error", err)
	}
	assertContents(t, dir, "active", "abc")
	if !sink.pendingPartial {
		t.Fatal("second partial retry cleared the partial unit marker")
	}
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("zero-byte retry Flush = %v, want injected error", err)
	}
	assertContents(t, dir, "active", "abc")
	if !sink.pendingPartial {
		t.Fatal("zero-byte retry cleared the partial unit marker")
	}
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("repeated zero-byte retry Flush = %v, want injected error", err)
	}
	assertContents(t, dir, "active", "abc")
	if !sink.pendingPartial {
		t.Fatal("repeated zero-byte retry cleared the partial unit marker")
	}
	if err := sink.Flush(); err != nil {
		t.Fatalf("successful retry Flush = %v", err)
	}
	if _, err := os.Lstat(archiveDir(path)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("archive namespace after completing partial unit = %v, want no namespace", err)
	}
	assertContents(t, dir, "active", string(unit))
}

func TestBufferedStreamPartialOversizedUnitStaysInItsOriginalSegment(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 5, Buffer: BufferPolicy{MaxBytes: 16}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	fault := errors.New("partial oversized buffered unit")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &sequenceWriteActiveFile{activeFile: file, counts: []int{3, 0}, err: fault}
	sink.activeMu.Unlock()
	unit := []byte("oversized")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("partial Flush = %v, want injected error", err)
	}
	assertContents(t, dir, "active", string(unit[:3]))
	if !sink.pendingPartial {
		t.Fatal("partial oversized unit lost its segment-affinity marker")
	}
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("zero-byte Flush = %v, want injected error", err)
	}
	assertContents(t, dir, "active", string(unit[:3]))
	if !sink.pendingPartial {
		t.Fatal("zero-byte retry cleared segment affinity")
	}
	if err := sink.Flush(); err != nil {
		t.Fatalf("complete same-segment retry = %v", err)
	}
	assertContents(t, dir, "active", string(unit))
	if _, err := os.Lstat(archiveDir(path)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("partial unit created an archive namespace before completion: %v", err)
	}
}

type sequenceWriteActiveFile struct {
	activeFile
	counts []int
	err    error
}

func (f *sequenceWriteActiveFile) Write(p []byte) (int, error) {
	if len(f.counts) == 0 {
		return f.activeFile.Write(p)
	}
	n := f.counts[0]
	f.counts = f.counts[1:]
	if n < 0 || n > len(p) {
		return 0, fmt.Errorf("invalid scripted write count %d for %d bytes", n, len(p))
	}
	if n > 0 {
		written, err := f.activeFile.Write(p[:n])
		if err != nil {
			return written, err
		}
	}
	return n, f.err
}

func TestBufferedRecordPartialWriteRollsBackOnlyIncompleteUnit(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	for _, p := range [][]byte{[]byte("one\n"), []byte("two\n")} {
		if n, err := sink.Write(p); n != len(p) || err != nil {
			t.Fatalf("buffered Write = (%d, %v)", n, err)
		}
	}
	fault := errors.New("partial batch record")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 5, err: fault}
	sink.activeMu.Unlock()
	if err := sink.Flush(); !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("Flush = %v, want recoverable write cause", err)
	}
	assertContents(t, dir, "active", "one\n")
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "one\ntwo\n")
}

func TestBufferedRecordPartialBatchPreservesCompletedPrefixAtEveryPosition(t *testing.T) {
	for _, tc := range []struct {
		name      string
		prefix    int
		completed string
	}{
		{name: "first unit", prefix: 2, completed: ""},
		{name: "middle unit", prefix: 6, completed: "one\n"},
		{name: "last unit", prefix: 10, completed: "one\ntwo\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testDir(t)
			path := filepath.Join(dir, "active")
			sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord, Buffer: BufferPolicy{MaxBytes: 32}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := sink.Close(); err != nil {
					t.Error(err)
				}
			})
			for _, unit := range []string{"one\n", "two\n", "tri\n"} {
				if n, err := sink.Write([]byte(unit)); n != len(unit) || err != nil {
					t.Fatalf("buffered Write = (%d, %v)", n, err)
				}
			}
			fault := errors.New("partial buffered record batch")
			sink.activeMu.Lock()
			file := sink.file
			sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: tc.prefix, err: fault}
			sink.activeMu.Unlock()
			if err := sink.Flush(); !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
				t.Fatalf("partial Flush = %v, want recoverable write cause", err)
			}
			assertContents(t, dir, "active", tc.completed)
			if err := sink.Flush(); err != nil {
				t.Fatalf("Flush retry = %v", err)
			}
			assertContents(t, dir, "active", "one\ntwo\ntri\n")
		})
	}
}

func TestBufferedRecordZeroWriteVerifiesStateBeforeRetry(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	unit := []byte("whole record\n")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("zero-byte file write")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 0, err: fault}
	sink.activeMu.Unlock()
	if err := sink.Flush(); !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("Flush after zero-byte failure = %v, want recoverable write cause", err)
	}
	assertContents(t, dir, "active", "")
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", string(unit))
}

func TestBufferedRecordZeroWriteReplacementFailsClosed(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	if n, err := sink.Write([]byte("pending\n")); n != 8 || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("zero-byte write with replacement")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &replacePathAfterPartialFile{activeFile: file, path: path, prefix: 0, err: fault}
	sink.activeMu.Unlock()
	flushErr := sink.Flush()
	if runtime.GOOS == "windows" {
		// Path removal failed while the append handle was open, so the path
		// remains owned and the zero-byte failure is retryable.
		if flushErr == nil || errors.Is(flushErr, ErrFailed) {
			t.Fatalf("Flush after Windows removal failure = %v, want retryable error", flushErr)
		}
		assertContents(t, dir, "active", "")
		if err := sink.Flush(); err != nil {
			t.Fatalf("Flush retry after blocked replacement = %v", err)
		}
		assertContents(t, dir, "active", "pending\n")
		return
	}
	if !errors.Is(flushErr, ErrFailed) || !errors.Is(flushErr, fault) {
		t.Fatalf("Flush after path replacement = %v, want terminal ownership failure", flushErr)
	}
	if n, err := sink.Write([]byte("later\n")); n != 0 || !errors.Is(err, ErrFailed) {
		t.Fatalf("Write after ambiguous zero-byte failure = (%d, %v)", n, err)
	}
	assertContents(t, dir, "active", "replacement")
}

func TestRecordModeRollbackAfterAutomaticRotation(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 4, WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	if n, err := sink.Write([]byte("old!")); n != 4 || err != nil {
		t.Fatalf("initial record = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	fault := errors.New("partial after rotation")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 2, err: fault}
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("new!")); n != 0 || !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("post-rotation record = (%d, %v)", n, err)
	}
	archives := consumerArchiveDirs(t, archiveDir(path))
	if len(archives) != 1 {
		t.Fatalf("archives = %d, want the prior complete record", len(archives))
	}
	assertContents(t, archives[0], rawArchive, "old!")
	assertContents(t, dir, "active", "")
	sink.activeMu.Lock()
	sink.file = file
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("new!")); n != 4 || err != nil {
		t.Fatalf("retry after rollback = (%d, %v)", n, err)
	}
	assertContents(t, dir, "active", "new!")
}

func TestRecordModeDoesNotTruncateReplacementPath(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	fault := errors.New("partial write before replacement")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &replacePathAfterPartialFile{activeFile: file, path: path, prefix: 2, err: fault}
	sink.activeMu.Unlock()
	n, writeErr := sink.Write([]byte("record\n"))
	if runtime.GOOS == "windows" {
		// Path removal failed while the file was actively owned. The partial
		// prefix is therefore rolled back through the verified truncate handle.
		if n != 0 || writeErr == nil || errors.Is(writeErr, ErrFailed) {
			t.Fatalf("Write after Windows removal failure = (%d, %v), want retryable rollback", n, writeErr)
		}
		assertContents(t, dir, "active", "")
		if n, err := sink.Write([]byte("record\n")); n != len("record\n") || err != nil {
			t.Fatalf("Write after verified Windows rollback = (%d, %v)", n, err)
		}
		assertContents(t, dir, "active", "record\n")
		return
	}
	if n != 2 || !errors.Is(writeErr, ErrFailed) || !errors.Is(writeErr, fault) {
		t.Fatalf("Write after replacement = (%d, %v)", n, writeErr)
	}
	assertContents(t, dir, "active", "replacement")
}

func TestBufferCapacityFlushFailureDoesNotAcceptNextUnit(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 8}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	if n, err := sink.Write([]byte("old\n")); n != 4 || err != nil {
		t.Fatalf("first buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("capacity-triggered flush")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 0, err: fault}
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("new!!")); n != 0 || !errors.Is(err, fault) {
		t.Fatalf("Write triggering flush = (%d, %v), want no acceptance of new unit", n, err)
	}
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, fault) {
		t.Fatalf("diagnostics = %+v", got)
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "old\n")
	if n, err := sink.Write([]byte("new!!")); n != 5 || err != nil {
		t.Fatalf("retry current unit = (%d, %v)", n, err)
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "old\nnew!!")
}

func TestRotateDoesNotStartWhenPendingBufferDeliveryFails(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	unit := []byte("pending rotation unit\n")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("rotation-triggered flush")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 4, err: fault}
	sink.activeMu.Unlock()
	if err := sink.Rotate(); !errors.Is(err, fault) {
		t.Fatalf("Rotate = %v, want pending delivery cause", err)
	}
	if got, err := os.ReadDir(archiveDir(path)); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	} else if len(got) != 0 {
		t.Fatalf("failed delivery created %d archive namespace entries", len(got))
	}
	assertContents(t, dir, "active", string(unit[:4]))
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	archives := consumerArchiveDirs(t, archiveDir(path))
	if len(archives) != 1 {
		t.Fatalf("archives after successful retry = %d, want 1", len(archives))
	}
	assertContents(t, archives[0], rawArchive, string(unit))
}

func TestBufferedSyncDeliversThenReportsSyncFailureSeparately(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	unit := []byte("sync after delivery\n")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("sync after successful flush")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &rotationFaultFile{activeFile: file, syncErr: fault}
	sink.activeMu.Unlock()
	if err := sink.Sync(); !errors.Is(err, fault) {
		t.Fatalf("Sync = %v, want file sync cause", err)
	}
	assertContents(t, dir, "active", string(unit))
	if got := sink.DeliveryDiagnostics(); got.Count != 0 || got.First != nil || got.Last != nil {
		t.Fatalf("successful delivery counted as flush failure: %+v", got)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBufferedCloseReturnsAndCachesFinalDeliveryFailure(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 16}})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := sink.Write([]byte("pending\n")); n != 8 || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("final flush fault")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 0, err: fault}
	sink.activeMu.Unlock()
	first := sink.Close()
	if !errors.Is(first, fault) || !errors.Is(sink.Close(), first) {
		t.Fatalf("cached Close results = (%v, %v)", first, sink.Close())
	}
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.First, fault) {
		t.Fatalf("diagnostics after Close = %+v", got)
	}
	// #nosec G304 -- path is created within this test's private temporary directory.
	if _, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
}

func TestBufferConfigurationValidation(t *testing.T) {
	dir := testDir(t)
	for _, config := range []Config{
		{Filename: filepath.Join(dir, "delay-without-buffer"), Buffer: BufferPolicy{MaxDelay: time.Second}},
		{Filename: filepath.Join(dir, "negative-buffer"), Buffer: BufferPolicy{MaxBytes: -1}},
		{Filename: filepath.Join(dir, "negative-delay"), Buffer: BufferPolicy{MaxBytes: 8, MaxDelay: -time.Second}},
		{Filename: filepath.Join(dir, "unknown-mode"), WriteMode: WriteMode(99)},
	} {
		if sink, err := Open(config); sink != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("Open(%+v) = (%v, %v), want invalid configuration", config, sink, err)
		}
	}
}

func TestDirectDefaultDoesNotCreateDeliveryWorker(t *testing.T) {
	sink, err := Open(Config{Filename: filepath.Join(testDir(t), "active")})
	if err != nil {
		t.Fatal(err)
	}
	if sink.deliveryStop != nil || sink.deliveryDone != nil || sink.deliveryControl != nil {
		t.Fatal("direct default created delivery scheduling resources")
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDeliveryDiagnosticsZeroValueAndSaturatingHistory(t *testing.T) {
	var zero Sink
	if got := zero.DeliveryDiagnostics(); got != (DeliveryDiagnostics{}) {
		t.Fatalf("zero-value diagnostics = %+v, want zero snapshot", got)
	}
	sink, err := Open(Config{Filename: filepath.Join(testDir(t), "active")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	firstCause := errors.New("first delivery cause")
	lastCause := errors.New("last delivery cause")
	first := pathError("flush", sink.path, firstCause)
	sink.lifeMu.Lock()
	sink.deliveryDiagnostics = DeliveryDiagnostics{Count: math.MaxUint64 - 1, First: first}
	sink.lifeMu.Unlock()
	sink.recordDeliveryFailure(pathError("flush", sink.path, lastCause))
	got := sink.DeliveryDiagnostics()
	if got.Count != math.MaxUint64 || !errors.Is(got.First, firstCause) || !errors.Is(got.Last, lastCause) {
		t.Fatalf("saturating diagnostic snapshot = %+v", got)
	}
}

func TestStopMaintenanceTimerDrainsPendingDeliveryTick(t *testing.T) {
	timer := newControlledMaintenanceTimer(time.Minute)
	if !timer.fire() {
		t.Fatal("timer did not create its pending tick")
	}
	stopMaintenanceTimer(timer)
	select {
	case <-timer.ticks:
		t.Fatal("stale timer tick remained after stop")
	default:
	}
	if timer.fire() {
		t.Fatal("stopped timer became active")
	}
}

func TestDeliveryControlKeepsLatestPendingState(t *testing.T) {
	sink := &Sink{deliveryControl: make(chan deliveryTimerState, 1)}
	sink.deliveryControl <- deliveryTimerState{pending: true}
	sink.activeMu.Lock()
	sink.signalDeliveryState(false)
	sink.activeMu.Unlock()
	if got := awaitValue(t, sink.deliveryControl); got.pending {
		t.Fatal("coalesced delivery control retained stale pending=true state")
	}
	select {
	case got := <-sink.deliveryControl:
		t.Fatalf("unexpected second delivery state: %+v", got)
	default:
	}
}

func TestFlushStreamPartialAtWriteBoundaryRetainsOnlyFollowingUnit(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	for _, unit := range [][]byte{[]byte("first\n"), []byte("second\n")} {
		if n, err := sink.Write(unit); n != len(unit) || err != nil {
			t.Fatalf("buffered Write = (%d, %v)", n, err)
		}
	}
	fault := errors.New("short write at complete unit boundary")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: len("first\n"), err: fault}
	sink.activeMu.Unlock()
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("Flush = %v, want injected write error", err)
	}
	assertContents(t, dir, "active", "first\n")
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, fault) {
		t.Fatalf("diagnostics = %+v", got)
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "first\nsecond\n")
}

func TestFlushStreamFullWriteWithErrorConsumesDeliveredBuffer(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	unit := []byte("delivered despite error\n")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	fault := errors.New("full buffered write error")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: len(unit), err: fault}
	sink.activeMu.Unlock()
	if err := sink.Flush(); !errors.Is(err, fault) {
		t.Fatalf("Flush = %v, want full-write error", err)
	}
	if len(sink.buffer) != 0 {
		t.Fatalf("buffer retained %d bytes after file accepted the whole unit", len(sink.buffer))
	}
	assertContents(t, dir, "active", string(unit))
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, fault) {
		t.Fatalf("diagnostics = %+v", got)
	}
}

func TestFlushInvalidInternalBoundaryFailsClosedBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		name string
		ends []int
	}{
		{name: "missing boundary"},
		{name: "zero boundary", ends: []int{0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := testDir(t)
			path := filepath.Join(dir, "active")
			sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 8}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sink.Close() })
			sink.activeMu.Lock()
			sink.buffer = []byte("x")
			sink.bufferEnds = tc.ends
			sink.activeMu.Unlock()
			if err := sink.Flush(); !errors.Is(err, ErrFailed) {
				t.Fatalf("Flush with invalid internal boundary = %v, want terminal failure", err)
			}
			assertContents(t, dir, "active", "")
			if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, ErrFailed) {
				t.Fatalf("diagnostics after invalid boundary = %+v", got)
			}
		})
	}
}

func TestTimedDeliveryFlushesAfterFirstPendingUnitAndRetriesAfterFailure(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	fault := errors.New("timed flush fault")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &notifyingActiveFile{activeFile: &partialActiveFile{activeFile: file, remaining: 1, prefix: 0, err: fault}, writes: make(chan string, 3)}
	sink.activeMu.Unlock()
	timer := newControlledMaintenanceTimer(time.Minute)
	stop, done, control := make(chan struct{}), make(chan struct{}), make(chan deliveryTimerState, 1)
	sink.deliveryStop, sink.deliveryDone, sink.deliveryControl = stop, done, control
	go runDeliveryTimer(time.Minute, func(time.Duration) maintenanceTimer { return timer }, stop, done, control, sink.runTimedDelivery)
	if n, err := sink.Write([]byte("first\n")); n != 6 || err != nil {
		t.Fatal(n, err)
	}
	assertTimerDelay(t, awaitValue(t, timer.resets), time.Minute)
	if !timer.fire() {
		t.Fatal("timed delivery timer was not armed")
	}
	if got := awaitValue(t, sink.file.(*notifyingActiveFile).writes); got != "first\n" {
		t.Fatalf("failed timed file write payload = %q, want first attempt", got)
	}
	assertTimerDelay(t, awaitValue(t, timer.resets), time.Minute)
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, fault) {
		t.Fatalf("timed failure diagnostics = %+v", got)
	}
	if !timer.fire() {
		t.Fatal("retry timer was not armed")
	}
	if got := awaitValue(t, sink.file.(*notifyingActiveFile).writes); got != "first\n" {
		t.Fatalf("retry write payload = %q", got)
	}
	if got := sink.DeliveryDiagnostics(); got.Count != 1 {
		t.Fatalf("successful timed retry changed failure history: %+v", got)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-timer.stopped:
	default:
		t.Fatal("timed delivery timer was not stopped during Close")
	}
	assertContents(t, dir, "active", "first\n")
}

func TestTimedDeliveryRearmsForNewPendingBatch(t *testing.T) {
	timer := newControlledMaintenanceTimer(time.Minute)
	stop, done, control := make(chan struct{}), make(chan struct{}), make(chan deliveryTimerState, 1)
	go runDeliveryTimer(time.Minute, func(time.Duration) maintenanceTimer { return timer }, stop, done, control,
		func() (bool, bool, bool, time.Time) { return false, true, false, time.Time{} })
	t.Cleanup(func() {
		close(stop)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("delivery timer did not stop")
		}
	})
	firstDeadline := time.Now().Add(time.Minute)
	control <- deliveryTimerState{pending: true, deadline: firstDeadline}
	if got := awaitValue(t, timer.resets); got < 0 || got > time.Minute {
		t.Fatalf("first batch remaining delay = %s", got)
	}
	secondDeadline := time.Now().Add(2 * time.Minute)
	control <- deliveryTimerState{pending: true, deadline: secondDeadline}
	if got := awaitValue(t, timer.resets); got < 0 || got > 2*time.Minute {
		t.Fatalf("new batch remaining delay = %s, want its absolute deadline", got)
	}
}

func TestOldTimerTickDoesNotFlushReplacementBatchEarly(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	sink.bufferPolicy.MaxDelay = time.Hour
	writes := make(chan string, 4)
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &notifyingActiveFile{activeFile: file, writes: writes}
	sink.activeMu.Unlock()
	timer := newControlledMaintenanceTimer(time.Hour)
	stop, done, control := make(chan struct{}), make(chan struct{}), make(chan deliveryTimerState, 1)
	if n, err := sink.Write([]byte("batch-a\n")); n != 8 || err != nil {
		t.Fatalf("batch A Write = (%d, %v)", n, err)
	}
	deadlineA := sink.deliveryDeadline
	if n, err := sink.Write([]byte("joined\n")); n != 7 || err != nil {
		t.Fatalf("joined Write = (%d, %v)", n, err)
	}
	if !sink.deliveryDeadline.Equal(deadlineA) {
		t.Fatal("an additional unit postponed the oldest pending batch deadline")
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	if !sink.deliveryDeadline.IsZero() {
		t.Fatal("explicit Flush retained the previous batch deadline")
	}
	if got := awaitValue(t, writes); got != "batch-a\njoined\n" {
		t.Fatalf("explicitly flushed batch A = %q", got)
	}
	if n, err := sink.Write([]byte("batch-b\n")); n != 8 || err != nil {
		t.Fatalf("batch B Write = (%d, %v)", n, err)
	}
	deadlineB := sink.deliveryDeadline
	if deadlineB.IsZero() || deadlineA.IsZero() {
		t.Fatal("replacement batch did not receive a new deadline")
	}

	sink.deliveryStop, sink.deliveryDone, sink.deliveryControl = stop, done, control
	// The worker starts after batch B in this test to model a delayed
	// notification consumer. Seed it from the authoritative current state as
	// Open's already-running worker would have observed through notifications.
	sink.activeMu.Lock()
	sink.signalDeliveryState(true)
	sink.activeMu.Unlock()
	go runDeliveryTimer(time.Hour, func(time.Duration) maintenanceTimer { return timer }, stop, done, control, sink.runTimedDelivery)
	if got := awaitValue(t, timer.resets); got < 0 || got > time.Hour {
		t.Fatalf("batch B timer duration = %s, want its absolute deadline", got)
	}
	if !timer.fire() {
		t.Fatal("controlled stale timer event could not be injected")
	}
	if got := awaitValue(t, timer.resets); got < 0 || got > time.Hour {
		t.Fatalf("stale timer event was not rescheduled to batch B deadline: %s", got)
	}
	select {
	case got := <-writes:
		t.Fatalf("stale batch A timer delivered replacement batch early: %q", got)
	default:
	}
	if got := string(sink.buffer); got != "batch-b\n" {
		t.Fatalf("pending bytes after stale tick = %q, want batch B", got)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	awaitSignal(t, done)
	assertContents(t, dir, "active", "batch-a\njoined\nbatch-b\n")
}

func TestOpenWiresLowVolumeTimedDelivery(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32, MaxDelay: time.Millisecond}})
	if err != nil {
		t.Fatal(err)
	}
	if sink.deliveryDone == nil || sink.deliveryStop == nil {
		t.Fatal("positive MaxDelay did not create an instance-local worker")
	}
	writes := make(chan string, 1)
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &notifyingSignalActiveFile{activeFile: file, writes: writes}
	sink.activeMu.Unlock()
	unit := []byte("low volume\n")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	if got := awaitValue(t, writes); got != string(unit) {
		t.Fatalf("timed delivery payload = %q, want %q", got, unit)
	}
	// #nosec G304 -- path is created within this test's private temporary directory.
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, unit) {
		t.Fatalf("timed delivery file = (%q, %v), want %q", got, err, unit)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.deliveryDone:
	default:
		t.Fatal("Close returned before joining delivery worker")
	}
}

func TestTimedDeliveryStopsAfterTerminalIntegrityFailure(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{
		Filename:  filepath.Join(dir, "active"),
		WriteMode: WriteModeRecord,
		Buffer:    BufferPolicy{MaxBytes: 32},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	fault := errors.New("terminal timed rollback failure")
	rollbackFault := errors.New("truncate denied")
	sink.activeMu.Lock()
	file := sink.file
	wrapped := &notifyingActiveFile{activeFile: &partialActiveFile{activeFile: file, remaining: 1, prefix: 2, err: fault, truncateErr: rollbackFault}, writes: make(chan string, 2)}
	sink.file = wrapped
	sink.activeMu.Unlock()
	timer := newControlledMaintenanceTimer(time.Minute)
	stop, done, control := make(chan struct{}), make(chan struct{}), make(chan deliveryTimerState, 1)
	sink.deliveryStop, sink.deliveryDone, sink.deliveryControl = stop, done, control
	go runDeliveryTimer(time.Minute, func(time.Duration) maintenanceTimer { return timer }, stop, done, control, sink.runTimedDelivery)
	if n, err := sink.Write([]byte("record\n")); n != 7 || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	assertTimerDelay(t, awaitValue(t, timer.resets), time.Minute)
	if !timer.fire() {
		t.Fatal("terminal delivery timer did not arm")
	}
	if got := awaitValue(t, wrapped.writes); got != "record\n" {
		t.Fatalf("timed write payload = %q", got)
	}
	awaitSignal(t, done)
	if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, ErrFailed) || !errors.Is(got.Last, fault) || !errors.Is(got.Last, rollbackFault) {
		t.Fatalf("terminal delivery diagnostics = %+v", got)
	}
	select {
	case delay := <-timer.resets:
		t.Fatalf("terminal failure scheduled another attempt after initial delay: %s", delay)
	default:
	}
	if err := sink.Close(); !errors.Is(err, ErrFailed) {
		t.Fatalf("Close after terminal delivery failure = %v", err)
	}
}

func TestTerminalRotationFailureStopsTimedDeliveryWorker(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{
		Filename: filepath.Join(dir, "active"),
		Buffer:   BufferPolicy{MaxBytes: 32, MaxDelay: time.Hour},
	})
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			if err := sink.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	if n, err := sink.Write([]byte("rotate me\n")); n != 10 || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}

	cause := errors.New("rotation close failed")
	sink.activeMu.Lock()
	sink.file = &rotationFaultFile{activeFile: sink.file, closeErr: cause}
	sink.activeMu.Unlock()
	if err := sink.Rotate(); !errors.Is(err, ErrFailed) || !errors.Is(err, cause) {
		t.Fatalf("Rotate = %v, want terminal rotation cause", err)
	}

	// An ordinary empty-buffer update may follow terminal publication. It must
	// not erase the independent one-way worker stop signal.
	sink.activeMu.Lock()
	sink.signalDeliveryState(false)
	sink.activeMu.Unlock()
	awaitSignal(t, sink.deliveryDone)
	if err := sink.Close(); err != nil {
		t.Fatalf("Close after terminal rotation failure = %v", err)
	}
	closed = true
}

func TestManagedMaintenanceAndDeliverySchedulingAreIndependent(t *testing.T) {
	dir := testDir(t)
	sink, err := OpenManaged(Config{
		Filename: filepath.Join(dir, "active"),
		Buffer:   BufferPolicy{MaxBytes: 32, MaxDelay: time.Hour},
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if sink.maintenanceDone == nil || sink.deliveryDone == nil || sink.maintenanceDone == sink.deliveryDone {
		t.Fatal("managed maintenance and buffered delivery do not have separate instance-local workers")
	}
	unit := []byte("separate clocks\n")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "")
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", string(unit))
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.maintenanceDone:
	default:
		t.Fatal("Close returned before joining maintenance worker")
	}
	select {
	case <-sink.deliveryDone:
	default:
		t.Fatal("Close returned before joining delivery worker")
	}
}

func TestMaintainDoesNotFlushActiveBuffer(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := sink.Write([]byte("pending\n")); n != 8 || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "")
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "pending\n")
}

func TestMaintainCompressesArchivesWithoutFlushingActiveBuffer(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Gzip: true, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	archived := []byte("completed archived unit\n")
	if n, err := sink.Write(archived); n != len(archived) || err != nil {
		t.Fatalf("first buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	pending := []byte("pending active unit\n")
	if n, err := sink.Write(pending); n != len(pending) || err != nil {
		t.Fatalf("second buffered Write = (%d, %v)", n, err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "")
	archives := consumerArchiveDirs(t, archiveDir(path))
	if len(archives) != 1 {
		t.Fatalf("compressed archives = %d, want 1", len(archives))
	}
	gzipPath := filepath.Join(archives[0], gzipArchive)
	if _, err := os.Stat(gzipPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(archives[0], rawArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("raw archive after successful compression = %v, want removed", err)
	}
	assertContents(t, archives[0], gzipArchive, string(gzipBytes(t, archived)))
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", string(pending))
}

func TestBufferedConcurrentWritesPreserveUnitsWithinSegments(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, MaxBytes: 64, Buffer: BufferPolicy{MaxBytes: 128}})
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for i := 0; i < 32; i++ {
		workers.Add(1)
		go func(id int) {
			defer workers.Done()
			record := []byte(fmt.Sprintf("record-%02d\n", id))
			if n, err := sink.Write(record); err != nil || n != len(record) {
				t.Errorf("Write(%d) = (%d, %v)", id, n, err)
			}
		}(i)
	}
	workers.Wait()
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, segment := range readSegments(t, path) {
		for _, line := range bytes.Split(segment, []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			if !bytes.HasPrefix(line, []byte("record-")) || len(line) != len("record-00") {
				t.Fatalf("invalid or split record in segment %q: %q", segment, line)
			}
			if seen[string(line)] {
				t.Fatalf("duplicate record %q", line)
			}
			seen[string(line)] = true
		}
	}
	if len(seen) != 32 {
		t.Fatalf("reconstructed %d records, want 32", len(seen))
	}
}

func TestOversizedBufferedUnitBypassesWithoutGrowingBuffer(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 8}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	unit := []byte("record-larger-than-buffer")
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("oversized bypass Write = (%d, %v)", n, err)
	}
	if len(sink.buffer) != 0 || cap(sink.buffer) > 8 {
		t.Fatalf("oversized unit was retained in buffer: len=%d cap=%d", len(sink.buffer), cap(sink.buffer))
	}
	assertContents(t, dir, "active", string(unit))
}

func TestOversizedBufferedStreamBypassReturnsAcceptedPrefix(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 4}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	fault := errors.New("oversized direct stream write")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 3, err: fault}
	sink.activeMu.Unlock()
	unit := []byte("oversized-unit")
	if n, err := sink.Write(unit); n != 3 || !errors.Is(err, fault) {
		t.Fatalf("oversized stream Write = (%d, %v), want accepted prefix and native cause", n, err)
	}
	assertContents(t, dir, "active", string(unit[:3]))
	if n, err := sink.Write([]byte("!")); n != 1 || err != nil {
		t.Fatalf("buffered Write after bypass = (%d, %v)", n, err)
	}
	if err := sink.Flush(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", string(unit[:3])+"!")
}

func TestBufferedWriteRechecksHealthBeforeAcknowledgingMemory(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	if n, err := sink.Write([]byte("first\n")); n != 6 || err != nil {
		t.Fatalf("initial buffered Write = (%d, %v)", n, err)
	}

	// Model maintenance publishing terminal health after Write's initial
	// health check but before its bounded-memory acceptance point.
	sink.activeMu.Lock()
	if err := sink.operationError("write"); err != nil {
		sink.activeMu.Unlock()
		t.Fatal(err)
	}
	cause := errors.New("maintenance could not verify active ownership")
	sink.storeMu.Lock()
	if err := sink.failActiveLocked("maintain", cause); !errors.Is(err, ErrFailed) || !errors.Is(err, cause) {
		sink.storeMu.Unlock()
		sink.activeMu.Unlock()
		t.Fatalf("publish terminal maintenance failure = %v", err)
	}
	sink.storeMu.Unlock()
	n, err := sink.writeBufferedLocked([]byte("later\n"))
	sink.activeMu.Unlock()
	if n != 0 || !errors.Is(err, ErrFailed) || !errors.Is(err, cause) {
		t.Fatalf("buffered Write after terminal transition = (%d, %v), want zero and terminal cause", n, err)
	}
	if got := string(sink.buffer); got != "first\n" {
		t.Fatalf("buffer after rejected Write = %q, want original pending unit", got)
	}
	if got := sink.DeliveryDiagnostics(); got.Count != 0 {
		t.Fatalf("rejected memory acceptance counted as a delivery attempt: %+v", got)
	}
}

func TestPendingDeliveryBlockedByTerminalHealthIsObservedOncePerRequest(t *testing.T) {
	for _, operation := range []struct {
		name string
		run  func(*Sink) error
	}{
		{name: "Flush", run: (*Sink).Flush},
		{name: "Sync", run: (*Sink).Sync},
		{name: "Rotate", run: (*Sink).Rotate},
	} {
		t.Run(operation.name, func(t *testing.T) {
			dir := testDir(t)
			sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Buffer: BufferPolicy{MaxBytes: 32}})
			if err != nil {
				t.Fatal(err)
			}
			closed := false
			t.Cleanup(func() {
				if !closed {
					if err := sink.Close(); err != nil {
						t.Error(err)
					}
				}
			})
			if n, err := sink.Write([]byte("pending\n")); n != 8 || err != nil {
				t.Fatalf("buffered Write = (%d, %v)", n, err)
			}
			cause := errors.New("terminal active identity failure")
			sink.storeMu.Lock()
			_ = sink.failActiveLocked("test", cause)
			sink.storeMu.Unlock()
			if err := operation.run(sink); !errors.Is(err, ErrFailed) || !errors.Is(err, cause) {
				t.Fatalf("%s after terminal failure = %v", operation.name, err)
			}
			if got := sink.DeliveryDiagnostics(); got.Count != 1 || !errors.Is(got.Last, cause) {
				t.Fatalf("diagnostics after blocked %s = %+v", operation.name, got)
			}
			if err := sink.Close(); !errors.Is(err, ErrFailed) {
				t.Fatalf("Close after blocked %s = %v", operation.name, err)
			}
			closed = true
		})
	}
}

func TestDirectStreamHoldsStoreOwnershipAcrossFileAppend(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unlock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(func() {
		unlock()
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	sink.activeMu.Lock()
	sink.file = &blockedDeliveryFile{activeFile: sink.file, entered: entered, release: release}
	sink.activeMu.Unlock()
	type result struct {
		n   int
		err error
	}
	written := make(chan result, 1)
	go func() {
		n, err := sink.Write([]byte("unit\n"))
		written <- result{n: n, err: err}
	}()
	awaitSignal(t, entered)
	// The barrier proves Write is inside the file append. TryLock now asserts
	// the intended activeMu -> storeMu ownership, not an unsynchronized waiter.
	if sink.storeMu.TryLock() {
		sink.storeMu.Unlock()
		t.Fatal("store ownership was released during an active stream append")
	}
	unlock()
	got := awaitValue(t, written)
	if got.n != len("unit\n") || got.err != nil {
		t.Fatalf("Write = (%d, %v)", got.n, got.err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "unit\n")
}

func TestOversizedBufferedUnitsRotateOnlyBetweenUnits(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{
		Filename: path,
		MaxBytes: 8,
		Buffer:   BufferPolicy{MaxBytes: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := []byte("first-oversized-unit")
	second := []byte("second-oversized-unit")
	if n, err := sink.Write(first); n != len(first) || err != nil {
		t.Fatalf("first oversized unit = (%d, %v)", n, err)
	}
	if n, err := sink.Write(second); n != len(second) || err != nil {
		t.Fatalf("second oversized unit after rotation = (%d, %v)", n, err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	archives := consumerArchiveDirs(t, archiveDir(path))
	if len(archives) != 1 {
		t.Fatalf("archive count = %d, want one whole-unit archive", len(archives))
	}
	assertContents(t, archives[0], rawArchive, string(first))
	assertContents(t, dir, "active", string(second))
}

func TestBufferedBytesAndBoundaryMetadataStayWithinConfiguredCapacity(t *testing.T) {
	// An 8 KiB payload cap can retain 8,192 one-byte Write boundaries. On
	// 64-bit targets that upper-bound case uses 64 KiB of int boundary payload,
	// separately from the 8 KiB byte buffer and slice allocation overhead.
	const capacity = 8 << 10
	sink, err := Open(Config{
		Filename: filepath.Join(testDir(t), "active"),
		Buffer:   BufferPolicy{MaxBytes: capacity},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	for i := 0; i < capacity; i++ {
		if n, err := sink.Write([]byte{'x'}); n != 1 || err != nil {
			t.Fatalf("one-byte Write %d = (%d, %v)", i, n, err)
		}
	}
	if len(sink.buffer) != capacity || len(sink.buffer) > capacity || len(sink.bufferEnds) != capacity || len(sink.bufferEnds) > capacity {
		t.Fatalf("buffer bounds: bytes=%d/%d boundaries=%d/%d", len(sink.buffer), capacity, len(sink.bufferEnds), capacity)
	}
	if cap(sink.buffer) > capacity || cap(sink.bufferEnds) > capacity {
		t.Fatalf("allocated capacities exceed configured bounds: bytes=%d boundaries=%d", cap(sink.buffer), cap(sink.bufferEnds))
	}
}

func TestTimedDeliveryWorkersExitAcrossRepeatedLifecycleCycles(t *testing.T) {
	warmDir := testDir(t)
	warm, err := Open(Config{Filename: filepath.Join(warmDir, "active"), Buffer: BufferPolicy{MaxBytes: 16, MaxDelay: time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	if err := warm.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		dir := testDir(t)
		sink, err := Open(Config{Filename: filepath.Join(dir, "active"), Buffer: BufferPolicy{MaxBytes: 16, MaxDelay: time.Hour}})
		if err != nil {
			t.Fatal(err)
		}
		done := sink.deliveryDone
		if err := sink.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("delivery worker did not exit on cycle %d", i)
		}
		assertFixtureDescriptors(t, dir, 0)
	}
}

func TestCloseStopsAndJoinsBlockedTimedDelivery(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, Buffer: BufferPolicy{MaxBytes: 32}})
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	closed := make(chan error, 1)
	var closeOnce sync.Once
	closeObserved := false
	startClose := func() {
		closeOnce.Do(func() {
			go func() { closed <- sink.Close() }()
		})
	}
	t.Cleanup(func() {
		releaseOnce.Do(func() { close(release) })
		startClose()
		if closeObserved {
			return
		}
		select {
		case err := <-closed:
			closeObserved = true
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Close fixture did not finish during cleanup")
		}
	})
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &blockedDeliveryFile{activeFile: file, entered: entered, release: release}
	sink.activeMu.Unlock()
	timer := newControlledMaintenanceTimer(time.Minute)
	stop, done, control := make(chan struct{}), make(chan struct{}), make(chan deliveryTimerState, 1)
	sink.deliveryStop, sink.deliveryDone, sink.deliveryControl = stop, done, control
	go runDeliveryTimer(time.Minute, func(time.Duration) maintenanceTimer { return timer }, stop, done, control, sink.runTimedDelivery)
	if n, err := sink.Write([]byte("pending\n")); n != 8 || err != nil {
		t.Fatalf("buffered Write = (%d, %v)", n, err)
	}
	assertTimerDelay(t, awaitValue(t, timer.resets), time.Minute)
	if !timer.fire() {
		t.Fatal("delivery timer was not armed")
	}
	awaitSignal(t, entered)
	startClose()
	sink.lifeMu.Lock()
	for sink.lifecycle != lifecycleClosing {
		sink.lifeCond.Wait()
	}
	sink.lifeMu.Unlock()
	if n, err := sink.Write([]byte("late\n")); n != 0 || !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Write after Close admission ended = (%d, %v)", n, err)
	}
	select {
	case err := <-closed:
		closeObserved = true
		t.Fatalf("Close returned before blocked timed delivery completed: %v", err)
	default:
	}
	releaseOnce.Do(func() { close(release) })
	closeErr := awaitValue(t, closed)
	closeObserved = true
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	assertContents(t, dir, "active", "pending\n")
}

func readSegments(t *testing.T, path string) [][]byte {
	t.Helper()
	var segments [][]byte
	for _, dir := range consumerArchiveDirs(t, archiveDir(path)) {
		// #nosec G304 -- dir is a fixture path inside t.TempDir.
		data, err := os.ReadFile(filepath.Join(dir, rawArchive))
		if err != nil {
			t.Fatal(err)
		}
		segments = append(segments, data)
	}
	// #nosec G304 -- path is created within this test's private temporary directory.
	active, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	segments = append(segments, active)
	return segments
}

type replacePathAfterPartialFile struct {
	activeFile
	path   string
	prefix int
	err    error
	done   bool
}

func (f *replacePathAfterPartialFile) Write(p []byte) (int, error) {
	if f.done {
		return f.activeFile.Write(p)
	}
	f.done = true
	n, err := f.activeFile.Write(p[:f.prefix])
	if err != nil {
		return n, err
	}
	if err := os.Remove(f.path); err != nil {
		return n, err
	}
	if err := os.WriteFile(f.path, []byte("replacement"), 0o600); err != nil {
		return n, err
	}
	return n, f.err
}

func (f *replacePathAfterPartialFile) Truncate(size int64) error {
	truncater, ok := f.activeFile.(activeFileTruncater)
	if !ok {
		return errors.New("underlying file cannot truncate")
	}
	return truncater.Truncate(size)
}

type notifyingActiveFile struct {
	activeFile
	writes chan string
}

func (f *notifyingActiveFile) Truncate(size int64) error {
	truncater, ok := f.activeFile.(activeFileTruncater)
	if !ok {
		return errors.New("underlying file cannot truncate")
	}
	return truncater.Truncate(size)
}

type notifyingSignalActiveFile struct {
	activeFile
	writes chan<- string
}

func (f *notifyingSignalActiveFile) Write(p []byte) (int, error) {
	n, err := f.activeFile.Write(p)
	f.writes <- string(p)
	return n, err
}

type blockedDeliveryFile struct {
	activeFile
	entered chan<- struct{}
	release <-chan struct{}
	once    sync.Once
}

func (f *blockedDeliveryFile) Write(p []byte) (int, error) {
	f.once.Do(func() { close(f.entered) })
	<-f.release
	return f.activeFile.Write(p)
}

func (f *notifyingActiveFile) Write(p []byte) (int, error) {
	f.writes <- string(p)
	return f.activeFile.Write(p)
}
