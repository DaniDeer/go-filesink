package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	fsink "github.com/DaniDeer/go-filesink"
)

type result struct {
	Backend          string `json:"backend"`
	MiB              int64  `json:"mib"`
	Compressible     bool   `json:"compressible"`
	MaintainNS       int64  `json:"maintain_ns"`
	AllocDelta       uint64 `json:"alloc_delta_bytes"`
	TotalAllocDelta  uint64 `json:"total_alloc_delta_bytes"`
	HeapInuse        uint64 `json:"heap_inuse_bytes"`
	PeakRSSKiB       int64  `json:"peak_rss_kib"`
	FDsBefore        int    `json:"fds_before"`
	FDsAfter         int    `json:"fds_after"`
	GoroutinesBefore int    `json:"goroutines_before"`
	GoroutinesAfter  int    `json:"goroutines_after"`
	CPUTimeNS        int64  `json:"cpu_time_ns"`
	RawBytes         int64  `json:"raw_bytes"`
	GzipBytes        int64  `json:"gzip_bytes"`
	SHA256           string `json:"sha256"`
	Integrity        string `json:"integrity"`
}

func status(key string) int64 {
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
func fds() int { e, _ := os.ReadDir("/proc/self/fd"); return len(e) }
func cpu() int64 {
	var u syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return u.Utime.Nano() + u.Stime.Nano()
}
func payload(w io.Writer, n int64, comp bool) (string, error) {
	h := sha256.New()
	out := io.MultiWriter(w, h)
	b := make([]byte, 64<<10)
	rng := rand.New(rand.NewSource(7107))
	pattern := []byte(`{"level":"info","service":"synthetic","message":"` + strings.Repeat("x", 180) + `"}` + "\n")
	for n > 0 {
		k := int64(len(b))
		if n < k {
			k = n
		}
		if comp {
			for i := 0; i < int(k); i++ {
				b[i] = pattern[i%len(pattern)]
			}
		} else {
			if _, e := rng.Read(b[:k]); e != nil {
				return "", e
			}
		}
		nn, e := out.Write(b[:k])
		if e != nil {
			return "", e
		}
		if nn != int(k) {
			return "", io.ErrShortWrite
		}
		n -= k
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func verify(root, want string) (int64, int64, error) {
	var raw, gz int64
	e := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if d.Name() == "raw.gz" {
			f, e := os.Open(p)
			if e != nil {
				return e
			}
			g, e := gzip.NewReader(f)
			if e != nil {
				_ = f.Close()
				return e
			}
			h := sha256.New()
			_, e = io.Copy(h, g)
			ce := g.Close()
			fe := f.Close()
			if e == nil {
				e = ce
			}
			if e == nil {
				e = fe
			}
			if e != nil {
				return e
			}
			if hex.EncodeToString(h.Sum(nil)) != want {
				return fmt.Errorf("gzip hash mismatch")
			}
			s, _ := os.Stat(p)
			gz = s.Size()
		} else if d.Name() == "raw" {
			s, _ := os.Stat(p)
			raw = s.Size()
		}
		return nil
	})
	return raw, gz, e
}
func main() {
	mib := flag.Int64("mib", 8, "input MiB")
	comp := flag.Bool("compressible", true, "synthetic JSON-like payload")
	label := flag.String("backend", "", "source label")
	flag.Parse()
	d, e := os.MkdirTemp("", "gfs-c6-memory-")
	if e != nil {
		panic(e)
	}
	defer os.RemoveAll(d)
	s, e := fsink.Open(fsink.Config{Filename: filepath.Join(d, "active"), Gzip: true})
	if e != nil {
		panic(e)
	}
	want, e := payload(s, *mib<<20, *comp)
	if e != nil {
		panic(e)
	}
	if e = s.Rotate(); e != nil {
		panic(e)
	}
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	r := result{Backend: *label, MiB: *mib, Compressible: *comp, FDsBefore: fds(), GoroutinesBefore: runtime.NumGoroutine()}
	r.PeakRSSKiB = status("VmHWM")
	r.CPUTimeNS = cpu()
	start := time.Now()
	done := make(chan struct{})
	stop := make(chan struct{})
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	var peak atomic.Int64
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				v := status("VmRSS")
				for old := peak.Load(); v > old; old = peak.Load() {
					if peak.CompareAndSwap(old, v) {
						break
					}
				}
			}
		}
	}()
	if e = s.Maintain(); e != nil {
		panic(e)
	}
	close(stop)
	<-done
	r.MaintainNS = time.Since(start).Nanoseconds()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	r.AllocDelta = after.HeapAlloc - before.HeapAlloc
	r.TotalAllocDelta = after.TotalAlloc - before.TotalAlloc
	r.HeapInuse = after.HeapInuse
	if peak.Load() > r.PeakRSSKiB {
		r.PeakRSSKiB = peak.Load()
	}
	if v := status("VmHWM"); v > r.PeakRSSKiB {
		r.PeakRSSKiB = v
	}
	r.CPUTimeNS = cpu() - r.CPUTimeNS
	r.FDsAfter = fds()
	r.GoroutinesAfter = runtime.NumGoroutine()
	r.SHA256 = want
	r.RawBytes, r.GzipBytes, e = verify(filepath.Join(d, ".active.filesink"), want)
	if e != nil {
		panic(e)
	}
	if r.GzipBytes > 0 && r.RawBytes == 0 {
		r.Integrity = "PASS"
	} else {
		r.Integrity = "FAIL"
	}
	_ = s.Close()
	_ = json.NewEncoder(os.Stdout).Encode(r)
}
