package filesink

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Maintain applies the configured retention policy synchronously. It preserves
// the active file and stops at the first error. Completed removals are kept.
func (s *Sink) Maintain() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.operationError("maintain"); err != nil {
		return err
	}
	if err := s.maintainLocked(time.Now(), os.Remove); err != nil {
		return pathError("maintain", s.path, err)
	}
	return nil
}

func (s *Sink) maintainLocked(now time.Time, remove func(string) error) error {
	policy := s.retention
	if policy == (RetentionPolicy{}) {
		return nil
	}
	active, err := checkOpenedFile(s.path, s.file, nil)
	if err != nil {
		return err
	}
	scan, err := scanArchives(s.path, active, true)
	if err != nil {
		return err
	}
	if scan.root == nil {
		return nil
	}
	if scan.alias.info != nil {
		return invalidArchive(scan.alias.path, "unfinished rotation requires reopening")
	}
	if scan.unfinished != "" {
		return invalidArchive(scan.unfinished, "unfinished compression requires reconciliation")
	}

	root := archiveDir(s.path)
	checkStore := func() error {
		if _, err := verifyIdentity(s.path, active); err != nil {
			return err
		}
		if _, err := verifyIdentity(root, scan.root); err != nil {
			return err
		}
		_, err := verifyIdentity(filepath.Join(root, archiveMarker), scan.marker)
		return err
	}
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
