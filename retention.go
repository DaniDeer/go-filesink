package filesink

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Maintain synchronously recovers interrupted compression, compresses raw
// archives when enabled, and applies retention. It stops at the first error
// and keeps completed progress. It may block writes and skips pruning when
// recovery or compression fails. The caller schedules maintenance and handles
// its errors.
func (s *Sink) Maintain() error {
	if err := s.admit("maintain", true); err != nil {
		return err
	}
	return s.maintainAdmitted()
}

func (s *Sink) maintainAdmitted() error {
	defer s.release(true)

	s.activeMu.Lock()
	defer s.activeMu.Unlock()
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if err := s.operationErrorLocked("maintain"); err != nil {
		return err
	}
	if err := s.maintainLocked(time.Now(), os.Remove); err != nil {
		return pathError("maintain", s.path, err)
	}
	return nil
}

func (s *Sink) maintainLocked(now time.Time, remove func(string) error) error {
	ops := filesystemCompression()
	ops.remove = remove
	return s.maintainArchives(now, ops)
}

// maintainArchives requires activeMu followed by storeMu for the complete pass.
func (s *Sink) maintainArchives(now time.Time, ops compressionOps) error {
	if err := s.validatePublishedActiveLocked("maintain"); err != nil {
		return err
	}
	active := s.activeID
	var err error
	scan, err := s.scanForMaintenance(active)
	if err != nil || scan.root == nil {
		return err
	}
	s.archiveRoot, s.markerID, s.lastSequence = scan.root, scan.marker, scan.last

	root := archiveDir(s.path)
	rootInfo, marker := scan.root, scan.marker
	checkStore := func() error {
		if err := s.validatePublishedActiveLocked("maintain"); err != nil {
			return err
		}
		if _, err := verifyIdentity(root, rootInfo); err != nil {
			return err
		}
		_, err := verifyIdentity(filepath.Join(root, archiveMarker), marker)
		return err
	}
	scan, err = s.prepareArchives(active, scan, checkStore, ops)
	if err != nil {
		return err
	}
	policy := s.retention
	if policy == (RetentionPolicy{}) {
		return nil
	}
	remove := ops.remove
	for _, empty := range scan.empty {
		if err := checkStore(); err != nil {
			return err
		}
		if err := removeVerified(empty.path, empty.info, remove); err != nil {
			return err
		}
	}

	prune := func(archive storedArchive) error {
		if err := checkStore(); err != nil {
			return err
		}
		return pruneArchive(archive, active, remove)
	}
	// The scan orders archives by their fixed-width sequence. Remove all
	// expired entries first, then prune the oldest prefix of the remainder.
	remaining := scan.archives[:0]
	for _, archive := range scan.archives {
		if policy.MaxAge > 0 && now.Sub(archive.stamp) >= policy.MaxAge {
			if err := prune(archive); err != nil {
				return err
			}
		} else {
			remaining = append(remaining, archive)
		}
	}
	for _, archive := range remaining[:retentionCutoff(remaining, policy)] {
		if err := prune(archive); err != nil {
			return err
		}
	}
	return nil
}

func (s *Sink) scanForMaintenance(active fs.FileInfo) (archiveScan, error) {
	scan, err := scanArchivesWithReservations(s.path, active, true, s.reservations)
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

func pruneArchive(archive storedArchive, active fs.FileInfo, remove func(string) error) error {
	dir, file := archive.dir, archive.file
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
