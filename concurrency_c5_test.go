package filesink

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestTerminalRotationFailureDuringSuccessfulCompression(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = true
	old := retentionSegment(t, root, 1, time.Now().Add(-time.Hour), map[string]string{
		gzipArchive: string(gzipBytes(t, []byte("oldest completed archive"))),
	})
	payload := bytes.Repeat([]byte("valid compression completes after terminal failure-"), 128)
	target := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: string(payload)})
	ops := filesystemCompression()
	newWriter := ops.newWriter
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	openStream := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(openStream)
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release, writeBeforeBlock: true}
	}
	var publishCalls int
	ops.link = func(oldPath, newPath string) error {
		publishCalls++
		return os.Link(oldPath, newPath)
	}
	maintainDone := startAdmittedMaintain(t, sink, ops)
	awaitSignal(t, entered)
	rotationErr, rotationCause := induceTerminalRotationFailure(sink)
	if !errors.Is(rotationErr, ErrFailed) || !errors.Is(rotationErr, rotationCause) {
		t.Fatalf("terminal rotation = %v, want ErrFailed and native cause", rotationErr)
	}
	openStream()
	maintainErr := awaitValue(t, maintainDone)
	if !errors.Is(maintainErr, ErrFailed) || errors.Is(maintainErr, io.ErrShortWrite) {
		t.Fatalf("Maintain after successful stream and terminal failure = %v, want only terminal classification", maintainErr)
	}
	if publishCalls != 0 {
		t.Fatalf("compression publication calls = %d, want zero after terminal failure", publishCalls)
	}
	assertContents(t, target, rawArchive, string(payload))
	if _, err := os.Lstat(filepath.Join(target, gzipStage)); err != nil {
		t.Fatalf("stage evidence removed after terminal failure: %v", err)
	}
	assertContents(t, old, gzipArchive, string(gzipBytes(t, []byte("oldest completed archive"))))
	assertNoLiveReservations(t, sink)
}

func TestTerminalRotationFailureAfterSuccessfulRecoveryComparison(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = true
	old := retentionSegment(t, root, 1, time.Now().Add(-time.Hour), map[string]string{
		gzipArchive: string(gzipBytes(t, []byte("older history"))),
	})
	payload := bytes.Repeat([]byte("comparison completes before commit failure-"), 64)
	target := retentionSegment(t, root, 2, time.Now(), map[string]string{
		rawArchive: string(payload), gzipArchive: string(gzipBytes(t, payload)),
	})
	rotationResult := make(chan struct{ err, cause error }, 1)
	var rawEOF bool
	ops := filesystemCompression()
	open := ops.open
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		reader, err := open(path, expected)
		if err != nil {
			return nil, err
		}
		if filepath.Base(path) == rawArchive {
			return observedEOFReadCloser{ReadCloser: reader, onEOF: func() { rawEOF = true }}, nil
		}
		if filepath.Base(path) == gzipArchive {
			return callbackReadCloser{ReadCloser: reader, callback: func() error {
				rotateErr, cause := induceTerminalRotationFailure(sink)
				rotationResult <- struct{ err, cause error }{rotateErr, cause}
				return nil
			}}, nil
		}
		return reader, nil
	}
	maintainDone := startAdmittedMaintain(t, sink, ops)
	maintainErr := awaitValue(t, maintainDone)
	rotation := awaitValue(t, rotationResult)
	if !errors.Is(rotation.err, ErrFailed) || !errors.Is(rotation.err, rotation.cause) {
		t.Fatalf("terminal rotation after comparison = %v, want ErrFailed and native cause", rotation.err)
	}
	if !errors.Is(maintainErr, ErrFailed) {
		t.Fatalf("Maintain after completed comparison and terminal failure = %v, want ErrFailed", maintainErr)
	}
	if !rawEOF {
		t.Fatal("terminal failure was not injected after the raw comparison reached EOF")
	}
	assertContents(t, target, rawArchive, string(payload))
	assertContents(t, target, gzipArchive, string(gzipBytes(t, payload)))
	assertContents(t, old, gzipArchive, string(gzipBytes(t, []byte("older history"))))
	assertNoLiveReservations(t, sink)
}

func TestTerminalRotationFailureAndRecoveryReadFailurePreserveBothCauses(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = true
	payload := bytes.Repeat([]byte("recovery read and terminal causes-"), 64)
	target := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: string(payload), gzipArchive: string(gzipBytes(t, payload)),
	})
	readFault := errors.New("injected recovery comparison read failure")
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	releaseComparison := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseComparison)
	ops := filesystemCompression()
	open := ops.open
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		reader, err := open(path, expected)
		if err != nil {
			return nil, err
		}
		if filepath.Base(path) == rawArchive {
			return &blockedReadFailure{ReadCloser: reader, entered: entered, release: release, cause: readFault}, nil
		}
		return reader, nil
	}
	maintainDone := startAdmittedMaintain(t, sink, ops)
	awaitSignal(t, entered)
	rotationErr, rotationCause := induceTerminalRotationFailure(sink)
	if !errors.Is(rotationErr, ErrFailed) || !errors.Is(rotationErr, rotationCause) {
		t.Fatalf("terminal rotation = %v, want ErrFailed and native cause", rotationErr)
	}
	releaseComparison()
	maintainErr := awaitValue(t, maintainDone)
	if !errors.Is(maintainErr, ErrFailed) || !errors.Is(maintainErr, readFault) {
		t.Fatalf("Maintain errors = %v, want terminal and comparison causes", maintainErr)
	}
	assertContents(t, target, rawArchive, string(payload))
	assertContents(t, target, gzipArchive, string(gzipBytes(t, payload)))
	assertNoLiveReservations(t, sink)
}

type callbackReadCloser struct {
	io.ReadCloser
	callback func() error
}

func (r callbackReadCloser) Close() error {
	return errors.Join(r.ReadCloser.Close(), r.callback())
}

type observedEOFReadCloser struct {
	io.ReadCloser
	onEOF func()
}

func (r observedEOFReadCloser) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		r.onEOF()
	}
	return n, err
}

type blockedReadFailure struct {
	io.ReadCloser
	entered chan<- struct{}
	release <-chan struct{}
	cause   error
	once    sync.Once
}

func (r *blockedReadFailure) Read([]byte) (int, error) {
	r.once.Do(func() { close(r.entered) })
	<-r.release
	return 0, r.cause
}

func induceTerminalRotationFailure(sink *Sink) (error, error) {
	cause := errors.New("injected replacement acquisition failure during maintenance")
	rotation := filesystemRotation()
	rotation.open = func(string, int, fs.FileMode) (activeFile, error) {
		return nil, cause
	}
	sink.activeMu.Lock()
	sink.storeMu.Lock()
	err := sink.rotateLocked(rotation)
	sink.storeMu.Unlock()
	sink.activeMu.Unlock()
	return err, cause
}

func TestCompressionInterruptionAfterConcurrentActiveProgress(t *testing.T) {
	const envKey = "GO_FILESINK_C5_INTERRUPT_ACTIVE"
	if active := os.Getenv(envKey); active != "" {
		interruptAfterConcurrentActiveProgress(t, active)
		return
	}

	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	payload := []byte("initial archive before C4 stream interruption")
	first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	active := sink.path
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G204 -- binary is this running test executable from os.Executable.
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestCompressionInterruptionAfterConcurrentActiveProgress$")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), envKey+"="+active)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 47 {
		t.Fatalf("child did not interrupt a blocked C4 compression stream: %v\n%s", err, out)
	}
	assertContents(t, dir, filepath.Base(active), " after-rotation")
	if got := archiveInventory(t, first); !slices.Equal(got, []string{"./", rawArchive, gzipStage}) {
		t.Fatalf("interrupted initial segment = %v, want raw and incomplete stage", got)
	}
	segments := consumerArchiveDirs(t, root)
	if len(segments) != 2 {
		t.Fatalf("segments after concurrent active progress = %d, want initial and rotated segments", len(segments))
	}
	second := segments[1]
	if got := archiveInventory(t, second); !slices.Equal(got, []string{"./", rawArchive}) {
		t.Fatalf("rotated segment inventory = %v, want raw archive", got)
	}
	assertContents(t, second, rawArchive, "active bytes during-stream")

	var completed fs.FileInfo
	for range 2 {
		recovered, err := Open(Config{Filename: active, Gzip: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(recovered.Maintain(), recovered.Close()); err != nil {
			t.Fatal(err)
		}
		assertDecoded(t, first, payload)
		assertDecoded(t, second, []byte("active bytes during-stream"))
		assertContents(t, dir, filepath.Base(active), " after-rotation")
		for _, segment := range []string{first, second} {
			if got := archiveInventory(t, segment); !slices.Equal(got, []string{"./", gzipArchive}) {
				t.Fatalf("recovered inventory at %s = %v, want one completed gzip", segment, got)
			}
			info, err := entryIdentity(filepath.Join(segment, gzipArchive), 0)
			if err != nil {
				t.Fatal(err)
			}
			if completed != nil && segment == first && !os.SameFile(completed, info) {
				t.Fatal("second recovery replaced the already completed archive")
			}
			if segment == first {
				completed = info
			}
		}
	}
}

func interruptAfterConcurrentActiveProgress(t *testing.T, active string) {
	sink, err := Open(Config{Filename: active, Gzip: true})
	if err != nil {
		t.Fatalf("child Open: %v", err)
	}
	ops := filesystemCompression()
	newWriter := ops.newWriter
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		return concurrentProgressThenExitWriter{WriteCloser: newWriter(dest), sink: sink}
	}
	if err := sink.admit("maintain", true); err != nil {
		t.Fatalf("child admission: %v", err)
	}
	_ = sink.maintainAdmittedWithOps(time.Now(), ops)
	os.Exit(48)
}

type concurrentProgressThenExitWriter struct {
	io.WriteCloser
	sink *Sink
}

func (w concurrentProgressThenExitWriter) Write(p []byte) (int, error) {
	n, err := w.WriteCloser.Write(p)
	if err != nil {
		return n, err
	}
	if accepted, err := w.sink.Write([]byte(" during-stream")); err != nil || accepted != len(" during-stream") {
		os.Exit(43)
	}
	if err := w.sink.Sync(); err != nil {
		os.Exit(44)
	}
	if err := w.sink.Rotate(); err != nil {
		os.Exit(45)
	}
	if accepted, err := w.sink.Write([]byte(" after-rotation")); err != nil || accepted != len(" after-rotation") {
		os.Exit(46)
	}
	if err := w.sink.Sync(); err != nil {
		os.Exit(49)
	}
	os.Exit(47)
	return n, nil
}
