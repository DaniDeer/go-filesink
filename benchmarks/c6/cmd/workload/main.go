// gfs-c6 privately compares the verified Alternative A and C product trees.
// It depends only on the Go standard library and the local go-filesink module.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	fsink "github.com/DaniDeer/go-filesink"
)

type sink interface {
	io.Writer
	Close() error
}
type rotater interface{ Rotate() error }
type maintainer interface{ Maintain() error }
type syncer interface{ Sync() error }
type result struct {
	Time                    string  `json:"time_utc"`
	Backend                 string  `json:"backend"`
	Workload                string  `json:"workload"`
	Rep                     int     `json:"rep"`
	GOMAXPROCS              int     `json:"gomaxprocs"`
	RecordBytes             int     `json:"record_bytes,omitempty"`
	Producers               int     `json:"producers,omitempty"`
	Buffered                bool    `json:"buffered,omitempty"`
	Ops                     int64   `json:"ops"`
	Bytes                   int64   `json:"bytes"`
	Offered                 int64   `json:"offered,omitempty"`
	Dropped                 int64   `json:"dropped,omitempty"`
	Failed                  int64   `json:"failed"`
	ElapsedNS               int64   `json:"elapsed_ns"`
	OpsSec                  float64 `json:"ops_per_second"`
	MiBSec                  float64 `json:"mib_per_second"`
	P50                     int64   `json:"write_p50_ns,omitempty"`
	P95                     int64   `json:"write_p95_ns,omitempty"`
	P99                     int64   `json:"write_p99_ns,omitempty"`
	Max                     int64   `json:"write_max_ns,omitempty"`
	Samples                 int     `json:"latency_samples,omitempty"`
	MaintNS                 int64   `json:"maintenance_ns,omitempty"`
	RotateNS                int64   `json:"rotation_ns,omitempty"`
	RotationP50             int64   `json:"rotation_p50_ns,omitempty"`
	RotationP95             int64   `json:"rotation_p95_ns,omitempty"`
	RotationP99             int64   `json:"rotation_p99_ns,omitempty"`
	RotationMax             int64   `json:"rotation_max_ns,omitempty"`
	RotationSamples         int     `json:"rotation_samples,omitempty"`
	SyncNS                  int64   `json:"sync_ns,omitempty"`
	Alloc                   uint64  `json:"allocated_bytes,omitempty"`
	Allocs                  uint64  `json:"allocations,omitempty"`
	HeapSys                 uint64  `json:"heap_sys_bytes,omitempty"`
	RSSKiB                  int64   `json:"rss_kib,omitempty"`
	FDs                     int     `json:"fd_count,omitempty"`
	GoroutinesBefore        int     `json:"goroutines_before,omitempty"`
	GoroutinesAfter         int     `json:"goroutines_after,omitempty"`
	CPUTimeNS               int64   `json:"process_cpu_ns,omitempty"`
	PeakRSSKiB              int64   `json:"peak_rss_kib,omitempty"`
	ActiveBytes             int64   `json:"active_bytes,omitempty"`
	ArchiveBytes            int64   `json:"archive_bytes,omitempty"`
	StageBytes              int64   `json:"stage_bytes,omitempty"`
	ArchiveCount            int     `json:"archive_count,omitempty"`
	PolicyDeletedRecords    int64   `json:"policy_deleted_records,omitempty"`
	PeakDiskBytes           int64   `json:"peak_disk_bytes,omitempty"`
	PeakStageBytes          int64   `json:"peak_stage_bytes,omitempty"`
	MaintenanceWriteP95     int64   `json:"maintenance_write_p95_ns,omitempty"`
	MaintenanceWriteP99     int64   `json:"maintenance_write_p99_ns,omitempty"`
	MaintenanceWriteSamples int     `json:"maintenance_write_samples,omitempty"`
	TotalCycleNS            int64   `json:"total_cycle_ns,omitempty"`
	AcceptedWrites          int64   `json:"accepted_writes,omitempty"`
	AcceptedBytes           int64   `json:"accepted_bytes,omitempty"`
	Integrity               string  `json:"integrity"`
	Error                   string  `json:"error,omitempty"`
	Notes                   string  `json:"notes,omitempty"`
}

var backend, out, mode string
var reps, count int
var payloadSize int64

func main() {
	flag.StringVar(&backend, "backend", "sink", "sink or os-file")
	flag.StringVar(&out, "out", "raw.jsonl", "JSONL output")
	flag.StringVar(&mode, "mode", "all", "append, slog, lifecycle, rotation, compression, recovery, scaling, sustained, all")
	flag.IntVar(&reps, "reps", 5, "repetitions")
	flag.IntVar(&count, "count", 1000, "writes per producer")
	flag.Int64Var(&payloadSize, "size", 100<<20, "archive payload bytes")
	flag.Parse()
	if reps < 1 || count < 1 {
		panic("reps and count must be positive")
	}
	f, e := os.Create(out)
	must(e)
	defer f.Close()
	enc := json.NewEncoder(f)
	emit := func(r result) {
		r.Time = time.Now().UTC().Format(time.RFC3339Nano)
		r.Backend = backend
		r.GOMAXPROCS = runtime.GOMAXPROCS(0)
		must(enc.Encode(r))
	}
	run := func(name string, fn func(int, func(result))) {
		if mode == "all" || mode == name {
			fn(reps, emit)
		}
	}
	run("append", func(n int, e func(result)) { runWriteMatrix(n, e, false) })
	run("slog", func(n int, e func(result)) { runWriteMatrix(n, e, true) })
	run("sync", runSync)
	run("lifecycle", runLifecycle)
	run("rotation", runRotation)
	run("compression", runCompression)
	run("openloop", runOpenLoop)
	run("recovery", runRecovery)
	run("scaling", runScaling)
	run("sustained", runSustained)
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func openSink(path string, max int64, gz bool, ret fsink.RetentionPolicy) (sink, error) {
	if backend == "os-file" {
		if max > 0 || gz || ret != (fsink.RetentionPolicy{}) {
			return nil, errors.New("os-file baseline does not provide sink maintenance")
		}
		return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	}
	return fsink.Open(fsink.Config{Filename: path, MaxBytes: max, Gzip: gz, Retention: ret})
}
func temp() string { d, e := os.MkdirTemp("", "gfs-c6-"); must(e); return d }
func cleanup(d string) {
	if e := os.RemoveAll(d); e != nil {
		fmt.Fprintln(os.Stderr, "cleanup", e)
	}
}
func writeAll(w io.Writer, p []byte) error {
	n, e := w.Write(p)
	if e == nil && n != len(p) {
		e = io.ErrShortWrite
	}
	return e
}
func percentile(v []int64, p float64) int64 {
	if len(v) == 0 {
		return 0
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	ix := int(float64(len(v)-1)*p + 0.5)
	if ix >= len(v) {
		ix = len(v) - 1
	}
	return v[ix]
}
func dist(s *result, lat []int64) {
	s.Samples = len(lat)
	cp := append([]int64(nil), lat...)
	s.P50 = percentile(cp, .50)
	cp = append(cp[:0], lat...)
	s.P95 = percentile(cp, .95)
	cp = append(cp[:0], lat...)
	s.P99 = percentile(cp, .99)
	for _, v := range lat {
		if v > s.Max {
			s.Max = v
		}
	}
}
func stats(s *result, elapsed time.Duration, ops, bytes int64) {
	s.ElapsedNS = elapsed.Nanoseconds()
	s.Ops = ops
	s.Bytes = bytes
	if elapsed > 0 {
		s.OpsSec = float64(ops) / elapsed.Seconds()
		s.MiBSec = float64(bytes) / (1 << 20) / elapsed.Seconds()
	}
}
func resources(s *result, before runtime.MemStats, gr int) {
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	s.Alloc = after.TotalAlloc - before.TotalAlloc
	s.Allocs = after.Mallocs - before.Mallocs
	s.HeapSys = after.HeapSys
	s.GoroutinesBefore = gr
	s.GoroutinesAfter = runtime.NumGoroutine()
	s.RSSKiB = readRSS()
	s.PeakRSSKiB = readRSSKey("VmHWM")
	s.FDs = fdCount()
}
func readRSS() int64 { return readRSSKey("VmRSS") }
func readRSSKey(key string) int64 {
	b, _ := os.ReadFile("/proc/self/status")
	for _, ln := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(ln, key+":") {
			f := strings.Fields(ln)
			if len(f) > 1 {
				n, _ := strconv.ParseInt(f[1], 10, 64)
				return n
			}
		}
	}
	return 0
}
func cpuNow() int64 {
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
		return 0
	}
	return u.Utime.Nano() + u.Stime.Nano()
}
func fdCount() int { e, _ := os.ReadDir("/proc/self/fd"); return len(e) }
func record(size, p, i int) []byte {
	prefix := []byte(fmt.Sprintf("p%02d-%010d", p, i))
	if len(prefix)+1 > size {
		panic("record too short")
	}
	b := make([]byte, size)
	copy(b, prefix)
	for j := len(prefix); j < size-1; j++ {
		b[j] = ' '
	}
	b[size-1] = '\n'
	return b
}

type locked struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *locked) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.w.Write(p) }

type counter struct {
	w io.Writer
	n atomic.Int64
}

func (c *counter) Write(p []byte) (int, error) { n, e := c.w.Write(p); c.n.Add(int64(n)); return n, e }
func verifyLines(root string, want int, structured bool) error {
	var lines int
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		base := d.Name()
		if base == "format" || base == "raw.gz.tmp" {
			return nil
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		var rd io.Reader = f
		if strings.HasSuffix(base, ".gz") {
			g, ge := gzip.NewReader(f)
			if ge != nil {
				f.Close()
				return ge
			}
			rd = g
		}
		b, re := io.ReadAll(rd)
		ce := f.Close()
		if re != nil {
			return re
		}
		if ce != nil {
			return ce
		}
		for _, ln := range bytes.Split(b, []byte{'\n'}) {
			if len(ln) == 0 {
				continue
			}
			lines++
			var id string
			if structured {
				var row map[string]any
				if er := json.Unmarshal(ln, &row); er != nil {
					return er
				}
				id = fmt.Sprintf("%v/%v", row["producer"], row["sequence"])
			} else {
				if len(ln) < 14 {
					return fmt.Errorf("short record")
				}
				id = string(ln[:14])
			}
			if seen[id] {
				return fmt.Errorf("duplicate record %q", id)
			}
			seen[id] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if lines != want {
		return fmt.Errorf("found %d records, want %d", lines, want)
	}
	return nil
}
func verifyPlainLines(path string, want int) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	lines := bytes.Split(bytes.TrimSuffix(b, []byte{'\n'}), []byte{'\n'})
	if want == 0 && len(b) == 0 {
		return nil
	}
	if len(lines) != want {
		return fmt.Errorf("active contains %d records, want %d", len(lines), want)
	}
	seen := map[string]bool{}
	for _, line := range lines {
		if len(line) < 14 {
			return fmt.Errorf("short active record")
		}
		id := string(line[:14])
		if seen[id] {
			return fmt.Errorf("duplicate active record %s", id)
		}
		seen[id] = true
	}
	return nil
}
func archiveSizes(root string) (active, archives, stage int64, n int) {
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return nil
		}
		i, x := d.Info()
		if x != nil {
			return nil
		}
		switch d.Name() {
		case "raw.gz.tmp":
			stage += i.Size()
		case "raw", "raw.gz":
			archives += i.Size()
			if d.Name() == "raw" || d.Name() == "raw.gz" {
				n++
			}
		default:
			if d.Name() != "format" {
				active += i.Size()
			}
		}
		return nil
	})
	return
}
func writePayload(w io.Writer, n int64, compressible bool) error {
	buf := make([]byte, 64<<10)
	var seed [32]byte
	copy(seed[:], []byte("gfs-c6-fixed-seed"))
	r := rand.New(rand.NewChaCha8(seed))
	pattern := []byte{}
	if compressible {
		prefix := `{"level":"info","service":"synthetic","message":"`
		suffix := `"}` + "\n"
		filler := 256 - len(prefix) - len(suffix)
		pattern = []byte(prefix + strings.Repeat("x", filler) + suffix)
		if len(pattern) != 256 {
			return fmt.Errorf("invalid synthetic JSON line length %d", len(pattern))
		}
	}
	offset := 0
	for n > 0 {
		k := int64(len(buf))
		if n < k {
			k = n
		}
		if compressible {
			for i := 0; i < int(k); i++ {
				buf[i] = pattern[(offset+i)%len(pattern)]
			}
			offset += int(k)
		} else {
			for i := 0; i < int(k); {
				v := r.Uint64()
				for j := 0; j < 8 && i < int(k); j++ {
					buf[i] = byte(v >> (8 * j))
					i++
				}
			}
		}
		if e := writeAll(w, buf[:k]); e != nil {
			return e
		}
		n -= k
	}
	return nil
}
func runWriteMatrix(n int, emit func(result), structured bool) {
	for rep := 0; rep < n; rep++ {
		for _, size := range []int{512, 1024, 4096} {
			for _, prods := range []int{1, 4, 16} {
				for _, buffered := range []bool{false, true} {
					d := temp()
					path := filepath.Join(d, "active.log")
					w, e := openSink(path, 0, false, fsink.RetentionPolicy{})
					if e != nil {
						cleanup(d)
						panic(e)
					}
					cw := &counter{w: w}
					var writer io.Writer = cw
					if buffered {
						writer = &locked{w: bufio.NewWriterSize(cw, 8192)}
					}
					var bw *bufio.Writer
					if buffered {
						bw = writer.(*locked).w.(*bufio.Writer)
					}
					handler := slog.New(slog.NewJSONHandler(writer, nil))
					lat := make([]int64, 0, prods*count)
					var lm sync.Mutex
					var fails atomic.Int64
					var wg sync.WaitGroup
					var before runtime.MemStats
					runtime.ReadMemStats(&before)
					gr := runtime.NumGoroutine()
					cpuStart := cpuNow()
					start := time.Now()
					for p := 0; p < prods; p++ {
						wg.Add(1)
						go func(p int) {
							defer wg.Done()
							for i := 0; i < count; i++ {
								t := time.Now()
								var err error
								if structured {
									rec := slog.NewRecord(time.Unix(0, 0), slog.LevelInfo, "synthetic", 0)
									rec.AddAttrs(slog.Int("producer", p), slog.Int("sequence", i), slog.String("payload", strings.Repeat("x", max(0, size-100))))
									err = handler.Handler().Handle(context.Background(), rec)
								} else {
									err = writeAll(writer, record(size, p, i))
								}
								dt := time.Since(t).Nanoseconds()
								lm.Lock()
								lat = append(lat, dt)
								lm.Unlock()
								if err != nil {
									fails.Add(1)
								}
							}
						}(p)
					}
					wg.Wait()
					if bw != nil {
						if e := bw.Flush(); e != nil {
							fails.Add(1)
						}
					}
					elapsed := time.Since(start)
					closeErr := w.Close()
					var r result
					r.Workload = map[bool]string{false: "append", true: "slog-json"}[structured]
					r.Rep = rep
					r.RecordBytes = size
					r.Producers = prods
					r.Buffered = buffered
					r.Failed = fails.Load()
					if closeErr != nil {
						r.Error = closeErr.Error()
					}
					stats(&r, elapsed, int64(prods*count), cw.n.Load())
					dist(&r, lat)
					resources(&r, before, gr)
					r.CPUTimeNS = cpuNow() - cpuStart
					if r.Failed == 0 && r.Error == "" {
						if e := verifyLines(d, prods*count, structured); e == nil {
							r.Integrity = "PASS"
						} else {
							r.Integrity = "FAIL"
							r.Error = e.Error()
						}
					} else {
						r.Integrity = "NOT VERIFIED"
					}
					emit(r)
					cleanup(d)
				}
			}
		}
	}
}
func runSync(n int, emit func(result)) {
	for rep := 0; rep < n; rep++ {
		d := temp()
		p := filepath.Join(d, "active")
		w, e := openSink(p, 0, false, fsink.RetentionPolicy{})
		must(e)
		sy, ok := w.(syncer)
		if !ok {
			w.Close()
			cleanup(d)
			continue
		}
		var lat []int64
		var fail int64
		start := time.Now()
		for i := 0; i < 1000; i++ {
			if e := writeAll(w, []byte("sync-record\n")); e != nil {
				fail++
			}
			t := time.Now()
			if e := sy.Sync(); e != nil {
				fail++
			}
			lat = append(lat, time.Since(t).Nanoseconds())
		}
		elapsed := time.Since(start)
		if e := w.Close(); e != nil {
			fail++
		}
		var r result
		r.Workload = "write-plus-explicit-sync-1000"
		r.Failed = fail
		stats(&r, elapsed, 1000, 13000)
		dist(&r, lat)
		if fail == 0 {
			r.Integrity = "PASS"
		} else {
			r.Integrity = "FAIL"
		}
		emit(r)
		cleanup(d)
	}
}
func runLifecycle(n int, emit func(result)) {
	for rep := 0; rep < n; rep++ {
		d := temp()
		p := filepath.Join(d, "active")
		before := runtime.NumGoroutine()
		start := time.Now()
		fail := int64(0)
		for i := 0; i < 1000; i++ {
			s, e := fsink.Open(fsink.Config{Filename: p})
			if e != nil {
				fail++
				break
			}
			_, e = s.Write([]byte("x\n"))
			if e != nil {
				fail++
			}
			if e = s.Close(); e != nil {
				fail++
			}
		}
		elapsed := time.Since(start)
		after := runtime.NumGoroutine()
		var r result
		r.Workload = "open-write-close-1000"
		r.Failed = fail
		r.GoroutinesBefore = before
		r.GoroutinesAfter = after
		stats(&r, elapsed, 1000, 2000)
		if fail == 0 {
			r.Integrity = "PASS"
		} else {
			r.Integrity = "FAIL"
		}
		emit(r)
		cleanup(d)
	}
}
func runRotation(n int, emit func(result)) {
	if backend == "os-file" {
		return
	}
	for rep := 0; rep < n; rep++ {
		for _, automatic := range []bool{false, true} {
			d := temp()
			path := filepath.Join(d, "active")
			s, err := fsink.Open(fsink.Config{Filename: path, MaxBytes: 1 << 20})
			must(err)
			writeLat := make([]int64, 0, 768)
			rotateLat := make([]int64, 0, 8)
			var failed int64
			var accepted int64
			start := time.Now()
			for i := 0; i < 768; i++ {
				b := record(4096, 0, i)
				t := time.Now()
				nn, e := s.Write(b)
				dt := time.Since(t).Nanoseconds()
				writeLat = append(writeLat, dt)
				if e != nil || nn != len(b) {
					failed++
				} else {
					accepted += int64(nn)
				}
				if !automatic && i%128 == 127 {
					t = time.Now()
					e = s.Rotate()
					rotateLat = append(rotateLat, time.Since(t).Nanoseconds())
					if e != nil {
						failed++
					}
				}
				if automatic && i > 0 && i%256 == 0 {
					rotateLat = append(rotateLat, dt)
				}
			}
			elapsed := time.Since(start)
			if e := s.Close(); e != nil {
				failed++
			}
			if e := verifyLines(d, 768, false); e != nil {
				failed++
			}
			var r result
			r.Workload = map[bool]string{false: "manual-rotation-4k", true: "automatic-rotation-1MiB-threshold"}[automatic]
			r.Rep = rep
			r.Failed = failed
			stats(&r, elapsed, 768, accepted)
			dist(&r, writeLat)
			r.RotationSamples = len(rotateLat)
			if len(rotateLat) > 0 {
				cp := append([]int64(nil), rotateLat...)
				r.RotationP50 = percentile(cp, .50)
				cp = append(cp[:0], rotateLat...)
				r.RotationP95 = percentile(cp, .95)
				cp = append(cp[:0], rotateLat...)
				r.RotationP99 = percentile(cp, .99)
				for _, v := range rotateLat {
					r.RotateNS += v
					if v > r.RotationMax {
						r.RotationMax = v
					}
				}
				r.RotateNS /= int64(len(rotateLat))
			}
			if failed == 0 {
				r.Integrity = "PASS"
			} else {
				r.Integrity = "FAIL"
			}
			emit(r)
			cleanup(d)
		} // Consumer threshold crossing: fill exactly 100 MiB outside the timed interval, then time the first record that must rotate.
		d := temp()
		path := filepath.Join(d, "active")
		s, e := fsink.Open(fsink.Config{Filename: path, MaxBytes: 100 << 20})
		must(e)
		h := sha256.New()
		if e = writePayload(io.MultiWriter(s, h), 100<<20, false); e != nil {
			panic(e)
		}
		want := hex.EncodeToString(h.Sum(nil))
		b := record(512, 0, rep)
		t := time.Now()
		nn, e := s.Write(b)
		elapsed := time.Since(t)
		failed := int64(0)
		if e != nil || nn != len(b) {
			failed++
		}
		if e = s.Close(); e != nil {
			failed++
		}
		var r result
		r.Workload = "automatic-rotation-100MiB-threshold"
		r.Rep = rep
		r.Failed = failed
		r.RotateNS = elapsed.Nanoseconds()
		stats(&r, elapsed, 1, int64(max(0, nn)))
		r.RotationSamples = 1
		r.RotationP50 = elapsed.Nanoseconds()
		r.RotationP95 = elapsed.Nanoseconds()
		r.RotationP99 = elapsed.Nanoseconds()
		r.RotationMax = elapsed.Nanoseconds()
		if e := verifyRawArchive(d, want); e != nil {
			r.Integrity = "FAIL"
			r.Error = e.Error()
		} else if e := verifyPlainLines(path, 1); e != nil {
			r.Integrity = "FAIL"
			r.Error = e.Error()
		} else if failed == 0 {
			r.Integrity = "PASS"
		}
		emit(r)
		cleanup(d)

	}
}
func verifyRawArchive(root, wantHash string) error {
	p := findRaw(root)
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	h := sha256.New()
	_, e = io.Copy(h, f)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if hex.EncodeToString(h.Sum(nil)) != wantHash {
		return fmt.Errorf("raw archive SHA-256 mismatch")
	}
	return nil
}
func updateMax(v *atomic.Int64, n int64) {
	for old := v.Load(); n > old; old = v.Load() {
		if v.CompareAndSwap(old, n) {
			return
		}
	}
}
func observeDisk(root string, stop <-chan struct{}, peakDisk, peakStage *atomic.Int64) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				a, b, c, _ := archiveSizes(root)
				updateMax(peakDisk, a+b+c)
				updateMax(peakStage, c)
			}
		}
	}()
	return done
}
func hasStage(root string) bool {
	found := false
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e == nil && !d.IsDir() && d.Name() == "raw.gz.tmp" {
			found = true
			return filepath.SkipAll
		}
		return e
	})
	return found
}
func waitForStage(root string, timeout time.Duration) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		if hasStage(root) {
			return true
		}
		select {
		case <-deadline.C:
			return false
		case <-tick.C:
		}
	}
}
func runCompression(n int, emit func(result)) {
	if backend == "os-file" {
		return
	}
	for rep := 0; rep < n; rep++ {
		for _, size := range []int64{8 << 20, 25 << 20, 100 << 20} {
			for _, compressible := range []bool{true, false} {
				for _, producers := range []int{1, 4} {
					d := temp()
					path := filepath.Join(d, "active")
					s, e := fsink.Open(fsink.Config{Filename: path, Gzip: true})
					must(e)
					rawHash := sha256.New()
					if e = writePayload(io.MultiWriter(s, rawHash), size, compressible); e != nil {
						panic(e)
					}
					wantHash := hex.EncodeToString(rawHash.Sum(nil))
					must(s.Rotate())
					var lat []int64
					var latMu sync.Mutex
					var failures, writes, offered atomic.Int64
					var wg sync.WaitGroup
					stop := make(chan struct{})
					var before runtime.MemStats
					runtime.ReadMemStats(&before)
					gr := runtime.NumGoroutine()
					var peakDisk, peakStage atomic.Int64
					obsStop := make(chan struct{})
					obsDone := observeDisk(d, obsStop, &peakDisk, &peakStage)
					maintDone := make(chan error, 1)
					cpuStart := cpuNow()
					start := time.Now()
					go func() { maintDone <- s.Maintain() }()
					stageSeen := waitForStage(d, 5*time.Second)
					if stageSeen {
						for p := 0; p < producers; p++ {
							wg.Add(1)
							go func(p int) {
								defer wg.Done()
								i := 0
								for {
									select {
									case <-stop:
										return
									default:
									}
									b := record(512, p, i)
									i++
									offered.Add(1)
									t := time.Now()
									nn, er := s.Write(b)
									latMu.Lock()
									lat = append(lat, time.Since(t).Nanoseconds())
									latMu.Unlock()
									if er != nil || nn != len(b) {
										failures.Add(1)
									} else {
										writes.Add(1)
									}
								}
							}(p)
						}
					}
					err := <-maintDone
					maint := time.Since(start)
					close(obsStop)
					<-obsDone
					close(stop)
					wg.Wait()
					if err != nil {
						failures.Add(1)
					}
					if !stageSeen {
						failures.Add(1)
					}
					if e = s.Close(); e != nil {
						failures.Add(1)
					}
					a, ar, st, c := archiveSizes(d)
					var r result
					r.Workload = fmt.Sprintf("compression-%dMiB-%s-%dproducers", size>>20, map[bool]string{true: "compressible-json", false: "deterministic-incompressible"}[compressible], producers)
					r.Rep = rep
					r.MaintNS = maint.Nanoseconds()
					r.CPUTimeNS = cpuNow() - cpuStart
					r.Offered = offered.Load()
					r.Failed = failures.Load()
					r.AcceptedWrites = writes.Load()
					r.AcceptedBytes = writes.Load() * 512
					r.ActiveBytes = a
					r.ArchiveBytes = ar
					r.StageBytes = st
					r.ArchiveCount = c
					r.PeakDiskBytes = peakDisk.Load()
					r.PeakStageBytes = peakStage.Load()
					r.Notes = "Writer latency samples start only after exclusive raw.gz.tmp stage is observed. Stage and filesystem sizes are sampled every 5ms; observer adds small scan overhead. Maintain completion is separately timed."
					dist(&r, lat)
					stats(&r, maint, size, size)
					resources(&r, before, gr)
					if e := verifyGzipArchives(d, size, wantHash); e != nil {
						r.Integrity = "FAIL"
						r.Error = e.Error()
					} else if e := verifyPlainLines(path, int(writes.Load())); e != nil {
						r.Integrity = "FAIL"
						r.Error = e.Error()
					} else if r.Failed == 0 {
						r.Integrity = "PASS"
					} else {
						r.Integrity = "PASS_BYTES_WITH_WRITE_ERRORS"
					}
					emit(r)
					cleanup(d)
				}
			}
		}
	}
}
func runOpenLoop(n int, emit func(result)) {
	if backend == "os-file" {
		return
	}
	for rep := 0; rep < n; rep++ {
		for _, compressible := range []bool{true, false} {
			d := temp()
			path := filepath.Join(d, "active")
			s, e := fsink.Open(fsink.Config{Filename: path, MaxBytes: 100 << 20, Gzip: true})
			must(e)
			rawHash := sha256.New()
			if e = writePayload(io.MultiWriter(s, rawHash), 100<<20, compressible); e != nil {
				panic(e)
			}
			wantHash := hex.EncodeToString(rawHash.Sum(nil))
			must(s.Rotate())
			var offered, dropped, accepted, failed atomic.Int64
			var wg sync.WaitGroup
			var latMu sync.Mutex
			lat := make([]int64, 0, 2048)
			sem := make(chan struct{}, 128)
			stop := make(chan struct{})
			var seq atomic.Int64
			var before runtime.MemStats
			runtime.ReadMemStats(&before)
			gr := runtime.NumGoroutine()
			cpuStart := cpuNow()
			maintDone := make(chan error, 1)
			start := time.Now()
			go func() { maintDone <- s.Maintain() }()
			stageSeen := waitForStage(d, 5*time.Second)
			schedDone := make(chan struct{})
			if stageSeen {
				go func() {
					defer close(schedDone)
					tick := time.NewTicker(2 * time.Millisecond)
					defer tick.Stop()
					for {
						select {
						case <-stop:
							return
						case <-tick.C:
							offered.Add(1)
							select {
							case sem <- struct{}{}:
								id := seq.Add(1)
								wg.Add(1)
								go func(id int64) {
									defer wg.Done()
									defer func() { <-sem }()
									b := record(512, 0, int(id))
									t := time.Now()
									nn, er := s.Write(b)
									latMu.Lock()
									lat = append(lat, time.Since(t).Nanoseconds())
									latMu.Unlock()
									if er != nil || nn != len(b) {
										failed.Add(1)
									} else {
										accepted.Add(1)
									}
								}(id)
							default:
								dropped.Add(1)
							}
						}
					}
				}()
			}
			err := <-maintDone
			maint := time.Since(start)
			close(stop)
			if stageSeen {
				<-schedDone
				wg.Wait()
			} else {
				failed.Add(1)
			}
			if err != nil {
				failed.Add(1)
			}
			if e = s.Close(); e != nil {
				failed.Add(1)
			}
			var r result
			r.Workload = fmt.Sprintf("open-loop-100MiB-%s-500writes-per-sec-cap128", map[bool]string{true: "compressible-json", false: "deterministic-incompressible"}[compressible])
			r.Rep = rep
			r.MaintNS = maint.Nanoseconds()
			r.CPUTimeNS = cpuNow() - cpuStart
			r.Offered = offered.Load()
			r.Dropped = dropped.Load()
			r.Failed = failed.Load()
			r.AcceptedWrites = accepted.Load()
			r.AcceptedBytes = accepted.Load() * 512
			r.Notes = "External fixed-rate ticker starts only after the staging file is observed; one due write every 2ms; at most 128 calls in flight. Stage detection polls at 1ms."
			dist(&r, lat)
			stats(&r, maint, 100<<20, 100<<20)
			resources(&r, before, gr)
			if e := verifyGzipArchives(d, 100<<20, wantHash); e != nil {
				r.Integrity = "FAIL"
				r.Error = e.Error()
			} else if e := verifyPlainLines(path, int(accepted.Load())); e != nil {
				r.Integrity = "FAIL"
				r.Error = e.Error()
			} else if r.Failed == 0 {
				r.Integrity = "PASS"
			} else {
				r.Integrity = "PASS_BYTES_WITH_WRITE_ERRORS"
			}
			emit(r)
			cleanup(d)
		}
	}
}

func verifyGzipArchives(root string, want int64, expectedHash string) error {
	found := false
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() || !strings.HasSuffix(p, "raw.gz") {
			return e
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		g, e := gzip.NewReader(f)
		if e != nil {
			f.Close()
			return e
		}
		h := sha256.New()
		n, e := io.Copy(h, g)
		ce := g.Close()
		fe := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if fe != nil {
			return fe
		}
		if n != want {
			return fmt.Errorf("decoded %d bytes want %d", n, want)
		}
		if hex.EncodeToString(h.Sum(nil)) != expectedHash {
			return fmt.Errorf("decoded content SHA-256 mismatch")
		}
		found = true
		return nil
	})
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("published gzip archive was not found")
	}
	return nil
}
func runRecovery(n int, emit func(result)) {
	if backend == "os-file" {
		return
	}
	for rep := 0; rep < n; rep++ {
		for _, size := range []int64{8 << 20, 25 << 20, 100 << 20} {
			d := temp()
			path := filepath.Join(d, "active")
			s, e := fsink.Open(fsink.Config{Filename: path, Gzip: true})
			must(e)
			payload := make([]byte, 64<<10)
			rawHash := sha256.New()
			for i := range payload {
				payload[i] = byte("recovery-fixture"[i%16])
			}
			left := size
			for left > 0 {
				k := int64(len(payload))
				if left < k {
					k = left
				}
				mustWrite(s, payload[:k])
				_, _ = rawHash.Write(payload[:k])
				left -= k
			}
			must(s.Rotate())
			raw := findRaw(d)
			must(makePublished(raw))
			var lat []int64
			var latMu sync.Mutex
			var wg sync.WaitGroup
			stop := make(chan struct{})
			var failures atomic.Int64
			var writes atomic.Int64
			var active atomic.Bool
			for p := 0; p < 4; p++ {
				wg.Add(1)
				go func(p int) {
					defer wg.Done()
					i := 0
					for {
						select {
						case <-stop:
							return
						default:
						}
						overlap := active.Load()
						t := time.Now()
						nn, er := s.Write(record(512, p, i))
						i++
						if dt := time.Since(t); overlap {
							latMu.Lock()
							lat = append(lat, dt.Nanoseconds())
							latMu.Unlock()
						}
						if er != nil || nn != 512 {
							failures.Add(1)
						} else {
							writes.Add(1)
						}
					}
				}(p)
			}
			active.Store(true)
			cpuStart := cpuNow()
			t := time.Now()
			err := s.Maintain()
			maint := time.Since(t)
			active.Store(false)
			close(stop)
			wg.Wait()
			if err != nil {
				failures.Add(1)
			}
			if e = s.Close(); e != nil {
				failures.Add(1)
			}
			var r result
			r.Workload = fmt.Sprintf("recovery-compare-%dMiB", size>>20)
			r.MaintNS = maint.Nanoseconds()
			r.CPUTimeNS = cpuNow() - cpuStart
			r.Failed = failures.Load()
			r.AcceptedWrites = writes.Load()
			r.AcceptedBytes = writes.Load() * 512
			dist(&r, lat)
			r.Notes = "Recovery fixture is a valid raw+published-gzip state; closed-loop writes overlap explicit Maintain."
			if e := verifyGzipArchives(d, size, hex.EncodeToString(rawHash.Sum(nil))); e != nil {
				r.Integrity = "FAIL"
				r.Error = e.Error()
			} else if e := verifyPlainLines(path, int(r.AcceptedWrites)); e != nil {
				r.Integrity = "FAIL"
				r.Error = e.Error()
			} else if r.Failed == 0 {
				r.Integrity = "PASS"
			} else {
				r.Integrity = "PASS_BYTES_WITH_WRITE_ERRORS"
			}
			emit(r)
			cleanup(d)
		}
	}
}
func mustWrite(w io.Writer, b []byte) { must(writeAll(w, b)) }
func findRaw(root string) string {
	var found string
	must(filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e == nil && !d.IsDir() && d.Name() == "raw" {
			found = p
		}
		return e
	}))
	if found == "" {
		panic("raw archive missing")
	}
	return found
}
func makePublished(raw string) error {
	f, e := os.Open(raw)
	if e != nil {
		return e
	}
	defer f.Close()
	out, e := os.Create(raw + ".gz")
	if e != nil {
		return e
	}
	g := gzip.NewWriter(out)
	_, e = io.Copy(g, f)
	e = errors.Join(e, g.Close(), out.Close())
	return e
}
func runScaling(n int, emit func(result)) {
	if backend == "os-file" {
		return
	}
	for rep := 0; rep < n; rep++ {
		for _, count := range []int{1, 16, 128, 512, 1024, 2048, 4000} {
			d := temp()
			p := filepath.Join(d, "active")
			s, e := fsink.Open(fsink.Config{Filename: p})
			must(e)
			for i := 0; i < count; i++ {
				mustWrite(s, []byte("x"))
				must(s.Rotate())
			}
			cpuStart := cpuNow()
			t := time.Now()
			e = s.Maintain()
			dur := time.Since(t)
			cpu := cpuNow() - cpuStart
			if e != nil {
				panic(e)
			}
			if e = s.Close(); e != nil {
				panic(e)
			}
			var r result
			r.Workload = fmt.Sprintf("inventory-maintain-gzip-disabled-%d", count)
			r.Rep = rep
			r.ArchiveCount = count
			r.MaintNS = dur.Nanoseconds()
			r.CPUTimeNS = cpu
			r.Integrity = "PASS"
			emit(r)
			cleanup(d)
		}
		for _, count := range []int{1, 16, 64, 256} {
			d := temp()
			p := filepath.Join(d, "active")
			s, e := fsink.Open(fsink.Config{Filename: p, Gzip: true})
			must(e)
			for i := 0; i < count; i++ {
				mustWrite(s, bytes.Repeat([]byte{byte('a' + i%26)}, 256))
				must(s.Rotate())
			}
			cpuStart := cpuNow()
			t := time.Now()
			e = s.Maintain()
			dur := time.Since(t)
			cpu := cpuNow() - cpuStart
			if e != nil {
				panic(e)
			}
			if e = s.Close(); e != nil {
				panic(e)
			}
			var r result
			r.Workload = fmt.Sprintf("transform-scan-gzip-%d", count)
			r.Rep = rep
			r.ArchiveCount = count
			r.MaintNS = dur.Nanoseconds()
			r.CPUTimeNS = cpu
			if e := verifyAllGzip(d, count, 256); e != nil {
				r.Integrity = "FAIL"
				r.Error = e.Error()
			} else {
				r.Integrity = "PASS"
			}
			emit(r)
			cleanup(d)
		}
	}
}
func verifyAllGzip(root string, wantCount int, wantSize int) error {
	count := 0
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() || d.Name() != "raw.gz" {
			return e
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		g, e := gzip.NewReader(f)
		if e != nil {
			f.Close()
			return e
		}
		b, e := io.ReadAll(g)
		ce := g.Close()
		fe := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if fe != nil {
			return fe
		}
		if len(b) != wantSize {
			return fmt.Errorf("decoded transformed archive %d bytes want %d", len(b), wantSize)
		}
		count++
		return nil
	})
	if err != nil {
		return err
	}
	if count != wantCount {
		return fmt.Errorf("found %d gzip archives want %d", count, wantCount)
	}
	return nil
}
func runSustained(n int, emit func(result)) {
	if backend == "os-file" {
		return
	}
	for rep := 0; rep < n; rep++ {
		for _, sinkCount := range []int{1, 3} {
			d := temp()
			ss := make([]*fsink.Sink, sinkCount)
			handlers := make([]slog.Handler, sinkCount)
			buffers := make([]*bufio.Writer, sinkCount)
			locks := make([]*locked, sinkCount)
			counters := make([]*counter, sinkCount)
			fixtureHashes := make([]string, sinkCount)
			for i := range ss {
				p := filepath.Join(d, fmt.Sprintf("active-%d", i))
				var err error
				ss[i], err = fsink.Open(fsink.Config{Filename: p, MaxBytes: 100 << 20, Gzip: true, Retention: fsink.RetentionPolicy{MaxBackups: 5, MaxAge: 30 * 24 * time.Hour}})
				must(err)
				h := sha256.New()
				if err = writePayload(io.MultiWriter(ss[i], h), 100<<20, true); err != nil {
					panic(err)
				}
				fixtureHashes[i] = hex.EncodeToString(h.Sum(nil))
				must(ss[i].Rotate())
				counters[i] = &counter{w: ss[i]}
				buffers[i] = bufio.NewWriterSize(counters[i], 8192)
				locks[i] = &locked{w: buffers[i]}
				handlers[i] = slog.NewJSONHandler(locks[i], nil)
			}
			var accepted, failed atomic.Int64
			acceptedBy := make([][]atomic.Int64, sinkCount)
			for i := range acceptedBy {
				acceptedBy[i] = make([]atomic.Int64, 4)
			}
			maintActive := make([]atomic.Bool, sinkCount)
			var latMu, maintLatMu sync.Mutex
			var lat, maintLat []int64
			done := make(chan struct{})
			var wg sync.WaitGroup
			var before runtime.MemStats
			runtime.ReadMemStats(&before)
			gr := runtime.NumGoroutine()
			cpuStart := cpuNow()
			start := time.Now()
			for id := range ss {
				for producer := 0; producer < 4; producer++ {
					wg.Add(1)
					go func(id, producer int) {
						defer wg.Done()
						seq := 0
						for {
							select {
							case <-done:
								return
							default:
							}
							rec := slog.NewRecord(time.Now(), slog.LevelInfo, "consumer-workload", 0)
							rec.AddAttrs(slog.Int("sink", id), slog.Int("producer", producer), slog.Int("sequence", seq), slog.String("payload", strings.Repeat("x", 220)))
							seq++
							overlap := maintActive[id].Load()
							t := time.Now()
							err := handlers[id].Handle(context.Background(), rec)
							ns := time.Since(t).Nanoseconds()
							if seq%64 == 0 {
								latMu.Lock()
								lat = append(lat, ns)
								latMu.Unlock()
								if overlap {
									maintLatMu.Lock()
									maintLat = append(maintLat, ns)
									maintLatMu.Unlock()
								}
							}
							if err != nil {
								failed.Add(1)
							} else {
								accepted.Add(1)
								acceptedBy[id][producer].Add(1)
							}
						}
					}(id, producer)
				}
			}
			var maint, maintCalls, maintFailures atomic.Int64
			var sched sync.WaitGroup
			sched.Add(1)
			go func() {
				defer sched.Done()
				tick := time.NewTicker(500 * time.Millisecond)
				defer tick.Stop()
				for {
					select {
					case <-done:
						return
					case <-tick.C:
						for i, s := range ss {
							maintActive[i].Store(true)
							t := time.Now()
							if e := s.Maintain(); e != nil {
								maintFailures.Add(1)
							}
							maintActive[i].Store(false)
							maint.Add(time.Since(t).Nanoseconds())
							maintCalls.Add(1)
						}
					}
				}
			}()
			time.Sleep(2 * time.Second)
			productionElapsed := time.Since(start)
			close(done)
			wg.Wait()
			sched.Wait()
			for i := range buffers {
				locks[i].mu.Lock()
				if e := buffers[i].Flush(); e != nil {
					failed.Add(1)
				}
				locks[i].mu.Unlock()
			}
			for _, s := range ss {
				if e := s.Rotate(); e != nil {
					failed.Add(1)
				}
				t := time.Now()
				if e := s.Maintain(); e != nil {
					maintFailures.Add(1)
				}
				maint.Add(time.Since(t).Nanoseconds())
				maintCalls.Add(1)
			}
			for _, s := range ss {
				if e := s.Close(); e != nil {
					failed.Add(1)
				}
			}
			elapsed := time.Since(start)
			var r result
			r.Workload = fmt.Sprintf("sustained-slog-%dsinks-8KiB-buffer-100MiB-5backups-30days-gzip", sinkCount)
			r.Rep = rep
			r.Failed = failed.Load() + maintFailures.Load()
			r.AcceptedWrites = accepted.Load()
			r.MaintNS = maint.Load()
			r.Offered = accepted.Load() + failed.Load()
			r.ArchiveCount = 0
			for i := range ss {
				_, ar, st, c := archiveSizes(filepath.Join(d, fmt.Sprintf(".active-%d.filesink", i)))
				r.ArchiveBytes += ar
				r.StageBytes += st
				r.ArchiveCount += c
				if fi, e := os.Stat(filepath.Join(d, fmt.Sprintf("active-%d", i))); e == nil {
					r.ActiveBytes += fi.Size()
				}
				r.Bytes += counters[i].n.Load()
			}
			r.CPUTimeNS = cpuNow() - cpuStart
			resources(&r, before, gr)
			latMu.Lock()
			latCopy := append([]int64(nil), lat...)
			latMu.Unlock()
			maintLatMu.Lock()
			maintLatCopy := append([]int64(nil), maintLat...)
			maintLatMu.Unlock()
			r.TotalCycleNS = elapsed.Nanoseconds()
			stats(&r, productionElapsed, accepted.Load(), r.Bytes)
			dist(&r, latCopy)
			r.MaintenanceWriteSamples = len(maintLatCopy)
			r.MaintenanceWriteP95 = percentile(maintLatCopy, .95)
			r.MaintenanceWriteP99 = percentile(maintLatCopy, .99)
			r.Integrity = "PASS"
			r.Notes = fmt.Sprintf("External 500ms maintenance cadence; %d completed passes; initialized each sink with one exact 100MiB synthetic JSON archive; initial fixture SHA-256 values recorded; MaxBackups=5 may intentionally prune the oldest fixture archive when five newer completed archives exist.", maintCalls.Load())
			retained, e := verifySlogRecords(d, acceptedBy)
			r.PolicyDeletedRecords = accepted.Load() - int64(retained)
			if e != nil {
				r.Integrity = "FAIL"
				r.Error = e.Error()
			} else if r.ArchiveCount > sinkCount*5 {
				r.Integrity = "FAIL"
				r.Error = fmt.Sprintf("retention left %d archives, cap %d", r.ArchiveCount, sinkCount*5)
			}
			if r.Failed > 0 && r.Integrity == "PASS" {
				r.Integrity = "PASS_RECORDS_WITH_ERRORS"
			}
			emit(r)
			if r.Integrity == "FAIL" && os.Getenv("GFS_C6_KEEP_FAILURE") == "1" {
				fmt.Fprintln(os.Stderr, "preserved failing fixture", d)
			} else {
				cleanup(d)
			}
		}
	}
}
func verifySlogRecords(root string, expected [][]atomic.Int64) (int, error) {
	observed := make([][][]int, len(expected))
	for i := range observed {
		observed[i] = make([][]int, 4)
	}
	for sinkID := range expected {
		base := fmt.Sprintf("active-%d", sinkID)
		active := filepath.Join(root, base)
		archiveRoot := filepath.Join(root, "."+base+".filesink")
		entries, e := os.ReadDir(archiveRoot)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return 0, e
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		readers := make([]io.Reader, 0, len(entries)+1)
		closers := make([]io.Closer, 0, len(entries)*2)
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(archiveRoot, entry.Name())
			for _, name := range []string{"raw.gz", "raw"} {
				p := filepath.Join(dir, name)
				f, e := os.Open(p)
				if errors.Is(e, os.ErrNotExist) {
					continue
				}
				if e != nil {
					return 0, e
				}
				if name == "raw.gz" {
					g, e := gzip.NewReader(f)
					if e != nil {
						f.Close()
						return 0, e
					}
					readers = append(readers, g)
					closers = append(closers, g, f)
				} else {
					readers = append(readers, f)
					closers = append(closers, f)
				}
				break
			}
		}
		f, e := os.Open(active)
		if e == nil {
			readers = append(readers, f)
			closers = append(closers, f)
		} else if !errors.Is(e, os.ErrNotExist) {
			return 0, e
		}
		scanner := bufio.NewScanner(io.MultiReader(readers...))
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		firstLine := true
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			if !bytes.Contains(line, []byte("\"sink\":")) {
				firstLine = false
				continue
			}
			var row map[string]any
			if er := json.Unmarshal(line, &row); er != nil {
				if firstLine && !bytes.HasPrefix(bytes.TrimSpace(line), []byte("{")) {
					firstLine = false
					continue
				}
				for _, c := range closers {
					_ = c.Close()
				}
				return 0, fmt.Errorf("decode concatenated %s log stream line %q: %w", base, string(line), er)
			}
			firstLine = false
			si, ok1 := row["sink"].(float64)
			pr, ok2 := row["producer"].(float64)
			sq, ok3 := row["sequence"].(float64)
			if !ok1 || !ok2 || !ok3 {
				return 0, fmt.Errorf("structured record has invalid identity fields")
			}
			if int(si) != sinkID || int(pr) < 0 || int(pr) >= 4 || sq < 0 {
				return 0, fmt.Errorf("structured record has out-of-range identity")
			}
			observed[sinkID][int(pr)] = append(observed[sinkID][int(pr)], int(sq))
		}
		err := scanner.Err()
		for _, c := range closers {
			if e := c.Close(); err == nil {
				err = e
			}
		}
		if err != nil {
			return 0, err
		}
	}
	retained := 0
	for sinkID := range expected {
		for producer := 0; producer < 4; producer++ {
			seqs := observed[sinkID][producer]
			accepted := int(expected[sinkID][producer].Load())
			if len(seqs) == 0 && accepted > 0 {
				return retained, fmt.Errorf("sink %d producer %d has no retained records", sinkID, producer)
			}
			sort.Ints(seqs)
			if len(seqs) > 0 && seqs[len(seqs)-1] != accepted-1 {
				return retained, fmt.Errorf("sink %d producer %d retained through sequence %d, want newest %d", sinkID, producer, seqs[len(seqs)-1], accepted-1)
			}
			for i := 1; i < len(seqs); i++ {
				if seqs[i] != seqs[i-1]+1 {
					return retained, fmt.Errorf("sink %d producer %d has an unexpected gap %d..%d", sinkID, producer, seqs[i-1], seqs[i])
				}
			}
			retained += len(seqs)
		}
	}
	return retained, nil
}
