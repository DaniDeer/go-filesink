package filesink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sync"
)

// Sink owns an append handle and admits operations through its lifecycle gate.
// activeMu serializes active-file operations and the complete rotation
// transaction; long maintenance streams run outside both operation locks after
// their archive identities are reserved. Its zero value is closed.
// A Sink must not be copied after first use.
type Sink struct {
	activeMu               sync.Mutex
	storeMu                sync.Mutex
	lifeMu                 sync.Mutex
	lifeCond               *sync.Cond
	lifecycle              lifecycleState
	inFlight               int
	maintaining            bool
	closeDone              chan struct{}
	maintenanceStop        chan struct{}
	maintenanceDone        chan struct{}
	maintenanceDiagnostics MaintenanceDiagnostics
	file                   activeFile
	path                   string
	size                   int64
	activeID               fs.FileInfo
	storeReady             bool
	archiveRoot            fs.FileInfo
	markerID               fs.FileInfo
	lastSequence           uint64
	reservations           map[string]*archiveReservation
	maxBytes               int64
	retention              RetentionPolicy
	gzip                   bool
	failure                error
	closeErr               error
}

type lifecycleState uint8

const (
	lifecycleClosed lifecycleState = iota
	lifecycleOpen
	lifecycleClosing
)

// Open validates the archive store and recovers recognized interrupted
// rotations before acquiring a regular file for append, creating it
// exclusively if absent. It returns a nil sink on error and does not start a
// maintenance worker.
// The parent must exist. The caller must control directory mutation and be the
// file's only writer across all path aliases. On Windows, new files inherit the
// directory's ACL and the path must resolve through a drive-letter volume.
func Open(config Config) (*Sink, error) {
	file, path, size, scan, err := acquireWithArchiveScan(config, openOSFile)
	if err != nil {
		return nil, err
	}
	activeID, err := checkOpenedFile(path, file, nil)
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if err := verifyArchiveIdentitySnapshot(path, scan); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	sink := &Sink{
		file: file, path: path, size: size, activeID: activeID,
		storeReady: true, archiveRoot: scan.root, markerID: scan.marker,
		lastSequence: scan.last, reservations: make(map[string]*archiveReservation),
		maxBytes: config.MaxBytes, retention: config.Retention, gzip: config.Gzip,
	}
	sink.initLifecycle()
	return sink, nil
}

func (s *Sink) initLifecycle() {
	s.lifeMu.Lock()
	s.lifecycle = lifecycleOpen
	s.closeDone = make(chan struct{})
	s.lifeCond = sync.NewCond(&s.lifeMu)
	s.lifeMu.Unlock()
}

// admit accounts an operation before it waits for the serialized filesystem
// operation mutex. A waiting Maintain remains unadmitted until it owns the
// single-maintenance slot.
func (s *Sink) admit(op string, singleMaintain bool) error {
	s.lifeMu.Lock()
	if singleMaintain {
		for s.lifecycle == lifecycleOpen && s.maintaining {
			s.lifeCond.Wait()
		}
	}
	if s.lifecycle != lifecycleOpen {
		s.lifeMu.Unlock()
		return pathError(op, s.path, fs.ErrClosed)
	}
	if singleMaintain {
		s.maintaining = true
	}
	s.inFlight++
	s.lifeMu.Unlock()
	return nil
}

func (s *Sink) release(singleMaintain bool) {
	s.lifeMu.Lock()
	s.inFlight--
	if singleMaintain {
		s.maintaining = false
	}
	if singleMaintain || s.inFlight == 0 {
		s.lifeCond.Broadcast()
	}
	s.lifeMu.Unlock()
}

// Write appends p to one segment and returns the actual number of bytes
// accepted by the file. A failed pre-write rotation accepts zero bytes. If a
// write is partial, the caller can decide whether to retry its suffix.
// Write does not sync the newly accepted bytes or run maintenance.
func (s *Sink) Write(p []byte) (int, error) {
	if err := s.admit("write", false); err != nil {
		return 0, err
	}
	defer s.release(false)

	s.activeMu.Lock()
	defer s.activeMu.Unlock()

	if err := s.operationError("write"); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if s.maxBytes > 0 && s.size > 0 && int64(len(p)) > s.maxBytes-s.size {
		s.storeMu.Lock()
		defer s.storeMu.Unlock()
		if err := s.operationErrorLocked("write"); err != nil {
			return 0, err
		}
		if err := s.rotateLocked(filesystemRotation()); err != nil {
			return 0, err
		}
	}
	n, err := s.file.Write(p)
	s.size += int64(n)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return n, pathError("write", s.path, err)
	}
	return n, nil
}

// Sync asks the operating system to synchronize the active file and reports
// the result. It does not synchronize archive directory metadata.
func (s *Sink) Sync() error {
	if err := s.admit("sync", false); err != nil {
		return err
	}
	defer s.release(false)

	return s.syncAdmitted()
}

func (s *Sink) syncAdmitted() error {
	s.activeMu.Lock()
	defer s.activeMu.Unlock()

	if err := s.operationError("sync"); err != nil {
		return err
	}
	if err := s.file.Sync(); err != nil {
		return pathError("sync", s.path, err)
	}
	return nil
}

// Close stops and joins any managed maintenance worker, waits for admitted
// operations, releases the active file once, and returns the same result on
// subsequent calls. It does not sync or run maintenance. After Close,
// operations other than Close return an error matching fs.ErrClosed.
func (s *Sink) Close() error {
	s.lifeMu.Lock()
	switch s.lifecycle {
	case lifecycleClosed:
		err := s.closeErr
		s.lifeMu.Unlock()
		return err
	case lifecycleClosing:
		done := s.closeDone
		s.lifeMu.Unlock()
		<-done
		s.lifeMu.Lock()
		err := s.closeErr
		s.lifeMu.Unlock()
		return err
	case lifecycleOpen:
		s.lifecycle = lifecycleClosing
		s.lifeCond.Broadcast()
	}
	stop, done := s.maintenanceStop, s.maintenanceDone
	s.lifeMu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
	s.lifeMu.Lock()
	for s.inFlight != 0 {
		s.lifeCond.Wait()
	}
	s.lifeMu.Unlock()

	s.activeMu.Lock()
	var cleanupErr error
	if s.file != nil {
		if err := s.file.Close(); err != nil {
			cleanupErr = pathError("close", s.path, err)
		}
		s.file = nil
	}
	s.activeMu.Unlock()

	s.lifeMu.Lock()
	s.closeErr = cleanupErr
	s.lifecycle = lifecycleClosed
	close(s.closeDone)
	err := cleanupErr
	s.lifeMu.Unlock()
	return err
}

func (s *Sink) operationError(op string) error {
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	return s.operationErrorLocked(op)
}

// operationErrorLocked requires activeMu and storeMu. Active-file operations
// acquire activeMu before storeMu; maintenance uses storeMu alone for archive
// ownership phases and releases it during long streams.
func (s *Sink) operationErrorLocked(op string) error {
	if err := s.activeHealthErrorLocked(op); err != nil {
		return err
	}
	if s.file == nil {
		return pathError(op, s.path, fs.ErrClosed)
	}
	return nil
}

func (s *Sink) activeHealthErrorLocked(op string) error {
	if s.failure != nil {
		return pathError(op, s.path, s.failure)
	}
	return nil
}

// validatePublishedActiveLocked requires storeMu and validates the current
// path against the identity published by Open or rotation. It deliberately
// does not consult the active handle, so store-only checks do not depend on it.
func (s *Sink) validatePublishedActiveLocked(op string) error {
	if err := s.activeHealthErrorLocked(op); err != nil {
		return err
	}
	if s.activeID == nil {
		return s.failActiveLocked(op, invalidArchive(s.path, "published active identity is missing"))
	}
	if _, err := verifyIdentity(s.path, s.activeID); err != nil {
		return s.failActiveLocked(op, err)
	}
	return nil
}

func (s *Sink) failActiveLocked(op string, cause error) error {
	if s.failure == nil {
		s.failure = fmt.Errorf("%w: %w", ErrFailed, cause)
	}
	return pathError(op, s.path, s.failure)
}
