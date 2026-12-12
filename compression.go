package filesink

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

type compressionSegment struct {
	dir         archiveEntry
	raw         fs.FileInfo
	stage       fs.FileInfo
	published   fs.FileInfo
	reservation *archiveReservation
}

type compressionOps struct {
	open      func(string, fs.FileInfo) (io.ReadCloser, error)
	create    func(string) (activeFile, error)
	newWriter func(io.Writer) io.WriteCloser
	link      func(string, string) error
	remove    func(string) error
}

type compressionSession struct {
	segment compressionSegment
	raw     io.ReadCloser
	stage   activeFile
}

type recoverySession struct {
	segment   compressionSegment
	raw       io.ReadCloser
	published io.ReadCloser
}

func filesystemCompression() compressionOps {
	return compressionOps{
		open: openArchiveForRead,
		create: func(path string) (activeFile, error) {
			return openOSFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		},
		newWriter: func(dest io.Writer) io.WriteCloser { return gzip.NewWriter(dest) },
		link:      os.Link,
		remove:    os.Remove,
	}
}

type maintenanceWorkItem struct {
	segment  compressionSegment
	recover  bool
	compress bool
}

// captureMaintenanceWorkSet snapshots verified segment identities and the
// states each item is allowed to transform. Later inventory entries are not
// added to this finite set.
func captureMaintenanceWorkSet(scan archiveScan, gzipEnabled bool) []maintenanceWorkItem {
	work := make([]maintenanceWorkItem, 0, len(scan.pending)+len(scan.archives))
	for _, segment := range scan.pending {
		work = append(work, maintenanceWorkItem{
			segment:  segment,
			recover:  true,
			compress: gzipEnabled && segment.raw != nil && segment.published == nil,
		})
	}
	if gzipEnabled {
		for _, archive := range scan.archives {
			if filepath.Base(archive.file.path) == rawArchive {
				work = append(work, maintenanceWorkItem{
					segment:  compressionSegment{dir: archive.dir, raw: archive.file.info},
					compress: true,
				})
			}
		}
	}
	return work
}

// prepareArchives processes only identities captured at pass start. It holds
// storeMu for setup and commit phases, and releases it during long streams.
func (s *Sink) prepareArchives(scan archiveScan, work []maintenanceWorkItem, checkStore func() error, ops compressionOps) error {
	for _, item := range work {
		segment := item.segment

		if item.recover {
			if segment.published == nil {
				// Removing a recognized unpublished stage has no long comparison.
				s.storeMu.Lock()
				if err := segment.verify(checkStore); err != nil {
					s.storeMu.Unlock()
					return pathError("verify maintenance work", segment.dir.path, err)
				}
				reservation := s.reserveTransformationLocked(scan, segment, reservationRecovering)
				segment.reservation = reservation
				err := segment.removeStage(checkStore, ops)
				s.releaseTransformationLocked(segment.dir.path, reservation)
				if err == nil {
					var rawRemains bool
					segment, rawRemains, err = refreshRecoveredWorkItem(item, checkStore)
					item.compress = item.compress && rawRemains
				}
				s.storeMu.Unlock()
				if err != nil {
					return pathError("recover gzip", item.segment.dir.path, err)
				}
			} else {
				s.storeMu.Lock()
				recovery, err := s.beginRecoveryLocked(scan, segment, checkStore, ops)
				if err != nil {
					s.storeMu.Unlock()
					return pathError("open gzip recovery", segment.dir.path, err)
				}
				s.storeMu.Unlock()
				// Comparison can read arbitrarily large archives. No operation lock
				// is held; rotation may proceed while the reservation protects them.
				compareErr := errors.Join(
					compareGzip(recovery.raw, recovery.published, recovery.segment.raw.Size()),
					recovery.published.Close(), recovery.raw.Close(),
				)
				s.storeMu.Lock()
				err = s.finishRecoveryLocked(recovery, compareErr, checkStore, ops)
				if err == nil {
					var rawRemains bool
					segment, rawRemains, err = refreshRecoveredWorkItem(item, checkStore)
					item.compress = item.compress && rawRemains
				}
				s.storeMu.Unlock()
				if err != nil {
					return pathError("recover gzip", item.segment.dir.path, err)
				}
			}
		}

		if item.compress {
			s.storeMu.Lock()
			if err := segment.verify(checkStore); err != nil {
				s.storeMu.Unlock()
				return pathError("verify maintenance work", segment.dir.path, err)
			}
			reservation := s.reserveTransformationLocked(scan, segment, reservationPreparing)
			segment.reservation = reservation
			session, err := segment.beginCompression(checkStore, ops)
			if err != nil {
				s.releaseTransformationLocked(segment.dir.path, reservation)
				s.storeMu.Unlock()
				return pathError("prepare compression", segment.path(rawArchive), err)
			}
			s.storeMu.Unlock()

			streamErr := session.stream(ops)
			s.storeMu.Lock()
			err = s.finishCompressionLocked(session, streamErr, checkStore, ops)
			s.storeMu.Unlock()
			if err != nil {
				return pathError("compress", segment.path(rawArchive), err)
			}
		}
	}
	return nil
}

func (s *Sink) beginRecoveryLocked(scan archiveScan, segment compressionSegment, checkStore func() error, ops compressionOps) (*recoverySession, error) {
	if err := segment.verify(checkStore); err != nil {
		return nil, err
	}
	reservation := s.reserveTransformationLocked(scan, segment, reservationRecovering)
	segment.reservation = reservation
	raw, err := ops.open(segment.path(rawArchive), segment.raw)
	if err != nil {
		s.releaseTransformationLocked(segment.dir.path, reservation)
		return nil, err
	}
	published, err := ops.open(segment.path(gzipArchive), segment.published)
	if err != nil {
		closeErr := raw.Close()
		s.releaseTransformationLocked(segment.dir.path, reservation)
		return nil, errors.Join(err, closeErr)
	}
	return &recoverySession{segment: segment, raw: raw, published: published}, nil
}

func (s *Sink) finishRecoveryLocked(session *recoverySession, compareErr error, checkStore func() error, ops compressionOps) error {
	segment := session.segment
	reservation := segment.reservation
	defer s.releaseTransformationLocked(segment.dir.path, reservation)
	if err := s.validateLiveReservationLocked(reservation); err != nil {
		return errors.Join(compareErr, err)
	}
	if compareErr != nil {
		return compareErr
	}
	if err := segment.verify(checkStore); err != nil {
		return err
	}
	return segment.finishPublication(checkStore, ops)
}

// refreshRecoveredWorkItem accepts only the completed transitions from a
// captured recovery state. A reused sequence or path with another identity is
// never adopted into the work set.
func refreshRecoveredWorkItem(item maintenanceWorkItem, checkStore func() error) (compressionSegment, bool, error) {
	original := item.segment
	if err := checkStore(); err != nil {
		return compressionSegment{}, false, err
	}
	if _, err := verifyIdentity(original.dir.path, original.dir.info); err != nil {
		return compressionSegment{}, false, err
	}
	files, err := scanSegment(original.dir.path)
	if err != nil {
		return compressionSegment{}, false, err
	}
	if original.published != nil {
		if files[rawArchive] != nil || files[gzipStage] != nil || files[gzipArchive] == nil ||
			!os.SameFile(original.published, files[gzipArchive]) {
			return compressionSegment{}, false, invalidArchive(original.dir.path, "recovered publication does not match the captured segment")
		}
		return compressionSegment{dir: original.dir, published: files[gzipArchive]}, false, nil
	}
	if original.raw == nil || files[rawArchive] == nil || files[gzipStage] != nil || files[gzipArchive] != nil ||
		!os.SameFile(original.raw, files[rawArchive]) {
		return compressionSegment{}, false, invalidArchive(original.dir.path, "recovery did not preserve the captured raw archive")
	}
	return compressionSegment{dir: original.dir, raw: files[rawArchive]}, true, nil
}

func (s *Sink) reserveTransformationLocked(scan archiveScan, segment compressionSegment, phase reservationPhase) *archiveReservation {
	if s.reservations == nil {
		s.reservations = make(map[string]*archiveReservation)
	}
	reservation := &archiveReservation{
		root: scan.root, marker: scan.marker, segment: segment.dir,
		raw: segment.raw, stage: segment.stage, published: segment.published,
		phase: phase,
	}
	s.reservations[segment.dir.path] = reservation
	return reservation
}

func (s *Sink) releaseTransformationLocked(path string, reservation *archiveReservation) {
	if s.reservations[path] == reservation {
		delete(s.reservations, path)
	}
}

func (s compressionSegment) path(name string) string {
	return filepath.Join(s.dir.path, name)
}

func (s compressionSegment) verify(checkStore func() error) error {
	if err := checkStore(); err != nil {
		return err
	}
	if _, err := verifyIdentity(s.dir.path, s.dir.info); err != nil {
		return err
	}
	files, err := scanSegment(s.dir.path)
	if err != nil {
		return err
	}
	for _, entry := range []struct {
		name     string
		snapshot fs.FileInfo
	}{{rawArchive, s.raw}, {gzipStage, s.stage}, {gzipArchive, s.published}} {
		name, snapshot := entry.name, entry.snapshot
		current := files[name]
		if snapshot == nil && current == nil {
			continue
		}
		if snapshot == nil || current == nil || !os.SameFile(snapshot, current) ||
			snapshot.Size() != current.Size() || !snapshot.ModTime().Equal(current.ModTime()) {
			return invalidArchive(s.path(name), "compression identity or layout changed")
		}
	}
	return nil
}

func openArchiveForRead(path string, expected fs.FileInfo) (io.ReadCloser, error) {
	if _, err := verifyIdentity(path, expected); err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	if _, err := checkOpenedFile(path, file, expected); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func (s compressionSegment) beginCompression(checkStore func() error, ops compressionOps) (*compressionSession, error) {
	if err := s.verify(checkStore); err != nil {
		return nil, err
	}
	raw, err := ops.open(s.path(rawArchive), s.raw)
	if err != nil {
		return nil, err
	}
	stagePath := s.path(gzipStage)
	stage, err := ops.create(stagePath)
	if err != nil {
		return nil, errors.Join(err, raw.Close())
	}
	identity, err := checkOpenedFile(stagePath, stage, nil)
	if err != nil {
		return nil, errors.Join(err, stage.Close(), raw.Close())
	}
	s.stage = identity
	s.setReservationStage(identity, reservationStreaming)
	return &compressionSession{segment: s, raw: raw, stage: stage}, nil
}

func (session *compressionSession) stream(ops compressionOps) error {
	return writeCompressedArchive(session.raw, session.stage, session.segment.raw.Size(), ops)
}

// setReservationStage requires storeMu; callers publish the new identity and
// phase while rotation and archive scans are excluded.
func (s compressionSegment) setReservationStage(identity fs.FileInfo, phase reservationPhase) {
	if s.reservation != nil {
		s.reservation.stage = identity
		s.reservation.phase = phase
	}
}

func (s *Sink) finishCompressionLocked(session *compressionSession, streamErr error, checkStore func() error, ops compressionOps) error {
	segment := session.segment
	reservation := segment.reservation
	defer s.releaseTransformationLocked(segment.dir.path, reservation)
	if err := s.validateLiveReservationLocked(reservation); err != nil {
		return errors.Join(streamErr, err)
	}
	stagePath := segment.path(gzipStage)
	stageInfo, err := verifyIdentity(stagePath, segment.stage)
	if err != nil {
		return errors.Join(streamErr, err)
	}
	segment.stage = stageInfo
	reservation.stage = stageInfo
	// The streaming phase allows stage size and modification time to change.
	// Once its writer is closed, snapshot that metadata under storeMu for all
	// subsequent identity and publication checks.
	if err := segment.verify(checkStore); err != nil {
		return errors.Join(streamErr, err)
	}
	if streamErr != nil {
		return errors.Join(streamErr, segment.removeStage(checkStore, ops))
	}
	if err := ops.link(stagePath, segment.path(gzipArchive)); err != nil {
		// Keep the raw file and stage. A conflicting final name is evidence.
		return err
	}
	segment.published = segment.stage
	reservation.published = segment.published
	reservation.phase = reservationPublished
	return segment.finishPublication(checkStore, ops)
}

func (s *Sink) validateLiveReservationLocked(reservation *archiveReservation) error {
	if reservation == nil || s.reservations[reservation.segment.path] != reservation {
		return invalidArchive(archiveDir(s.path), "maintenance reservation is no longer live")
	}
	scan, err := s.scanForMaintenanceLocked()
	if err != nil {
		return err
	}
	for _, live := range scan.live {
		if filepath.Clean(live.path) == filepath.Clean(reservation.segment.path) &&
			os.SameFile(live.info, reservation.segment.info) {
			return nil
		}
	}
	return invalidArchive(reservation.segment.path, "maintenance reservation is absent from the current inventory")
}

func writeCompressedArchive(raw io.ReadCloser, stage activeFile, size int64, ops compressionOps) error {
	encoder := ops.newWriter(stage)
	n, copyErr := io.Copy(encoder, raw)
	if copyErr == nil && n != size {
		copyErr = fmt.Errorf("%w: raw archive length changed during compression", fs.ErrInvalid)
	}
	writeErr := errors.Join(copyErr, encoder.Close())
	if writeErr == nil {
		writeErr = stage.Sync()
	}
	return errors.Join(writeErr, stage.Close(), raw.Close())
}

func (s compressionSegment) removeStage(checkStore func() error, ops compressionOps) error {
	if err := s.verify(checkStore); err != nil {
		return err
	}
	if err := removeVerified(s.path(gzipStage), s.stage, ops.remove); err != nil {
		return err
	}
	if s.reservation != nil {
		s.reservation.stage = nil
		if s.reservation.published != nil {
			s.reservation.phase = reservationPublished
		} else if s.reservation.phase != reservationRecovering {
			s.reservation.phase = reservationPreparing
		}
	}
	return nil
}

func (s compressionSegment) finishPublication(checkStore func() error, ops compressionOps) error {
	if s.stage != nil {
		if err := s.removeStage(checkStore, ops); err != nil {
			return err
		}
		s.stage = nil
	}
	if err := s.verify(checkStore); err != nil {
		return err
	}
	if err := removeVerified(s.path(rawArchive), s.raw, ops.remove); err != nil {
		return err
	}
	if s.reservation != nil {
		s.reservation.raw = nil
	}
	return nil
}

func compareGzip(raw, compressed io.Reader, size int64) error {
	buffer := bufio.NewReader(compressed)
	reader, err := gzip.NewReader(buffer)
	if err != nil {
		return errors.Join(fs.ErrInvalid, err)
	}
	reader.Multistream(false)
	return errors.Join(compareGzipMember(raw, reader, buffer, size), reader.Close())
}

func compareGzipMember(raw, decoded io.Reader, compressed *bufio.Reader, size int64) error {
	var expected, actual [32 * 1024]byte
	for size > 0 {
		chunk := min(int64(len(expected)), size)
		want, got := expected[:chunk], actual[:chunk]
		if _, err := io.ReadFull(raw, want); err != nil {
			return err
		}
		if _, err := io.ReadFull(decoded, got); err != nil {
			return errors.Join(fs.ErrInvalid, err)
		}
		if !bytes.Equal(want, got) {
			return fmt.Errorf("%w: decoded archive differs from raw bytes", fs.ErrInvalid)
		}
		size -= chunk
	}
	// Probe past the expected bytes to check size and force CRC validation.
	for _, stream := range []io.Reader{raw, decoded} {
		if _, err := io.ReadFull(stream, actual[:1]); !errors.Is(err, io.EOF) {
			return errors.Join(fmt.Errorf("%w: archive length or gzip checksum differs", fs.ErrInvalid), err)
		}
	}
	// Multistream(false) leaves the buffered reader at the end of one
	// member. A second member or any other trailing byte is ambiguous.
	if _, err := compressed.ReadByte(); !errors.Is(err, io.EOF) {
		return errors.Join(fmt.Errorf("%w: expected EOF after one gzip member", fs.ErrInvalid), err)
	}
	return nil
}
