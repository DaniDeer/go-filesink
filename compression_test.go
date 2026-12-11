package filesink

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var compressed bytes.Buffer
	encoder := gzip.NewWriter(&compressed)
	_, err := encoder.Write(data)
	if err := errors.Join(err, encoder.Close()); err != nil {
		t.Fatal(err)
	}
	return compressed.Bytes()
}

func assertDecoded(t *testing.T, dir string, want []byte) {
	t.Helper()
	got := readGzipArchive(t, dir, int64(len(want))+1)
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded bytes differ: length %d, want %d", len(got), len(want))
	}
}

func readGzipArchive(t *testing.T, dir string, limit int64) []byte {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	compressed, err := root.ReadFile(gzipArchive)
	if err := errors.Join(err, root.Close()); err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(io.LimitReader(reader, limit))
	if err := errors.Join(readErr, reader.Close()); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMaintainCompressesRotatedBinaryArchive(t *testing.T) {
	dir := testDir(t)
	active := filepath.Join(dir, "active")
	sink, err := Open(Config{Filename: active, Gzip: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	var hash [32]byte
	data := make([]byte, 0, 512*1024)
	for len(data) < cap(data) {
		hash = sha256.Sum256(hash[:])
		data = append(data, hash[:]...)
	}
	if n, err := sink.Write(data); err != nil || n != len(data) {
		t.Fatalf("write = (%d, %v)", n, err)
	}
	if err := sink.Rotate(); err != nil {
		t.Fatal(err)
	}
	root := archiveDir(active)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var segment string
	for _, entry := range entries {
		if entry.IsDir() {
			segment = filepath.Join(root, entry.Name())
		}
	}
	assertArchives(t, dir, string(data))
	beforeActive, err := activeIdentity(active)
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertDecoded(t, segment, data)
	if _, err := verifyIdentity(active, beforeActive); err != nil {
		t.Fatal(err)
	}
	assertContents(t, dir, "active", "")
	want := []string{"./", gzipArchive}
	if got := archiveInventory(t, segment); !slices.Equal(got, want) {
		t.Fatalf("archive inventory = %v, want %v", got, want)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertDecoded(t, segment, data)
	if got := archiveInventory(t, segment); !slices.Equal(got, want) {
		t.Fatalf("repeat inventory = %v, want %v", got, want)
	}
}

func TestMaintainRecoversPublishedArchiveWithGzipDisabled(t *testing.T) {
	sink, dir, root := retentionFixture(t, RetentionPolicy{})
	raw := "original\x00bytes\xFF"
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: raw, gzipArchive: string(gzipBytes(t, []byte(raw))),
	})
	if err := os.Link(filepath.Join(segment, gzipArchive), filepath.Join(segment, gzipStage)); err != nil {
		t.Fatal(err)
	}
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertDecoded(t, segment, []byte(raw))
	assertContents(t, dir, "active", "active bytes")
	if got := archiveInventory(t, segment); !slices.Equal(got, []string{"./", gzipArchive}) {
		t.Fatalf("remaining archive entries: %v", got)
	}
}

func TestMaintainRejectsAmbiguousCompressedData(t *testing.T) {
	raw := "source data"
	valid := gzipBytes(t, []byte(raw))
	checksum := bytes.Clone(valid)
	checksum[len(checksum)-8] ^= 0x80
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"invalid header", []byte("not a gzip member")},
		{"truncated", valid[:len(valid)-1]},
		{"bad checksum", checksum},
		{"different same length", gzipBytes(t, []byte("other bytes"))},
		{"larger decoded size", gzipBytes(t, []byte(raw+"extra"))},
		{"trailing data", append(bytes.Clone(valid), 0)},
		{"extra member", append(bytes.Clone(valid), gzipBytes(t, nil)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
			older := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: "preserve"})
			segment := retentionSegment(t, root, 2, time.Now(), map[string]string{
				rawArchive: raw, gzipArchive: string(tc.data),
			})
			if tc.name == "bad checksum" {
				if err := os.Link(filepath.Join(segment, gzipArchive), filepath.Join(segment, gzipStage)); err != nil {
					t.Fatal(err)
				}
			}
			if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) || errors.Is(err, ErrFailed) {
				t.Fatalf("maintenance = %v, want an ambiguous gzip error", err)
			}
			assertContents(t, segment, rawArchive, raw)
			assertContents(t, segment, gzipArchive, string(tc.data))
			if tc.name == "bad checksum" {
				assertContents(t, segment, gzipStage, string(tc.data))
			}
			assertContents(t, older, rawArchive, "preserve")
			assertContents(t, dir, "active", "active bytes")
		})
	}
}

func TestCompressionComparisonStopsAfterOneExcessByte(t *testing.T) {
	raw := []byte("expected")
	decoded := bytes.NewReader(bytes.Repeat(raw, 16))
	capacity := decoded.Len()
	if err := compareGzipMember(bytes.NewReader(raw), decoded, bufio.NewReader(bytes.NewReader(nil)), int64(len(raw))); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("comparison = %v, want excess decoded bytes rejected", err)
	}
	if consumed := capacity - decoded.Len(); consumed != len(raw)+1 {
		t.Fatalf("comparison consumed %d bytes beyond a %d-byte source", consumed, len(raw))
	}
}

func TestMaintainPreservesStageWithoutRaw(t *testing.T) {
	for _, withPublished := range []bool{false, true} {
		sink, dir, root := retentionFixture(t, RetentionPolicy{MaxBackups: 1})
		payload := gzipBytes(t, []byte("orphaned gzip"))
		segment := retentionSegment(t, root, 1, time.Now(), map[string]string{gzipStage: string(payload)})
		if withPublished {
			if err := os.Link(filepath.Join(segment, gzipStage), filepath.Join(segment, gzipArchive)); err != nil {
				t.Fatal(err)
			}
		}
		inventory := archiveInventory(t, segment)
		if err := sink.Maintain(); !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("maintenance = %v, want an ambiguous archive error", err)
		}
		assertContents(t, segment, gzipStage, string(payload))
		assertContents(t, dir, "active", "active bytes")
		if got := archiveInventory(t, segment); !slices.Equal(got, inventory) {
			t.Fatalf("orphaned stage inventory = %v, want %v", got, inventory)
		}
	}
}

func TestCompressionRetentionUsesPublishedSize(t *testing.T) {
	payload := bytes.Repeat([]byte("repeat\x00"), 4096)
	budget := int64(len(gzipBytes(t, payload)))
	sink, dir, root := retentionFixture(t, RetentionPolicy{MaxTotalBytes: budget})
	sink.gzip = true
	first := retentionSegment(t, root, 1, time.Now(), map[string]string{rawArchive: string(payload)})
	second := retentionSegment(t, root, 2, time.Now(), map[string]string{rawArchive: string(payload)})
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(first); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("oldest archive after maintenance: %v", err)
	}
	info, err := os.Stat(filepath.Join(second, gzipArchive))
	if err != nil || info.Size() != budget {
		t.Fatalf("published archive = %v, %v, want %d bytes", info, err, budget)
	}
	assertDecoded(t, second, payload)
	assertContents(t, dir, "active", "active bytes")
}

func TestMaintenancePreservesRawWhenGzipDisabled(t *testing.T) {
	sink, _, root := retentionFixture(t, RetentionPolicy{})
	segment := retentionSegment(t, root, 1, time.Now(), map[string]string{
		rawArchive: "raw file", gzipStage: "interrupted stage",
	})
	if err := sink.Maintain(); err != nil {
		t.Fatal(err)
	}
	assertContents(t, segment, rawArchive, "raw file")
	if got := archiveInventory(t, segment); !slices.Equal(got, []string{"./", rawArchive}) {
		t.Fatalf("archive inventory after recovery: %v", got)
	}
}
