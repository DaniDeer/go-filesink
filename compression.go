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

// prepareArchives processes only the identities captured at pass start. It
// runs with activeMu then storeMu held; C2 retains both locks through streams.
func (s *Sink) prepareArchives(scan archiveScan, work []maintenanceWorkItem, checkStore func() error, ops compressionOps) error {
	for _, item := range work {
		segment := item.segment
		if err := segment.verify(checkStore); err != nil {
			return pathError("verify maintenance work", segment.dir.path, err)
		}

		if item.recover {
			reservation := s.reserveTransformationLocked(scan, segment, reservationRecovering)
			segment.reservation = reservation
			err := segment.reconcile(checkStore, ops)
			s.releaseTransformationLocked(segment.dir.path, reservation)
			if err != nil {
				return pathError("recover gzip", segment.dir.path, err)
			}
			var rawRemains bool
			segment, rawRemains, err = refreshRecoveredWorkItem(item, checkStore)
			if err != nil {
				return pathError("verify recovered gzip", item.segment.dir.path, err)
			}
			item.compress = item.compress && rawRemains
		}

		if item.compress {
			reservation := s.reserveTransformationLocked(scan, segment, reservationPreparing)
			segment.reservation = reservation
			err := segment.compress(checkStore, ops)
			s.releaseTransformationLocked(segment.dir.path, reservation)
			if err != nil {
				return pathError("compress", segment.path(rawArchive), err)
			}
		}
	}
	return nil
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

func (s compressionSegment) compress(checkStore func() error, ops compressionOps) error {
	if err := s.verify(checkStore); err != nil {
		return err
	}
	raw, err := ops.open(s.path(rawArchive), s.raw)
	if err != nil {
		return err
	}
	stagePath := s.path(gzipStage)
	stage, err := ops.create(stagePath)
	if err != nil {
		return errors.Join(err, raw.Close())
	}
	identity, err := checkOpenedFile(stagePath, stage, nil)
	if err != nil {
		return errors.Join(err, stage.Close(), raw.Close())
	}
	s.setReservationStage(identity, reservationStreaming)

	writeErr := writeCompressedArchive(raw, stage, s.raw.Size(), ops)
	// Writes update stage metadata. Keep the original identity check and
	// capture the finished size and timestamp after the handles close.
	s.stage, err = verifyIdentity(stagePath, identity)
	if err != nil {
		return errors.Join(writeErr, err)
	}
	s.setReservationStage(s.stage, reservationStreaming)
	if writeErr != nil {
		return errors.Join(writeErr, s.removeStage(checkStore, ops))
	}
	if err := s.verify(checkStore); err != nil {
		return err
	}
	if err := ops.link(stagePath, s.path(gzipArchive)); err != nil {
		// Keep the raw file and stage. A conflicting final name is evidence.
		return err
	}
	s.published = s.stage
	if s.reservation != nil {
		s.reservation.published = s.published
		s.reservation.phase = reservationPublished
	}
	return s.finishPublication(checkStore, ops)
}

func (s compressionSegment) setReservationStage(identity fs.FileInfo, phase reservationPhase) {
	if s.reservation != nil {
		s.reservation.stage = identity
		s.reservation.phase = phase
	}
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

func (s compressionSegment) reconcile(checkStore func() error, ops compressionOps) error {
	if s.published == nil {
		return s.removeStage(checkStore, ops)
	}
	if err := s.verify(checkStore); err != nil {
		return err
	}
	raw, err := ops.open(s.path(rawArchive), s.raw)
	if err != nil {
		return err
	}
	published, err := ops.open(s.path(gzipArchive), s.published)
	if err != nil {
		return errors.Join(err, raw.Close())
	}
	if err := errors.Join(compareGzip(raw, published, s.raw.Size()), published.Close(), raw.Close()); err != nil {
		return err
	}
	return s.finishPublication(checkStore, ops)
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
