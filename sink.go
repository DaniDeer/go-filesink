package filesink

import (
	"io"
	"io/fs"
	"sync"
)

// Sink owns an append handle and serializes its operations. Its zero value is
// closed. A Sink must not be copied after first use.
type Sink struct {
	mu        sync.Mutex
	file      activeFile
	path      string
	size      int64
	maxBytes  int64
	retention RetentionPolicy
	gzip      bool
	failure   error
	closeErr  error
}

// Open validates the archive store and recovers recognized interrupted
// rotations before acquiring a regular file for append, creating it
// exclusively if absent. It returns a nil sink on error.
// The parent must exist. The caller must control directory mutation and be the
// file's only writer across all path aliases. On Windows, new files inherit the
// directory's ACL and the path must resolve through a drive-letter volume.
func Open(config Config) (*Sink, error) {
	file, path, size, err := acquire(config, openOSFile)
	if err != nil {
		return nil, err
	}
	return &Sink{file: file, path: path, size: size, maxBytes: config.MaxBytes, retention: config.Retention, gzip: config.Gzip}, nil
}

// Write appends p to one segment and returns the actual number of bytes
// accepted by the file. A failed pre-write rotation accepts zero bytes. If a
// write is partial, the caller can decide whether to retry its suffix.
// Write does not sync the newly accepted bytes or run maintenance.
func (s *Sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.operationError("write"); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if s.maxBytes > 0 && s.size > 0 && int64(len(p)) > s.maxBytes-s.size {
		if err := s.rotateLocked(filesystemRotation()); err != nil {
			return 0, err
		}
	}
	n, err := s.file.Write(p)
	s.size += int64(n)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return n, pathError("write", s.path, err)
	}
	return n, nil
}

// Sync asks the operating system to synchronize the active file and reports
// the result. It does not synchronize archive directory metadata.
func (s *Sink) Sync() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.operationError("sync"); err != nil {
		return err
	}
	if err := s.file.Sync(); err != nil {
		return pathError("sync", s.path, err)
	}
	return nil
}

// Close releases the active file once and returns the same result on subsequent
// calls. It does not sync or run maintenance. After Close, operations other than
// Close return an error matching fs.ErrClosed.
func (s *Sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.file != nil {
		if err := s.file.Close(); err != nil {
			s.closeErr = pathError("close", s.path, err)
		}
		s.file = nil
	}
	s.failure = nil
	return s.closeErr
}

func (s *Sink) operationError(op string) error {
	if s.failure != nil {
		return pathError(op, s.path, s.failure)
	}
	if s.file == nil {
		return pathError(op, s.path, fs.ErrClosed)
	}
	return nil
}
