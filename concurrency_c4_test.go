package filesink

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestWriteCompletesWhileCompressionStreamIsBlocked(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	payload := bytes.Repeat([]byte("compressible-record-"), 2048)
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	ops := filesystemCompression()
	newWriter := ops.newWriter
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	openStream := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(openStream)
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		return &blockedCompressionWriter{
			WriteCloser:      newWriter(dest),
			entered:          entered,
			release:          release,
			writeBeforeBlock: true,
		}
	}

	if err := sink.admit("maintain", true); err != nil {
		t.Fatal(err)
	}
	maintainDone := make(chan error, 1)
	go func() { maintainDone <- sink.maintainAdmittedWithOps(time.Now(), ops) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("compression stream did not reach its barrier")
	}

	writeDone := make(chan error, 1)
	go func() {
		_, err := sink.Write([]byte("concurrent-active-write"))
		writeDone <- err
	}()
	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("Write during blocked compression = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Write remained blocked while compression streaming was held")
	}

	openStream()
	select {
	case err := <-maintainDone:
		if err != nil {
			t.Fatalf("Maintain = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Maintain did not finish after releasing the stream")
	}
	assertDecoded(t, segment, payload)
	assertContents(t, dir, "active", "active bytesconcurrent-active-write")
}

func TestMaintenanceCanProgressWhileActiveFileSyncIsBlocked(t *testing.T) {
	sink, _, _ := retentionFixture(t, RetentionPolicy{})
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	openSync := func() { releaseOnce.Do(func() { close(release) }) }
	sink.activeMu.Lock()
	owned := sink.file
	sink.file = &blockedSyncActiveFile{activeFile: owned, entered: entered, release: release}
	sink.activeMu.Unlock()
	t.Cleanup(func() {
		openSync()
		if err := sink.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	syncDone := make(chan error, 1)
	go func() { syncDone <- sink.Sync() }()
	awaitSignal(t, entered)

	maintainDone := make(chan error, 1)
	go func() { maintainDone <- sink.Maintain() }()
	select {
	case err := <-maintainDone:
		if err != nil {
			t.Fatalf("Maintain while active Sync is blocked: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("maintenance remained blocked by the active file Sync syscall")
	}

	openSync()
	select {
	case err := <-syncDone:
		if err != nil {
			t.Fatalf("Sync: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Sync did not finish after releasing its barrier")
	}
}

type blockedSyncActiveFile struct {
	activeFile
	entered chan<- struct{}
	release <-chan struct{}
	once    sync.Once
}

func (f *blockedSyncActiveFile) Sync() error {
	f.once.Do(func() { close(f.entered) })
	<-f.release
	return f.activeFile.Sync()
}

func TestBufferedWriteAndFlushProgressWhileCompressionStreamingBlocked(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	sink.bufferPolicy = BufferPolicy{MaxBytes: 64}
	payload := bytes.Repeat([]byte("compressible-record-"), 1024)
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	ops := filesystemCompression()
	newWriter := ops.newWriter
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	openStream := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(openStream)
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release, writeBeforeBlock: true}
	}

	maintainDone := startAdmittedMaintain(t, sink, ops)
	awaitSignal(t, entered)
	const record = "buffered-active-record"
	writeDone := make(chan error, 1)
	go func() {
		n, err := sink.Write([]byte(record))
		if err == nil && n != len(record) {
			err = io.ErrShortWrite
		}
		writeDone <- err
	}()
	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("buffered Write during compression = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("buffered Write remained blocked during compression streaming")
	}
	flushDone := make(chan error, 1)
	go func() { flushDone <- sink.Flush() }()
	select {
	case err := <-flushDone:
		if err != nil {
			t.Fatalf("Flush during compression = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("buffer delivery remained blocked during compression streaming")
	}

	openStream()
	select {
	case err := <-maintainDone:
		if err != nil {
			t.Fatalf("Maintain = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Maintain did not finish after releasing the stream")
	}
	assertDecoded(t, segment, payload)
	assertContents(t, dir, "active", "active bytes"+record)
}

func TestRecordDeliveryProgressDuringBlockedMaintenanceStreams(t *testing.T) {
	for _, kind := range []string{"compression", "recovery"} {
		for _, buffered := range []bool{false, true} {
			name := kind + "/direct-record"
			if buffered {
				name = kind + "/buffered-record"
			}
			t.Run(name, func(t *testing.T) {
				dir := testDir(t)
				path := filepath.Join(dir, "active")
				root := archiveDir(path)
				if err := createArchiveRoot(root, path, os.Mkdir); err != nil {
					t.Fatal(err)
				}
				config := Config{Filename: path, Gzip: true, WriteMode: WriteModeRecord}
				if buffered {
					config.Buffer.MaxBytes = 64
				}
				sink, err := Open(config)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := sink.Close(); err != nil {
						t.Error(err)
					}
				})

				payload := bytes.Repeat([]byte("verified-archive-record-"), 256)
				files := map[string]string{rawArchive: string(payload)}
				if kind == "recovery" {
					files[gzipArchive] = string(gzipBytes(t, payload))
				}
				segment := retentionSegment(t, root, 1, time.Now(), files)
				ops := filesystemCompression()
				entered, release := make(chan struct{}), make(chan struct{})
				var releaseOnce sync.Once
				releaseStream := func() { releaseOnce.Do(func() { close(release) }) }
				t.Cleanup(releaseStream)
				if kind == "compression" {
					newWriter := ops.newWriter
					ops.newWriter = func(dest io.Writer) io.WriteCloser {
						return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release, writeBeforeBlock: true}
					}
				} else {
					open := ops.open
					ops.open = func(name string, expected fs.FileInfo) (io.ReadCloser, error) {
						reader, err := open(name, expected)
						if err != nil {
							return nil, err
						}
						if filepath.Base(name) == rawArchive {
							return &blockedReadCloser{ReadCloser: reader, entered: entered, release: release}, nil
						}
						return reader, nil
					}
				}

				maintainDone := startAdmittedMaintain(t, sink, ops)
				awaitSignal(t, entered)
				const record = "record-write-during-maintenance"
				type writeResult struct {
					n   int
					err error
				}
				writeDone := make(chan writeResult, 1)
				go func() {
					n, err := sink.Write([]byte(record))
					if err == nil && n != len(record) {
						err = io.ErrShortWrite
					}
					if err == nil && buffered {
						err = sink.Flush()
					}
					writeDone <- writeResult{n: n, err: err}
				}()
				select {
				case result := <-writeDone:
					if result.n != len(record) || result.err != nil {
						t.Fatalf("record delivery during blocked %s = (%d, %v)", kind, result.n, result.err)
					}
				case <-time.After(5 * time.Second):
					t.Fatalf("record delivery remained blocked during %s streaming", kind)
				}

				releaseStream()
				if err := awaitValue(t, maintainDone); err != nil {
					t.Fatalf("Maintain after record delivery = %v", err)
				}
				assertDecoded(t, segment, payload)
				assertContents(t, dir, "active", record)
			})
		}
	}
}

type blockedCompressionWriter struct {
	io.WriteCloser
	entered          chan struct{}
	release          <-chan struct{}
	started          sync.Once
	writeErr         error
	writeBeforeBlock bool
}

func (w *blockedCompressionWriter) Write(p []byte) (int, error) {
	if w.writeBeforeBlock {
		n, err := w.WriteCloser.Write(p)
		w.started.Do(func() { close(w.entered) })
		<-w.release
		return n, err
	}
	w.started.Do(func() { close(w.entered) })
	<-w.release
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	return w.WriteCloser.Write(p)
}

func TestActiveOperationsProgressDuringCompressionAndRecovery(t *testing.T) {
	for _, kind := range []string{"compression", "recovery"} {
		for _, operation := range []string{"Write", "Sync", "Rotate"} {
			t.Run(kind+"/"+operation, func(t *testing.T) {
				sink, dir, root := retentionFixture(t, RetentionPolicy{})
				sink.gzip = true
				payload := bytes.Repeat([]byte("archive-record-"), 256)
				files := map[string]string{rawArchive: string(payload)}
				if kind == "recovery" {
					files[gzipArchive] = string(gzipBytes(t, payload))
				}
				segment := retentionSegment(t, root, 1, time.Now(), files)
				ops := filesystemCompression()
				entered, release := make(chan struct{}), make(chan struct{})
				var once sync.Once
				openStream := func() { once.Do(func() { close(release) }) }
				t.Cleanup(openStream)
				if kind == "compression" {
					newWriter := ops.newWriter
					ops.newWriter = func(dest io.Writer) io.WriteCloser {
						return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release, writeBeforeBlock: true}
					}
				} else {
					open := ops.open
					ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
						reader, err := open(path, expected)
						if err != nil {
							return nil, err
						}
						if filepath.Base(path) == rawArchive {
							return &blockedReadCloser{ReadCloser: reader, entered: entered, release: release}, nil
						}
						return reader, nil
					}
				}

				maintainDone := startAdmittedMaintain(t, sink, ops)
				awaitSignal(t, entered)
				opDone := make(chan error, 1)
				go func() {
					switch operation {
					case "Write":
						n, err := sink.Write([]byte("during-maintenance"))
						if err == nil && n != len("during-maintenance") {
							err = io.ErrShortWrite
						}
						opDone <- err
					case "Sync":
						opDone <- sink.Sync()
					case "Rotate":
						opDone <- sink.Rotate()
					}
				}()
				select {
				case err := <-opDone:
					if err != nil {
						t.Fatalf("%s during blocked %s = %v", operation, kind, err)
					}
				case <-time.After(5 * time.Second):
					t.Fatalf("%s did not complete during blocked %s", operation, kind)
				}
				openStream()
				if err := awaitValue(t, maintainDone); err != nil {
					t.Fatalf("Maintain after blocked %s = %v", kind, err)
				}
				assertDecoded(t, segment, payload)
				if operation == "Write" {
					assertContents(t, dir, "active", "active bytesduring-maintenance")
				}
				if operation == "Rotate" {
					assertContents(t, segment, gzipArchive, string(gzipBytes(t, payload)))
					if got := countRawArchives(t, root); got != 1 {
						t.Fatalf("later rotation raw archive count = %d, want 1", got)
					}
				}
			})
		}
	}
}

func TestFiniteMaintenanceAllowsMultipleRotationsAndRetentionBarrier(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = true
	payload := bytes.Repeat([]byte("initial-work-set-"), 512)
	initial := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	ops := filesystemCompression()
	newWriter := ops.newWriter
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	openStream := func() { once.Do(func() { close(release) }) }
	t.Cleanup(openStream)
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release, writeBeforeBlock: true}
	}
	maintainDone := startAdmittedMaintain(t, sink, ops)
	awaitSignal(t, entered)
	if err := sink.Rotate(); err != nil {
		t.Fatalf("first rotation during compression = %v", err)
	}
	if n, err := sink.Write([]byte("second active")); err != nil || n != len("second active") {
		t.Fatalf("write before second rotation = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatalf("second rotation during compression = %v", err)
	}
	openStream()
	err := awaitValue(t, maintainDone)
	if !errors.Is(err, ErrRetentionUnsatisfied) || errors.Is(err, ErrFailed) {
		t.Fatalf("Maintain with later raw retention barrier = %v, want nonterminal ErrRetentionUnsatisfied", err)
	}
	if _, err := os.Lstat(initial); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("eligible captured archive was not deleted as safe progress: %v", err)
	}
	if got := countRawArchives(t, root); got != 2 {
		t.Fatalf("later raw archive count = %d, want both rotations preserved", got)
	}
	archives := rawArchivePayloads(t, root)
	if !slices.Contains(archives, "active bytes") || !slices.Contains(archives, "second active") {
		t.Fatalf("later raw archive payloads = %q", archives)
	}
	assertContents(t, filepath.Dir(sink.path), filepath.Base(sink.path), "")
}

func TestGzipDisabledLaterRawIsRetentionEligibleDuringRecovery(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = false
	payload := []byte("interrupted publication exact bytes")
	initial := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: string(payload), gzipArchive: string(gzipBytes(t, payload)),
	})
	ops := filesystemCompression()
	open := ops.open
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	openStream := func() { once.Do(func() { close(release) }) }
	t.Cleanup(openStream)
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		reader, err := open(path, expected)
		if err != nil {
			return nil, err
		}
		if filepath.Base(path) == rawArchive {
			return &blockedReadCloser{ReadCloser: reader, entered: entered, release: release}, nil
		}
		return reader, nil
	}
	maintainDone := startAdmittedMaintain(t, sink, ops)
	awaitSignal(t, entered)
	if err := sink.Rotate(); err != nil {
		t.Fatalf("rotation during recovery comparison = %v", err)
	}
	openStream()
	if err := awaitValue(t, maintainDone); err != nil {
		t.Fatalf("Maintain with gzip-disabled raw = %v", err)
	}
	if _, err := os.Lstat(initial); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("recovered archive did not age out under count limit: %v", err)
	}
	if got := countRawArchives(t, root); got != 1 {
		t.Fatalf("eligible later raw count = %d, want 1", got)
	}
	if got := rawArchivePayloads(t, root); !slices.Equal(got, []string{"active bytes"}) {
		t.Fatalf("retained raw payloads = %q", got)
	}
}

func startAdmittedMaintain(t *testing.T, sink *Sink, ops compressionOps) <-chan error {
	t.Helper()
	if err := sink.admit("maintain", true); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- sink.maintainAdmittedWithOps(time.Now(), ops) }()
	return done
}

type blockedReadCloser struct {
	io.ReadCloser
	entered chan struct{}
	release <-chan struct{}
	started sync.Once
}

func (r *blockedReadCloser) Read(p []byte) (int, error) {
	r.started.Do(func() { close(r.entered) })
	<-r.release
	return r.ReadCloser.Read(p)
}

func countRawArchives(t *testing.T, root string) int {
	t.Helper()
	return len(rawArchivePayloads(t, root))
}

func rawArchivePayloads(t *testing.T, root string) []string {
	t.Helper()
	store, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	dir, err := store.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	entries, readDirErr := dir.ReadDir(-1)
	if err := errors.Join(readDirErr, dir.Close()); err != nil {
		t.Fatal(err)
	}
	var payloads []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		segment, err := store.OpenRoot(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := segment.ReadFile(rawArchive)
		closeErr := segment.Close()
		err = errors.Join(readErr, closeErr)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		payloads = append(payloads, string(data))
	}
	return payloads
}

func TestTerminalRotationFailureDuringStreamPreservesEvidenceAndCauses(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = true
	payload := bytes.Repeat([]byte("preserve-original-"), 256)
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	ops := filesystemCompression()
	newWriter := ops.newWriter
	streamFault := errors.New("injected streaming failure")
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	openStream := func() { once.Do(func() { close(release) }) }
	t.Cleanup(openStream)
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release, writeErr: streamFault}
	}
	var compressionLinks int
	ops.link = func(old, new string) error {
		compressionLinks++
		return os.Link(old, new)
	}
	maintainDone := startAdmittedMaintain(t, sink, ops)
	awaitSignal(t, entered)

	rotationFault := errors.New("injected rotation link failure")
	rotation := filesystemRotation()
	rotation.open = func(string, int, fs.FileMode) (activeFile, error) {
		return nil, rotationFault
	}
	sink.activeMu.Lock()
	sink.storeMu.Lock()
	rotationErr := sink.rotateLocked(rotation)
	sink.storeMu.Unlock()
	sink.activeMu.Unlock()
	if !errors.Is(rotationErr, ErrFailed) || !errors.Is(rotationErr, rotationFault) {
		t.Fatalf("terminal rotation = %v, want ErrFailed and native cause", rotationErr)
	}

	openStream()
	maintainErr := awaitValue(t, maintainDone)
	if !errors.Is(maintainErr, ErrFailed) || !errors.Is(maintainErr, streamFault) {
		t.Fatalf("Maintain after terminal rotation and stream failure = %v, want both causes", maintainErr)
	}
	if compressionLinks != 0 {
		t.Fatalf("published gzip after terminal failure = %d, want zero", compressionLinks)
	}
	assertContents(t, segment, rawArchive, string(payload))
	if _, err := os.Lstat(filepath.Join(segment, gzipStage)); err != nil {
		t.Fatalf("stream stage evidence removed after terminal failure: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(segment, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("gzip published after terminal failure: %v", err)
	}
	assertNoLiveReservations(t, sink)
}

func TestCompressionPreservesAmbiguousStageReplacement(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	sink.gzip = true
	payload := bytes.Repeat([]byte("identity-bound-stage-"), 256)
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	ops := filesystemCompression()
	create := ops.create
	var stageClosed int
	ops.create = func(path string) (activeFile, error) {
		stage, err := create(path)
		if err != nil {
			return nil, err
		}
		return &mutateStageAfterClose{activeFile: stage, path: path, closed: &stageClosed}, nil
	}
	if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Maintain after stage replacement = %v, want invalid archive", err)
	}
	assertContents(t, segment, rawArchive, string(payload))
	assertContents(t, segment, "saved-stage", string(gzipBytes(t, payload)))
	assertContents(t, segment, gzipStage, "replacement stage")
	if _, err := os.Lstat(filepath.Join(segment, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ambiguous stage replacement was published: %v", err)
	}
	if stageClosed != 1 {
		t.Fatalf("stage close calls = %d, want exactly one", stageClosed)
	}
	assertNoLiveReservations(t, sink)
}

func TestRecoverySetupFailureClosesRawAndReleasesReservation(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	payload := []byte("raw retained when recovery setup fails")
	gzipData := gzipBytes(t, payload)
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: string(payload), gzipArchive: string(gzipData),
	})
	openErr := errors.New("injected published archive open failure")
	closeErr := errors.New("injected raw handle close failure")
	var rawClosed bool
	ops := filesystemCompression()
	open := ops.open
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		if filepath.Base(path) == gzipArchive {
			return nil, openErr
		}
		reader, err := open(path, expected)
		if err != nil {
			return nil, err
		}
		return closeErrorReadCloser{ReadCloser: reader, closeErr: closeErr, closed: &rawClosed}, nil
	}

	err := awaitValue(t, startAdmittedMaintain(t, sink, ops))
	if !errors.Is(err, openErr) || !errors.Is(err, closeErr) {
		t.Fatalf("recovery setup error = %v, want both open and close causes", err)
	}
	if !rawClosed {
		t.Fatal("raw recovery handle was not closed")
	}
	if len(sink.reservations) != 0 {
		t.Fatalf("reservations after failed setup = %d, want none", len(sink.reservations))
	}
	assertContents(t, segment, rawArchive, string(payload))
	assertContents(t, segment, gzipArchive, string(gzipData))
}

func TestRecoveryPreservesReplacementBeforeCommit(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	payload := bytes.Repeat([]byte("recovery-original-"), 128)
	gzipData := gzipBytes(t, payload)
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: string(payload), gzipArchive: string(gzipData),
	})
	savedPath := filepath.Join(filepath.Dir(root), "saved-published-gzip")
	replacement := []byte("unexpected replacement")
	ops := filesystemCompression()
	open := ops.open
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		reader, err := open(path, expected)
		if err != nil {
			return nil, err
		}
		if filepath.Base(path) != gzipArchive {
			return reader, nil
		}
		return replacePathOnClose{ReadCloser: reader, path: path, savedPath: savedPath, replacement: replacement}, nil
	}

	err := awaitValue(t, startAdmittedMaintain(t, sink, ops))
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Maintain with replaced recovery archive = %v, want ambiguous identity error", err)
	}
	assertContents(t, segment, rawArchive, string(payload))
	assertContents(t, filepath.Dir(root), filepath.Base(savedPath), string(gzipData))
	assertContents(t, segment, gzipArchive, string(replacement))
	if len(sink.reservations) != 0 {
		t.Fatalf("reservations after replacement failure = %d, want none", len(sink.reservations))
	}
}

type closeErrorReadCloser struct {
	io.ReadCloser
	closeErr error
	closed   *bool
}

func (r closeErrorReadCloser) Close() error {
	*r.closed = true
	return errors.Join(r.ReadCloser.Close(), r.closeErr)
}

type replacePathOnClose struct {
	io.ReadCloser
	path        string
	savedPath   string
	replacement []byte
}

func (r replacePathOnClose) Close() error {
	err := r.ReadCloser.Close()
	if err != nil {
		return err
	}
	if err := os.Rename(r.path, r.savedPath); err != nil {
		return err
	}
	return os.WriteFile(r.path, r.replacement, 0o600)
}

type mutateStageAfterClose struct {
	activeFile
	path   string
	closed *int
}

func (f *mutateStageAfterClose) Close() error {
	err := f.activeFile.Close()
	*f.closed++
	if err != nil {
		return err
	}
	if err := os.Rename(f.path, filepath.Join(filepath.Dir(f.path), "saved-stage")); err != nil {
		return err
	}
	return os.WriteFile(f.path, []byte("replacement stage"), 0o600)
}

func TestCloseDrainsStreamingMaintenanceAndRejectsQueuedMaintain(t *testing.T) {
	for _, kind := range []string{"compression", "recovery"} {
		t.Run(kind, func(t *testing.T) {
			sink, _, root := retentionFixture(t, RetentionPolicy{})
			sink.gzip = true
			payload := bytes.Repeat([]byte("close-drain-"), 512)
			files := map[string]string{rawArchive: string(payload)}
			if kind == "recovery" {
				files[gzipArchive] = string(gzipBytes(t, payload))
			}
			segment := retentionSegment(t, root, 1, time.Now(), files)
			ops := filesystemCompression()
			entered, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			openStream := func() { once.Do(func() { close(release) }) }
			t.Cleanup(openStream)
			if kind == "compression" {
				newWriter := ops.newWriter
				ops.newWriter = func(dest io.Writer) io.WriteCloser {
					return &blockedCompressionWriter{WriteCloser: newWriter(dest), entered: entered, release: release}
				}
			} else {
				open := ops.open
				ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
					reader, err := open(path, expected)
					if err != nil {
						return nil, err
					}
					if filepath.Base(path) == rawArchive {
						return &blockedReadCloser{ReadCloser: reader, entered: entered, release: release}, nil
					}
					return reader, nil
				}
			}
			maintainDone := startAdmittedMaintain(t, sink, ops)
			awaitSignal(t, entered)

			waits := observeLifecycleWaits(sink)
			queued := make(chan error, 1)
			go func() { queued <- sink.Maintain() }()
			awaitSignal(t, waits)
			closeDone := make(chan error, 1)
			go func() { closeDone <- sink.Close() }()
			waitLifecycle(t, sink, func(s *Sink) bool { return s.lifecycle == lifecycleClosing })
			if err := awaitValue(t, queued); !errors.Is(err, fs.ErrClosed) {
				t.Fatalf("queued Maintain after Close = %v, want fs.ErrClosed", err)
			}
			select {
			case err := <-closeDone:
				t.Fatalf("Close returned before admitted %s maintenance drained: %v", kind, err)
			default:
			}

			openStream()
			if err := awaitValue(t, maintainDone); err != nil {
				t.Fatalf("admitted Maintain = %v", err)
			}
			if err := awaitValue(t, closeDone); err != nil {
				t.Fatalf("Close after maintenance drain = %v", err)
			}
			if err := sink.Close(); err != nil {
				t.Fatalf("repeated Close changed cached cleanup result: %v", err)
			}
			assertDecoded(t, segment, payload)
		})
	}
}
