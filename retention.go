package filesink

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ErrRetentionUnsatisfied reports that enabled retention limits remain
// exceeded because a required archive deletion is blocked by eligibility.
// It is nonterminal; the sink remains usable subject to its independent health.
var ErrRetentionUnsatisfied = errors.New("filesink: retention limits unsatisfied")

type retentionCandidate struct {
	archive  storedArchive
	sequence uint64
	eligible bool
}

type retentionPlan struct {
	deletions []retentionCandidate
	blocked   bool
}

// Maintain synchronously recovers interrupted compression, compresses the
// finite work set captured at pass start, and applies retention to a separately
// validated final inventory. It stops at the first I/O or ownership error and
// preserves completed progress. In managed mode scheduled calls use this same
// admission and execution path.
func (s *Sink) Maintain() error {
	err, _ := s.runMaintenance()
	return err
}

func (s *Sink) maintainAdmitted() error {
	return s.maintainAdmittedWithOps(time.Now(), filesystemCompression())
}

func (s *Sink) maintainAdmittedWithOps(now time.Time, ops compressionOps) error {
	defer s.release(true)

	if ops.remove == nil {
		ops.remove = os.Remove
	}
	if err := s.maintainArchives(now, ops); err != nil {
		wrapped := pathError("maintain", s.path, err)
		s.recordMaintenanceFailure(wrapped)
		return wrapped
	}
	return nil
}

func (s *Sink) maintainLocked(now time.Time, remove func(string) error) error {
	ops := filesystemCompression()
	ops.remove = remove
	return s.maintainArchives(now, ops)
}

// maintainArchives uses storeMu for the initial snapshot and final retention
// transaction. Long compression and published-gzip comparison hold neither
// operation lock; lifecycle admission remains held by the caller.
func (s *Sink) maintainArchives(now time.Time, ops compressionOps) error {
	s.storeMu.Lock()
	if err := s.validatePublishedActiveLocked("maintain"); err != nil {
		s.storeMu.Unlock()
		return err
	}
	initial, err := s.scanForMaintenanceLocked()
	if err != nil {
		s.storeMu.Unlock()
		return err
	}
	s.lastSequence = max(s.lastSequence, initial.last)
	work := captureMaintenanceWorkSet(initial, s.gzip)

	checkStore := func() error {
		if err := s.validatePublishedActiveLocked("maintain"); err != nil {
			return err
		}
		if s.archiveRoot == nil || s.markerID == nil {
			return invalidArchive(archiveDir(s.path), "archive identity state is not initialized")
		}
		if _, err := verifyIdentity(archiveDir(s.path), s.archiveRoot); err != nil {
			return err
		}
		_, err := verifyIdentity(filepath.Join(archiveDir(s.path), archiveMarker), s.markerID)
		return err
	}
	s.storeMu.Unlock()

	if err := s.prepareArchives(initial, work, checkStore, ops); err != nil {
		return err
	}

	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if err := s.validatePublishedActiveLocked("maintain"); err != nil {
		return err
	}
	// This inventory is deliberately separate from the finite transformation
	// snapshot. It accounts for every current completed archive without chasing
	// later raw files into the transform work set.
	final, err := s.scanForMaintenanceLocked()
	if err != nil {
		return err
	}
	s.lastSequence = max(s.lastSequence, final.last)
	candidates, err := retentionCandidates(final, s.gzip)
	if err != nil {
		return err
	}
	policy := s.retention
	plan := planRetention(candidates, policy, now)
	if policy != (RetentionPolicy{}) {
		for _, empty := range final.empty {
			if err := checkStore(); err != nil {
				return err
			}
			if err := removeVerified(empty.path, empty.info, ops.remove); err != nil {
				return err
			}
		}
		for _, candidate := range plan.deletions {
			if !candidate.eligible {
				return invalidArchive(candidate.archive.dir.path, "retention selected an ineligible archive")
			}
			if err := checkStore(); err != nil {
				return err
			}
			if err := s.pruneArchiveLocked(candidate.archive, ops.remove); err != nil {
				return err
			}
		}
	}

	// Assess only after the planned deletions. The final scan revalidates the
	// current active/store identities and catches any layout transition before a
	// policy result is reported.
	after, err := s.scanForMaintenanceLocked()
	if err != nil {
		return err
	}
	remaining, err := retentionCandidates(after, s.gzip)
	if err != nil {
		return err
	}
	if retentionSatisfied(remaining, policy, now) {
		return nil
	}
	if planRetention(remaining, policy, now).blocked {
		return ErrRetentionUnsatisfied
	}
	return invalidArchive(archiveDir(s.path), "retention plan did not satisfy enabled limits")
}

func (s *Sink) scanForMaintenanceLocked() (archiveScan, error) {
	if err := s.validatePublishedActiveLocked("maintain"); err != nil {
		return archiveScan{}, err
	}
	scan, err := scanArchivesWithReservations(s.path, s.activeID, true, s.reservations)
	if err != nil {
		return scan, err
	}
	if err := s.validateStoreSnapshotLocked(scan, false); err != nil {
		return scan, err
	}
	if scan.alias.info != nil {
		return scan, invalidArchive(scan.alias.path, "unfinished rotation requires reopening")
	}
	return scan, nil
}

func retentionCandidates(scan archiveScan, gzipEnabled bool) ([]retentionCandidate, error) {
	if len(scan.live) != 0 {
		return nil, invalidArchive(scan.live[0].path, "live transformation remains after maintenance work set")
	}
	if len(scan.pending) != 0 {
		return nil, invalidArchive(scan.pending[0].dir.path, "unprocessed compression state is outside the maintenance work set")
	}
	candidates := make([]retentionCandidate, 0, len(scan.archives))
	for _, archive := range scan.archives {
		sequence, _, ok := segmentIdentity(filepath.Base(archive.dir.path))
		if !ok {
			return nil, invalidArchive(archive.dir.path, "completed archive has no valid sequence")
		}
		eligible := !gzipEnabled || filepath.Base(archive.file.path) == gzipArchive
		candidates = append(candidates, retentionCandidate{
			archive:  archive,
			sequence: sequence,
			eligible: eligible,
		})
	}
	return candidates, nil
}

func planRetention(candidates []retentionCandidate, policy RetentionPolicy, now time.Time) retentionPlan {
	plan := retentionPlan{}
	if policy == (RetentionPolicy{}) {
		return plan
	}
	ordered := slices.Clone(candidates)
	slices.SortFunc(ordered, func(a, b retentionCandidate) int {
		if a.sequence < b.sequence {
			return -1
		}
		if a.sequence > b.sequence {
			return 1
		}
		return 0
	})

	remaining := make([]retentionCandidate, 0, len(ordered))
	blockedAge := false
	for _, candidate := range ordered {
		expired := policy.MaxAge > 0 && now.Sub(candidate.archive.stamp) >= policy.MaxAge
		if expired && !blockedAge && candidate.eligible {
			plan.deletions = append(plan.deletions, candidate)
			continue
		}
		if expired && !candidate.eligible {
			blockedAge = true
			plan.blocked = true
		}
		remaining = append(remaining, candidate)
	}

	archives := make([]storedArchive, len(remaining))
	for i, candidate := range remaining {
		archives[i] = candidate.archive
	}
	cutoff := retentionCutoff(archives, policy)
	for _, candidate := range remaining[:cutoff] {
		if !candidate.eligible {
			plan.blocked = true
			break
		}
		plan.deletions = append(plan.deletions, candidate)
	}
	return plan
}

func retentionSatisfied(candidates []retentionCandidate, policy RetentionPolicy, now time.Time) bool {
	if policy == (RetentionPolicy{}) {
		return true
	}
	var count int
	remainingBytes := policy.MaxTotalBytes
	for _, candidate := range candidates {
		if policy.MaxAge > 0 && now.Sub(candidate.archive.stamp) >= policy.MaxAge {
			return false
		}
		count++
		if policy.MaxBackups > 0 && count > policy.MaxBackups {
			return false
		}
		if policy.MaxTotalBytes > 0 {
			size := candidate.archive.file.info.Size()
			if size > remainingBytes {
				return false
			}
			remainingBytes -= size
		}
	}
	return true
}

// Keep the largest newest suffix that fits. Subtract before adding each file
// so a total larger than MaxInt64 never needs to be represented.
func retentionCutoff(archives []storedArchive, policy RetentionPolicy) int {
	firstKept := len(archives)
	var bytes int64
	for firstKept > 0 {
		if policy.MaxBackups > 0 && len(archives)-firstKept >= policy.MaxBackups {
			break
		}
		if policy.MaxTotalBytes > 0 {
			size := archives[firstKept-1].file.info.Size()
			if size > policy.MaxTotalBytes-bytes {
				break
			}
			bytes += size
		}
		firstKept--
	}
	return firstKept
}

func (s *Sink) pruneArchiveLocked(archive storedArchive, remove func(string) error) error {
	if err := s.validatePublishedActiveLocked("maintain"); err != nil {
		return err
	}
	dir, file, active := archive.dir, archive.file, s.activeID
	if _, err := verifyIdentity(dir.path, dir.info); err != nil {
		return err
	}
	files, err := scanSegment(dir.path)
	if err != nil {
		return err
	}
	current := files[filepath.Base(file.path)]
	if len(files) != 1 || current == nil || !os.SameFile(file.info, current) || os.SameFile(active, current) {
		return invalidArchive(dir.path, "archive identity or layout changed before pruning")
	}
	if err := removeVerified(file.path, file.info, remove); err != nil {
		return err
	}
	return removeVerified(dir.path, dir.info, remove)
}
