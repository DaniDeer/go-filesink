package filesink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Config describes an active file and its archive policies.
// Negative limits are invalid.
type Config struct {
	// Filename is required. Open resolves relative paths against the working
	// directory at acquisition. The parent directory must already exist.
	Filename string
	// MaxBytes is the active file size threshold in bytes. Zero disables
	// automatic rotation. A write larger than the threshold can occupy an
	// entire segment.
	MaxBytes int64
	// Retention supplies archive limits for explicit or scheduled Maintain calls.
	Retention RetentionPolicy
	// Gzip enables compression of raw archives during Maintain. When false,
	// Maintain still reconciles interrupted compression.
	Gzip bool
}

// RetentionPolicy describes limits for completed archives. Zero disables each
// limit. Maintain applies age first, then prunes oldest sequences until both
// capacity limits fit.
type RetentionPolicy struct {
	// MaxBackups counts completed archives.
	MaxBackups int
	// MaxAge is the time since rotation. An archive expires at this age.
	MaxAge time.Duration
	// MaxTotalBytes is the sum of logical published file sizes in bytes.
	// It excludes the active file and staging files.
	MaxTotalBytes int64
}

type activeFile interface {
	io.WriteCloser
	Stat() (fs.FileInfo, error)
	Sync() error
}

func openOSFile(path string, flags int, mode fs.FileMode) (activeFile, error) {
	return os.OpenFile(filepath.Clean(path), flags, mode)
}

func acquire(config Config, open func(string, int, fs.FileMode) (activeFile, error)) (activeFile, string, int64, error) {
	file, path, size, _, err := acquireWithArchiveScan(config, open)
	return file, path, size, err
}

func acquireWithArchiveScan(config Config, open func(string, int, fs.FileMode) (activeFile, error)) (activeFile, string, int64, archiveScan, error) {
	if err := validateConfig(config); err != nil {
		return nil, "", 0, archiveScan{}, pathError("open", config.Filename, err)
	}
	path, err := resolveFilename(config.Filename)
	if err != nil {
		return nil, "", 0, archiveScan{}, err
	}
	before, err := activeIdentity(path)
	if err != nil {
		return nil, "", 0, archiveScan{}, err
	}
	scan, err := recoverArchives(path, before)
	if err != nil {
		return nil, "", 0, archiveScan{}, err
	}
	file, size, err := openActive(path, before, open)
	return file, path, size, scan, err
}

func activeIdentity(path string) (fs.FileInfo, error) {
	before, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case !before.Mode().IsRegular():
		return nil, pathError("open", path, fs.ErrInvalid)
	}
	return captureIdentity(path, before)
}

// Windows can load an Lstat result's file ID on the first SameFile call.
// Resolve it before another operation can rebind the path.
func captureIdentity(path string, info fs.FileInfo) (fs.FileInfo, error) {
	if runtime.GOOS == "windows" && !os.SameFile(info, info) {
		return nil, pathError("stat", path, fmt.Errorf("%w: cannot resolve file identity", fs.ErrInvalid))
	}
	return info, nil
}

func openActive(path string, before fs.FileInfo, open func(string, int, fs.FileMode) (activeFile, error)) (activeFile, int64, error) {
	flags := os.O_WRONLY | os.O_APPEND
	if before == nil {
		flags |= os.O_CREATE | os.O_EXCL
	}
	file, err := open(path, flags, 0o600)
	if err != nil {
		return nil, 0, err
	}
	info, err := checkOpenedFile(path, file, before)
	if err != nil {
		return nil, 0, errors.Join(err, file.Close())
	}
	return file, info.Size(), nil
}

func validateConfig(config Config) error {
	if config.Filename == "" || strings.IndexByte(config.Filename, 0) >= 0 {
		return fmt.Errorf("%w: filename is required and must not contain NUL", fs.ErrInvalid)
	}
	retention := config.Retention
	if config.MaxBytes < 0 || retention.MaxBackups < 0 || retention.MaxAge < 0 || retention.MaxTotalBytes < 0 {
		return fmt.Errorf("%w: limits must be nonnegative", fs.ErrInvalid)
	}
	return nil
}

// resolveFilename checks each parent before applying dot-dot traversal. A
// lexical clean of the entire path first could hide a symlink or missing parent.
func resolveFilename(name string) (string, error) {
	if os.IsPathSeparator(name[len(name)-1]) {
		return "", pathError("open", name, fs.ErrInvalid)
	}
	path := name
	if !filepath.IsAbs(path) {
		if filepath.VolumeName(path) != "" || os.IsPathSeparator(path[0]) {
			return "", pathError("open", name, fs.ErrInvalid)
		}
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = cwd + string(os.PathSeparator) + path
	}
	volume := filepath.VolumeName(path)
	if runtime.GOOS == "windows" && len(volume) != 2 {
		return "", pathError("open", name, fs.ErrInvalid)
	}
	parts := strings.FieldsFunc(path[len(volume):], func(r rune) bool {
		return r == '/' || (runtime.GOOS == "windows" && r == '\\')
	})
	base := parts[len(parts)-1]
	if base == "." || base == ".." {
		return "", pathError("open", name, fs.ErrInvalid)
	}

	current := volume + string(os.PathSeparator)
	for i, part := range parts {
		if part == "." || part == ".." {
			current = filepath.Join(current, part)
			continue
		}
		if !filepath.IsLocal(part) || (runtime.GOOS == "windows" && strings.TrimRight(part, ". ") != part) {
			return "", pathError("open", name, fs.ErrInvalid)
		}
		current = filepath.Join(current, part)
		if i == len(parts)-1 {
			break
		}
		info, err := os.Lstat(current)
		if err != nil {
			return "", err
		}
		if info.Mode().Type() != fs.ModeDir {
			return "", pathError("open", current, fs.ErrInvalid)
		}
	}
	return current, nil
}

func checkOpenedFile(path string, file activeFile, before fs.FileInfo) (fs.FileInfo, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, pathError("stat", path, err)
	}
	current, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || !current.Mode().IsRegular() || !os.SameFile(info, current) ||
		(before != nil && !os.SameFile(info, before)) {
		return nil, pathError("open", path, fmt.Errorf("%w: active file identity changed during acquisition", fs.ErrInvalid))
	}
	return info, nil
}

func pathError(op, path string, err error) error {
	return &fs.PathError{Op: op, Path: path, Err: err}
}
