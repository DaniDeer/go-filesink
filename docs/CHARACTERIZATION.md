# GFS-09 resource, security, and performance characterization

## Reproduce the measurements

The measurements use the locked Nix flake with Nix 2.34.0 and Go 1.26.12.
The cloud guest reports Linux AMD64 kernel 6.18.64, KVM, an AMD EPYC
9V74 80-Core Processor, five visible logical CPUs, a four-CPU cgroup
quota, and a 32 GiB cgroup memory limit. Benchmark files were on the
container's temporary OverlayFS. Go ran with four logical processors.
The benchmark runs used the default Go compiler and garbage collector
settings. They did not use race instrumentation or flush filesystem caches.

```sh
nix develop --no-update-lock-file --command env GOTOOLCHAIN=local go test -mod=readonly -run '^$' -bench '^BenchmarkFilesink$' -benchtime=150ms -count=5 -benchmem -cpu=4 -timeout=15m ./...
```

Each result is a Go benchmark mean for one repetition. Report the median
and range across five repetitions. Allocation counts and allocated bytes
reflect Go heap allocations in the timed region. The runs are descriptive
measurements on a shared cloud instance and do not establish statistical
significance. Throughput uses decimal MB/s.

- Append uses 512-byte writes over an already opened file. The direct
  `os.File` baseline uses the same append and exclusive-create flags and
  filesystem as the sink. Parallel append shares one sink among four
  independent callers. JSON uses one `slog.NewJSONHandler` and a prebuilt
  56-byte JSON record. Its timing includes encoding and delivery.
- Rotation starts with a 4 KiB active file and no archive store. Automatic
  rotation includes the 512-byte triggering write. Reported throughput
  uses 4 KiB of logical archived bytes per operation. The workload includes
  ownership marker creation, file sync, and publication on every iteration.
  Sync alone times one explicit sync after an untimed 512-byte append.
- Retention starts with 32 completed raw archives of 1 KiB each and keeps
  the newest eight. Compression starts with one raw archive. Recovery starts
  after publication and staging unlink, so both raw and completed gzip are
  present. It times verification, source cleanup, and a rescan. The fixed
  seed generates incompressible data in a stream, and setup and cleanup
  occur outside the timer.
- Contention measures one 512-byte `Write` while maintenance holds the
  sink mutex. A staging hook releases compression immediately before the
  write call. The timed interval includes the remaining real encode,
  sync and publication work and any scheduling delay.

## Benchmark results

| Workload | Median µs/op (range of run means) | Median MB/s | Median B/op | Median allocs/op |
| --- | ---: | ---: | ---: | ---: |
| Direct `os.File` append | 1.163 (0.611–1.339) | 440.12 | 0 | 0 |
| Sink append | 0.688 (0.642–0.772) | 744.56 | 0 | 0 |
| Parallel sink append | 0.885 (0.788–1.950) | 578.65 | 0 | 0 |
| Structured JSON | 0.795 (0.738–0.830) | 70.48 | 0 | 0 |
| Explicit sync | 215.106 (203.742–249.474) | — | 0 | 0 |
| Manual rotation | 582.565 (515.248–707.344) | 7.03 | 7,013 | 64 |
| Automatic rotation | 527.118 (445.364–567.430) | 7.77 | 7,012 | 64 |
| Retention, 32 to 8 | 1,005.901 (984.864–1,820.259) | — | 164,711 | 1,422 |
| Gzip, 64 KiB | 1,956.159 (1,904.133–2,412.635) | 33.50 | 874,871 | 261 |
| Recovery, 64 KiB | 193.835 (174.099–218.994) | 338.10 | 132,676 | 197 |
| Gzip, 1 MiB | 18,132.831 (17,034.039–23,347.766) | 57.83 | 876,166 | 262 |
| Recovery, 1 MiB | 759.299 (649.015–780.776) | 1,380.98 | 133,429 | 198 |
| Gzip, 8 MiB | 131,802.483 (127,887.025–140,679.670) | 63.65 | 877,764 | 262 |
| Recovery, 8 MiB | 5,503.917 (5,198.215–6,539.460) | 1,524.12 | 134,665 | 198 |
| Write during 1 MiB gzip | 21,474.203 (17,830.620–24,236.632) | 0.02 | 865,096 | 173 |

The direct append and sink append ranges overlap. The result establishes
allocation-free appends for this fixture. It is insufficient to rank the
two append paths. Sync and rotation were hundreds of microseconds on the
measured filesystem, and 1 MiB gzip caused a waiting write to take
approximately 18–24 ms across the run means. The contention allocation
numbers include the concurrent maintenance work within the timed window.
A separate 1 MiB gzip run used a one-second CPU profile. The standard
library's deflate compressor accounted for 1.01 s of 1.21 s of sampled
CPU time, including callees. That identifies the main CPU cost for the
incompressible input. The CPU profile cannot quantify wall-clock I/O wait.

Increasing input from 64 KiB to 8 MiB increased the median compression
allocation from 874,871 to 877,764 bytes per pass. The corresponding
recovery values were 132,676 and 134,665. These are allocation totals,
distinct from live heap, total process memory, kernel page cache, and the
size of caller-owned data or externally retained objects.

Five fresh Linux processes per combination also ran one operation apiece.
A small launcher called `wait4` and recorded maximum resident set size.
Peak RSS includes process startup, fixture preparation, and benchmark
execution. It does not isolate live Go heap, and these snapshots do not
measure the filesystem page cache or memory held by other processes.

| Input | Compression peak RSS in KiB, median (range) | Recovery peak RSS in KiB, median (range) |
| --- | ---: | ---: |
| 64 KiB | 6,200 (6,200–6,268) | 6,396 (6,140–6,584) |
| 1 MiB | 6,200 (6,012–6,396) | 6,396 (6,268–6,456) |
| 8 MiB | 6,268 (6,140–6,456) | 6,396 (6,012–6,456) |

To repeat the RSS probe, build a standalone test binary. On Linux, GNU
`time -v` also reports the child's maximum resident set size. Run a fresh
process for each repetition and vary the workload and size selectors.

```sh
nix develop --no-update-lock-file --command env GOTOOLCHAIN=local go test -mod=readonly -c -o /tmp/filesink.test
/usr/bin/time -v /tmp/filesink.test -test.run='^$' -test.bench='^BenchmarkFilesink$/^Gzip$/^1024KiB$' -test.benchtime=1x -test.cpu=4
```

The measured gzip output occupied 65,579 bytes, 1,048,919 bytes, and
8,391,191 bytes of logical size, respectively. Raw plus staged output
therefore occupied approximately twice the raw logical size in these
incompressible fixtures, before any filesystem metadata overhead.

## Resource and security findings

- The ownership test holds references to observed native file objects
  while checking that they close. It runs one warm-up and 12 measured
  cycles of acquisition, write, sync, rotation, gzip maintenance, recovery,
  and close. Injected failures include acquisition stat, compression
  cleanup, recovery open, terminal rotation unlink and close. The Linux
  test also checks `/proc/self/fd` for fixture paths. Cross-platform file
  checks use native `os.File` handles exposed to the test. The scope of the
  Linux descriptor count is the fixture directory, and the worker check
  compares process goroutine counts before and after the cycles.
- Compression uses the standard-library encoder and streaming I/O.
  Recovery compares two 32 KiB buffers, uses a buffered gzip decoder, and
  checks one byte beyond the expected raw length. Archive book-keeping grows
  with entries. The root cap is 4,096 entries including the marker and
  unrecognized entries. Each segment has up to three known names. Rotation
  makes at most 16 allocation attempts. Expensive scans and synchronous
  maintenance can delay writers. The entry cap bounds inventory size even
  when the byte and age policies are disabled.
- A gzip pass needs the full temporary output in addition to the raw file.
  During publication the stage and final names share one file identity.
  Pending outputs can accumulate across interrupted passes. Retention
  charges completed logical file bytes after successful maintenance.
  Temporary disk requirements vary with compressibility, filesystem
  allocation, and pending work. A full volume can prevent compression
  and postpone pruning.
- Acquisition validates path components, rejects unsupported target types,
  and checks that the opened file still has the expected identity.
  Ownership requires a trusted local parent and one writer across path
  aliases. On Windows, the caller provisions ACLs and uses a drive-letter
  path. A valid marker and archive names carry meaning within this trust
  boundary. Path and identity checks can detect a change they observe.
  Concurrent hostile mutation, path-alias coordination, and provenance
  verification for externally populated stores remain outside the contract.
- Rotation and gzip use exclusive creation and no-replace hard links.
  The tests cover active-to-marker hard links, duplicate sequence numbers,
  overfull segments, replacement before reading raw data, and replacement
  of the archive root before source unlink. The linked or replaced data
  remains available after rejection. Native Windows tests qualify sharing
  denial and preservation of read-only data and attributes on the runner.
  Other filesystems and mount configurations need separate qualification.
  Process-interruption tests run with the OS alive.
  Power-loss durability remains unverified.

See the [acceptance matrix](ACCEPTANCE.md) and [project status](STATUS.md)
for verification results.

## C6 performance and resource characterization — 2026-12-13

C6 compared Alternative A at commit `1967302ef97bb96c71a90aa9104a32a60843f774` (tree `9fe0db8950f343353e34df9478a87f4bba6c056c`) with Alternative C at merged C5 tree `4900966039988e84be56fc2e9ee88d0a1fd8534f` (main merge commit `ce9aa95e221b2191e89c45a655a30a0451d8c4a5`). PR #15 head `0229af8ec05722f490cc5e129fe2b641f1b86474` and the merge have the same tree. C5 hosted workflow `49090742272` passed all five checks.

All measurements used the existing pinned Nix environment: Nix 2.34.0, Go 1.26.12, `GOTOOLCHAIN=local`, Linux AMD64, kernel 6.18.64, AMD EPYC 9V45, four-CPU cgroup quota and `GOMAXPROCS=4`, 32 GiB memory limit and OverlayFS. Performance runs were not race-enabled. A and C used the same standard-library-only harness and synthetic input conditions; `os.File` was included for append and structured output. Five repetitions were used for append/slog matrices; three for compression, recovery, open-loop and sustained cases. Inventory scaling used single-run probes and is descriptive only. No statistical significance or universal ranking is claimed.

The matched open-loop 100 MiB compression workload showed the main C4 benefit: Alternative C accepted all offered writes during long streaming where Alternative A calls waited for synchronous maintenance. Decompressed archive and accepted-record integrity checks passed. A separate producer-free sweep over increasing archive sizes preserved exact decompressed hashes and showed stable low-single-digit live heap and process RSS in this Linux environment. These are bounded observations, not universal memory guarantees.

Normal non-rotating Write overhead was mixed, generally near A for many small-record/low-producer cases, with slower C cells in some buffered and high-producer comparisons. Corrected sustained runs showed increased throughput for C in the one-sink scenario and similar aggregate throughput with three independently owned sinks. Retention intentionally pruned older records in one C one-sink repetition; the surviving producer sequences remained contiguous. No accepted write failed.

The most visible residual cost is inventory/reservation validation. Single-run probes found materially higher scan time for Alternative C as entry and transformation-work-set counts increased; these are not significance claims. High-backlog scans can hold store serialization long enough to delay active operations. Avoiding a large archive backlog is the current operational mitigation. Detailed A/B values remain in the private report. No optimization is proposed without a consumer latency requirement and a reproducible profile.

The full private report, tables, raw JSONL, environment record, manifest and checksums are retained at `/workspace/gfsc6-private` in the qualified workspace. They are not included in this public repository. Reproduce the harness from [`benchmarks/c6`](../benchmarks/c6/README.md). Measurements did not separately isolate per-operation latency during final inventory/retention, concurrent Rotate or Sync latency during each stream phase, long-duration backlog convergence, or performance on Windows/macOS/Linux ARM64. C4 barrier tests qualify progress functionally; C5 native checks qualify correctness, not native performance. Process-interruption tests do not establish power-loss durability.

**C6 and standalone architecture acceptance:** PASS. On 2026-12-13 the owner accepted C6 and selected Alternative C as the final standalone go-filesink architecture within the stated qualification scope. The high-backlog inventory/reservation scan cost remains an operational limitation; mixed normal-write results and unmeasured platform/workload areas remain qualifications. Consumer integration/production acceptance is separate. The 90% coverage target remains release-facing; the C6 documentation and benchmark changes add no production code or tests.

The final local C6 candidate had 90.9% statement coverage. Infrastructure, formatting, static analysis and race/coverage gates passed; documentation lint and local links passed. The full local gate was incomplete at vulnerability database fetch because the configured proxy timed out; TLS verification remained intact. All five hosted checks passed on final PR #16 head `eeb6eea2bfd05f41a48e8899db6dff3725a5bc35` in workflow `49102557891`, including the canonical quality gate. PR #16 merged as `15f551e64a3d0dbb89eed1273c2b038e5db2adfa`; merged-main workflow `49103380706` passed all five checks.

PR #16 implementation candidate `00d42c5fb3259564aba0267a97b14ed21981c937` passed all five hosted checks in workflow `49102324243`. The documentation-only status follow-up requires its own final-head hosted run.
