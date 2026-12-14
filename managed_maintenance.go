package filesink

import (
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// MaintenanceDiagnostics is a bounded snapshot of failed maintenance
// executions. Its zero value means that no admitted maintenance failure has
// been observed. Count saturates at MaxUint64. First and Last retain the first
// and most recently observed wrapped errors; successful maintenance does not
// clear them. Error values are returned as-is and must be treated as
// immutable. The number of retained references is bounded, but arbitrary
// error values do not have a byte-level memory bound.
type MaintenanceDiagnostics struct {
	Count uint64
	First error
	Last  error
}

type maintenanceTimer interface {
	channel() <-chan time.Time
	reset(time.Duration)
	stop()
}

type maintenanceTimerFactory func(time.Duration) maintenanceTimer

type realMaintenanceTimer struct{ timer *time.Timer }

func (t realMaintenanceTimer) channel() <-chan time.Time { return t.timer.C }
func (t realMaintenanceTimer) reset(d time.Duration)     { t.timer.Reset(d) }
func (t realMaintenanceTimer) stop()                     { t.timer.Stop() }

func newRealMaintenanceTimer(d time.Duration) maintenanceTimer {
	return realMaintenanceTimer{timer: time.NewTimer(d)}
}

// OpenManaged acquires a Sink and runs synchronous maintenance after each
// fixed delay. The first pass starts after interval; nonpositive intervals
// are invalid. The returned Sink has the same ownership and lifecycle
// semantics as one returned by Open.
func OpenManaged(config Config, interval time.Duration) (*Sink, error) {
	return openManaged(config, interval, newRealMaintenanceTimer)
}

func openManaged(config Config, interval time.Duration, timers maintenanceTimerFactory) (*Sink, error) {
	if interval <= 0 {
		return nil, pathError("open", config.Filename, fmt.Errorf("maintenance interval must be positive: %w", fs.ErrInvalid))
	}
	sink, err := Open(config)
	if err != nil {
		return nil, err
	}
	sink.startManagedMaintenance(interval, timers)
	return sink, nil
}

func (s *Sink) startManagedMaintenance(interval time.Duration, timers maintenanceTimerFactory) {
	stop := make(chan struct{})
	done := make(chan struct{})
	s.lifeMu.Lock()
	s.maintenanceStop = stop
	s.maintenanceDone = done
	s.lifeMu.Unlock()
	go runManagedMaintenance(interval, timers, stop, done, s.runMaintenance)
}

// runMaintenance uses the same admission and execution path for explicit and
// scheduled maintenance. admitted is false when lifecycle admission rejects
// the request (for example, because Close has begun).
func (s *Sink) runMaintenance() (err error, admitted bool) {
	if err := s.admit("maintain", true); err != nil {
		return err, false
	}
	return s.maintainAdmitted(), true
}

func runManagedMaintenance(interval time.Duration, timers maintenanceTimerFactory, stop <-chan struct{}, done chan<- struct{}, run func() (error, bool)) {
	defer close(done)
	timer := timers(interval)
	defer timer.stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.channel():
		}

		err, admitted := run()
		if !admitted || errors.Is(err, ErrFailed) {
			return
		}
		// Reset only after the synchronous pass has completed: ticks cannot
		// accumulate while maintenance is running.
		timer.reset(interval)
	}
}

// MaintenanceDiagnostics returns an independent snapshot of failures from
// admitted maintenance executions. Admission rejections are not executions.
// The snapshot remains available after Close.
func (s *Sink) MaintenanceDiagnostics() MaintenanceDiagnostics {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	return s.maintenanceDiagnostics
}

func (s *Sink) recordMaintenanceFailure(err error) {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	if s.maintenanceDiagnostics.Count == 0 {
		s.maintenanceDiagnostics.First = err
	}
	if s.maintenanceDiagnostics.Count < ^uint64(0) {
		s.maintenanceDiagnostics.Count++
	}
	s.maintenanceDiagnostics.Last = err
}
