package filesink

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompressionFailuresPreserveRawAndSkipRetention(t *testing.T) {
	for _, step := range []string{
		"raw read", "raw close", "stage create", "encoder write", "encoder close",
		"stage write", "stage sync", "stage close", "publish", "stage unlink", "raw unlink",
	} {
		t.Run(step, func(t *testing.T) {
			sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
			sink.gzip = true
			const raw = "source to preserve"
			first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: raw})
			other := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: "newest"})
			fault := errors.New(step + " fault")
			ops := filesystemCompression()
			switch step {
			case "raw read", "raw close":
				open := ops.open
				ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
					file, err := open(path, expected)
					if err != nil {
						return nil, err
					}
					f := &faultReadCloser{ReadCloser: file}
					if step == "raw read" {
						f.readErr = fault
					} else {
						f.closeErr = fault
					}
					return f, nil
				}
			case "encoder write", "encoder close":
				newWriter := ops.newWriter
				ops.newWriter = func(dest io.Writer) io.WriteCloser {
					f := &faultWriteCloser{WriteCloser: newWriter(dest)}
					if step == "encoder write" {
						f.writeErr = fault
					} else {
						f.closeErr = fault
					}
					return f
				}
			case "stage create":
				ops.create = func(string) (activeFile, error) { return nil, fault }
			case "stage write", "stage sync", "stage close":
				create := ops.create
				ops.create = func(path string) (activeFile, error) {
					file, err := create(path)
					if err != nil {
						return nil, err
					}
					f := &faultCompressedStage{activeFile: file}
					switch step {
					case "stage write":
						f.writeErr = fault
					case "stage sync":
						f.syncErr = fault
					case "stage close":
						f.closeErr = fault
					}
					return f, nil
				}
			case "publish":
				ops.link = func(_, _ string) error { return fault }
			default:
				ops.remove = func(path string) error {
					if filepath.Base(path) == gzipStage && step == "stage unlink" ||
						filepath.Base(path) == rawArchive && step == "raw unlink" {
						return fault
					}
					return os.Remove(path)
				}
			}
			if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fault) || errors.Is(err, ErrFailed) || errors.Is(err, ErrRetentionUnsatisfied) {
				t.Fatalf("maintenance = %v, want the recoverable %s error", err, step)
			}
			assertNoLiveReservations(t, sink)
			assertContents(t, first, rawArchive, raw)
			assertContents(t, other, rawArchive, "newest")
			assertContents(t, dir, "active", "active bytes")
			if step == "stage unlink" || step == "raw unlink" {
				assertDecoded(t, first, []byte(raw))
			}
			if _, err := sink.Write([]byte("+after")); err != nil {
				t.Fatal(err)
			}
			if err := sink.Maintain(); err != nil {
				t.Fatal(err)
			}
			assertDecoded(t, other, []byte("newest"))
			assertContents(t, dir, "active", "active bytes+after")
			if _, err := os.Lstat(first); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("oldest archive after successful retry: %v", err)
			}
		})
	}
}

type faultReadCloser struct {
	io.ReadCloser
	readErr, closeErr error
}

func TestGzipRecoveryPreservesBothArchivesOnReaderCleanupFailure(t *testing.T) {
	for _, openFailure := range []bool{false, true} {
		name := "both readers fail to close"
		if openFailure {
			name = "published open fails and raw close fails"
		}
		t.Run(name, func(t *testing.T) {
			sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
			const raw = "source to preserve"
			published := string(gzipBytes(t, []byte(raw)))
			older := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "preserve"})
			segment := retentionSegment(t, root, 2, time.Now(), map[string]string{
				rawArchive: raw, gzipArchive: published,
			})
			if err := os.Link(filepath.Join(segment, gzipArchive), filepath.Join(segment, gzipStage)); err != nil {
				t.Fatal(err)
			}
			rawClose := errors.New("raw reader close fault")
			publishedFault := errors.New("published reader fault")
			ops := filesystemCompression()
			open := ops.open
			ops.open = func(path string, expected fs.FileInfo) (io.ReadCloser, error) {
				isRaw := filepath.Base(path) == rawArchive
				if openFailure && !isRaw {
					return nil, publishedFault
				}
				file, err := open(path, expected)
				if err != nil {
					return nil, err
				}
				closeErr := publishedFault
				if isRaw {
					closeErr = rawClose
				}
				return &faultReadCloser{ReadCloser: file, closeErr: closeErr}, nil
			}

			if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, rawClose) ||
				!errors.Is(err, publishedFault) || errors.Is(err, ErrFailed) {
				t.Fatalf("maintenance = %v, want both I/O causes", err)
			}
			assertNoLiveReservations(t, sink)
			assertContents(t, segment, rawArchive, raw)
			assertContents(t, segment, gzipArchive, published)
			assertContents(t, segment, gzipStage, published)
			assertContents(t, older, rawArchive, "preserve")
			assertContents(t, dir, "active", "active bytes")
			if err := sink.Maintain(); err != nil {
				t.Fatal(err)
			}
			assertDecoded(t, segment, []byte(raw))
			if _, err := os.Lstat(older); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("oldest archive after retry: %v", err)
			}
		})
	}
}

func (f *faultReadCloser) Read(p []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	return f.ReadCloser.Read(p)
}

func (f *faultReadCloser) Close() error {
	return errors.Join(f.ReadCloser.Close(), f.closeErr)
}

type faultWriteCloser struct {
	io.WriteCloser
	writeErr, closeErr error
}

func (f *faultWriteCloser) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.WriteCloser.Write(p)
}

func (f *faultWriteCloser) Close() error {
	return errors.Join(f.WriteCloser.Close(), f.closeErr)
}

type faultCompressedStage struct {
	activeFile
	writeErr, syncErr, closeErr error
}

func (f *faultCompressedStage) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.activeFile.Write(p)
}

func (f *faultCompressedStage) Sync() error {
	return errors.Join(f.activeFile.Sync(), f.syncErr)
}

func (f *faultCompressedStage) Close() error {
	return errors.Join(f.activeFile.Close(), f.closeErr)
}

func TestCompressionDoesNotOverwriteStageOrPublishedName(t *testing.T) {
	for _, name := range []string{gzipStage, gzipArchive} {
		t.Run(name, func(t *testing.T) {
			sink, _, root := retentionFixture(t, RetentionPolicy{})
			sink.gzip = true
			segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "original"})
			ops := filesystemCompression()
			if name == gzipStage {
				create := ops.create
				ops.create = func(path string) (activeFile, error) {
					if err := os.WriteFile(path, []byte("occupant"), 0o600); err != nil {
						return nil, err
					}
					return create(path)
				}
			} else {
				ops.link = func(stage, final string) error {
					if err := os.WriteFile(final, []byte("occupant"), 0o600); err != nil {
						return err
					}
					return os.Link(stage, final)
				}
			}
			if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fs.ErrExist) {
				t.Fatalf("maintenance = %v, want occupied-name error", err)
			}
			assertContents(t, segment, name, "occupant")
			assertContents(t, segment, rawArchive, "original")
		})
	}
}

func TestCompressionRevalidatesRawBeforeUnlink(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	sink.gzip = true
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "original"})
	ops := filesystemCompression()
	ops.remove = func(path string) error {
		if filepath.Base(path) == gzipStage {
			raw := filepath.Join(segment, rawArchive)
			if err := os.Rename(raw, filepath.Join(root, "saved")); err != nil {
				return err
			}
			if err := os.WriteFile(raw, []byte("replacement"), 0o600); err != nil {
				return err
			}
		}
		return os.Remove(path)
	}
	if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("maintenance = %v, want identity change rejected", err)
	}
	assertContents(t, root, "saved", "original")
	assertContents(t, segment, rawArchive, "replacement")
	assertDecoded(t, segment, []byte("original"))
}
