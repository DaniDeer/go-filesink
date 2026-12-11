package filesink

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func archivePathLengthError(err error) bool {
	const (
		errorInvalidName        syscall.Errno = 123
		errorFilenameExcedRange syscall.Errno = 206
	)
	return errors.Is(err, syscall.ENAMETOOLONG) ||
		errors.Is(err, errorFilenameExcedRange) ||
		errors.Is(err, errorInvalidName)
}

func checkArchiveComponent(path string, lookupErr error) error {
	// Windows may report ERROR_INVALID_NAME for overlong components.
	// Confirm against the actual parent volume before allowing append.
	name, err := syscall.UTF16FromString(filepath.Base(path))
	if err != nil {
		return errors.Join(lookupErr, err)
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return errors.Join(lookupErr, err)
	}
	maximum, volumeErr := maxArchiveComponentLength(parent)
	if err := errors.Join(volumeErr, parent.Close()); err != nil {
		return errors.Join(lookupErr, err)
	}
	if maximum == 0 || len(name)-1 <= int(maximum) {
		return lookupErr
	}
	return nil
}

func maxArchiveComponentLength(parent *os.File) (uint32, error) {
	volumeInfo := syscall.NewLazyDLL("kernel32.dll").NewProc("GetVolumeInformationByHandleW")
	if err := volumeInfo.Find(); err != nil {
		return 0, err
	}
	var maximum uint32
	ok, _, err := volumeInfo.Call(parent.Fd(), 0, 0, 0, uintptr(unsafe.Pointer(&maximum)), 0, 0, 0)
	if ok == 0 {
		return 0, os.NewSyscallError("GetVolumeInformationByHandleW", err)
	}
	return maximum, nil
}
