package filesink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
	"time"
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
	deliveryDiagnostics    DeliveryDiagnostics
	deliveryStop           chan struct{}
	deliveryDone           chan struct{}
	deliveryControl        chan deliveryTimerState
	deliveryDeadline       time.Time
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
	writeMode              WriteMode
	bufferPolicy           BufferPolicy
	buffer                 []byte
	bufferEnds             []int
	pendingPartial         bool
	deliveryFailed         bool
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
		writeMode:    config.WriteMode,
		bufferPolicy: config.Buffer,
	}
	sink.initLifecycle()
	if config.Buffer.MaxBytes > 0 {
		sink.startDeliveryTimer(config.Buffer.MaxDelay)
	}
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

// Write appends p as one write unit. In direct mode it returns the byte prefix
// accepted by the file API. Record mode attempts verified rollback after a
// partial write; a successful rollback returns zero, while an unprovable
// rollback terminally fails the sink and returns the prefix initially accepted
// by the file API with an error matching ErrFailed. When buffering is enabled,
// a successful buffered Write means p was copied into sink-owned memory, not
// delivered to the file. Units larger than the configured buffer bypass it and
// return the file API count. Write never syncs data or runs maintenance.
func (s *Sink) Write(p []byte) (int, error) {
	if err := s.admit("write", false); err != nil {
		return 0, err
	}
	defer s.release(false)

	s.activeMu.Lock()
	defer s.activeMu.Unlock()

	if len(p) == 0 {
		if err := s.operationError("write"); err != nil {
			return 0, err
		}
		return 0, nil
	}
	if s.bufferPolicy.MaxBytes > 0 {
		if err := s.operationError("write"); err != nil {
			return 0, err
		}
		return s.writeBufferedLocked(p)
	}
	if s.writeMode == WriteModeStream {
		// Serialize the health check and append against store-only maintenance
		// transitions. Maintenance still releases storeMu during archive streams.
		s.storeMu.Lock()
		defer s.storeMu.Unlock()
		if err := s.operationErrorLocked("write"); err != nil {
			return 0, err
		}
		if s.maxBytes > 0 && s.size > 0 && int64(len(p)) > s.maxBytes-s.size {
			if err := s.rotateLocked(filesystemRotation()); err != nil {
				return 0, err
			}
		}
		return s.writeStreamLocked(p)
	}
	if err := s.operationError("write"); err != nil {
		return 0, err
	}
	// Record writes recheck health and identity under storeMu in
	// writeRecordLocked. Rotation therefore remains a separate protected phase.
	if s.maxBytes > 0 && s.size > 0 && int64(len(p)) > s.maxBytes-s.size {
		s.storeMu.Lock()
		if err := s.operationErrorLocked("write"); err != nil {
			s.storeMu.Unlock()
			return 0, err
		}
		err := s.rotateLocked(filesystemRotation())
		s.storeMu.Unlock()
		if err != nil {
			return 0, err
		}
	}
	return s.writeRecordLocked(p)
}

func (s *Sink) writeDirectLocked(p []byte) (int, error) {
	if s.writeMode == WriteModeStream {
		s.storeMu.Lock()
		defer s.storeMu.Unlock()
		if err := s.operationErrorLocked("write"); err != nil {
			return 0, err
		}
		if s.maxBytes > 0 && s.size > 0 && int64(len(p)) > s.maxBytes-s.size {
			if err := s.rotateLocked(filesystemRotation()); err != nil {
				return 0, err
			}
		}
		return s.writeStreamLocked(p)
	}
	if s.maxBytes > 0 && s.size > 0 && int64(len(p)) > s.maxBytes-s.size {
		s.storeMu.Lock()
		if err := s.operationErrorLocked("write"); err != nil {
			s.storeMu.Unlock()
			return 0, err
		}
		err := s.rotateLocked(filesystemRotation())
		s.storeMu.Unlock()
		if err != nil {
			return 0, err
		}
	}
	return s.writeRecordLocked(p)
}

func (s *Sink) writeStreamLocked(p []byte) (int, error) {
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

// writeRecordLocked preserves the legacy successful path but attempts to
// restore the exact pre-write size after a partial append. It requires
// activeMu; identity checks and truncation use activeMu followed by storeMu.
func (s *Sink) writeRecordLocked(p []byte) (int, error) {
	// Keep store health and published identity stable across the write and any
	// rollback. This follows the permitted activeMu -> storeMu order and keeps
	// concurrent maintenance from publishing terminal failure between the
	// verification and destructive truncation.
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	before, err := s.verifyRollbackStateStoreLocked(s.size)
	if err != nil {
		return 0, err
	}
	n, writeErr := s.file.Write(p)
	if n < 0 || n > len(p) {
		return 0, s.failActiveLocked("write", fmt.Errorf("invalid file write count %d for %d bytes", n, len(p)))
	}
	s.size += int64(n)
	if writeErr == nil && n < len(p) {
		writeErr = io.ErrShortWrite
	}
	if n == len(p) {
		if writeErr != nil {
			return n, pathError("write", s.path, writeErr)
		}
		return n, nil
	}
	if writeErr == nil {
		writeErr = io.ErrShortWrite
	}
	if n == 0 {
		if _, verifyErr := s.verifyRollbackStateStoreLocked(before.Size()); verifyErr != nil {
			return 0, errors.Join(pathError("write", s.path, writeErr), verifyErr)
		}
		s.size = before.Size()
		return 0, pathError("write", s.path, writeErr)
	}
	restored, rollbackErr := s.rollbackPartialRecordLocked(before, int64(n), writeErr)
	if restored {
		return 0, pathError("write", s.path, rollbackErr)
	}
	return n, rollbackErr
}

// verifyRollbackStateStoreLocked proves that the open handle, published path,
// terminal health, and expected size are current while activeMu and storeMu
// are held in that order.
func (s *Sink) verifyRollbackStateStoreLocked(expectedSize int64) (fs.FileInfo, error) {
	if err := s.operationErrorLocked("write"); err != nil {
		return nil, err
	}
	info, err := s.file.Stat()
	if err != nil {
		return nil, s.failActiveLocked("write", pathError("stat", s.path, err))
	}
	pathInfo, err := os.Lstat(s.path)
	if err != nil {
		return nil, s.failActiveLocked("write", err)
	}
	if !info.Mode().IsRegular() || !pathInfo.Mode().IsRegular() || s.activeID == nil ||
		!os.SameFile(info, s.activeID) || !os.SameFile(info, pathInfo) || info.Size() != expectedSize {
		return nil, s.failActiveLocked("write", invalidArchive(s.path, "active identity or size cannot be proven for record rollback"))
	}
	return info, nil
}

type activeFileTruncater interface {
	Truncate(size int64) error
}

// rollbackPartialRecordLocked requires activeMu and storeMu. The caller has
// already verified the published active file before the write.
func (s *Sink) rollbackPartialRecordLocked(before fs.FileInfo, accepted int64, writeErr error) (bool, error) {
	return s.rollbackToSizeLocked(before, before.Size()+accepted, before.Size(), writeErr)
}

// rollbackToSizeLocked verifies the current file size and identity before
// truncation and verifies the requested target afterward. It requires both
// operation locks in activeMu -> storeMu order.
func (s *Sink) rollbackToSizeLocked(before fs.FileInfo, expectedAfter, target int64, writeErr error) (bool, error) {
	if _, err := s.verifyRollbackStateStoreLocked(expectedAfter); err != nil {
		return false, errors.Join(pathError("write", s.path, writeErr), err)
	}
	truncater, ok := s.file.(activeFileTruncater)
	if !ok {
		return false, s.failActiveLocked("write", errors.Join(writeErr, errors.New("active file does not support verified truncation")))
	}
	truncateErr := truncater.Truncate(target)
	info, verifyErr := s.verifyRollbackStateStoreLocked(target)
	if verifyErr != nil {
		return false, errors.Join(pathError("write", s.path, writeErr), truncateErr, verifyErr)
	}
	if info.Size() != target {
		return false, s.failActiveLocked("write", errors.Join(writeErr, truncateErr, invalidArchive(s.path, "record rollback size verification failed")))
	}
	s.size = target
	return true, errors.Join(writeErr, truncateErr)
}

func (s *Sink) failRecordWriteLocked(cause error) error {
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	return s.failActiveLocked("write", cause)
}

// Sync first delivers pending buffered units, if any, then asks the operating
// system to synchronize the active file. It does not synchronize archive
// directory metadata.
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
		s.recordBlockedDelivery(err)
		return err
	}
	if err := s.flushBufferLocked(); err != nil {
		s.recordDeliveryFailure(err)
		return err
	}
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if err := s.operationErrorLocked("sync"); err != nil {
		return err
	}
	if err := s.file.Sync(); err != nil {
		return pathError("sync", s.path, err)
	}
	return nil
}

// Close stops and joins enabled workers, waits for admitted operations, and
// releases the active file once. In buffered mode it attempts a final delivery
// before closing and joins delivery and cleanup errors in its cached result;
// pending bytes that still cannot be delivered are discarded. In direct mode
// the result remains the active-handle cleanup result. Close does not sync or
// run maintenance or separately call Sync. Final delivery that triggers
// automatic rotation synchronizes the outgoing segment as part of that
// rotation. After Close, operations other than Close return an error matching
// fs.ErrClosed.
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
	deliveryStop, deliveryDone := s.deliveryStop, s.deliveryDone
	s.lifeMu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
	if deliveryStop != nil {
		close(deliveryStop)
		<-deliveryDone
	}
	s.lifeMu.Lock()
	for s.inFlight != 0 {
		s.lifeCond.Wait()
	}
	s.lifeMu.Unlock()

	s.activeMu.Lock()
	var cleanupErr error
	if s.bufferPolicy.MaxBytes > 0 {
		if len(s.buffer) != 0 {
			if err := s.flushBufferLocked(); err != nil {
				s.recordDeliveryFailure(err)
				cleanupErr = errors.Join(cleanupErr, err)
			}
		}
		// Close ends the delivery owner's lifetime. Undelivered bytes cannot be
		// retried after this point; the cached error is the caller's evidence.
		s.buffer = nil
		s.bufferEnds = nil
		s.pendingPartial = false
		s.deliveryDeadline = time.Time{}
	}
	if s.file != nil {
		if err := s.file.Close(); err != nil {
			cleanupErr = errors.Join(cleanupErr, pathError("close", s.path, err))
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
		s.signalDeliveryTerminal()
	}
	return pathError(op, s.path, s.failure)
}
