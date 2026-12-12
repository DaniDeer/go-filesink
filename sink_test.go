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
