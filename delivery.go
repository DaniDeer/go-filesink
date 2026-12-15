package filesink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"time"
)

// DeliveryDiagnostics is a bounded snapshot of failed attempts to deliver
// bytes previously accepted into the sink's optional buffer. Count saturates
// at MaxUint64. First and Last retain wrapped error values; successful flushes
// do not clear them. The number of retained references is bounded, but
// arbitrary errors have no byte-level memory bound.
type DeliveryDiagnostics struct {
	// Count is the saturating number of failed buffered delivery attempts.
	Count uint64
	// First is the first retained delivery error, if any.
	First error
	// Last is the most recently retained delivery error, if any.
	Last error
}

type deliveryTimerState struct {
	pending  bool
	deadline time.Time
}

func (s *Sink) startDeliveryTimer(delay time.Duration) {
	if delay <= 0 {
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	control := make(chan deliveryTimerState, 1)
	s.lifeMu.Lock()
	s.deliveryStop, s.deliveryDone, s.deliveryControl = stop, done, control
	s.lifeMu.Unlock()
	go runDeliveryTimer(delay, newRealMaintenanceTimer, stop, done, control, s.runTimedDelivery)
}

func runDeliveryTimer(
	delay time.Duration,
	timers maintenanceTimerFactory,
	stop <-chan struct{},
	done chan<- struct{},
	control <-chan deliveryTimerState,
	run func() (pending, admitted, terminal bool, deadline time.Time),
) {
	defer close(done)
	timer := timers(delay)
	defer timer.stop()
	timer.stop()
	active := false
	for {
		select {
		case <-stop:
			return
		case state := <-control:
			if state.pending {
				deadline := state.deadline
				if deadline.IsZero() {
					deadline = time.Now().Add(delay)
				}
				resetDeliveryTimer(timer, deadline)
				active = true
			} else if active {
				stopMaintenanceTimer(timer)
				active = false
			}
		case <-timer.channel():
			active = false
			pending, admitted, terminal, deadline := run()
			if !admitted || terminal {
				return
			}
			if pending {
				if deadline.IsZero() {
					deadline = time.Now().Add(delay)
				}
				resetDeliveryTimer(timer, deadline)
				active = true
			}
		}
	}
}

func resetDeliveryTimer(timer maintenanceTimer, deadline time.Time) {
	delay := time.Until(deadline)
	if delay < 0 {
		delay = 0
	}
	timer.reset(delay)
}

func stopMaintenanceTimer(timer maintenanceTimer) {
	timer.stop()
	select {
	case <-timer.channel():
	default:
	}
}

// signalDeliveryState requires activeMu. The deadline is authoritative state
// owned by the active domain; this bounded channel only wakes the timer worker.
func (s *Sink) signalDeliveryState(pending bool) {
	if s.deliveryControl == nil {
		return
	}
	state := deliveryTimerState{pending: pending}
	if pending {
		state.deadline = s.deliveryDeadline
	}
	select {
	case s.deliveryControl <- state:
	default:
		select {
		case <-s.deliveryControl:
		default:
		}
		select {
		case s.deliveryControl <- state:
		default:
		}
	}
}

// stopDeliveryWorker is a persistent one-way signal separate from the
// replaceable, coalesced pending-state notifications. Terminal failure and
// Close may both request it; sync.Once gives the worker one shared stop path.
func (s *Sink) stopDeliveryWorker() {
	if s.deliveryStop == nil {
		return
	}
	s.deliveryStopOnce.Do(func() { close(s.deliveryStop) })
}

// runTimedDelivery admits a timer-triggered flush through the ordinary
// lifecycle gate. Admission rejection during Close is not a delivery failure.
func (s *Sink) runTimedDelivery() (pending, admitted, terminal bool, deadline time.Time) {
	if err := s.admit("flush", false); err != nil {
		return false, false, false, time.Time{}
	}
	s.activeMu.Lock()
	if len(s.buffer) == 0 {
		s.activeMu.Unlock()
		s.release(false)
		return false, true, false, time.Time{}
	}
	if !s.deliveryDeadline.IsZero() && time.Now().Before(s.deliveryDeadline) {
		deadline = s.deliveryDeadline
		s.activeMu.Unlock()
		s.release(false)
		return true, true, false, deadline
	}
	err := s.flushBufferLocked()
	pending = len(s.buffer) != 0
	if err != nil {
		s.recordDeliveryFailure(err)
		terminal = errors.Is(err, ErrFailed)
	}
	deadline = s.deliveryDeadline
	s.activeMu.Unlock()
	s.release(false)
	return pending, true, terminal, deadline
}

// Write has already admitted the operation and owns activeMu.
func (s *Sink) writeBufferedLocked(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.buffer) == 0 {
		s.deliveryFailed = false
	}
	capacity := s.bufferPolicy.MaxBytes
	if s.deliveryFailed && len(s.buffer) != 0 {
		if err := s.flushBufferLocked(); err != nil {
			s.recordDeliveryFailure(err)
			return 0, err
		}
	}
	if len(p) > capacity || len(p) > capacity-len(s.buffer) {
		if len(s.buffer) != 0 {
			if err := s.flushBufferLocked(); err != nil {
				s.recordDeliveryFailure(err)
				return 0, err
			}
		}
		if len(p) > capacity {
			// Oversized units bypass the bounded buffer. Their count is therefore
			// the file API's accepted prefix, not a memory acknowledgment.
			return s.writeDirectLocked(p)
		}
	}
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if err := s.operationErrorLocked("write"); err != nil {
		return 0, err
	}
	wasEmpty := len(s.buffer) == 0
	if wasEmpty && s.bufferPolicy.MaxDelay > 0 {
		s.deliveryDeadline = time.Now().Add(s.bufferPolicy.MaxDelay)
	}
	s.appendBufferedUnit(p)
	if wasEmpty {
		s.signalDeliveryState(true)
	}
	return len(p), nil
}

func (s *Sink) appendBufferedUnit(p []byte) {
	needed := len(s.buffer) + len(p)
	if cap(s.buffer) < needed {
		newCapacity := cap(s.buffer) * 2
		if newCapacity < needed {
			newCapacity = needed
		}
		if newCapacity > s.bufferPolicy.MaxBytes {
			newCapacity = s.bufferPolicy.MaxBytes
		}
		next := make([]byte, len(s.buffer), newCapacity)
		copy(next, s.buffer)
		s.buffer = next
	}
	s.buffer = append(s.buffer, p...)
	if cap(s.bufferEnds) < len(s.bufferEnds)+1 {
		newCapacity := cap(s.bufferEnds) * 2
		if newCapacity < len(s.bufferEnds)+1 {
			newCapacity = len(s.bufferEnds) + 1
		}
		if newCapacity > s.bufferPolicy.MaxBytes {
			newCapacity = s.bufferPolicy.MaxBytes
		}
		next := make([]int, len(s.bufferEnds), newCapacity)
		copy(next, s.bufferEnds)
		s.bufferEnds = next
	}
	s.bufferEnds = append(s.bufferEnds, len(s.buffer))
}

// Flush synchronously delivers pending buffered units to the active file. It
// does not separately call Sync on the active file, though delivery that
// triggers automatic rotation synchronizes the outgoing segment as part of
// that rotation. It is a no-op in direct mode.
func (s *Sink) Flush() error {
	if err := s.admit("flush", false); err != nil {
		return err
	}
	defer s.release(false)
	s.activeMu.Lock()
	defer s.activeMu.Unlock()
	if err := s.operationError("flush"); err != nil {
		s.recordBlockedDelivery(err)
		return err
	}
	if err := s.flushBufferLocked(); err != nil {
		s.recordDeliveryFailure(err)
		return err
	}
	return nil
}

// recordBlockedDelivery requires activeMu. A request to flush accepted pending
// units is observable even when terminal health prevents file access; a new
// Write rejected before admission to the buffer is not a delivery attempt.
func (s *Sink) recordBlockedDelivery(err error) {
	if len(s.buffer) != 0 && errors.Is(err, ErrFailed) {
		s.recordDeliveryFailure(err)
	}
}

// flushBufferLocked requires activeMu. It groups complete Write units only
// while they fit the current segment and never rotates in the middle of a
// unit. A stream-mode partial unit remains at the front of the buffer and is
// completed in the same segment before later units are delivered.
func (s *Sink) flushBufferLocked() error {
	if len(s.buffer) == 0 {
		s.deliveryFailed = false
		s.pendingPartial = false
		s.deliveryDeadline = time.Time{}
		s.signalDeliveryState(false)
		return nil
	}
	for len(s.buffer) != 0 {
		if err := s.operationError("flush"); err != nil {
			s.deliveryFailed = true
			return err
		}
		end, rotate, err := s.nextDeliveryBatchLocked()
		if err != nil {
			s.deliveryFailed = true
			return err
		}
		if rotate {
			s.storeMu.Lock()
			if err := s.operationErrorLocked("flush"); err != nil {
				s.storeMu.Unlock()
				s.deliveryFailed = true
				return err
			}
			err := s.rotateLocked(filesystemRotation())
			s.storeMu.Unlock()
			if err != nil {
				s.deliveryFailed = true
				return err
			}
			continue
		}
		if end <= 0 || end > len(s.buffer) {
			s.deliveryFailed = true
			return s.failRecordWriteLocked(fmt.Errorf("invalid buffered delivery boundary %d", end))
		}
		if err := s.writeBufferedBatchLocked(end); err != nil {
			s.deliveryFailed = true
			return err
		}
	}
	s.deliveryFailed = false
	s.pendingPartial = false
	s.signalDeliveryState(false)
	return nil
}

func (s *Sink) nextDeliveryBatchLocked() (end int, rotate bool, err error) {
	if len(s.bufferEnds) == 0 {
		return 0, false, s.failRecordWriteLocked(errors.New("missing buffered write-unit boundary"))
	}
	firstEnd := s.bufferEnds[0]
	if s.pendingPartial {
		return firstEnd, false, nil
	}
	segmentSize := s.size
	previous := 0
	for _, boundary := range s.bufferEnds {
		unitSize := boundary - previous
		if unitSize <= 0 {
			return 0, false, s.failRecordWriteLocked(fmt.Errorf("invalid buffered write-unit boundary"))
		}
		if s.maxBytes > 0 && segmentSize > 0 && int64(unitSize) > s.maxBytes-segmentSize {
			if end == 0 {
				return 0, true, nil
			}
			break
		}
		end = boundary
		segmentSize += int64(unitSize)
		previous = boundary
		if s.maxBytes > 0 && segmentSize >= s.maxBytes {
			break
		}
		if s.maxBytes > 0 && int64(unitSize) > s.maxBytes {
			break
		}
	}
	return end, false, nil
}

func (s *Sink) writeBufferedBatchLocked(end int) error {
	preSize := s.size
	var before fs.FileInfo
	var err error
	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if err := s.operationErrorLocked("flush"); err != nil {
		return err
	}
	if s.writeMode == WriteModeRecord {
		before, err = s.verifyRollbackStateStoreLocked(preSize)
		if err != nil {
			return err
		}
	}
	n, writeErr := s.file.Write(s.buffer[:end])
	if n < 0 || n > end {
		cause := fmt.Errorf("invalid file write count %d for %d buffered bytes", n, end)
		return s.failActiveLocked("flush", cause)
	}
	s.size += int64(n)
	if writeErr == nil && n < end {
		writeErr = io.ErrShortWrite
	}
	if n == end {
		s.consumeBufferedPrefix(end, false)
		if writeErr != nil {
			return pathError("flush", s.path, writeErr)
		}
		return nil
	}
	if writeErr == nil {
		writeErr = io.ErrShortWrite
	}
	if s.writeMode == WriteModeRecord {
		complete := s.completeBoundaryAtOrBefore(n)
		if n == 0 {
			if _, verifyErr := s.verifyRollbackStateStoreLocked(preSize); verifyErr != nil {
				return errors.Join(pathError("flush", s.path, writeErr), verifyErr)
			}
			s.size = preSize
		} else if n > complete {
			restored, rollbackErr := s.rollbackToSizeLocked(before, preSize+int64(n), preSize+int64(complete), writeErr)
			if !restored {
				s.consumeBufferedPrefix(complete, false)
				return rollbackErr
			}
			writeErr = rollbackErr
		}
		s.consumeBufferedPrefix(complete, false)
		return pathError("flush", s.path, writeErr)
	}
	partial := s.pendingPartial
	if n > 0 {
		partial = !s.isBoundary(n)
	}
	s.consumeBufferedPrefix(n, partial)
	return pathError("flush", s.path, writeErr)
}

func (s *Sink) completeBoundaryAtOrBefore(n int) int {
	complete := 0
	for _, boundary := range s.bufferEnds {
		if boundary > n {
			break
		}
		complete = boundary
	}
	return complete
}

func (s *Sink) isBoundary(n int) bool {
	for _, boundary := range s.bufferEnds {
		if boundary == n {
			return true
		}
		if boundary > n {
			return false
		}
	}
	return false
}

func (s *Sink) consumeBufferedPrefix(n int, partial bool) {
	if n > 0 {
		copy(s.buffer, s.buffer[n:])
		s.buffer = s.buffer[:len(s.buffer)-n]
		removed := 0
		for removed < len(s.bufferEnds) && s.bufferEnds[removed] <= n {
			removed++
		}
		copy(s.bufferEnds, s.bufferEnds[removed:])
		s.bufferEnds = s.bufferEnds[:len(s.bufferEnds)-removed]
		for i := range s.bufferEnds {
			s.bufferEnds[i] -= n
		}
	}
	s.pendingPartial = partial
	if len(s.buffer) == 0 {
		s.bufferEnds = s.bufferEnds[:0]
		s.pendingPartial = false
		s.deliveryDeadline = time.Time{}
		s.signalDeliveryState(false)
	}
}

// DeliveryDiagnostics returns an independent snapshot of failed buffered
// delivery attempts. The snapshot remains available after Close.
func (s *Sink) DeliveryDiagnostics() DeliveryDiagnostics {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	return s.deliveryDiagnostics
}

func (s *Sink) recordDeliveryFailure(err error) {
	s.lifeMu.Lock()
	d := &s.deliveryDiagnostics
	if d.Count == 0 {
		d.First = err
	}
	if d.Count < math.MaxUint64 {
		d.Count++
	}
	d.Last = err
	open := s.lifecycle == lifecycleOpen
	s.lifeMu.Unlock()
	if errors.Is(err, ErrFailed) {
		s.stopDeliveryWorker()
	} else if open && s.bufferPolicy.MaxDelay > 0 && len(s.buffer) != 0 {
		// A failed attempt starts one fixed-delay retry interval from completion.
		s.deliveryDeadline = time.Now().Add(s.bufferPolicy.MaxDelay)
		s.signalDeliveryState(true)
	}
}
