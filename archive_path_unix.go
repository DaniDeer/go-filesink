//go:build !windows

package filesink

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func archivePathLengthError(err error) bool {
	return errors.Is(err, syscall.ENAMETOOLONG)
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
	if archivePathLengthError(statErr) {
		return closeErr
	}
	return errors.Join(lookupErr, statErr, closeErr)
}
