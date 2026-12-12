package filesink

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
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

func TestOrdinaryWriteAndSyncSkipIdentityChecks(t *testing.T) {
	path := filepath.Join(testDir(t), "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })

	counted := &statCountingFile{activeFile: sink.file}
	otherPath := filepath.Join(filepath.Dir(path), "other")
	if err := os.WriteFile(otherPath, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	sink.activeMu.Lock()
	sink.file = counted
	sink.activeMu.Unlock()
	sink.storeMu.Lock()
	sink.activeID = other
	sink.storeMu.Unlock()

	if n, err := sink.Write([]byte("ordinary append")); n != len("ordinary append") || err != nil {
		t.Fatalf("Write = (%d, %v)", n, err)
	}
	if err := sink.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := counted.statCalls.Load(); got != 0 {
		t.Fatalf("active handle identity stats on ordinary Write/Sync = %d, want 0", got)
	}
	assertContents(t, filepath.Dir(path), filepath.Base(path), "ordinary append")
}

func TestUnexpectedActiveIdentityIsTerminalBeforeRotation(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	if _, err := sink.Write([]byte("preserve active")); err != nil {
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
	activeInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	closeCalls := &atomic.Int32{}
	sink.activeMu.Lock()
	underlying := sink.file
	sink.file = &identityOverrideFile{activeFile: underlying, info: activeInfo, closeCalls: closeCalls}
	sink.activeMu.Unlock()
	sink.storeMu.Lock()
	sink.activeID = other
	sink.storeMu.Unlock()

	if err := sink.Rotate(); !errors.Is(err, ErrFailed) || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Rotate after identity mismatch = %v, want terminal ownership error", err)
	}
	if n, err := sink.Write([]byte("must-not-append")); n != 0 || !errors.Is(err, ErrFailed) || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Write after terminal identity mismatch = (%d, %v)", n, err)
	}
	assertContents(t, dir, "active", "preserve active")
	if _, err := os.Lstat(archiveDir(path)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("archive namespace after rejected rotation: stat error = %v, want absent", err)
	}
	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("active handle Close calls before Sink.Close = %d, want one", got)
	}
	sink.activeMu.Lock()
	retained := sink.file != nil
	sink.activeMu.Unlock()
	if retained {
		t.Fatal("terminal rotation failure retained a handle after its Close attempt")
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close after terminal identity failure = %v", err)
	}
	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("active handle Close calls = %d, want exactly one", got)
	}
	if n, err := sink.Write([]byte("closed")); n != 0 || !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("Write after Close = (%d, %v), want fs.ErrClosed", n, err)
	}
}

func TestRotationPreservesCloseErrorAfterActiveIdentityMismatch(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	if _, err := sink.Write([]byte("preserve")); err != nil {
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
	activeInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("active cleanup failed")
	closeCalls := &atomic.Int32{}
	sink.activeMu.Lock()
	sink.file = &identityOverrideFile{activeFile: sink.file, info: activeInfo, closeCalls: closeCalls, closeErr: closeErr}
	sink.activeMu.Unlock()
	sink.storeMu.Lock()
	sink.activeID = other
	sink.storeMu.Unlock()

	if err := sink.Rotate(); !errors.Is(err, ErrFailed) || !errors.Is(err, fs.ErrInvalid) || !errors.Is(err, closeErr) {
		t.Fatalf("Rotate identity and cleanup failure = %v", err)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close result = %v, want independent successful cleanup after consumed handle", err)
	}
	if got := closeCalls.Load(); got != 1 {
		t.Fatalf("active handle Close calls = %d, want one", got)
	}
	assertContents(t, dir, "active", "preserve")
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

func TestUnexpectedArchiveRootIdentityIsPreserved(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	original := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "original archive"})
	snapshot, err := scanArchives(sink.path, sink.activeID, false)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(dir, "original-store")
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := createArchiveRoot(root, sink.path, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	replacement := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "replacement archive"})
	if err := verifyArchiveIdentitySnapshot(sink.path, snapshot); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Open identity snapshot after root replacement = %v, want invalid identity", err)
	}
	if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
		t.Fatalf("Maintain after root replacement = %v, want recoverable archive ownership error", err)
	}
	assertContents(t, filepath.Join(moved, filepath.Base(original)), rawArchive, "original archive")
	assertContents(t, replacement, rawArchive, "replacement archive")
}

func TestMaintenanceValidatesCurrentPublishedIdentityBeforeMutation(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "keep archive"})
	otherPath := filepath.Join(filepath.Dir(sink.path), "other-active")
	if err := os.WriteFile(otherPath, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	before := archiveInventory(t, root)
	sink.storeMu.Lock()
	sink.activeID = other
	sink.storeMu.Unlock()

	if err := sink.Maintain(); !errors.Is(err, ErrFailed) || !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Maintain with a mismatched current published identity = %v", err)
	}
	if got := archiveInventory(t, root); !slices.Equal(got, before) {
		t.Fatalf("archive inventory after active identity failure = %v, want %v", got, before)
	}
	assertContents(t, segment, rawArchive, "keep archive")
	assertContents(t, filepath.Dir(sink.path), filepath.Base(sink.path), "active bytes")
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
}

type identityOverrideFile struct {
	activeFile
	info       fs.FileInfo
	closeCalls *atomic.Int32
	closeErr   error
}

func (f *identityOverrideFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *identityOverrideFile) Close() error {
	if f.closeCalls != nil {
		f.closeCalls.Add(1)
	}
	return errors.Join(f.closeErr, f.activeFile.Close())
}

type statCountingFile struct {
	activeFile
	statCalls atomic.Int32
}

func (f *statCountingFile) Stat() (fs.FileInfo, error) {
	f.statCalls.Add(1)
	return f.activeFile.Stat()
}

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

func TestRotationAllocationScanIncludesLiveReservations(t *testing.T) {
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	root := archiveDir(active)
	if err := createArchiveRoot(root, active, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: "raw payload", gzipStage: "partial stage",
	})
	sink, err := Open(Config{Filename: active})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	reservations := map[string]*archiveReservation{segment: reservationForSegment(t, active, sink.activeID, segment, reservationStreaming)}

	var scans int
	entry, err := reserveArchiveValidated(active, sink.activeID, filesystemRotation(), 0, reservations, func(scan archiveScan, initialized bool) error {
		scans++
		if initialized {
			t.Fatal("existing archive root was reported as newly initialized")
		}
		if len(scan.live) != 1 || len(scan.pending) != 0 || len(scan.archives) != 0 {
			t.Fatalf("allocation scan classified live reservation as live=%d pending=%d completed=%d", len(scan.live), len(scan.pending), len(scan.archives))
		}
		if scan.count != 2 || scan.last != 1 {
			t.Fatalf("allocation accounting = count %d last %d, want 2 and 1", scan.count, scan.last)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scans != 1 {
		t.Fatalf("complete allocation scans = %d, want one", scans)
	}
	if sequence, _, ok := segmentIdentity(filepath.Base(entry.path)); !ok || sequence != 2 {
		t.Fatalf("allocated sequence = %q, want sequence 2", filepath.Base(entry.path))
	}
	assertContents(t, segment, rawArchive, "raw payload")
	assertContents(t, segment, gzipStage, "partial stage")
}

func TestReservationScansRejectMissingOrChangedEvidence(t *testing.T) {
	for _, scenario := range []string{"missing root", "missing segment", "empty segment", "missing stage", "replaced segment", "replaced raw", "replaced published"} {
		t.Run(scenario, func(t *testing.T) {
			files, phase := map[string]string{rawArchive: "original raw"}, reservationPreparing
			if scenario == "missing stage" {
				files[gzipStage] = "original stage"
				phase = reservationStreaming
			}
			if scenario == "replaced published" {
				files[gzipArchive] = "original gzip"
				phase = reservationRecovering
			}
			active, sink, root, segment, reservations := newReservationFixture(t, files, phase)
			defer func() {
				if err := sink.Close(); err != nil {
					t.Error(err)
				}
			}()
			switch scenario {
			case "missing root":
				if err := os.RemoveAll(root); err != nil {
					t.Fatal(err)
				}
			case "missing segment":
				if err := os.RemoveAll(segment); err != nil {
					t.Fatal(err)
				}
			case "empty segment":
				if err := os.Remove(filepath.Join(segment, rawArchive)); err != nil {
					t.Fatal(err)
				}
			case "missing stage":
				if err := os.Remove(filepath.Join(segment, gzipStage)); err != nil {
					t.Fatal(err)
				}
			case "replaced segment":
				moved := filepath.Join(filepath.Dir(active), "moved-segment")
				if err := os.Rename(segment, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(segment, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(segment, rawArchive), []byte("replacement"), 0o600); err != nil {
					t.Fatal(err)
				}
				assertContents(t, moved, rawArchive, "original raw")
			case "replaced raw":
				moved := filepath.Join(filepath.Dir(active), "moved-raw")
				if err := os.Rename(filepath.Join(segment, rawArchive), moved); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(segment, rawArchive), []byte("replacement"), 0o600); err != nil {
					t.Fatal(err)
				}
				assertContents(t, filepath.Dir(moved), filepath.Base(moved), "original raw")
			case "replaced published":
				moved := filepath.Join(filepath.Dir(active), "moved-gzip")
				if err := os.Rename(filepath.Join(segment, gzipArchive), moved); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(segment, gzipArchive), []byte("replacement gzip"), 0o600); err != nil {
					t.Fatal(err)
				}
				assertContents(t, filepath.Dir(moved), filepath.Base(moved), "original gzip")
			}
			if _, err := scanArchivesWithReservations(active, sink.activeID, true, reservations); !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("scan after %s = %v, want preserved ownership ambiguity", scenario, err)
			}
			switch scenario {
			case "replaced segment", "replaced raw":
				assertContents(t, segment, rawArchive, "replacement")
			case "missing stage":
				assertContents(t, segment, rawArchive, "original raw")
			case "replaced published":
				assertContents(t, segment, rawArchive, "original raw")
				assertContents(t, segment, gzipArchive, "replacement gzip")
			}
		})
	}
}

func TestReservationScanAcceptsOwnedPhases(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		phase reservationPhase
		link  bool
	}{
		{name: "preparing", files: map[string]string{rawArchive: "raw"}, phase: reservationPreparing},
		{name: "streaming", files: map[string]string{rawArchive: "raw", gzipStage: "stage"}, phase: reservationStreaming},
		{name: "recovering raw only", files: map[string]string{rawArchive: "raw"}, phase: reservationRecovering},
		{name: "recovering published", files: map[string]string{rawArchive: "raw", gzipArchive: "gzip"}, phase: reservationRecovering},
		{name: "published with stage alias", files: map[string]string{rawArchive: "raw", gzipStage: "gzip"}, phase: reservationPublished, link: true},
		{name: "published after raw unlink", files: map[string]string{gzipArchive: "gzip"}, phase: reservationPublished},
		{name: "recovery after raw unlink", files: map[string]string{gzipArchive: "gzip"}, phase: reservationRecovering},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			active, sink, _, segment, reservations := newReservationFixture(t, test.files, test.phase)
			defer func() {
				if err := sink.Close(); err != nil {
					t.Error(err)
				}
			}()
			reservation := reservations[segment]
			if test.link {
				stage := filepath.Join(segment, gzipStage)
				if err := os.Link(stage, filepath.Join(segment, gzipArchive)); err != nil {
					t.Fatal(err)
				}
				reservation.published = reservation.stage
			}
			if test.name == "published after raw unlink" || test.name == "recovery after raw unlink" {
				reservation.raw = nil
			}
			scan, err := scanArchivesWithReservations(active, sink.activeID, true, reservations)
			if err != nil {
				t.Fatal(err)
			}
			if len(scan.live) != 1 || len(scan.pending) != 0 || len(scan.archives) != 0 {
				t.Fatalf("phase scan = live %d pending %d archives %d", len(scan.live), len(scan.pending), len(scan.archives))
			}
			if scan.count != 2 || scan.last != 1 {
				t.Fatalf("reserved namespace accounting = count %d last %d", scan.count, scan.last)
			}
		})
	}
}

func TestReservationScanRejectsUnknownPhaseAndPreservesEvidence(t *testing.T) {
	active, sink, _, segment, reservations := newReservationFixture(t, map[string]string{
		rawArchive: "raw payload",
	}, reservationPreparing)
	defer func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	}()
	reservations[segment].phase = reservationPhase(255)

	if _, err := scanArchivesWithReservations(active, sink.activeID, true, reservations); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("scan with unknown reservation phase = %v, want invalid archive error", err)
	}
	assertContents(t, segment, rawArchive, "raw payload")
}

func TestCompressionReservationTracksPublishedOnlyTransition(t *testing.T) {
	active, sink, _, segment, reservations := newReservationFixture(t, map[string]string{
		rawArchive: "raw payload", gzipStage: "published gzip",
	}, reservationPublished)
	defer func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	}()
	stagePath := filepath.Join(segment, gzipStage)
	if err := os.Link(stagePath, filepath.Join(segment, gzipArchive)); err != nil {
		t.Fatal(err)
	}
	reservation := reservations[segment]
	reservation.published = reservation.stage
	sink.reservations = reservations
	segmentInfo, err := entryIdentity(segment, fs.ModeDir)
	if err != nil {
		t.Fatal(err)
	}
	work := compressionSegment{
		dir: archiveEntry{path: segment, info: segmentInfo},
		raw: reservation.raw, stage: reservation.stage,
		published: reservation.published, reservation: reservation,
	}
	if err := work.finishPublication(func() error { return nil }, filesystemCompression()); err != nil {
		t.Fatal(err)
	}
	if reservation.raw != nil || reservation.stage != nil || reservation.published == nil {
		t.Fatalf("reservation after raw unlink = raw %v stage %v published %v", reservation.raw, reservation.stage, reservation.published)
	}
	live, err := scanArchivesWithReservations(active, sink.activeID, true, reservations)
	if err != nil {
		t.Fatal(err)
	}
	if len(live.live) != 1 || len(live.archives) != 0 || len(live.pending) != 0 {
		t.Fatalf("published-only live scan = live %d archives %d pending %d", len(live.live), len(live.archives), len(live.pending))
	}
	sink.storeMu.Lock()
	sink.releaseTransformationLocked(segment, reservation)
	sink.storeMu.Unlock()
	completed, err := scanArchivesWithReservations(active, sink.activeID, true, sink.reservations)
	if err != nil {
		t.Fatal(err)
	}
	if len(completed.live) != 0 || len(completed.archives) != 1 || len(completed.pending) != 0 {
		t.Fatalf("released published scan = live %d archives %d pending %d", len(completed.live), len(completed.archives), len(completed.pending))
	}
}

func newReservationFixture(t *testing.T, files map[string]string, phase reservationPhase) (string, *Sink, string, string, map[string]*archiveReservation) {
	t.Helper()
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	root := archiveDir(active)
	if err := createArchiveRoot(root, active, os.Mkdir); err != nil {
		t.Fatal(err)
	}
	segment := retentionSegment(t, root, 1, time.Now(), files)
	sink, err := Open(Config{Filename: active})
	if err != nil {
		t.Fatal(err)
	}
	reservation := reservationForSegment(t, active, sink.activeID, segment, phase)
	return active, sink, root, segment, map[string]*archiveReservation{segment: reservation}
}

func reservationForSegment(t *testing.T, active string, original fs.FileInfo, segment string, phase reservationPhase) *archiveReservation {
	t.Helper()
	scan, err := scanArchives(active, original, false)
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
	return &archiveReservation{
		root: scan.root, marker: scan.marker,
		segment: archiveEntry{path: segment, info: segmentID},
		raw:     files[rawArchive], stage: files[gzipStage], published: files[gzipArchive], phase: phase,
	}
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

func TestMaintenanceValidatesPublishedIdentityWithoutActiveHandleStat(t *testing.T) {
	sink, _, _ := retentionFixture(t, RetentionPolicy{})
	defer func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	}()
	statErr := errors.New("active handle stat should not be used by store validation")
	sink.activeMu.Lock()
	sink.file = statFaultFile{activeFile: sink.file, err: statErr}
	sink.activeMu.Unlock()
	if err := sink.Maintain(); err != nil {
		t.Fatalf("Maintain validated current published identity through handle Stat: %v", err)
	}
}

type statFaultFile struct {
	activeFile
	err error
}

func (f statFaultFile) Stat() (fs.FileInfo, error) { return nil, f.err }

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
