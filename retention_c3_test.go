package filesink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPlanRetentionAgeThenOldestCapacity(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	candidates := []retentionCandidate{
		policyCandidate(1, now.Add(-time.Minute), 3, true),
		policyCandidate(2, now.Add(-2*time.Hour), 9, true),
		policyCandidate(3, now.Add(-time.Minute), 3, true),
		policyCandidate(4, now.Add(-3*time.Hour), 9, true),
		policyCandidate(5, now.Add(time.Hour), 3, true),
	}
	plan := planRetention(candidates, RetentionPolicy{MaxAge: time.Hour, MaxBackups: 2, MaxTotalBytes: 6}, now)
	if got, want := plannedSequences(plan), []uint64{2, 4, 1}; !slices.Equal(got, want) {
		t.Fatalf("age then count/byte deletion order = %v, want %v", got, want)
	}
	if plan.blocked {
		t.Fatal("eligible plan marked blocked")
	}
}

func TestPlanRetentionClockRollbackAndFutureTimestamps(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	candidates := []retentionCandidate{
		policyCandidate(1, now.Add(-time.Hour), 1, true),
		policyCandidate(2, now.Add(time.Hour), 1, true),
	}
	if plan := planRetention(candidates, RetentionPolicy{MaxAge: time.Hour}, now); !slices.Equal(plannedSequences(plan), []uint64{1}) {
		t.Fatalf("boundary/future plan = %v, want sequence 1", plannedSequences(plan))
	}
	rollback := now.Add(-2 * time.Hour)
	if plan := planRetention(candidates, RetentionPolicy{MaxAge: time.Hour}, rollback); len(plan.deletions) != 0 {
		t.Fatalf("rollback plan deleted future-dated history: %v", plannedSequences(plan))
	}
}

func TestPlanRetentionStopsAtRequiredIneligibleArchive(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	t.Run("count barrier preserves newer history", func(t *testing.T) {
		candidates := []retentionCandidate{
			policyCandidate(1, now, 1, true),
			policyCandidate(2, now, 10, false),
			policyCandidate(3, now, 1, true),
		}
		plan := planRetention(candidates, RetentionPolicy{MaxBackups: 1}, now)
		if got, want := plannedSequences(plan), []uint64{1}; !slices.Equal(got, want) {
			t.Fatalf("deletions = %v, want safe oldest prefix %v", got, want)
		}
		if !plan.blocked {
			t.Fatal("ineligible required entry did not block the plan")
		}
	})
	t.Run("age barrier preserves newer expired entries", func(t *testing.T) {
		candidates := []retentionCandidate{
			policyCandidate(1, now.Add(-2*time.Hour), 1, true),
			policyCandidate(2, now.Add(-2*time.Hour), 1, false),
			policyCandidate(3, now.Add(-2*time.Hour), 1, true),
		}
		plan := planRetention(candidates, RetentionPolicy{MaxAge: time.Hour}, now)
		if got, want := plannedSequences(plan), []uint64{1}; !slices.Equal(got, want) {
			t.Fatalf("age deletions = %v, want oldest safe prefix %v", got, want)
		}
		if !plan.blocked {
			t.Fatal("ineligible expired entry did not block age plan")
		}
	})
}

func TestPlanRetentionBoundariesOverflowAndDisabledLimits(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	t.Run("exact combined boundary", func(t *testing.T) {
		candidates := []retentionCandidate{
			policyCandidate(1, now, 2, true),
			policyCandidate(2, now, 2, true),
		}
		plan := planRetention(candidates, RetentionPolicy{MaxBackups: 1, MaxTotalBytes: 2}, now)
		if got, want := plannedSequences(plan), []uint64{1}; !slices.Equal(got, want) {
			t.Fatalf("exact-boundary deletions = %v, want %v", got, want)
		}
	})
	t.Run("oversized newest archive is deleted", func(t *testing.T) {
		candidates := []retentionCandidate{
			policyCandidate(1, now, 1, true),
			policyCandidate(2, now, 10, true),
		}
		plan := planRetention(candidates, RetentionPolicy{MaxTotalBytes: 3}, now)
		if got, want := plannedSequences(plan), []uint64{1, 2}; !slices.Equal(got, want) {
			t.Fatalf("oversized archive deletions = %v, want %v", got, want)
		}
	})
	t.Run("overflow-safe newest suffix", func(t *testing.T) {
		candidates := []retentionCandidate{
			policyCandidate(1, now, int64(^uint64(0)>>1), true),
			policyCandidate(2, now, int64(^uint64(0)>>1)-1, true),
			policyCandidate(3, now, 1, true),
		}
		plan := planRetention(candidates, RetentionPolicy{MaxTotalBytes: int64(^uint64(0) >> 1)}, now)
		if got, want := plannedSequences(plan), []uint64{1}; !slices.Equal(got, want) {
			t.Fatalf("overflow-safe deletions = %v, want %v", got, want)
		}
	})
	t.Run("disabled policy", func(t *testing.T) {
		plan := planRetention([]retentionCandidate{policyCandidate(1, now.Add(-time.Hour), 99, true)}, RetentionPolicy{}, now)
		if len(plan.deletions) != 0 || plan.blocked || !retentionSatisfied([]retentionCandidate{policyCandidate(1, now.Add(-time.Hour), 99, true)}, RetentionPolicy{}, now) {
			t.Fatalf("disabled policy plan = %+v", plan)
		}
	})
}

func TestGzipWorkSetDoesNotAdoptReusedSegmentPath(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	stamp := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	segment := retentionSegment(t, root, 1, stamp, map[string]string{rawArchive: "original raw"})
	initial, err := scanMaintenanceFixture(sink)
	if err != nil {
		t.Fatal(err)
	}
	work := captureMaintenanceWorkSet(initial, true)
	if len(work) != 1 || work[0].segment.dir.path != segment || work[0].segment.raw == nil || !work[0].compress {
		t.Fatalf("captured work set = %+v", work)
	}

	moved := filepath.Join(filepath.Dir(segment), "saved-original-segment")
	if err := os.Rename(segment, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(segment, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(segment, rawArchive), []byte("replacement raw"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkStore := func() error {
		if err := sink.validatePublishedActiveLocked("maintain"); err != nil {
			return err
		}
		if _, err := verifyIdentity(archiveDir(sink.path), sink.archiveRoot); err != nil {
			return err
		}
		_, err := verifyIdentity(filepath.Join(archiveDir(sink.path), archiveMarker), sink.markerID)
		return err
	}
	if err := sink.prepareArchives(initial, work, checkStore, filesystemCompression()); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("transform reused sequence/path = %v, want identity rejection", err)
	}
	assertContents(t, moved, rawArchive, "original raw")
	assertContents(t, segment, rawArchive, "replacement raw")
	if _, err := os.Lstat(filepath.Join(segment, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("replacement segment was transformed: %v", err)
	}
}

func TestRetentionCandidatesRejectUnfinishedOrInvalidInventory(t *testing.T) {
	segment := "00000000000000000001-20261212T120000.000000000Z"
	t.Run("live reservation", func(t *testing.T) {
		_, err := retentionCandidates(archiveScan{live: []archiveEntry{{path: filepath.Join(segment, rawArchive)}}}, true)
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("live reservation inventory error = %v, want invalid archive", err)
		}
	})
	t.Run("unprocessed recovery", func(t *testing.T) {
		_, err := retentionCandidates(archiveScan{pending: []compressionSegment{{dir: archiveEntry{path: segment}}}}, true)
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("pending recovery inventory error = %v, want invalid archive", err)
		}
	})
	t.Run("unrecognized segment", func(t *testing.T) {
		_, err := retentionCandidates(archiveScan{archives: []storedArchive{{dir: archiveEntry{path: "not-a-segment"}}}}, false)
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("unrecognized inventory error = %v, want invalid archive", err)
		}
	})
}

func TestRefreshRecoveredWorkItemRejectsChangedRawIdentity(t *testing.T) {
	_, _, root := retentionFixture(t, RetentionPolicy{})
	segmentPath := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "original raw"})
	dirInfo, err := os.Stat(segmentPath)
	if err != nil {
		t.Fatal(err)
	}
	rawPath := filepath.Join(segmentPath, rawArchive)
	rawInfo, err := os.Stat(rawPath)
	if err != nil {
		t.Fatal(err)
	}
	item := maintenanceWorkItem{segment: compressionSegment{
		dir: archiveEntry{path: segmentPath, info: dirInfo},
		raw: rawInfo,
	}}
	saved := filepath.Join(segmentPath, "saved-raw")
	if err := os.Rename(rawPath, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rawPath, []byte("replacement raw"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = refreshRecoveredWorkItem(item, func() error { return nil })
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("refresh after raw replacement = %v, want invalid archive", err)
	}
	assertContents(t, segmentPath, "saved-raw", "original raw")
	assertContents(t, segmentPath, rawArchive, "replacement raw")
}

func TestMaintainRecoversThenCompressesSameInitialSegment(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	payload := "recover then compress\x00exact bytes"
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: payload, gzipStage: "interrupted stage",
	})
	initial, err := scanMaintenanceFixture(sink)
	if err != nil {
		t.Fatal(err)
	}
	work := captureMaintenanceWorkSet(initial, true)
	if len(work) != 1 || !work[0].recover || !work[0].compress {
		t.Fatalf("captured recovery work item = %+v", work)
	}
	if err := sink.maintainArchives(time.Now(), filesystemCompression()); err != nil {
		t.Fatal(err)
	}
	assertDecoded(t, segment, []byte(payload))
	if got, want := archiveInventory(t, segment), []string{"./", gzipArchive}; !slices.Equal(got, want) {
		t.Fatalf("recovered and compressed inventory = %v, want %v", got, want)
	}
}

func TestMaintainUsesSeparateFinalInventoryForLaterRawArchives(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	sink, _, root := retentionFixture(t, RetentionPolicy{MaxBackups: 2})
	sink.gzip = true
	initial := retentionSegment(t, root, 1, now, map[string]string{rawArchive: "initial archive"})
	var later string
	ops := filesystemCompression()
	newWriter := ops.newWriter
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		if later == "" {
			later = retentionSegment(t, root, 2, now.Add(-time.Hour), map[string]string{rawArchive: "later raw"})
		}
		return newWriter(dest)
	}
	if err := sink.maintainArchives(now, ops); err != nil {
		t.Fatalf("maintenance with within-limit later raw = %v", err)
	}
	assertDecoded(t, initial, []byte("initial archive"))
	assertContents(t, later, rawArchive, "later raw")
	if _, err := os.Lstat(filepath.Join(later, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("later raw was added to transform work set: %v", err)
	}
	final, err := scanMaintenanceFixture(sink)
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := retentionCandidates(final, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 2 || candidates[1].eligible || candidates[1].archive.file.info.Size() != int64(len("later raw")) {
		t.Fatalf("separately validated final inventory candidates = %+v", candidates)
	}
}

func TestMaintainReturnsNonterminalRetentionUnsatisfiedAfterSafeProgress(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	initialBytes := []byte(fmt.Sprintf("%0400s", "initial"))
	compressedSize := int64(len(gzipBytes(t, initialBytes)))
	policy := RetentionPolicy{MaxTotalBytes: compressedSize + 1}
	sink, dir, root := retentionFixture(t, policy)
	sink.gzip = true
	initial := retentionSegment(t, root, 1, now, map[string]string{rawArchive: string(initialBytes)})
	laterPayload := stringsRepeat("later raw ", 40)
	var later string
	ops := filesystemCompression()
	newWriter := ops.newWriter
	ops.newWriter = func(dest io.Writer) io.WriteCloser {
		if later == "" {
			later = retentionSegment(t, root, 2, now.Add(-2*time.Hour), map[string]string{rawArchive: laterPayload})
		}
		return newWriter(dest)
	}
	err := sink.maintainArchives(now, ops)
	if !errors.Is(err, ErrRetentionUnsatisfied) || errors.Is(err, ErrFailed) {
		t.Fatalf("maintenance = %v, want nonterminal ErrRetentionUnsatisfied", err)
	}
	if _, err := os.Lstat(initial); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("safe older deletion did not complete before policy result: %v", err)
	}
	assertContents(t, later, rawArchive, laterPayload)
	if _, err := os.Lstat(filepath.Join(later, gzipArchive)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ineligible raw archive was transformed after snapshot: %v", err)
	}
	if n, writeErr := sink.Write([]byte("still usable")); writeErr != nil || n != len("still usable") {
		t.Fatalf("Write after ErrRetentionUnsatisfied = (%d, %v)", n, writeErr)
	}
	assertContents(t, dir, "active", "active bytesstill usable")
}

func policyCandidate(sequence uint64, stamp time.Time, size int64, eligible bool) retentionCandidate {
	name := fmt.Sprintf("%020d-%s", sequence, stamp.UTC().Format(segmentTime))
	return retentionCandidate{
		archive: storedArchive{
			dir:   archiveEntry{path: name},
			file:  archiveEntry{path: filepath.Join(name, rawArchive), info: sizedFile{size: size}},
			stamp: stamp,
		},
		sequence: sequence,
		eligible: eligible,
	}
}

func plannedSequences(plan retentionPlan) []uint64 {
	sequences := make([]uint64, len(plan.deletions))
	for i, candidate := range plan.deletions {
		sequences[i] = candidate.sequence
	}
	return sequences
}

func stringsRepeat(value string, count int) string {
	return strings.Repeat(value, count)
}

func scanMaintenanceFixture(sink *Sink) (archiveScan, error) {
	sink.storeMu.Lock()
	defer sink.storeMu.Unlock()
	return sink.scanForMaintenanceLocked()
}
