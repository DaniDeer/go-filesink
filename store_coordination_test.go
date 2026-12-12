package filesink

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAndRotationPublishActiveIdentity(t *testing.T) {
	path := filepath.Join(testDir(t), "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	initial, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	sink.activeMu.Lock()
	sink.storeMu.Lock()
	if sink.activeID == nil || !os.SameFile(sink.activeID, initial) {
		t.Fatal("Open did not publish the acquired active-file identity")
	}
	sink.storeMu.Unlock()
	sink.activeMu.Unlock()

	if _, err := sink.Write([]byte("segment")); err != nil {
		t.Fatal(err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	sink.activeMu.Lock()
	sink.storeMu.Lock()
	if sink.activeID == nil || !os.SameFile(sink.activeID, current) || os.SameFile(sink.activeID, initial) {
		t.Fatal("rotation did not atomically publish the replacement active identity")
	}
	if sink.failure != nil {
		t.Fatalf("rotation published terminal health: %v", sink.failure)
	}
	sink.storeMu.Unlock()
	sink.activeMu.Unlock()
}

func TestUnexpectedActiveIdentityIsTerminalBeforeWrite(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	otherPath := filepath.Join(dir, "other")
	if err := os.WriteFile(otherPath, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G304 -- path is constructed below this test's private TempDir.
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sink.activeMu.Lock()
	underlying := sink.file
	sink.file = &identityOverrideFile{activeFile: underlying, info: other}
	sink.activeMu.Unlock()

	if n, err := sink.Write([]byte("must-not-append")); n != 0 || !errors.Is(err, ErrFailed) || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Write after identity mismatch = (%d, %v), want terminal ownership error", n, err)
	}
	// #nosec G304 -- path is constructed below this test's private TempDir.
	if got, err := os.ReadFile(path); err != nil || string(got) != string(original) {
		t.Fatalf("active bytes after rejected write = %q, %v; want %q", got, err, original)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close after terminal identity failure = %v", err)
	}
	if n, err := sink.Write([]byte("closed")); n != 0 || !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Write after Close = (%d, %v), want fs.ErrClosed", n, err)
	}
}

func TestUnexpectedArchiveMarkerIdentityIsPreserved(t *testing.T) {
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	root := archiveDir(active)
	if err := createArchiveRoot(root, active, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "keep raw"})
	sink, err := Open(Config{Filename: active})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })

	temporary := filepath.Join(root, "format.replacement")
	if err := os.WriteFile(temporary, markerContents(active), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, archiveMarker)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temporary, filepath.Join(root, archiveMarker)); err != nil {
		t.Fatal(err)
	}
	if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Maintain after marker identity replacement = %v, want ownership mismatch", err)
	}
	assertContents(t, segment, rawArchive, "keep raw")
}

type identityOverrideFile struct {
	activeFile
	info fs.FileInfo
}

func (f *identityOverrideFile) Stat() (fs.FileInfo, error) { return f.info, nil }

func assertNoLiveReservations(t *testing.T, sink *Sink) {
	t.Helper()
	sink.storeMu.Lock()
	defer sink.storeMu.Unlock()
	if len(sink.reservations) != 0 {
		t.Fatalf("live reservations after operation = %d, want none", len(sink.reservations))
	}
}

func TestArchiveScanClassifiesMatchingLiveReservation(t *testing.T) {
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	root := archiveDir(active)
	if err := createArchiveRoot(root, active, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	segment := retentionSegment(t, root, 1, stamp, map[string]string{
		rawArchive: "raw payload", gzipStage: "partial stage",
	})
	sink, err := Open(Config{Filename: active})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })

	scan, err := scanArchives(active, sink.activeID, true)
	if err != nil {
		t.Fatal(err)
	}
	files, err := scanSegment(segment)
	if err != nil {
		t.Fatal(err)
	}
	segmentID, err := entryIdentity(segment, fs.ModeDir)
	if err != nil {
		t.Fatal(err)
	}
	reservation := &archiveReservation{
		root: scan.root, marker: scan.marker,
		segment: archiveEntry{path: segment, info: segmentID},
		raw:     files[rawArchive], stage: files[gzipStage],
		phase: reservationStreaming,
	}
	reservations := map[string]*archiveReservation{segment: reservation}
	live, err := scanArchivesWithReservations(active, sink.activeID, true, reservations)
	if err != nil {
		t.Fatal(err)
	}
	if len(live.live) != 1 || len(live.pending) != 0 || len(live.archives) != 0 {
		t.Fatalf("live scan classification = live %d, pending %d, completed %d", len(live.live), len(live.pending), len(live.archives))
	}
	reservation.phase = reservationPublished
	if _, err := scanArchivesWithReservations(active, sink.activeID, true, reservations); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("scan with invalid reservation phase = %v, want phase mismatch", err)
	}
	reservation.phase = reservationStreaming

	replacement := filepath.Join(segment, "replacement.tmp")
	if err := os.WriteFile(replacement, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(segment, gzipStage)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, filepath.Join(segment, gzipStage)); err != nil {
		t.Fatal(err)
	}
	if _, err := scanArchivesWithReservations(active, sink.activeID, true, reservations); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("scan after reserved stage replacement = %v, want preserved ambiguous identity error", err)
	}
	assertContents(t, segment, rawArchive, "raw payload")
	assertContents(t, segment, gzipStage, "replacement")
}

func TestMaintenanceReleasesReservationsAfterSuccessAndFailure(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "archive"})

	ops := filesystemCompression()
	ops.link = func(string, string) error { return fs.ErrPermission }
	if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("injected publication failure = %v", err)
	}
	if len(sink.reservations) != 0 {
		t.Fatalf("reservations after failed transformation = %d, want none", len(sink.reservations))
	}
	assertContents(t, segment, rawArchive, "archive")

	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	if len(sink.reservations) != 0 {
		t.Fatalf("reservations after successful transformation = %d, want none", len(sink.reservations))
	}
	assertDecoded(t, segment, []byte("archive"))
}

func TestReservationOutlivesTransformationHandleCleanup(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "archive"})
	ops := filesystemCompression()
	open, create := ops.open, ops.create
	var rawClosed, stageClosed bool
	ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
		reader, err := open(path, expected)
		if err != nil {
			return nil, err
		}
		return &reservationReadCloser{ReadCloser: reader, sink: sink, onClose: &rawClosed, t: t}, nil
	}
	ops.create = func(path string) (activeFile, error) {
		file, err := create(path)
		if err != nil {
			return nil, err
		}
		return &reservationActiveFile{activeFile: file, sink: sink, onClose: &stageClosed, t: t}, nil
	}
	if err := sink.maintainArchives(time.Now(), ops); err != nil {
		t.Fatal(err)
	}
	if !rawClosed || !stageClosed {
		t.Fatalf("transformation handles closed: raw=%v stage=%v", rawClosed, stageClosed)
	}
	assertNoLiveReservations(t, sink)
}

type reservationReadCloser struct {
	io.ReadCloser
	sink    *Sink
	onClose *bool
	t       *testing.T
}

func (f *reservationReadCloser) Close() error {
	if len(f.sink.reservations) == 0 {
		f.t.Error("raw reader closed after its reservation was released")
	}
	*f.onClose = true
	return f.ReadCloser.Close()
}

type reservationActiveFile struct {
	activeFile
	sink    *Sink
	onClose *bool
	t       *testing.T
}

func (f *reservationActiveFile) Close() error {
	if len(f.sink.reservations) == 0 {
		f.t.Error("stage handle closed after its reservation was released")
	}
	*f.onClose = true
	return f.activeFile.Close()
}
