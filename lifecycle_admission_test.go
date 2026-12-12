package filesink

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCloseStopsAdmissionAndDrainsAdmittedWrite(t *testing.T) {
	fixture := newLifecycleFixture(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var writes atomic.Int32
	fixture.handle.write = func(p []byte) (int, error) {
		writes.Add(1)
		close(started)
		<-release
		return fixture.file.Write(p)
	}
	closeErr := errors.New("cleanup fault")
	fixture.handle.close = func() error {
		fixture.closes.Add(1)
		return errors.Join(fixture.file.Close(), closeErr)
	}

	type writeResult struct {
		n   int
		err error
	}
	writeDone := make(chan writeResult, 1)
	go func() {
		n, err := fixture.sink.Write([]byte("admitted"))
		writeDone <- writeResult{n, err}
	}()
	awaitSignal(t, started)
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.inFlight == 1 })
	if !fixture.sink.lifeMu.TryLock() {
		t.Fatal("lifecycle gate remained locked during blocking file write")
	}
	fixture.sink.lifeMu.Unlock()

	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })

	for _, call := range []struct {
		name string
		fn   func() error
	}{{
		name: "Write",
		fn:   func() error { _, err := fixture.sink.Write([]byte("rejected")); return err },
	}, {name: "Sync", fn: fixture.sink.Sync}, {name: "Rotate", fn: fixture.sink.Rotate}, {name: "Maintain", fn: fixture.sink.Maintain}} {
		if err := call.fn(); !errors.Is(err, fs.ErrClosed) {
			t.Errorf("%s during closing = %v, want fs.ErrClosed", call.name, err)
		}
	}
	if got := writes.Load(); got != 1 {
		t.Fatalf("file writes before admitted write released = %d, want 1", got)
	}
	if got := fixture.stats.Load(); got != 0 {
		t.Fatalf("filesystem stats during rejected operations = %d, want 0", got)
	}
	if got := fixture.syncs.Load(); got != 0 {
		t.Fatalf("sync calls during rejected operations = %d, want 0", got)
	}
	if got := fixture.closes.Load(); got != 0 {
		t.Fatalf("close calls before admitted write released = %d, want 0", got)
	}

	close(release)
	result := awaitValue(t, writeDone)
	if result.n != len("admitted") || result.err != nil {
		t.Fatalf("admitted write = (%d, %v)", result.n, result.err)
	}
	firstClose := awaitValue(t, closeDone)
	if !errors.Is(firstClose, closeErr) || errors.Is(firstClose, ErrFailed) {
		t.Fatalf("Close = %v, want only cleanup error", firstClose)
	}
	if got := fixture.closes.Load(); got != 1 {
		t.Fatalf("handle close calls = %d, want 1", got)
	}
	if second := fixture.sink.Close(); !errors.Is(second, firstClose) {
		t.Fatalf("repeated Close = %v, first = %v", second, firstClose)
	}
	if got := readFixture(t, fixture.path); got != "admitted" {
		t.Fatalf("active contents = %q", got)
	}
}

func TestCloseWaitsForAdmittedOperationQueuedOnOperationMutex(t *testing.T) {
	fixture := newLifecycleFixture(t)
	var orderMu sync.Mutex
	var order []string
	fixture.handle.sync = func() error {
		orderMu.Lock()
		order = append(order, "sync")
		orderMu.Unlock()
		fixture.syncs.Add(1)
		return fixture.file.Sync()
	}
	fixture.handle.close = func() error {
		orderMu.Lock()
		order = append(order, "close")
		orderMu.Unlock()
		fixture.closes.Add(1)
		return fixture.file.Close()
	}

	fixture.sink.mu.Lock()
	locked := true
	defer func() {
		if locked {
			fixture.sink.mu.Unlock()
		}
	}()
	syncDone := make(chan error, 1)
	go func() { syncDone <- fixture.sink.Sync() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.inFlight == 1 })

	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
	if err := fixture.sink.Sync(); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Sync after close admission closed = %v, want fs.ErrClosed", err)
	}
	if fixture.syncs.Load() != 0 || fixture.closes.Load() != 0 {
		t.Fatalf("file calls before releasing operation mutex: sync=%d close=%d", fixture.syncs.Load(), fixture.closes.Load())
	}
	if !fixture.sink.lifeMu.TryLock() {
		t.Fatal("lifecycle gate held while Close waited for operation mutex")
	}
	fixture.sink.lifeMu.Unlock()

	fixture.sink.mu.Unlock()
	locked = false
	if err := awaitValue(t, syncDone); err != nil {
		t.Fatalf("admitted Sync = %v", err)
	}
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), order...)
	orderMu.Unlock()
	if len(gotOrder) != 2 || gotOrder[0] != "sync" || gotOrder[1] != "close" {
		t.Fatalf("operation order = %v, want [sync close]", gotOrder)
	}
}

func TestMaintainIsSingleFlightAndCloseRejectsQueuedCallers(t *testing.T) {
	fixture := newLifecycleFixture(t)
	fixture.sink.mu.Lock()
	locked := true
	defer func() {
		if locked {
			fixture.sink.mu.Unlock()
		}
	}()

	type maintainResult struct {
		name string
		err  error
	}
	results := make(chan maintainResult, 3)
	go func() { results <- maintainResult{"first", fixture.sink.Maintain()} }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.inFlight == 1 && s.maintaining })
	go func() { results <- maintainResult{"second", fixture.sink.Maintain()} }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.maintainWaiters == 1 })
	go func() { results <- maintainResult{"third", fixture.sink.Maintain()} }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.maintainWaiters == 2 })

	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
	for range 2 {
		result := awaitValue(t, results)
		if result.name == "first" || !errors.Is(result.err, fs.ErrClosed) {
			t.Fatalf("queued Maintain %s = %v", result.name, result.err)
		}
	}
	if got := fixture.stats.Load(); got != 0 {
		t.Fatalf("queued Maintain performed %d active-file stats before release", got)
	}
	if !fixture.sink.lifeMu.TryLock() {
		t.Fatal("lifecycle gate held while waiting Maintain callers were rejected")
	}
	fixture.sink.lifeMu.Unlock()

	fixture.sink.mu.Unlock()
	locked = false
	result := awaitValue(t, results)
	if result.name != "first" || result.err != nil {
		t.Fatalf("admitted Maintain = (%s, %v)", result.name, result.err)
	}
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if got := fixture.stats.Load(); got != 1 {
		t.Fatalf("active-file stat calls = %d, want one from admitted Maintain", got)
	}
	waitLifecycle(t, fixture.sink, func(s *Sink) bool {
		return s.lifecycle == lifecycleClosed && s.inFlight == 0 && !s.maintaining && s.maintainWaiters == 0
	})
}

func TestAdmissionIsReleasedAfterOperationErrors(t *testing.T) {
	fixture := newLifecycleFixture(t)
	writeErr := errors.New("write fault")
	statErr := errors.New("stat fault")
	writes := 0
	stats := 0
	fixture.handle.write = func(p []byte) (int, error) {
		writes++
		if writes == 1 {
			return 0, writeErr
		}
		return fixture.file.Write(p)
	}
	fixture.handle.stat = func() (fs.FileInfo, error) {
		stats++
		if stats == 1 {
			return nil, statErr
		}
		return fixture.file.Stat()
	}
	if n, err := fixture.sink.Write([]byte("fault")); n != 0 || !errors.Is(err, writeErr) {
		t.Fatalf("failed Write = (%d, %v)", n, err)
	}
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.inFlight == 0 })
	if n, err := fixture.sink.Write([]byte("ok")); n != 2 || err != nil {
		t.Fatalf("Write after error = (%d, %v)", n, err)
	}
	if err := fixture.sink.Maintain(); !errors.Is(err, statErr) {
		t.Fatalf("failed Maintain = %v", err)
	}
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.inFlight == 0 && !s.maintaining })
	if err := fixture.sink.Maintain(); err != nil {
		t.Fatalf("Maintain after error = %v", err)
	}
	if err := fixture.sink.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
}

func TestCloseAfterTerminalFailureKeepsCleanupResultIndependent(t *testing.T) {
	fixture := newLifecycleFixture(t)
	terminalErr := errors.Join(ErrFailed, errors.New("terminal active fault"))
	closeErr := errors.New("cleanup fault")
	fixture.sink.failure = terminalErr
	fixture.handle.close = func() error {
		fixture.closes.Add(1)
		return errors.Join(fixture.file.Close(), closeErr)
	}
	if n, err := fixture.sink.Write([]byte("rejected")); n != 0 || !errors.Is(err, ErrFailed) {
		t.Fatalf("Write on terminal sink = (%d, %v)", n, err)
	}
	first := fixture.sink.Close()
	if !errors.Is(first, closeErr) || errors.Is(first, ErrFailed) || errors.Is(first, terminalErr) {
		t.Fatalf("Close result = %v, want independent cleanup error", first)
	}
	if second := fixture.sink.Close(); !errors.Is(second, first) {
		t.Fatalf("repeated Close = %v, first = %v", second, first)
	}
	if got := fixture.closes.Load(); got != 1 {
		t.Fatalf("close calls = %d, want 1", got)
	}
}

func TestClosingRejectionPrecedesTerminalHealth(t *testing.T) {
	fixture := newLifecycleFixture(t)
	fixture.sink.failure = errors.Join(ErrFailed, errors.New("terminal active fault"))
	fixture.sink.mu.Lock()
	locked := true
	defer func() {
		if locked {
			fixture.sink.mu.Unlock()
		}
	}()
	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
	if n, err := fixture.sink.Write([]byte("rejected")); n != 0 || !errors.Is(err, fs.ErrClosed) || errors.Is(err, ErrFailed) {
		t.Fatalf("Write after admission closed = (%d, %v), want fs.ErrClosed only", n, err)
	}
	if !fixture.sink.lifeMu.TryLock() {
		t.Fatal("lifecycle gate held while Close waited for operation mutex")
	}
	fixture.sink.lifeMu.Unlock()
	fixture.sink.mu.Unlock()
	locked = false
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
}

func TestOpenReturnsNewInstanceAfterClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "active")
	first, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("Open reused a closed Sink instance")
	}
	if _, err := first.Write([]byte("old")); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("old instance Write = %v, want fs.ErrClosed", err)
	}
	if n, err := second.Write([]byte("new")); n != 3 || err != nil {
		t.Fatalf("new instance Write = (%d, %v)", n, err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if got := readFixture(t, path); got != "new" {
		t.Fatalf("reopened contents = %q", got)
	}
}

type lifecycleFixture struct {
	sink   *Sink
	file   *os.File
	handle *lifecycleFile
	path   string
	stats  atomic.Int32
	syncs  atomic.Int32
	closes atomic.Int32
}

func newLifecycleFixture(t *testing.T) *lifecycleFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "active")
	// #nosec G304 -- path is constructed below this test's private TempDir.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	fixture := &lifecycleFixture{file: file, path: path}
	handle := &lifecycleFile{activeFile: file}
	handle.write = file.Write
	handle.sync = func() error {
		fixture.syncs.Add(1)
		return file.Sync()
	}
	handle.close = func() error {
		fixture.closes.Add(1)
		return file.Close()
	}
	handle.stat = func() (fs.FileInfo, error) {
		fixture.stats.Add(1)
		return file.Stat()
	}
	fixture.handle = handle
	fixture.sink = &Sink{file: handle, path: path}
	fixture.sink.initLifecycle()
	return fixture
}

func waitLifecycle(t *testing.T, sink *Sink, condition func(*Sink) bool) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		sink.lifeMu.Lock()
		defer sink.lifeMu.Unlock()
		for !condition(sink) {
			sink.lifeCond.Wait()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("lifecycle condition timed out")
	}
}

func awaitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal("operation barrier timed out")
	}
}

func awaitValue[T any](t *testing.T, result <-chan T) T {
	t.Helper()
	select {
	case value := <-result:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("operation result timed out")
		var zero T
		return zero
	}
}

func readFixture(t *testing.T, path string) string {
	t.Helper()
	// #nosec G304 -- callers pass only active paths created under t.TempDir.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
