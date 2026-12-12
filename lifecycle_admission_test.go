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
	var releaseOnce sync.Once
	releaseWrite := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(func() {
		releaseWrite()
		_ = fixture.sink.Close()
	})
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
	statsBeforeRejected := fixture.stats.Load()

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
	if got := fixture.stats.Load(); got != statsBeforeRejected {
		t.Fatalf("filesystem stats during rejected operations = %d, before rejection %d", got, statsBeforeRejected)
	}
	if got := fixture.syncs.Load(); got != 0 {
		t.Fatalf("sync calls during rejected operations = %d, want 0", got)
	}
	if got := fixture.closes.Load(); got != 0 {
		t.Fatalf("close calls before admitted write released = %d, want 0", got)
	}

	releaseWrite()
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
	if second := fixture.sink.Close(); !samePathErrorIdentity(second, firstClose) {
		t.Fatalf("repeated Close = %v, first = %v", second, firstClose)
	}
	if got := readFixture(t, fixture.path); got != "admitted" {
		t.Fatalf("active contents = %q", got)
	}
}

func TestCloseWaitsForAdmittedOperationQueuedOnOperationMutex(t *testing.T) {
	fixture := newLifecycleFixture(t)
	t.Cleanup(func() { _ = fixture.sink.Close() })
	waits := observeLifecycleWaits(fixture.sink)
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

	fixture.sink.activeMu.Lock()
	locked := true
	defer func() {
		if locked {
			fixture.sink.activeMu.Unlock()
		}
	}()
	syncDone := make(chan error, 1)
	if err := fixture.sink.admit("sync", false); err != nil {
		t.Fatalf("test operation admission = %v", err)
	}
	go func() {
		defer fixture.sink.release(false)
		syncDone <- fixture.sink.syncAdmitted()
	}()

	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	awaitSignal(t, waits)
	if state := lifecycleOf(fixture.sink); state != lifecycleClosing {
		t.Fatalf("lifecycle after Close began waiting = %v, want closing", state)
	}
	if err := fixture.sink.Sync(); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Sync after close admission closed = %v, want fs.ErrClosed", err)
	}
	if fixture.syncs.Load() != 0 || fixture.closes.Load() != 0 {
		t.Fatalf("file calls before releasing operation mutex: sync=%d close=%d", fixture.syncs.Load(), fixture.closes.Load())
	}

	fixture.sink.activeMu.Unlock()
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

func TestMaintainCallersProgressWhenSingleFlightSlotBecomesAvailable(t *testing.T) {
	fixture := newLifecycleFixture(t)
	waits := observeLifecycleWaits(fixture.sink)
	statStarted := make(chan struct{})
	releaseStat := make(chan struct{})
	var releaseOnce sync.Once
	finishStat := func() { releaseOnce.Do(func() { close(releaseStat) }) }
	t.Cleanup(func() {
		finishStat()
		_ = fixture.sink.Close()
	})
	var statCalls atomic.Int32
	fixture.handle.stat = func() (fs.FileInfo, error) {
		fixture.stats.Add(1)
		if statCalls.Add(1) == 1 {
			close(statStarted)
			<-releaseStat
		}
		return fixture.file.Stat()
	}

	type maintainResult struct {
		name string
		err  error
	}
	results := make(chan maintainResult, 3)
	started := make(chan string, 2)
	launch := func(name string, signal chan<- string) {
		go func() {
			if signal != nil {
				signal <- name
			}
			results <- maintainResult{name, fixture.sink.Maintain()}
		}()
	}
	launch("first", nil)
	awaitSignal(t, statStarted)
	launch("second", started)
	launch("third", started)
	for range 2 {
		_ = awaitValue(t, started)
	}
	for range 2 {
		awaitSignal(t, waits)
	}
	finishStat()
	seen := make(map[string]bool)
	for range 3 {
		result := awaitValue(t, results)
		if result.err != nil {
			t.Fatalf("Maintain %s = %v", result.name, result.err)
		}
		seen[result.name] = true
	}
	if len(seen) != 3 || statCalls.Load() != 6 {
		t.Fatalf("completed Maintains = %v, active-file stats = %d; want three calls each checking active identity and opening maintenance", seen, statCalls.Load())
	}
	if err := fixture.sink.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if got := fixture.stats.Load(); got != 6 {
		t.Fatalf("active-file stat calls = %d, want six", got)
	}
}

func TestCloseRejectsMultipleMaintainCallersQueuedBehindBlockedMaintenance(t *testing.T) {
	fixture := newLifecycleFixture(t)
	waits := observeLifecycleWaits(fixture.sink)
	statStarted := make(chan struct{})
	releaseStat := make(chan struct{})
	var releaseOnce sync.Once
	finishStat := func() { releaseOnce.Do(func() { close(releaseStat) }) }
	t.Cleanup(func() {
		finishStat()
		_ = fixture.sink.Close()
	})
	var statCalls atomic.Int32
	fixture.handle.stat = func() (fs.FileInfo, error) {
		fixture.stats.Add(1)
		if statCalls.Add(1) == 1 {
			close(statStarted)
			<-releaseStat
		}
		return fixture.file.Stat()
	}
	type maintainResult struct {
		name string
		err  error
	}
	results := make(chan maintainResult, 3)
	started := make(chan string, 2)
	go func() { results <- maintainResult{"first", fixture.sink.Maintain()} }()
	awaitSignal(t, statStarted)
	for _, name := range []string{"second", "third"} {
		go func(name string) {
			started <- name
			results <- maintainResult{name, fixture.sink.Maintain()}
		}(name)
	}
	for range 2 {
		_ = awaitValue(t, started)
	}
	for range 2 {
		awaitSignal(t, waits)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
	for range 2 {
		result := awaitValue(t, results)
		if result.name == "first" || !errors.Is(result.err, fs.ErrClosed) {
			t.Fatalf("queued Maintain %s = %v, want fs.ErrClosed", result.name, result.err)
		}
	}
	if got := statCalls.Load(); got != 1 {
		t.Fatalf("active-file stats while first Maintain blocked = %d, want one", got)
	}
	finishStat()
	first := awaitValue(t, results)
	if first.name != "first" || first.err != nil {
		t.Fatalf("admitted Maintain = (%s, %v)", first.name, first.err)
	}
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if got := statCalls.Load(); got != 2 {
		t.Fatalf("active-file stats after close = %d, want the admitted call's two identity checks", got)
	}
}

func TestAdmissionIsReleasedAfterOperationErrors(t *testing.T) {
	fixture := newLifecycleFixture(t)
	writeErr := errors.New("write fault")
	writes := 0
	fixture.handle.write = func(p []byte) (int, error) {
		writes++
		if writes == 1 {
			return 0, writeErr
		}
		return fixture.file.Write(p)
	}
	if n, err := fixture.sink.Write([]byte("fault")); n != 0 || !errors.Is(err, writeErr) {
		t.Fatalf("failed Write = (%d, %v)", n, err)
	}
	if n, err := fixture.sink.Write([]byte("ok")); n != 2 || err != nil {
		t.Fatalf("Write after error = (%d, %v)", n, err)
	}
	root := archiveDir(fixture.path)
	if err := createArchiveRoot(root, fixture.path, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	segment := filepath.Join(root, "00000000000000000001-20261212T000000.000000000Z")
	if err := os.Mkdir(segment, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(segment, "unexpected"), []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture.sink.storeMu.Lock()
	rootInfo, err := entryIdentity(root, fs.ModeDir)
	var markerInfo fs.FileInfo
	if err == nil {
		markerInfo, err = readMarker(root, markerContents(fixture.path))
	}
	if err == nil {
		fixture.sink.archiveRoot, fixture.sink.markerID = rootInfo, markerInfo
	}
	fixture.sink.storeMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.sink.Maintain(); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("failed Maintain = %v, want malformed archive error", err)
	}
	if err := os.Remove(filepath.Join(segment, "unexpected")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(segment); err != nil {
		t.Fatal(err)
	}
	if err := fixture.sink.Maintain(); err != nil {
		t.Fatalf("Maintain after archive error = %v", err)
	}
	if err := fixture.sink.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
}

func TestCloseAfterTerminalFailureKeepsCleanupResultIndependent(t *testing.T) {
	fixture := newLifecycleFixture(t)
	t.Cleanup(func() { _ = fixture.sink.Close() })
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
	if second := fixture.sink.Close(); !samePathErrorIdentity(second, first) {
		t.Fatalf("repeated Close = %v, first = %v", second, first)
	}
	if got := fixture.closes.Load(); got != 1 {
		t.Fatalf("close calls = %d, want 1", got)
	}
}

func TestClosingRejectionPrecedesTerminalHealth(t *testing.T) {
	fixture := newLifecycleFixture(t)
	t.Cleanup(func() { _ = fixture.sink.Close() })
	fixture.sink.failure = errors.Join(ErrFailed, errors.New("terminal active fault"))
	fixture.sink.activeMu.Lock()
	locked := true
	defer func() {
		if locked {
			fixture.sink.activeMu.Unlock()
		}
	}()
	closeDone := make(chan error, 1)
	go func() { closeDone <- fixture.sink.Close() }()
	waitLifecycle(t, fixture.sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
	if n, err := fixture.sink.Write([]byte("rejected")); n != 0 || !errors.Is(err, fs.ErrClosed) || errors.Is(err, ErrFailed) {
		t.Fatalf("Write after admission closed = (%d, %v), want fs.ErrClosed only", n, err)
	}
	fixture.sink.activeMu.Unlock()
	locked = false
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
}

func TestOpenReturnsNewInstanceAfterClose(t *testing.T) {
	path := filepath.Join(testDir(t), "active")
	first, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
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
	path := filepath.Join(testDir(t), "active")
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
	activeID, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	fixture.sink = &Sink{
		file: handle, path: path, activeID: activeID, storeReady: true,
		reservations: make(map[string]*archiveReservation),
	}
	fixture.sink.initLifecycle()
	t.Cleanup(func() { _ = fixture.sink.Close() })
	return fixture
}

func waitLifecycle(t *testing.T, sink *Sink, condition func(*Sink) bool) {
	t.Helper()
	done := make(chan struct{})
	cancel := make(chan struct{})
	go func() {
		sink.lifeMu.Lock()
		defer sink.lifeMu.Unlock()
		for {
			if condition(sink) {
				close(done)
				return
			}
			select {
			case <-cancel:
				close(done)
				return
			default:
			}
			sink.lifeCond.Wait()
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		close(cancel)
		sink.lifeMu.Lock()
		sink.lifeCond.Broadcast()
		sink.lifeMu.Unlock()
		<-done
		t.Fatal("lifecycle condition timed out")
	}
}

type condWaitObserver struct {
	locker sync.Locker
	waits  chan<- struct{}
}

func (o *condWaitObserver) Lock() { o.locker.Lock() }

func (o *condWaitObserver) Unlock() {
	o.locker.Unlock()
	select {
	case o.waits <- struct{}{}:
	default:
	}
}

func observeLifecycleWaits(sink *Sink) <-chan struct{} {
	waits := make(chan struct{}, 32)
	sink.lifeCond = sync.NewCond(&condWaitObserver{locker: &sink.lifeMu, waits: waits})
	return waits
}

func lifecycleOf(sink *Sink) lifecycleState {
	sink.lifeMu.Lock()
	defer sink.lifeMu.Unlock()
	return sink.lifecycle
}

func samePathErrorIdentity(first, second error) bool {
	var firstPathError, secondPathError *fs.PathError
	if !errors.As(first, &firstPathError) || !errors.As(second, &secondPathError) {
		return false
	}
	return firstPathError == secondPathError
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
