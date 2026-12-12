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

	s.activeMu.Lock()
	defer s.activeMu.Unlock()
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if err := s.operationErrorLocked("rotate"); err != nil {
		return err
	}
	return s.rotateLocked(filesystemRotation())
}

// rotateLocked requires activeMu followed by storeMu and publishes activeID
// before either lock is released.
func (s *Sink) rotateLocked(ops rotationOps) error {
	if s.size == 0 {
		return nil
	}
	before, err := checkOpenedFile(s.path, s.file, nil)
	if err != nil {
		return s.failRotation(errors.Join(err, s.file.Close()))
	}
	if s.activeID == nil || !os.SameFile(s.activeID, before) {
		return s.failRotation(invalidArchive(s.path, "published active identity changed"))
	}
	reservation, err := s.reserveArchiveLocked(before, ops)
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
		s.file, s.size, s.activeID = file, size, before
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
	identity, err := checkOpenedFile(s.path, file, nil)
	if err != nil {
		return s.failRotation(errors.Join(err, file.Close()))
	}
	s.file, s.size, s.activeID = file, size, identity
	return nil
}

func (s *Sink) failRotation(cause error) error {
	s.file = nil
	if s.failure == nil {
		s.failure = fmt.Errorf("%w: %w", ErrFailed, cause)
	}
	return s.failure
}

// reserveArchiveLocked runs with activeMu then storeMu held. The initial scan
// proves that the cached namespace identities have not been replaced. The
// second scan publishes identities for a root created by this rotation.
func (s *Sink) reserveArchiveLocked(original fs.FileInfo, ops rotationOps) (archiveEntry, error) {
	scan, err := scanArchivesWithReservations(s.path, original, false, s.reservations)
	if err != nil {
		return archiveEntry{}, err
	}
	if err := s.validateStoreSnapshotLocked(scan, false); err != nil {
		return archiveEntry{}, err
	}
	s.lastSequence = scan.last
	entry, err := reserveArchiveValidated(s.path, original, ops, s.lastSequence, func(scan archiveScan, initialized bool) error {
		if initialized && s.archiveRoot == nil && scan.root != nil {
			if err := s.validateStoreSnapshotLocked(scan, true); err != nil {
				return err
			}
			s.archiveRoot, s.markerID = scan.root, scan.marker
			return nil
		}
		return s.validateStoreSnapshotLocked(scan, false)
	})
	if err != nil {
		return archiveEntry{}, err
	}
	scan, err = scanArchivesWithReservations(s.path, original, false, s.reservations)
	if err != nil {
		return archiveEntry{}, err
	}
	if err := s.validateStoreSnapshotLocked(scan, true); err != nil {
		return archiveEntry{}, err
	}
	s.archiveRoot, s.markerID = scan.root, scan.marker
	if sequence, _, ok := segmentIdentity(filepath.Base(entry.path)); ok {
		s.lastSequence = max(s.lastSequence, sequence)
	}
	return entry, nil
}

func (s *Sink) validateStoreSnapshotLocked(scan archiveScan, allowInitialization bool) error {
	if !s.storeReady {
		return invalidArchive(archiveDir(s.path), "archive identity state is not initialized")
	}
	root, marker := s.archiveRoot, s.markerID
	if root == nil {
		if scan.root != nil && !allowInitialization {
			return invalidArchive(archiveDir(s.path), "archive root appeared after Open")
		}
	} else if scan.root == nil || !os.SameFile(root, scan.root) {
		return invalidArchive(archiveDir(s.path), "archive root identity changed")
	}
	if marker == nil {
		if scan.marker != nil && !allowInitialization {
			return invalidArchive(filepath.Join(archiveDir(s.path), archiveMarker), "ownership marker appeared after Open")
		}
	} else if scan.marker == nil || !os.SameFile(marker, scan.marker) {
		return invalidArchive(filepath.Join(archiveDir(s.path), archiveMarker), "ownership marker identity changed")
	}
	return nil
}

func reserveArchive(active string, original fs.FileInfo, ops rotationOps) (archiveEntry, error) {
	return reserveArchiveValidated(active, original, ops, 0, nil)
}

func reserveArchiveValidated(active string, original fs.FileInfo, ops rotationOps, sequenceBase uint64, validate func(archiveScan, bool) error) (archiveEntry, error) {
	root := archiveDir(active)
	timestamp := time.Now().UTC().Format(segmentTime)
	var sequence uint64
	createdRoot := false
	for range segmentRetries {
		scan, err := scanArchives(active, original, false)
		if err != nil {
			return archiveEntry{}, err
		}
		if validate != nil {
			if err := validate(scan, false); err != nil {
				return archiveEntry{}, err
			}
		}
		if scan.root == nil {
			if err := createArchiveRoot(root, active, ops.mkdir); err != nil {
				return archiveEntry{}, err
			}
			createdRoot = true
			scan, err = scanArchives(active, original, false)
			if err != nil {
				return archiveEntry{}, err
			}
			if validate != nil {
				if err := validate(scan, createdRoot); err != nil {
					return archiveEntry{}, err
				}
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
		sequence = max(sequence, scan.last, sequenceBase)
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
