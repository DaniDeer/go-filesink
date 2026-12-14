package filesink

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

type controlledMaintenanceTimer struct {
	mu      sync.Mutex
	ticks   chan time.Time
	resets  chan time.Duration
	stopped chan struct{}
	active  bool
	once    sync.Once
}

func newControlledMaintenanceTimer(time.Duration) *controlledMaintenanceTimer {
	return &controlledMaintenanceTimer{
		ticks:   make(chan time.Time, 1),
		resets:  make(chan time.Duration, 8),
		stopped: make(chan struct{}),
		active:  true,
	}
}

func (t *controlledMaintenanceTimer) channel() <-chan time.Time { return t.ticks }

func (t *controlledMaintenanceTimer) reset(d time.Duration) {
	t.mu.Lock()
	t.active = true
	t.mu.Unlock()
	t.resets <- d
}

func (t *controlledMaintenanceTimer) stop() {
	t.mu.Lock()
	t.active = false
	t.mu.Unlock()
	t.once.Do(func() { close(t.stopped) })
}

func (t *controlledMaintenanceTimer) fire() bool {
	t.mu.Lock()
	if !t.active {
		t.mu.Unlock()
		return false
	}
	t.active = false
	t.mu.Unlock()
	t.ticks <- time.Time{}
	return true
}

type controlledMaintenanceTimers struct {
	created chan *controlledMaintenanceTimer
}

type pendingTickShutdownTimer struct {
	ticks       chan time.Time
	entered     chan struct{}
	release     chan struct{}
	stopped     chan struct{}
	enteredOnce sync.Once
	stoppedOnce sync.Once
	releaseOnce sync.Once
}

func newPendingTickShutdownTimer() *pendingTickShutdownTimer {
	return &pendingTickShutdownTimer{
		ticks:   make(chan time.Time, 1),
		entered: make(chan struct{}),
		release: make(chan struct{}),
		stopped: make(chan struct{}),
	}
}

func (t *pendingTickShutdownTimer) channel() <-chan time.Time {
	t.enteredOnce.Do(func() { close(t.entered) })
	<-t.release
	return t.ticks
}

func (*pendingTickShutdownTimer) reset(time.Duration) {}

func (t *pendingTickShutdownTimer) stop() {
	t.stoppedOnce.Do(func() { close(t.stopped) })
}

func (t *pendingTickShutdownTimer) unblock() {
	t.releaseOnce.Do(func() { close(t.release) })
}

func newControlledMaintenanceTimers() *controlledMaintenanceTimers {
	return &controlledMaintenanceTimers{created: make(chan *controlledMaintenanceTimer, 1)}
}

func (f *controlledMaintenanceTimers) new(time.Duration) maintenanceTimer {
	timer := newControlledMaintenanceTimer(0)
	f.created <- timer
	return timer
}

func managedSinkForTest(t *testing.T, config Config) (*Sink, *controlledMaintenanceTimer) {
	t.Helper()
	factory := newControlledMaintenanceTimers()
	sink, err := openManaged(config, time.Hour, factory.new)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	timer := awaitValue(t, factory.created)
	return sink, timer
}

func TestOpenManagedRejectsInvalidIntervalBeforeAcquisition(t *testing.T) {
	path := filepath.Join(testDir(t), "missing", "active")
	for _, interval := range []time.Duration{0, -time.Nanosecond} {
		sink, err := OpenManaged(Config{Filename: path}, interval)
		if sink != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("OpenManaged interval %s = (%v, %v), want nil and fs.ErrInvalid", interval, sink, err)
		}
	}
	if _, err := os.Lstat(filepath.Dir(path)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("invalid interval acquired filesystem state: %v", err)
	}
}

func TestOpenDoesNotCreateMaintenanceResources(t *testing.T) {
	sink, err := Open(Config{Filename: filepath.Join(testDir(t), "active")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	if sink.maintenanceStop != nil || sink.maintenanceDone != nil {
		t.Fatal("manual Open initialized managed scheduling resources")
	}
}

func ExampleOpenManaged() {
	dir, err := os.MkdirTemp("", "go-filesink-managed-example-")
	if err != nil {
		panic(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			panic(err)
		}
	}()

	sink, err := OpenManaged(Config{Filename: filepath.Join(dir, "app.log")}, time.Hour)
	if err != nil {
		panic(err)
	}
	record := []byte("started\n")
	n, writeErr := sink.Write(record)
	if writeErr == nil && n != len(record) {
		writeErr = io.ErrShortWrite
	}
	closeErr := sink.Close()
	diagnostics := sink.MaintenanceDiagnostics()
	if err := errors.Join(writeErr, diagnostics.First, diagnostics.Last, closeErr); err != nil {
		panic(err)
	}
	fmt.Println(n)
	// Output: 8
}

func TestOpenManagedSchedulesMaintenanceAfterControlledFirstDelay(t *testing.T) {
	path := filepath.Join(testDir(t), "active")
	sink, timer := managedSinkForTest(t, Config{Filename: path, Gzip: true})
	if n, err := sink.Write([]byte("archive payload")); n != len("archive payload") || err != nil {
		t.Fatalf("Write = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(archiveDir(path))
	if err != nil {
		t.Fatal(err)
	}
	var segment string
	for _, entry := range entries {
		if entry.IsDir() {
			segment = filepath.Join(archiveDir(path), entry.Name())
			break
		}
	}
	if segment == "" {
		t.Fatal("Rotate did not create an archive segment")
	}
	if _, err := os.Lstat(filepath.Join(segment, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("OpenManaged performed maintenance before its first interval: %v", err)
	}
	if !timer.fire() {
		t.Fatal("first scheduled delay was not armed")
	}
	if got := awaitValue(t, timer.resets); got != time.Hour {
		t.Fatalf("next delay = %s, want fixed delay %s after completed pass", got, time.Hour)
	}
	if _, err := os.Stat(filepath.Join(segment, gzipArchive)); err != nil {
		t.Fatal("scheduled Maintain did not compress the rotated archive")
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.maintenanceDone:
	case <-time.After(5 * time.Second):
		t.Fatal("managed worker did not stop after Close")
	}
}

func TestManagedLoopFixedDelayNoAccumulatedTicksAndNonterminalRetry(t *testing.T) {
	timer := newControlledMaintenanceTimer(time.Hour)
	stop, done := make(chan struct{}), make(chan struct{})
	started, release := make(chan int, 3), make(chan struct{})
	var calls int
	go runManagedMaintenance(time.Hour, func(time.Duration) maintenanceTimer { return timer }, stop, done, func() (error, bool) {
		calls++
		started <- calls
		if calls == 1 {
			<-release
			return fs.ErrPermission, true
		}
		if calls == 2 {
			return ErrRetentionUnsatisfied, true
		}
		return nil, true
	})
	if !timer.fire() {
		t.Fatal("initial timer was not armed")
	}
	if got := awaitValue(t, started); got != 1 {
		t.Fatalf("first execution = %d", got)
	}
	if timer.fire() {
		t.Fatal("timer remained active during maintenance; ticks could accumulate")
	}
	select {
	case <-timer.resets:
		t.Fatal("next interval was reset before the pass completed")
	default:
	}
	close(release)
	if got := awaitValue(t, timer.resets); got != time.Hour {
		t.Fatalf("retry delay = %s", got)
	}
	if !timer.fire() {
		t.Fatal("retry interval was not armed")
	}
	if got := awaitValue(t, started); got != 2 {
		t.Fatalf("second execution = %d", got)
	}
	if got := awaitValue(t, timer.resets); got != time.Hour {
		t.Fatalf("retention retry delay = %s", got)
	}
	if !timer.fire() {
		t.Fatal("post-retention interval was not armed")
	}
	if got := awaitValue(t, started); got != 3 {
		t.Fatalf("third execution = %d", got)
	}
	close(stop)
	awaitSignal(t, done)
}

func TestManagedLoopStopsAfterRecordedTerminalResult(t *testing.T) {
	timer := newControlledMaintenanceTimer(time.Minute)
	stop, done := make(chan struct{}), make(chan struct{})
	var calls int
	go runManagedMaintenance(time.Minute, func(time.Duration) maintenanceTimer { return timer }, stop, done, func() (error, bool) {
		calls++
		return errors.Join(ErrFailed, fs.ErrPermission), true
	})
	if !timer.fire() {
		t.Fatal("initial timer was not armed")
	}
	awaitSignal(t, done)
	if calls != 1 {
		t.Fatalf("scheduled calls after terminal failure = %d, want 1", calls)
	}
	select {
	case <-timer.resets:
		t.Fatal("terminal failure scheduled a retry")
	default:
	}
}

func TestManagedLoopStopsWhenAdmissionIsRejected(t *testing.T) {
	timer := newControlledMaintenanceTimer(time.Minute)
	stop, done := make(chan struct{}), make(chan struct{})
	var calls int
	go runManagedMaintenance(time.Minute, func(time.Duration) maintenanceTimer { return timer }, stop, done, func() (error, bool) {
		calls++
		return fs.ErrClosed, false
	})
	if !timer.fire() {
		t.Fatal("initial timer was not armed")
	}
	awaitSignal(t, done)
	if calls != 1 {
		t.Fatalf("worker calls = %d, want one rejected admission", calls)
	}
}

func TestCloseWithPendingManagedTimerRejectsMaintenanceAdmission(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	timer := newPendingTickShutdownTimer()
	sink, err := openManaged(Config{Filename: path, Gzip: true}, time.Minute, func(time.Duration) maintenanceTimer {
		return timer
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		closeDone := make(chan error, 1)
		go func() { closeDone <- sink.Close() }()
		waitLifecycle(t, sink, func(s *Sink) bool { return s.lifecycle != lifecycleOpen })
		timer.unblock()
		if err := awaitValue(t, closeDone); err != nil {
			t.Error(err)
		}
	})
	awaitSignal(t, timer.entered)

	payload := []byte("must remain raw while Close rejects the pending tick")
	if n, err := sink.Write(payload); n != len(payload) || err != nil {
		t.Fatalf("Write = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(archiveDir(path))
	if err != nil {
		t.Fatal(err)
	}
	var segment string
	for _, entry := range entries {
		if entry.IsDir() {
			segment = filepath.Join(archiveDir(path), entry.Name())
			break
		}
	}
	if segment == "" {
		t.Fatal("Rotate did not create an archive segment")
	}
	// #nosec G304 -- segment was discovered under this test's private TempDir.
	if got, err := os.ReadFile(filepath.Join(segment, rawArchive)); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("Rotate raw bytes = %q, err=%v", got, err)
	}
	// Make the timer tick genuinely ready while the worker is poised to enter
	// its select. Close will transition lifecycle state and signal stop before
	// the worker is released. Once released, either ready select arm is legal:
	// a selected tick must still be rejected by lifecycle admission.
	timer.ticks <- time.Now()
	closeDone := make(chan error, 1)
	go func() { closeDone <- sink.Close() }()
	waitLifecycle(t, sink, func(s *Sink) bool {
		return s.lifecycle == lifecycleClosing && s.inFlight == 0
	})
	timer.unblock()
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
	awaitSignal(t, timer.stopped)
	if got := sink.MaintenanceDiagnostics(); got.Count != 0 || got.First != nil || got.Last != nil {
		t.Fatalf("rejected pending tick changed diagnostics: %+v", got)
	}
	// #nosec G304 -- segment was discovered under this test's private TempDir.
	if got, err := os.ReadFile(filepath.Join(segment, rawArchive)); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("pending tick modified raw archive: bytes=%q err=%v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(segment, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("pending tick was admitted after Close began: gzip stat error = %v", err)
	}
	if err := sink.Maintain(); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Maintain after Close = %v, want fs.ErrClosed", err)
	}
	if got := sink.MaintenanceDiagnostics().Count; got != 0 {
		t.Fatalf("shutdown-rejected maintenance changed diagnostics: count=%d", got)
	}
}

func TestCloseRejectsManagedWorkerWaitingForAdmission(t *testing.T) {
	sink, timer := managedSinkForTest(t, Config{Filename: filepath.Join(testDir(t), "active")})
	waits := observeLifecycleWaits(sink)
	sink.storeMu.Lock()
	storeLocked := true
	t.Cleanup(func() {
		if storeLocked {
			sink.storeMu.Unlock()
		}
		_ = sink.Close()
	})
	if err := sink.admit("maintain", true); err != nil {
		t.Fatal(err)
	}
	manualDone := make(chan error, 1)
	go func() { manualDone <- sink.maintainAdmitted() }()
	if !timer.fire() {
		t.Fatal("managed timer was not armed")
	}
	awaitSignal(t, waits) // Scheduled Maintain is queued behind the admitted pass.
	closeDone := make(chan error, 1)
	go func() { closeDone <- sink.Close() }()
	waitLifecycle(t, sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
	if storeLocked {
		storeLocked = false
		sink.storeMu.Unlock()
	}
	if err := awaitValue(t, manualDone); err != nil {
		t.Fatalf("admitted manual Maintain = %v", err)
	}
	if err := awaitValue(t, closeDone); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if got := sink.MaintenanceDiagnostics().Count; got != 0 {
		t.Fatalf("successful admitted pass plus rejected worker recorded %d failures", got)
	}
	select {
	case <-sink.maintenanceDone:
	default:
		t.Fatal("Close returned before managed worker joined")
	}
}

func TestExplicitAndScheduledMaintenanceShareSingleFlightAdmission(t *testing.T) {
	sink, timer := managedSinkForTest(t, Config{Filename: filepath.Join(testDir(t), "active")})
	waits := observeLifecycleWaits(sink)
	sink.storeMu.Lock()
	storeLocked := true
	t.Cleanup(func() {
		if storeLocked {
			sink.storeMu.Unlock()
		}
		_ = sink.Close()
	})
	if err := sink.admit("maintain", true); err != nil {
		t.Fatal(err)
	}
	manualDone := make(chan error, 1)
	go func() { manualDone <- sink.maintainAdmitted() }()
	waitLifecycle(t, sink, func(s *Sink) bool { return s.maintaining })
	if !timer.fire() {
		t.Fatal("managed timer was not armed")
	}
	awaitSignal(t, waits) // Scheduled operation waits for the admitted manual pass.
	if storeLocked {
		storeLocked = false
		sink.storeMu.Unlock()
	}
	if err := awaitValue(t, manualDone); err != nil {
		t.Fatalf("explicit Maintain = %v", err)
	}
	if got := awaitValue(t, timer.resets); got != time.Hour {
		t.Fatalf("scheduled retry delay = %s", got)
	}
	waitLifecycle(t, sink, func(s *Sink) bool { return s.inFlight == 0 && !s.maintaining })
	if got := sink.MaintenanceDiagnostics().Count; got != 0 {
		t.Fatalf("successful passes recorded %d failures", got)
	}
}

func TestMaintenanceDiagnosticsRecordFailuresOnceAndPersist(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxAge: time.Hour})
	now := time.Now()
	retentionSegment(t, root, 1, now.Add(-2*time.Hour), map[string]string{rawArchive: "old"})
	firstCause := errors.New("first unlink failure")
	runFailingMaintain := func(cause error) error {
		t.Helper()
		if err := sink.admit("maintain", true); err != nil {
			t.Fatal(err)
		}
		return sink.maintainAdmittedWithOps(now, compressionOps{remove: func(string) error { return cause }})
	}
	first := runFailingMaintain(firstCause)
	if !errors.Is(first, firstCause) {
		t.Fatalf("first Maintain = %v, want wrapped native cause", first)
	}
	var firstPathError *fs.PathError
	if !errors.As(first, &firstPathError) {
		t.Fatalf("first Maintain = %v, want path-wrapped error", first)
	}
	secondCause := errors.New("second unlink failure")
	second := runFailingMaintain(secondCause)
	if !errors.Is(second, secondCause) {
		t.Fatalf("second Maintain = %v, want wrapped native cause", second)
	}
	diagnostics := sink.MaintenanceDiagnostics()
	if diagnostics.Count != 2 || !sameErrorIdentity(diagnostics.First, first) || !sameErrorIdentity(diagnostics.Last, second) {
		t.Fatalf("diagnostics = (%d, %v, %v), want two exact wrapped errors", diagnostics.Count, diagnostics.First, diagnostics.Last)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatalf("successful maintenance = %v", err)
	}
	if got := sink.MaintenanceDiagnostics(); got.Count != 2 || !sameErrorIdentity(got.First, first) || !sameErrorIdentity(got.Last, second) {
		t.Fatalf("successful pass reset historical diagnostics: %+v", got)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	if got := sink.MaintenanceDiagnostics(); got.Count != 2 || !sameErrorIdentity(got.First, first) || !sameErrorIdentity(got.Last, second) {
		t.Fatalf("Close cleared diagnostics: %+v", got)
	}
	if err := sink.Maintain(); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Maintain after Close = %v, want fs.ErrClosed", err)
	}
	if got := sink.MaintenanceDiagnostics(); got.Count != 2 {
		t.Fatalf("rejected call changed diagnostics: %+v", got)
	}
}

func TestMaintenanceDiagnosticsSaturateCountAndKeepErrorIdentity(t *testing.T) {
	sink := &Sink{}
	first := errors.New("first")
	last := errors.New("last")
	sink.lifeMu.Lock()
	sink.maintenanceDiagnostics = MaintenanceDiagnostics{Count: math.MaxUint64, First: first}
	sink.lifeMu.Unlock()
	sink.recordMaintenanceFailure(last)
	diagnostics := sink.MaintenanceDiagnostics()
	if diagnostics.Count != math.MaxUint64 || !sameErrorIdentity(diagnostics.First, first) || !sameErrorIdentity(diagnostics.Last, last) {
		t.Fatalf("saturated diagnostics = %+v", diagnostics)
	}
}

func TestManagedOpenCloseRepeatedWorkerLifecycle(t *testing.T) {
	for range 50 {
		path := filepath.Join(testDir(t), "active")
		sink, _ := managedSinkForTest(t, Config{Filename: path})
		if err := sink.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-sink.maintenanceDone:
		default:
			t.Fatal("managed worker remained after Close")
		}
	}
}

func BenchmarkManagedOpenCloseOverhead(b *testing.B) {
	for _, mode := range []struct {
		name    string
		managed bool
	}{
		{name: "manual"},
		{name: "managed", managed: true},
	} {
		b.Run(mode.name, func(b *testing.B) {
			dir, err := filepath.EvalSymlinks(b.TempDir())
			benchmarkOK(b, err)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				path := filepath.Join(dir, fmt.Sprintf("active-%d", i))
				config := Config{Filename: path}
				var sink *Sink
				var err error
				if mode.managed {
					sink, err = OpenManaged(config, time.Hour)
				} else {
					sink, err = Open(config)
				}
				if err != nil {
					b.Fatal(err)
				}
				if err := sink.Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestScheduledTerminalFailureIsRecordedBeforeWorkerStops(t *testing.T) {
	sink, timer := managedSinkForTest(t, Config{Filename: filepath.Join(testDir(t), "active")})
	terminalCause := errors.New("terminal active fault")
	sink.storeMu.Lock()
	sink.failure = errors.Join(ErrFailed, terminalCause)
	sink.storeMu.Unlock()
	if !timer.fire() {
		t.Fatal("managed timer was not armed")
	}
	select {
	case <-sink.maintenanceDone:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop after terminal maintenance failure")
	}
	diagnostics := sink.MaintenanceDiagnostics()
	if diagnostics.Count != 1 || !errors.Is(diagnostics.First, ErrFailed) || !errors.Is(diagnostics.First, terminalCause) || !sameErrorIdentity(diagnostics.Last, diagnostics.First) {
		t.Fatalf("terminal diagnostics = %+v", diagnostics)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close should report cleanup only, got %v", err)
	}
}

func sameErrorIdentity(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	av, bv := reflect.ValueOf(a), reflect.ValueOf(b)
	return av.Type() == bv.Type() && av.Kind() == reflect.Pointer && av.Pointer() == bv.Pointer()
}
