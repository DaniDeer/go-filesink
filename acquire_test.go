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

func testDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAcquireInvalidConfig(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	configs := map[string]Config{
		"empty":            {},
		"negative size":    {Filename: path, MaxBytes: -1},
		"negative count":   {Filename: path, Retention: RetentionPolicy{MaxBackups: -1}},
		"negative age":     {Filename: path, Retention: RetentionPolicy{MaxAge: -time.Second}},
		"negative bytes":   {Filename: path, Retention: RetentionPolicy{MaxTotalBytes: -1}},
		"rotation pending": {Filename: path, MaxBytes: 1},
		"count pending":    {Filename: path, Retention: RetentionPolicy{MaxBackups: 1}},
		"age pending":      {Filename: path, Retention: RetentionPolicy{MaxAge: time.Second}},
		"bytes pending":    {Filename: path, Retention: RetentionPolicy{MaxTotalBytes: 1}},
		"gzip pending":     {Filename: path, Gzip: true},
	}
	for name, config := range configs {
		t.Run(name, func(t *testing.T) {
			file, _, _, err := acquire(config, nil)
			if file != nil || !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("acquire = (%v, %v), want no handle and fs.ErrInvalid", file, err)
			}
		})
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("invalid configuration affected active path: %v", err)
	}
}

func TestAcquireAppendAndCreate(t *testing.T) {
	dir := testDir(t)
	t.Chdir(dir)
	file, path, size, err := acquire(Config{Filename: "active"}, openOSFile)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "active") || size != 0 {
		t.Errorf("created file path = %q, size = %d", path, size)
	}
	writeAndClose(t, file, "seed")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	file, _, size, err = acquire(Config{Filename: path}, openOSFile)
	if err != nil {
		t.Fatal(err)
	}
	after, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if size != 4 || !os.SameFile(before, after) {
		t.Errorf("reacquired file size = %d, same identity = %t", size, os.SameFile(before, after))
	}
	writeAndClose(t, file, "+suffix")
	assertContents(t, dir, "active", "seed+suffix")
}

func TestAcquireInvalidPaths(t *testing.T) {
	dir := testDir(t)
	regular := filepath.Join(dir, "regular")
	if err := os.WriteFile(regular, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		path string
		want error
	}{
		"directory target":   {dir, fs.ErrInvalid},
		"missing parent":     {filepath.Join(dir, "missing", "active"), fs.ErrNotExist},
		"file parent":        {filepath.Join(regular, "active"), fs.ErrInvalid},
		"trailing separator": {regular + string(os.PathSeparator), fs.ErrInvalid},
		"missing component before dot dot": {
			filepath.Join(dir, "missing") + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "regular",
			fs.ErrNotExist,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			file, _, _, err := acquire(Config{Filename: tc.path}, nil)
			if file != nil || !errors.Is(err, tc.want) {
				t.Fatalf("acquire = (%v, %v), want no handle and %v", file, err, tc.want)
			}
			var pathErr *fs.PathError
			if !errors.As(err, &pathErr) {
				t.Fatalf("acquisition error lacks path context: %v", err)
			}
		})
	}
	assertContents(t, dir, "regular", "keep")
}

func TestAcquireSymlinks(t *testing.T) {
	dir := testDir(t)
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(target, "active")
	if err := os.WriteFile(active, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(dir, "parent-link")
	aliasFile := filepath.Join(dir, "file-link")
	dangling := filepath.Join(dir, "dangling")
	for link, dest := range map[string]string{
		aliasDir: target, aliasFile: active, dangling: filepath.Join(dir, "missing"),
	} {
		if err := os.Symlink(dest, link); err != nil {
			if symlinksUnavailable(err) {
				t.Skipf("symlink fixture unavailable: %v", err)
			}
			t.Fatal(err)
		}
	}
	sep := string(os.PathSeparator)
	for _, path := range []string{aliasFile, dangling, filepath.Join(aliasDir, "active"), aliasDir + sep + ".." + sep + "active"} {
		file, _, _, err := acquire(Config{Filename: path}, nil)
		if file != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("acquire(%q) = (%v, %v), want no handle and fs.ErrInvalid", path, file, err)
		}
	}
	assertContents(t, target, "active", "keep")
}

func TestAcquireExclusiveCollision(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	open := func(name string, flag int, mode fs.FileMode) (activeFile, error) {
		if flag&os.O_EXCL == 0 || flag&os.O_CREATE == 0 || flag&os.O_TRUNC != 0 {
			t.Fatalf("unexpected create flags: %#x", flag)
		}
		if err := os.WriteFile(path, []byte("new occupant"), 0o600); err != nil {
			t.Fatal(err)
		}
		return openOSFile(name, flag, mode)
	}
	file, _, _, err := acquire(Config{Filename: path}, open)
	if file != nil || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("acquire = (%v, %v), want exclusive-create conflict", file, err)
	}
	assertContents(t, dir, "active", "new occupant")
}

func TestAcquirePreservesStatAndCleanupErrors(t *testing.T) {
	dir := testDir(t)
	fault := errors.New("stat fault")
	cleanup := errors.New("close fault")
	handle := &acquisitionFault{statErr: fault, closeErr: cleanup}
	open := func(string, int, fs.FileMode) (activeFile, error) { return handle, nil }
	file, _, _, err := acquire(Config{Filename: filepath.Join(dir, "active")}, open)
	if file != nil || !errors.Is(err, fault) || !errors.Is(err, cleanup) || handle.closes != 1 {
		t.Fatalf("acquire = (%v, %v), close calls = %d", file, err, handle.closes)
	}
}

func TestAcquireRejectsReplacementAndClosesHandle(t *testing.T) {
	dir := testDir(t)
	path := filepath.Join(dir, "active")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	var opened activeFile
	open := func(name string, flag int, mode fs.FileMode) (activeFile, error) {
		if err := os.Rename(path, filepath.Join(dir, "original")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
			t.Fatal(err)
		}
		var err error
		opened, err = openOSFile(name, flag, mode)
		return opened, err
	}
	file, _, _, err := acquire(Config{Filename: path}, open)
	if file != nil {
		t.Errorf("acquire returned the replacement handle")
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	}
	if !errors.Is(err, fs.ErrInvalid) || opened == nil {
		t.Fatalf("acquire = (%v, %v), want identity mismatch after opening", file, err)
	}
	// Stat on a closed handle can return a native invalid-handle error on Windows.
	if _, err := opened.Stat(); err == nil {
		t.Fatal("rejected handle is still open")
	}
	assertContents(t, dir, "active", "replacement")
	assertContents(t, dir, "original", "original")
}

func TestAcquirePreservesOpenError(t *testing.T) {
	path := filepath.Join(testDir(t), "active")
	fault := &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	open := func(string, int, fs.FileMode) (activeFile, error) { return nil, fault }
	file, _, _, err := acquire(Config{Filename: path}, open)
	if file != nil || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("acquire = (%v, %v), want permission error", file, err)
	}
}

type acquisitionFault struct {
	activeFile
	statErr  error
	closeErr error
	closes   int
}

func (f *acquisitionFault) Stat() (fs.FileInfo, error) { return nil, f.statErr }
func (f *acquisitionFault) Close() error {
	f.closes++
	return f.closeErr
}

func writeAndClose(t *testing.T, file io.WriteCloser, data string) {
	t.Helper()
	n, err := file.Write([]byte(data))
	closeErr := file.Close()
	if err != nil || n != len(data) || closeErr != nil {
		t.Fatalf("write = (%d, %v), close = %v", n, err, closeErr)
	}
}

func assertContents(t *testing.T, dir, name, want string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := root.ReadFile(name)
	if err := errors.Join(readErr, root.Close()); err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("%s contains %q, want %q", name, data, want)
	}
}
