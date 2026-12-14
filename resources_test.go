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
	"testing"
	"time"
)

func TestLifecycleReturnsFileAndWorkerOwnership(t *testing.T) {
	dir := testDir(t)
	exerciseResourceLifecycle(t, dir, 0)
	workers := runtime.NumGoroutine()
	const repetitions = 12
	for i := 1; i <= repetitions; i++ {
		exerciseResourceLifecycle(t, dir, i)
	}
	if got := runtime.NumGoroutine(); got > workers {
		t.Fatalf("goroutines after %d cycles = %d, baseline %d", repetitions, got, workers)
	}
	t.Logf("%d cycles after warm-up, goroutines %d -> %d; fixture descriptors checked on Linux",
		repetitions, workers, runtime.NumGoroutine())
}

func exerciseResourceLifecycle(t *testing.T, dir string, iteration int) {
	t.Helper()
	path := filepath.Join(dir, fmt.Sprintf("active-%d", iteration))
	config := Config{Filename: path, Gzip: true, Retention: RetentionPolicy{MaxBackups: 1}}
	fault := errors.New("injected I/O failure")
	var handles []*os.File
	openFault := func(name string, flags int, mode fs.FileMode) (activeFile, error) {
		file, err := os.OpenFile(filepath.Clean(name), flags, mode)
		if err != nil {
			return nil, err
		}
		handles = append(handles, file)
		return &resourceStatFault{File: file, fault: fault}, nil
	}
	if file, _, _, err := acquire(config, openFault); file != nil || !errors.Is(err, fault) {
		t.Fatalf("failed acquisition = (%v, %v)", file, err)
	}
	assertResourceHandlesClosed(t, handles)
	assertFixtureDescriptors(t, dir, 0)

	sink, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sink.Close() }() // The required cleanup results are checked below.
	assertFixtureDescriptors(t, dir, 1)
	for range 2 {
		previous := ownedFileHandle(t, sink.file)
		if _, err := io.WriteString(sink, "record"); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(sink.Sync(), sink.Rotate()); err != nil {
			t.Fatal(err)
		}
		assertResourceHandlesClosed(t, []*os.File{previous})
		assertFixtureDescriptors(t, dir, 1)
	}

	ops := filesystemCompression()
	create, open := ops.create, ops.open
	ops.create = func(name string) (activeFile, error) {
		stage, err := create(name)
		if err == nil {
			handles = append(handles, stage.(*os.File))
		}
		return stage, err
	}
	failRecoveryOpen := false
	ops.open = func(name string, info fs.FileInfo) (io.ReadCloser, error) {
		if failRecoveryOpen && filepath.Base(name) == gzipArchive {
			return nil, fault
		}
		reader, err := open(name, info)
		if err == nil {
			handles = append(handles, reader.(*os.File))
		}
		return reader, err
	}
	ops.remove = func(name string) error {
		if filepath.Base(name) == rawArchive {
			return fault
		}
		return os.Remove(name)
	}
	for _, step := range []string{"compression unlink", "recovery open"} {
		if err := sink.maintainArchives(time.Now(), ops); !errors.Is(err, fault) {
			t.Fatalf("%s = %v, want injected failure", step, err)
		}
		assertNoLiveReservations(t, sink)
		assertResourceHandlesClosed(t, handles)
		assertFixtureDescriptors(t, dir, 1)
		failRecoveryOpen = true
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertFixtureDescriptors(t, dir, 1)

	if _, err := io.WriteString(sink, "active record"); err != nil {
		t.Fatal(err)
	}
	rotation := filesystemRotation()
	rotation.remove = func(name string) error {
		if name == path {
			return fault
		}
		return os.Remove(name)
	}
	active := ownedFileHandle(t, sink.file)
	if err := sink.rotateLocked(rotation); !errors.Is(err, ErrFailed) || !errors.Is(err, fault) {
		t.Fatalf("failed rotation = %v, want ErrFailed and unlink failure", err)
	}
	assertResourceHandlesClosed(t, []*os.File{active})
	assertFixtureDescriptors(t, dir, 0)
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(config)
	if err != nil {
		t.Fatal(err)
	}
	recoveredHandle := ownedFileHandle(t, reopened.file)
	reopened.file = &rotationFaultFile{activeFile: recoveredHandle, closeErr: fault}
	firstClose := reopened.Close()
	if !errors.Is(firstClose, fault) || !errors.Is(reopened.Close(), firstClose) {
		t.Fatalf("close result = %v, want persistent cleanup error", firstClose)
	}
	assertResourceHandlesClosed(t, []*os.File{recoveredHandle})
	assertFixtureDescriptors(t, dir, 0)
	assertContents(t, dir, filepath.Base(path), "active record")
}

func ownedFileHandle(t *testing.T, file activeFile) *os.File {
	t.Helper()
	if owned, ok := file.(*ownedActiveFile); ok {
		return owned.File
	}
	if native, ok := file.(*os.File); ok {
		return native
	}
	t.Fatalf("active file has unexpected wrapper %T", file)
	return nil
}

type resourceStatFault struct {
	*os.File
	fault error
}

func (f *resourceStatFault) Stat() (fs.FileInfo, error) { return nil, f.fault }

func assertResourceHandlesClosed(t *testing.T, handles []*os.File) {
	t.Helper()
	for _, file := range handles {
		if file.Fd() != ^uintptr(0) {
			t.Fatalf("native handle remains open: %s", file.Name())
		}
	}
}

func assertFixtureDescriptors(t *testing.T, dir string, want int) {
	t.Helper()
	if runtime.GOOS != "linux" {
		return
	}
	const proc = "/proc/self/fd"
	entries, err := os.ReadDir(proc)
	if err != nil {
		t.Fatal(err)
	}
	var matched []string
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(proc, entry.Name()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if strings.HasPrefix(target, dir+string(os.PathSeparator)) {
			matched = append(matched, target)
		}
	}
	if len(matched) != want {
		t.Fatalf("native fixture descriptors = %v, want %d", matched, want)
	}
}
