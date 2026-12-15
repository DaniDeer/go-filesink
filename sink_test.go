package filesink

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

var _ io.WriteCloser = (*Sink)(nil)

func TestOpenResolvesRelativePath(t *testing.T) {
	dir := testDir(t)
	t.Chdir(dir)
	if err := os.Mkdir("nested", 0o700); err != nil {
		t.Fatal(err)
	}
	sep := string(os.PathSeparator)
	for _, path := range []string{"nested", "nested" + sep + ".", "nested" + sep + ".."} {
		sink, err := Open(Config{Filename: path})
		if sink != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("Open(%q) = (%v, %v), want an invalid target error", path, sink, err)
		}
	}

	sink, err := Open(Config{Filename: "nested" + sep + ".." + sep + "." + sep + "active"})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := sink.Write([]byte("data")); n != 4 || err != nil {
		t.Errorf("write = (%d, %v)", n, err)
	}
	if err := errors.Join(sink.Sync(), sink.Close()); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "data")
}

func TestWriteResults(t *testing.T) {
	fault := errors.New("write fault")
	for _, tc := range []struct {
		name      string
		n         int
		err, want error
	}{
		{name: "full", n: 4},
		{name: "partial error", n: 2, err: fault, want: fault},
		{name: "unexplained short write", n: 2, want: io.ErrShortWrite},
		{name: "zero progress", err: fault, want: fault},
		{name: "full with error", n: 4, err: fault, want: fault},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes int
			file := &lifecycleFile{write: func(p []byte) (int, error) {
				writes++
				if string(p) != "data" {
					t.Fatalf("unexpected write: %q", p)
				}
				return tc.n, tc.err
			}}
			sink := &Sink{file: file, path: "active", size: 7}
			sink.initLifecycle()
			if n, err := sink.Write(nil); n != 0 || err != nil {
				t.Fatalf("empty write = (%d, %v)", n, err)
			}
			n, err := sink.Write([]byte("data"))
			if n != tc.n || !errors.Is(err, tc.want) || sink.size != 7+int64(tc.n) || writes != 1 {
				t.Fatalf("write = (%d, %v), file size = %d, attempts = %d", n, err, sink.size, writes)
			}
			if err != nil {
				var pathErr *fs.PathError
				if !errors.As(err, &pathErr) || pathErr.Path != "active" {
					t.Fatalf("write error lacks active path: %v", err)
				}
			}
		})
	}
}

func TestRecordModeRollsBackPartialUnitAndContinues(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	if n, err := sink.Write([]byte("first\n")); n != 6 || err != nil {
		t.Fatalf("initial Write = (%d, %v)", n, err)
	}
	fault := errors.New("partial record write")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 3, err: fault}
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("second\n")); n != 0 || !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("partial record Write = (%d, %v), want zero and recoverable cause", n, err)
	}
	// #nosec G304 -- path is created within this test's private temporary directory.
	if got, err := os.ReadFile(path); err != nil || string(got) != "first\n" {
		t.Fatalf("file after rollback = (%q, %v), want prior complete unit", got, err)
	}
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 2}
	if n, err := sink.Write([]byte("short\n")); n != 0 || !errors.Is(err, io.ErrShortWrite) || errors.Is(err, ErrFailed) {
		t.Fatalf("short write without cause = (%d, %v), want verified rollback", n, err)
	}
	sink.activeMu.Lock()
	sink.file = file
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("third\n")); n != 6 || err != nil {
		t.Fatalf("Write after verified rollback = (%d, %v)", n, err)
	}
	// #nosec G304 -- path is created within this test's private temporary directory.
	if got, err := os.ReadFile(path); err != nil || string(got) != "first\nthird\n" {
		t.Fatalf("file after later Write = (%q, %v)", got, err)
	}
}

func TestRecordModeFailsClosedWhenRollbackCannotBeProven(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	fault := errors.New("partial record write")
	rollbackFault := errors.New("truncate denied")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 2, err: fault, truncateErr: rollbackFault}
	sink.activeMu.Unlock()
	n, err := sink.Write([]byte("record\n"))
	if n != 2 || !errors.Is(err, ErrFailed) || !errors.Is(err, fault) || !errors.Is(err, rollbackFault) {
		t.Fatalf("uncertain partial Write = (%d, %v), want accepted prefix and terminal causes", n, err)
	}
	if n, err := sink.Write([]byte("later\n")); n != 0 || !errors.Is(err, ErrFailed) {
		t.Fatalf("Write after uncertain rollback = (%d, %v), want terminal rejection", n, err)
	}
}

func TestRecordModeReportsTruncateErrorWhenSizeWasRestored(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	initial := []byte("previous\n")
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
	writeFault := errors.New("partial record append")
	truncateFault := errors.New("truncate reported a late error")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialWriteTruncateErrorActiveFile{
		activeFile: file, prefix: 2, writeErr: writeFault, truncateErr: truncateFault,
	}
	sink.activeMu.Unlock()
	n, err := sink.Write([]byte("rejected\n"))
	if n != 0 || !errors.Is(err, writeFault) || !errors.Is(err, truncateFault) || errors.Is(err, ErrFailed) {
		t.Fatalf("Write after verified restore = (%d, %v), want zero and both causes without terminal failure", n, err)
	}
	assertContents(t, dir, "active", string(initial))
	sink.activeMu.Lock()
	sink.file = file
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("next\n")); n != len("next\n") || err != nil {
		t.Fatalf("Write after restored-size error = (%d, %v)", n, err)
	}
	assertContents(t, dir, "active", string(append(initial, []byte("next\n")...)))
}

func TestRecordModeFullWriteWithErrorPreservesCountAndAllowsRetry(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("full write reports an error")
	sink.activeMu.Lock()
	sink.file = &fullWriteErrorActiveFile{activeFile: sink.file, err: fault, remaining: 1}
	sink.activeMu.Unlock()
	first := []byte("complete-with-error\n")
	if n, err := sink.Write(first); n != len(first) || !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("full Write with error = (%d, %v), want accepted bytes and nonterminal cause", n, err)
	}
	second := []byte("retry remains available\n")
	if n, err := sink.Write(second); n != len(second) || err != nil {
		t.Fatalf("Write after full-write error = (%d, %v)", n, err)
	}
	assertContents(t, dir, "active", string(append(first, second...)))
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordModeRejectsInvalidFileWriteCount(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	sink.activeMu.Lock()
	sink.file = &invalidCountActiveFile{activeFile: sink.file}
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("unit\n")); n != 0 || !errors.Is(err, ErrFailed) {
		t.Fatalf("invalid file count = (%d, %v), want terminal zero-acceptance error", n, err)
	}
	if n, err := sink.Write([]byte("later\n")); n != 0 || !errors.Is(err, ErrFailed) {
		t.Fatalf("Write after invalid file count = (%d, %v), want terminal rejection", n, err)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close reports cleanup result, got %v", err)
	}
}

func TestRecordModeRejectsReplacementBeforeWriting(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path, WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		// Removal failed while the append handle was open. Confirm that the
		// still-owned file remains usable without assuming the native error cause.
		unit := []byte("still owned\n")
		if n, writeErr := sink.Write(unit); n != len(unit) || writeErr != nil {
			t.Fatalf("Write after Windows removal failure = (%d, %v)", n, writeErr)
		}
		assertContents(t, dir, "active", string(unit))
		if err := sink.Close(); err != nil {
			t.Fatalf("Close after Windows removal failure = %v", err)
		}
		return
	}
	if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	unit := []byte("must not reach replacement\n")
	if n, err := sink.Write(unit); n != 0 || !errors.Is(err, ErrFailed) {
		t.Fatalf("Write after active replacement = (%d, %v), want terminal zero-acceptance", n, err)
	}
	assertContents(t, dir, "active", "replacement")
	if err := sink.Close(); err != nil {
		t.Fatalf("Close reports cleanup result, got %v", err)
	}
}

func TestRecordModeZeroByteFailureIsRetryable(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	fault := errors.New("record write made zero progress")
	sink.activeMu.Lock()
	file := sink.file
	sink.file = &partialActiveFile{activeFile: file, remaining: 1, prefix: 0, err: fault}
	sink.activeMu.Unlock()
	unit := []byte("complete record\n")
	if n, err := sink.Write(unit); n != 0 || !errors.Is(err, fault) || errors.Is(err, ErrFailed) {
		t.Fatalf("zero-progress record Write = (%d, %v), want retryable zero acceptance", n, err)
	}
	assertContents(t, dir, "active", "")
	sink.activeMu.Lock()
	sink.file = file
	sink.activeMu.Unlock()
	if n, err := sink.Write(unit); n != len(unit) || err != nil {
		t.Fatalf("record retry = (%d, %v)", n, err)
	}
	assertContents(t, dir, "active", string(unit))
}

func TestRecordModeStatFailureStopsBeforeWriting(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active"), WriteMode: WriteModeRecord})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	fault := errors.New("active stat failed")
	sink.activeMu.Lock()
	sink.file = &statErrorActiveFile{activeFile: sink.file, err: fault}
	sink.activeMu.Unlock()
	if n, err := sink.Write([]byte("record\n")); n != 0 || !errors.Is(err, ErrFailed) || !errors.Is(err, fault) {
		t.Fatalf("Write with failed active Stat = (%d, %v), want terminal zero-acceptance cause", n, err)
	}
	assertContents(t, dir, "active", "")
}

type partialActiveFile struct {
	activeFile
	remaining   int
	prefix      int
	err         error
	truncateErr error
}

type partialWriteTruncateErrorActiveFile struct {
	activeFile
	prefix                int
	writeErr, truncateErr error
	wrotePartial          bool
}

func (f *partialWriteTruncateErrorActiveFile) Write(p []byte) (int, error) {
	if !f.wrotePartial {
		f.wrotePartial = true
		if f.prefix > len(p) {
			f.prefix = len(p)
		}
		n, err := f.activeFile.Write(p[:f.prefix])
		if err != nil {
			return n, err
		}
		return n, f.writeErr
	}
	return f.activeFile.Write(p)
}

func (f *partialWriteTruncateErrorActiveFile) Truncate(size int64) error {
	truncater, ok := f.activeFile.(activeFileTruncater)
	if !ok {
		return errors.New("underlying file cannot truncate")
	}
	if err := truncater.Truncate(size); err != nil {
		return err
	}
	return f.truncateErr
}

type fullWriteErrorActiveFile struct {
	activeFile
	err       error
	remaining int
}

func (f *fullWriteErrorActiveFile) Write(p []byte) (int, error) {
	n, err := f.activeFile.Write(p)
	if err != nil {
		return n, err
	}
	if f.remaining > 0 {
		f.remaining--
		return n, f.err
	}
	return n, nil
}

type invalidCountActiveFile struct{ activeFile }

func (f *invalidCountActiveFile) Write(p []byte) (int, error) {
	return len(p) + 1, nil
}

type statErrorActiveFile struct {
	activeFile
	err error
}

func (f *statErrorActiveFile) Stat() (os.FileInfo, error) {
	return nil, f.err
}

func (f *partialActiveFile) Write(p []byte) (int, error) {
	if f.remaining > 0 {
		f.remaining--
		if f.prefix > len(p) {
			f.prefix = len(p)
		}
		n, err := f.activeFile.Write(p[:f.prefix])
		if err != nil {
			return n, err
		}
		return n, f.err
	}
	return f.activeFile.Write(p)
}

func (f *partialActiveFile) Truncate(size int64) error {
	if f.truncateErr != nil {
		return f.truncateErr
	}
	truncater, ok := f.activeFile.(activeFileTruncater)
	if !ok {
		return errors.New("underlying file cannot truncate")
	}
	return truncater.Truncate(size)
}

func TestWriteSuffixRetry(t *testing.T) {
	var accepted bytes.Buffer
	sink := &Sink{file: &lifecycleFile{write: func(p []byte) (int, error) {
		if accepted.Len() == 0 {
			n, err := accepted.Write(p[:2])
			return n, errors.Join(err, fs.ErrPermission)
		}
		return accepted.Write(p)
	}}}
	sink.initLifecycle()
	data := []byte("record")
	n, err := sink.Write(data)
	if n != 2 || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("first write = (%d, %v)", n, err)
	}
	if n, err := sink.Write(data[n:]); n != 4 || err != nil {
		t.Fatalf("suffix write = (%d, %v)", n, err)
	}
	if accepted.String() != "record" || sink.size != 6 {
		t.Fatalf("accepted bytes = %q, count = %d", accepted.String(), sink.size)
	}
}

func TestSyncAndTerminalClose(t *testing.T) {
	syncErr := errors.New("sync fault")
	closeErr := errors.New("close fault")
	var syncs, closes int
	sink := &Sink{path: "active", file: &lifecycleFile{
		write: func(p []byte) (int, error) { return len(p), nil },
		sync: func() error {
			syncs++
			return syncErr
		},
		close: func() error {
			closes++
			return closeErr
		},
	}}
	sink.initLifecycle()
	if n, err := sink.Write([]byte("data")); n != 4 || err != nil || syncs != 0 {
		t.Fatalf("write = (%d, %v), sync calls = %d", n, err, syncs)
	}
	if err := sink.Sync(); !errors.Is(err, syncErr) {
		t.Fatalf("sync = %v", err)
	}
	if n, err := sink.Write([]byte("more")); n != 4 || err != nil {
		t.Fatalf("write after sync error = (%d, %v)", n, err)
	}

	first := sink.Close()
	if !errors.Is(first, closeErr) || !errors.Is(sink.Close(), first) || closes != 1 || syncs != 1 {
		t.Fatalf("close result = %v, close calls = %d, sync calls = %d", first, closes, syncs)
	}
	checkClosed(t, sink)
	var zero Sink
	checkClosed(t, &zero)
	if err := zero.Close(); err != nil {
		t.Fatalf("close zero sink = %v", err)
	}
}

func checkClosed(t *testing.T, sink *Sink) {
	t.Helper()
	for _, data := range [][]byte{nil, []byte("closed")} {
		if n, err := sink.Write(data); n != 0 || !errors.Is(err, fs.ErrClosed) {
			t.Fatalf("closed write = (%d, %v)", n, err)
		}
	}
	for _, call := range []struct {
		op string
		fn func() error
	}{{"Sync", sink.Sync}, {"Rotate", sink.Rotate}, {"Maintain", sink.Maintain}} {
		if err := call.fn(); !errors.Is(err, fs.ErrClosed) {
			t.Fatalf("%s after Close = %v, want fs.ErrClosed", call.op, err)
		}
	}
}

func TestConcurrentCloseWaitsForWrite(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	closeErr := errors.New("close fault")
	closes := 0
	sink := &Sink{file: &lifecycleFile{
		write: func(p []byte) (int, error) {
			close(started)
			<-release
			close(finished)
			return len(p), nil
		},
		close: func() error {
			closes++
			select {
			case <-finished:
			default:
				t.Error("close reached the handle while write was in flight")
			}
			return closeErr
		},
	}}
	sink.initLifecycle()
	writeDone := make(chan error, 1)
	go func() {
		_, err := sink.Write([]byte("record"))
		writeDone <- err
	}()
	<-started
	if sink.activeMu.TryLock() {
		sink.activeMu.Unlock()
		t.Error("write did not hold the operation mutex during the file operation")
	}
	var closers sync.WaitGroup
	const count = 8
	results := make([]error, count)
	for i := range results {
		closers.Go(func() { results[i] = sink.Close() })
	}
	close(release)
	if err := <-writeDone; err != nil {
		t.Fatal(err)
	}
	closers.Wait()
	for _, err := range results {
		if !errors.Is(err, closeErr) || !samePathErrorIdentity(err, results[0]) {
			t.Fatalf("concurrent close result = %v, first = %v", err, results[0])
		}
	}
	if closes != 1 {
		t.Fatalf("cleanup calls = %d, want 1", closes)
	}
	checkClosed(t, sink)
}

func TestConcurrentWritesSyncAndClose(t *testing.T) {
	dir := testDir(t)
	sink, err := Open(Config{Filename: filepath.Join(dir, "active")})
	if err != nil {
		t.Fatal(err)
	}
	const count = 48
	start := make(chan struct{})
	success := make([]bool, count)
	var work sync.WaitGroup
	for i := range success {
		work.Go(func() {
			<-start
			data := fmt.Sprintf("%03d\n", i)
			n, err := sink.Write([]byte(data))
			success[i] = err == nil && n == len(data)
			if !success[i] && (n != 0 || !errors.Is(err, fs.ErrClosed)) {
				t.Errorf("write %d = (%d, %v)", i, n, err)
			}
		})
	}
	work.Go(func() {
		<-start
		if err := sink.Sync(); err != nil && !errors.Is(err, fs.ErrClosed) {
			t.Errorf("sync: %v", err)
		}
	})
	work.Go(func() {
		<-start
		if err := sink.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	if n, err := sink.Write([]byte("seed\n")); n != 5 || err != nil {
		t.Errorf("seed write = (%d, %v)", n, err)
	}
	close(start)
	work.Wait()
	checkClosed(t, sink)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := root.ReadFile("active")
	if err := errors.Join(readErr, root.Close()); err != nil {
		t.Fatal(err)
	}
	records := strings.Split(string(data), "\n")
	if records[0] != "seed" || records[len(records)-1] != "" {
		t.Fatalf("invalid record boundaries: %q", data)
	}
	seen := map[string]int{}
	for _, record := range records[1 : len(records)-1] {
		seen[record]++
	}
	for i, ok := range success {
		record := fmt.Sprintf("%03d", i)
		want := 0
		if ok {
			want = 1
		}
		if seen[record] != want {
			t.Errorf("record %q occurs %d times, want %d", record, seen[record], want)
		}
		delete(seen, record)
	}
	if len(seen) != 0 {
		t.Fatalf("unexpected records: %v", seen)
	}
}

func TestSyncedAppendSurvivesProcessInterruption(t *testing.T) {
	const envKey = "FILESINK_SYNC_TEST_PATH"
	if path := os.Getenv(envKey); path != "" {
		sink, err := Open(Config{Filename: path})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sink.Write([]byte("child\n")); err != nil {
			t.Fatal(err)
		}
		if err := sink.Sync(); err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Println("synced"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		t.Fatal("expected parent to terminate this process")
	}

	dir := testDir(t)
	path := filepath.Join(dir, "active")
	if err := os.WriteFile(path, []byte("seed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G204 -- os.Executable returns this test binary and the child test is fixed.
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestSyncedAppendSurvivesProcessInterruption$")
	cmd.Env = append(cmd.Environ(), envKey+"="+path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	marker, readErr := bufio.NewReader(stdout).ReadString('\n')
	killErr := cmd.Process.Kill()
	waitErr := cmd.Wait()
	var exitErr *exec.ExitError
	if marker != "synced\n" || readErr != nil || killErr != nil || !errors.As(waitErr, &exitErr) {
		t.Fatalf("child marker = %q, read = %v, kill = %v, wait = %v, stderr = %q", marker, readErr, killErr, waitErr, stderr.String())
	}
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	writeAndClose(t, sink, "parent\n")
	assertContents(t, dir, "active", "seed\nchild\nparent\n")
}

func TestRepeatedAcquireWriteClose(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	const repeats = 32
	for range repeats {
		sink, err := Open(Config{Filename: path})
		if err != nil {
			t.Fatal(err)
		}
		writeAndClose(t, sink, "record\n")
		if err := sink.Close(); err != nil {
			t.Fatal(err)
		}
	}
	assertContents(t, dir, "active", strings.Repeat("record\n", repeats))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

type lifecycleFile struct {
	activeFile
	write func([]byte) (int, error)
	sync  func() error
	close func() error
	stat  func() (fs.FileInfo, error)
}

func (f *lifecycleFile) Write(p []byte) (int, error) { return f.write(p) }
func (f *lifecycleFile) Sync() error                 { return f.sync() }
func (f *lifecycleFile) Close() error                { return f.close() }
func (f *lifecycleFile) Stat() (fs.FileInfo, error)  { return f.stat() }
