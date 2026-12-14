package filesink

import (
	"errors"
	"os"
)

// Windows append handles intentionally lack FILE_WRITE_DATA, which
// SetEndOfFile requires. Open a second non-append handle, verify that it names
// the same regular file as the owned handle, and truncate through that handle.
func (f *ownedActiveFile) Truncate(size int64) error {
	ownedInfo, err := f.File.Stat()
	if err != nil {
		return pathError("stat", f.path, err)
	}
	pathInfo, err := os.Lstat(f.path)
	if err != nil {
		return pathError("lstat", f.path, err)
	}
	if !pathInfo.Mode().IsRegular() || !os.SameFile(ownedInfo, pathInfo) {
		return invalidArchive(f.path, "active identity changed before record rollback")
	}
	rollback, err := os.OpenFile(f.path, os.O_WRONLY, 0)
	if err != nil {
		return pathError("open", f.path, err)
	}
	rollbackInfo, statErr := rollback.Stat()
	if statErr != nil {
		return errors.Join(pathError("stat", f.path, statErr), pathError("close", f.path, rollback.Close()))
	}
	if !rollbackInfo.Mode().IsRegular() || !os.SameFile(ownedInfo, rollbackInfo) {
		return errors.Join(invalidArchive(f.path, "rollback handle does not identify the owned active file"), pathError("close", f.path, rollback.Close()))
	}
	truncateErr := rollback.Truncate(size)
	closeErr := rollback.Close()
	if truncateErr != nil {
		truncateErr = pathError("truncate", f.path, truncateErr)
	}
	if closeErr != nil {
		closeErr = pathError("close", f.path, closeErr)
	}
	return errors.Join(truncateErr, closeErr)
}
