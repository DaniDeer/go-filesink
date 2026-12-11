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
	"syscall"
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

type archiveScan struct {
	root  fs.FileInfo
	count int
	last  uint64
	empty []archiveEntry
	alias archiveEntry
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
	var scan archiveScan
	root := archiveDir(active)
	info, err := entryIdentity(root, fs.ModeDir)
	if errors.Is(err, fs.ErrNotExist) {
		return scan, nil
	}
	if recovering && archiveNameTooLong(err) {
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
	for _, entry := range entries {
		sequence, ok := segmentSequence(entry.Name())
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
		files, err := scanSegment(dir)
		if err != nil {
			return scan, err
		}
		if len(files) == 0 {
			scan.empty = append(scan.empty, archiveEntry{dir, dirInfo})
			continue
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
		}
	}
	return scan, nil
}

func archiveNameTooLong(err error) bool {
	const errorFilenameExcedRange syscall.Errno = 206
	return errors.Is(err, syscall.ENAMETOOLONG) ||
		(runtime.GOOS == "windows" && errors.Is(err, errorFilenameExcedRange))
}

func checkArchiveComponent(path string, lookupErr error) error {
	// A full-path length error can also occur when an existing namespace
	// is reachable relative to its parent. Only bypass recovery when the
	// filesystem rejects the component itself.
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.Join(lookupErr, err)
	}
	_, statErr := parent.Lstat(filepath.Base(path))
	closeErr := parent.Close()
	if archiveNameTooLong(statErr) {
		return closeErr
	}
	return errors.Join(lookupErr, statErr, closeErr)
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

func segmentSequence(name string) (uint64, bool) {
	if len(name) != 21+len(segmentTime) || name[20] != '-' {
		return 0, false
	}
	sequence, err := strconv.ParseUint(name[:20], 10, 64)
	if err != nil || sequence == 0 || fmt.Sprintf("%020d", sequence) != name[:20] {
		return 0, false
	}
	stamp, err := time.Parse(segmentTime, name[21:])
	return sequence, err == nil && stamp.Format(segmentTime) == name[21:]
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

func recoverArchives(active string, original fs.FileInfo) error {
	scan, err := scanArchives(active, original, true)
	if err != nil {
		return err
	}
	if scan.alias.info != nil {
		raw := filepath.Join(scan.alias.path, rawArchive)
		if _, err := verifyIdentity(active, original); err != nil {
			return err
		}
		if err := removeVerified(raw, original, os.Remove); err != nil {
			return err
		}
		scan.empty = append(scan.empty, scan.alias)
	}
	for _, entry := range scan.empty {
		if err := removeVerified(entry.path, entry.info, os.Remove); err != nil {
			return err
		}
	}
	return nil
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
