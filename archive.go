package filesink

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	archiveMarker  = "format"
	rawArchive     = "raw"
	gzipArchive    = "raw.gz"
	gzipStage      = "raw.gz.tmp"
	archiveLimit   = 4096
	segmentRetries = 16
	segmentTime    = "20060102T150405.000000000Z"
)

type archiveEntry struct {
	path string
	info fs.FileInfo
}

type storedArchive struct {
	dir   archiveEntry
	file  archiveEntry
	stamp time.Time
}

type archiveScan struct {
	root     fs.FileInfo
	marker   fs.FileInfo
	count    int
	last     uint64
	empty    []archiveEntry
	alias    archiveEntry
	live     []archiveEntry
	archives []storedArchive
	pending  []compressionSegment
}

type reservationPhase uint8

const (
	reservationPreparing reservationPhase = iota + 1
	reservationStreaming
	reservationPublished
	reservationRecovering
)

// archiveReservation captures the identities and phase owned by one live
// transformation. It is protected by Sink.storeMu and is not persisted.
type archiveReservation struct {
	root, marker fs.FileInfo
	segment      archiveEntry
	raw          fs.FileInfo
	stage        fs.FileInfo
	published    fs.FileInfo
	phase        reservationPhase
}

func archiveDir(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".filesink")
}

func markerContents(path string) []byte {
	return []byte("go-filesink/v1\n" + filepath.Base(path))
}

func invalidArchive(path, reason string) error {
	return pathError("archive", path, fmt.Errorf("%w: %s", fs.ErrInvalid, reason))
}

func scanArchives(active string, original fs.FileInfo, recovering bool) (archiveScan, error) {
	return scanArchivesWithReservations(active, original, recovering, nil)
}

func scanArchivesWithReservations(active string, original fs.FileInfo, recovering bool, reservations map[string]*archiveReservation) (archiveScan, error) {
	var scan archiveScan
	root := archiveDir(active)
	info, err := entryIdentity(root, fs.ModeDir)
	if errors.Is(err, fs.ErrNotExist) {
		if len(reservations) != 0 {
			return scan, invalidArchive(root, "archive root is missing while live reservations exist")
		}
		return scan, nil
	}
	if recovering && archivePathLengthError(err) {
		return scan, checkArchiveComponent(root, err)
	}
	if err != nil {
		return scan, err
	}
	scan.root = info
	marker, err := readMarker(root, markerContents(active))
	if err != nil {
		return scan, err
	}
	scan.marker = marker
	if original != nil && os.SameFile(original, marker) {
		return scan, invalidArchive(root, "active file aliases the ownership marker")
	}
	entries, err := readArchiveDir(root, archiveLimit)
	if err != nil {
		return scan, err
	}
	scan.count = len(entries)

	// Hard links share size and modification time. Group likely aliases to
	// avoid comparing every pair of unrelated archived files.
	type fileKey struct {
		size, modified int64
	}
	identities := map[fileKey][]fs.FileInfo{
		{marker.Size(), marker.ModTime().UnixNano()}: {marker},
	}
	sequences := make(map[uint64]bool)
	observedReservations := make(map[string]bool, len(reservations))
	for _, entry := range entries {
		sequence, stamp, ok := segmentIdentity(entry.Name())
		if !ok {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if sequences[sequence] {
			return scan, invalidArchive(dir, "duplicate segment sequence")
		}
		sequences[sequence] = true
		scan.last = max(scan.last, sequence)
		dirInfo, err := entryIdentity(dir, fs.ModeDir)
		if err != nil {
			return scan, err
		}
		reservation := reservations[dir]
		if reservation != nil {
			observedReservations[dir] = true
		}
		files, err := scanSegment(dir)
		if err != nil {
			return scan, err
		}
		if len(files) == 0 {
			if reservation != nil {
				return scan, invalidArchive(dir, "reserved segment is unexpectedly empty")
			}
			scan.empty = append(scan.empty, archiveEntry{dir, dirInfo})
			continue
		}
		live := reservation != nil
		if live && !reservation.matches(scan.root, scan.marker, archiveEntry{dir, dirInfo}, files) {
			return scan, invalidArchive(dir, "live reservation identities or phase do not match archive state")
		}
		if len(files) > 1 && !live {
			scan.pending = append(scan.pending, compressionSegment{
				dir: archiveEntry{dir, dirInfo},
				raw: files[rawArchive], stage: files[gzipStage], published: files[gzipArchive],
			})
		}
		if live {
			scan.live = append(scan.live, archiveEntry{dir, dirInfo})
		}
		for _, name := range []string{rawArchive, gzipArchive, gzipStage} {
			info := files[name]
			if info == nil {
				continue
			}
			file := filepath.Join(dir, name)
			if original != nil && os.SameFile(original, info) {
				if name != rawArchive || len(files) != 1 || scan.alias.info != nil {
					return scan, invalidArchive(file, "ambiguous aliases of active file")
				}
				scan.alias = archiveEntry{dir, dirInfo}
			}
			if name == gzipStage && files[gzipArchive] != nil {
				// The stage and published gzip can temporarily be two names for one file.
				continue
			}
			key := fileKey{info.Size(), info.ModTime().UnixNano()}
			for _, prior := range identities[key] {
				if os.SameFile(prior, info) {
					return scan, invalidArchive(file, "unexpected archive file alias")
				}
			}
			identities[key] = append(identities[key], info)
			if len(files) == 1 && !live {
				scan.archives = append(scan.archives, storedArchive{
					dir:   archiveEntry{dir, dirInfo},
					file:  archiveEntry{file, info},
					stamp: stamp,
				})
			}
		}
	}
	for dir, reservation := range reservations {
		if reservation == nil {
			return scan, invalidArchive(dir, "live reservation is missing")
		}
		if !observedReservations[dir] {
			return scan, invalidArchive(dir, "reserved segment is missing from archive inventory")
		}
	}
	return scan, nil
}

func (r *archiveReservation) matches(root, marker fs.FileInfo, segment archiveEntry, files map[string]fs.FileInfo) bool {
	if r == nil || r.root == nil || r.marker == nil || r.segment.info == nil || r.phase == 0 ||
		filepath.Clean(r.segment.path) != filepath.Clean(segment.path) ||
		!os.SameFile(r.root, root) || !os.SameFile(r.marker, marker) ||
		!os.SameFile(r.segment.info, segment.info) {
		return false
	}
	for _, entry := range []struct {
		name string
		want fs.FileInfo
	}{{rawArchive, r.raw}, {gzipStage, r.stage}, {gzipArchive, r.published}} {
		got := files[entry.name]
		if entry.want == nil || got == nil {
			if entry.want != nil || got != nil {
				return false
			}
			continue
		}
		if !os.SameFile(entry.want, got) {
			return false
		}
	}
	switch r.phase {
	case reservationPreparing:
		return r.raw != nil && r.stage == nil && r.published == nil
	case reservationStreaming:
		return r.raw != nil && r.stage != nil && r.published == nil
	case reservationPublished:
		return r.published != nil && (r.stage == nil || (r.raw != nil && os.SameFile(r.stage, r.published))) &&
			(r.raw != nil || r.stage == nil)
	case reservationRecovering:
		return r.raw != nil || (r.published != nil && r.stage == nil)
	default:
		return false
	}
}

func scanSegment(dir string) (map[string]fs.FileInfo, error) {
	entries, err := readArchiveDir(dir, 3)
	if err != nil {
		return nil, err
	}
	files := make(map[string]fs.FileInfo, len(entries))
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		switch entry.Name() {
		case rawArchive, gzipArchive, gzipStage:
			info, err := entryIdentity(path, 0)
			if err != nil {
				return nil, err
			}
			files[entry.Name()] = info
		default:
			return nil, invalidArchive(path, "unexpected entry in segment")
		}
	}
	if stage := files[gzipStage]; stage != nil {
		gzip := files[gzipArchive]
		if files[rawArchive] == nil || (gzip != nil && !os.SameFile(stage, gzip)) {
			return nil, invalidArchive(dir, "ambiguous compression artifacts")
		}
	}
	return files, nil
}

func segmentIdentity(name string) (uint64, time.Time, bool) {
	if len(name) != 21+len(segmentTime) || name[20] != '-' {
		return 0, time.Time{}, false
	}
	sequence, err := strconv.ParseUint(name[:20], 10, 64)
	if err != nil || sequence == 0 || fmt.Sprintf("%020d", sequence) != name[:20] {
		return 0, time.Time{}, false
	}
	stamp, err := time.Parse(segmentTime, name[21:])
	return sequence, stamp, err == nil && stamp.Format(segmentTime) == name[21:]
}

func entryIdentity(path string, mode fs.FileMode) (fs.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode().Type() != mode {
		return nil, invalidArchive(path, "unexpected file type")
	}
	return captureIdentity(path, info)
}

func verifyIdentity(path string, expected fs.FileInfo) (fs.FileInfo, error) {
	info, err := entryIdentity(path, expected.Mode().Type())
	if err != nil {
		return nil, err
	}
	if !os.SameFile(expected, info) {
		return nil, invalidArchive(path, "file identity changed")
	}
	return info, nil
}

func readArchiveDir(path string, limit int) (entries []fs.DirEntry, err error) {
	dir, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	for {
		batch, readErr := dir.ReadDir(64)
		if len(entries)+len(batch) > limit {
			return nil, invalidArchive(path, "entry limit exceeded")
		}
		entries = append(entries, batch...)
		if errors.Is(readErr, io.EOF) {
			slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
			return entries, nil
		}
		if readErr != nil {
			return nil, readErr
		}
	}
}

func readMarker(root string, expected []byte) (fs.FileInfo, error) {
	path := filepath.Join(root, archiveMarker)
	before, err := entryIdentity(path, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, invalidArchive(path, "ownership marker is missing")
	}
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	if _, err := checkOpenedFile(path, file, before); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(file, int64(len(expected)+1)))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	if !bytes.Equal(data, expected) {
		return nil, invalidArchive(path, "ownership marker does not match")
	}
	return before, nil
}

func recoverArchives(active string, original fs.FileInfo) (archiveScan, error) {
	scan, err := scanArchives(active, original, true)
	if err != nil {
		return scan, err
	}
	if scan.alias.info != nil {
		raw := filepath.Join(scan.alias.path, rawArchive)
		if _, err := verifyIdentity(active, original); err != nil {
			return scan, err
		}
		if err := removeVerified(raw, original, os.Remove); err != nil {
			return scan, err
		}
		scan.empty = append(scan.empty, scan.alias)
	}
	for _, entry := range scan.empty {
		if err := removeVerified(entry.path, entry.info, os.Remove); err != nil {
			return scan, err
		}
	}
	// The verified scan remains a valid identity snapshot after only the
	// verified empty/active-alias segments have been removed. Recompute the
	// sequence from surviving entries so Open need not rescan the full store.
	scan.last = 0
	for _, archive := range scan.archives {
		if scan.alias.info != nil && os.SameFile(archive.dir.info, scan.alias.info) {
			continue
		}
		if sequence, _, ok := segmentIdentity(filepath.Base(archive.dir.path)); ok {
			scan.last = max(scan.last, sequence)
		}
	}
	for _, pending := range scan.pending {
		if sequence, _, ok := segmentIdentity(filepath.Base(pending.dir.path)); ok {
			scan.last = max(scan.last, sequence)
		}
	}
	return scan, nil
}

func verifyArchiveIdentitySnapshot(active string, scan archiveScan) error {
	if scan.root == nil {
		return nil
	}
	root := archiveDir(active)
	if _, err := verifyIdentity(root, scan.root); err != nil {
		return err
	}
	if scan.marker == nil {
		return invalidArchive(filepath.Join(root, archiveMarker), "ownership marker identity is missing")
	}
	_, err := verifyIdentity(filepath.Join(root, archiveMarker), scan.marker)
	return err
}

func removeVerified(path string, expected fs.FileInfo, remove func(string) error) error {
	info, err := verifyIdentity(path, expected)
	if err != nil {
		return err
	}
	// On Windows os.Remove can clear a regular file's read-only attribute
	// before deleting its name. That would also change the surviving hard link.
	if runtime.GOOS == "windows" && info.Mode().IsRegular() && info.Mode().Perm()&0o222 == 0 {
		return pathError("remove", path, fs.ErrPermission)
	}
	return remove(path)
}
