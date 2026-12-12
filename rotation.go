package filesink

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"
)

// ErrFailed identifies a terminal loss of a provably writable active file.
var ErrFailed = errors.New("filesink: active file unavailable")

type rotationOps struct {
	mkdir  func(string, fs.FileMode) error
	link   func(string, string) error
	remove func(string) error
	open   func(string, int, fs.FileMode) (activeFile, error)
}

func filesystemRotation() rotationOps {
	return rotationOps{os.Mkdir, os.Link, os.Remove, openOSFile}
}

// Rotate publishes a nonempty active file as a raw archive and creates an
// empty active file. On success the archived bytes are no longer writable
// through the sink. An empty active file is left in place.
func (s *Sink) Rotate() error {
	if err := s.admit("rotate", false); err != nil {
		return err
	}
	defer s.release(false)

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.operationError("rotate"); err != nil {
		return err
	}
	return s.rotateLocked(filesystemRotation())
}

func (s *Sink) rotateLocked(ops rotationOps) error {
	if s.size == 0 {
		return nil
	}
	before, err := checkOpenedFile(s.path, s.file, nil)
	if err != nil {
		return s.failRotation(errors.Join(err, s.file.Close()))
	}
	reservation, err := reserveArchive(s.path, before, ops)
	if err != nil {
		return err
	}
	cleanup := func() error { return removeVerified(reservation.path, reservation.info, ops.remove) }

	if err := s.file.Sync(); err != nil {
		return errors.Join(pathError("sync", s.path, err), cleanup())
	}
	if err := s.file.Close(); err != nil {
		return s.failRotation(errors.Join(pathError("close", s.path, err), cleanup()))
	}
	s.file = nil

	raw := filepath.Join(reservation.path, rawArchive)
	if _, err := verifyIdentity(s.path, before); err != nil {
		return s.failRotation(errors.Join(err, cleanup()))
	}
	if err := ops.link(s.path, raw); err != nil {
		// A conflict or uncertain publication leaves all paths for recovery.
		if _, statErr := os.Lstat(raw); !errors.Is(statErr, fs.ErrNotExist) {
			return s.failRotation(err)
		}
		file, size, reopenErr := openActive(s.path, before, ops.open)
		if reopenErr != nil {
			return s.failRotation(errors.Join(err, reopenErr, cleanup()))
		}
		s.file, s.size = file, size
		return errors.Join(err, cleanup())
	}

	if _, err := verifyIdentity(raw, before); err != nil {
		return s.failRotation(err)
	}
	if err := removeVerified(s.path, before, ops.remove); err != nil {
		return s.failRotation(err)
	}
	file, size, err := openActive(s.path, nil, ops.open)
	if err != nil {
		return s.failRotation(err)
	}
	s.file, s.size = file, size
	return nil
}

func (s *Sink) failRotation(cause error) error {
	s.file = nil
	s.failure = fmt.Errorf("%w: %w", ErrFailed, cause)
	return s.failure
}

func reserveArchive(active string, original fs.FileInfo, ops rotationOps) (archiveEntry, error) {
	root := archiveDir(active)
	timestamp := time.Now().UTC().Format(segmentTime)
	var sequence uint64
	for range segmentRetries {
		scan, err := scanArchives(active, original, false)
		if err != nil {
			return archiveEntry{}, err
		}
		if scan.root == nil {
			if err := createArchiveRoot(root, active, ops.mkdir); err != nil {
				return archiveEntry{}, err
			}
			scan, err = scanArchives(active, original, false)
			if err != nil {
				return archiveEntry{}, err
			}
			if scan.root == nil {
				return archiveEntry{}, invalidArchive(root, "store disappeared during initialization")
			}
		}
		if _, err := verifyIdentity(root, scan.root); err != nil {
			return archiveEntry{}, err
		}
		if scan.alias.info != nil {
			return archiveEntry{}, invalidArchive(root, "unfinished rotation requires reopening")
		}
		if scan.count >= archiveLimit {
			return archiveEntry{}, invalidArchive(root, "no room for another segment")
		}
		sequence = max(sequence, scan.last)
		if sequence == math.MaxUint64 {
			return archiveEntry{}, invalidArchive(root, "segment sequence exhausted")
		}
		sequence++
		path := filepath.Join(root, fmt.Sprintf("%020d-%s", sequence, timestamp))
		if err := ops.mkdir(path, 0o700); err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return archiveEntry{}, err
		}
		info, err := entryIdentity(path, fs.ModeDir)
		return archiveEntry{path, info}, err
	}
	return archiveEntry{}, invalidArchive(root, "segment allocation attempts exhausted")
}

func createArchiveRoot(root, active string, mkdir func(string, fs.FileMode) error) error {
	if err := mkdir(root, 0o700); err != nil {
		return err
	}
	// A missing or malformed marker requires inspection on the next Open.
	// Keep the directory after a failed initialization.
	path := filepath.Join(root, archiveMarker)
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(markerContents(active))
	return errors.Join(writeErr, file.Close())
}
