package filesink

import (
	"io"
	"io/fs"
	"sync"
)

// Sink owns an append handle and serializes its operations. Its zero value is
// closed. A Sink must not be copied after first use.
type Sink struct {
	mu       sync.Mutex
	file     activeFile
	path     string
	size     int64
	closeErr error
}

// Open acquires a regular file for append, creating it exclusively if absent.
// The parent must exist. The caller must control directory mutation and be the
// file's only writer across all path aliases. On Windows, new files inherit the
// directory's ACL and the path must resolve through a drive-letter volume.
func Open(config Config) (*Sink, error) {
	file, path, size, err := acquire(config, openOSFile)
	if err != nil {
		return nil, err
	}
	return &Sink{file: file, path: path, size: size}, nil
}

// Write appends p and returns the actual number of bytes accepted by the file.
// If a write is partial, the caller can decide whether to retry its suffix.
func (s *Sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.file == nil {
		return 0, pathError("write", s.path, fs.ErrClosed)
	}
	if len(p) == 0 {
		return 0, nil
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

// Sync asks the operating system to synchronize the active file.
func (s *Sink) Sync() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.file == nil {
		return pathError("sync", s.path, fs.ErrClosed)
	}
	if err := s.file.Sync(); err != nil {
		return pathError("sync", s.path, err)
	}
	return nil
}

// Close releases the active file once and returns the same result on subsequent
// calls. Use Sync before Close to request synchronization explicitly.
func (s *Sink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.file != nil {
		if err := s.file.Close(); err != nil {
			s.closeErr = pathError("close", s.path, err)
		}
		s.file = nil
	}
	return s.closeErr
}
