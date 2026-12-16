# GFS-M01 decision checkpoint

Status: research only. No production code, API, dependencies, Nix inputs, CI,
consumer repository, release or tag was changed. No implementation approval is
requested implicitly by this report.

## Baseline and evidence boundary

- Verified remote main: `4058ab68b10a6dd4b54844604649541f764a002a`, tree
  `bf7d169e2cffac698f8371eb9a3b1d035e74dc95`.
- Research branch: `research/gfs-m01-consumer-record-delivery-performance`,
  based on that exact main revision. The source checkout was clean before this
  report was added.
- Published v0.3.0 remains at `6e8d48f3608a62b76b2065c082b23ab7bf5e5a2b`,
  tree `8119aa8de564be5a9bace122880e88617272780d`. The Go production files,
  `go.mod`, and `go.sum` are unchanged between that tag and current main.
- The direct-stream comparison baseline v0.2.0 is commit
  `f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`, tree
  `f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`.
- Current go-logx remote main is
  `78ed6ec2cd70903882e862194bd5a8a0e5bb31e8`; the accessible repository
  currently lists only the merged infrastructure PR #3 and two open issues.
  I could not independently locate a GLX-06.7 consumer implementation or its
  benchmark source there. Therefore the GLX workload numbers below are treated
  as owner-provided evidence, not as independently reproduced measurements.

The accepted reports and deferred issue list were reviewed. Issues #25–#28,
#33–#34, #38, #40 and #41 remain deferred. This checkpoint does not activate or
change any of them.

## Environment and method

Local canonical runtime: Nix 2.34.0, Go 1.26.12, `GOTOOLCHAIN=local`, Linux
AMD64, kernel 6.18.64, Xeon Platinum 8573C, four-CPU cgroup quota, 32 GiB
cgroup memory limit, and OverlayFS. Benchmarks used `GOMAXPROCS=1`. This differs
from the supplied consumer environment (Xeon Platinum 8370C, two CPUs, ext4),
so these measurements are explanatory and must not be presented as a repeat of
that consumer run. Container limits were `cpu.max=400000 100000` and
`memory.max=34359738368`; `/repo` was an OverlayFS mount with a 63 GiB reported
filesystem and 14 GiB available before the benchmark campaign. Filesystem
mount options and host I/O contention were not independently characterized.

The comparison reused `BenchmarkCompatDelivery` from the exact same source
file at both v0.2.0 and current main. A temporary v0.2.0 worktree received a
copy of that compatibility test and was removed after measurement. Five rounds
ran current main then v0.2.0, with 1-second benchmark windows per case. The
compatibility benchmark measures raw synthetic byte writes and external
`bufio`; it does not include slog JSON encoding. The existing current-main
`BenchmarkDeliveryPaths` and `BenchmarkJSONDeliveryPaths` measured direct
record rollback and 8 KiB native record buffering. Their complete variants
include final `Flush`; buffer-ack variants stop timing before delivery. Exact
stored bytes are checked by the existing harness. This is distinct from
initialization, 10,000-record end-to-end consumer batches.

The root-module benchmark harness source SHA-256:

| File | SHA-256 |
| --- | --- |
| `go.mod` | `bc70e15cee95fef99bd81659ad15e4e7d9300cd498085a255caa6155b32c9ebf` |
| `delivery_compat_benchmark_test.go` | `5775a592429f5c57747df51c6a4720b3b02b1c7e4c5037486c5658f6454025eb` |
| `delivery_benchmark_test.go` | `536459cbc0d2d5d03d1a70d61d94cd465bc422bb87cd70988340c2121be246f8` |
| `benchmark_test.go` | `03b57c32f649f522ad3585c16a8136db7c3b7ad564adcab9b92ca5ff791b7be3` |

The existing size-rotation benchmark threshold was 64 MiB and all files were
under benchmark temporary directories. The largest observed 4 KiB variant
could write a few GiB of temporary synthetic archive bytes during its timed
window; it completed with 14 GiB available on the checkout OverlayFS and
removed the temporary fixture. No shared or non-temporary files were used.

## Owner-provided GLX consumer results (not reproduced)

**The actual GLX-06.7 consumer workload has not yet been reproduced. These
measurements do not establish end-to-end consumer performance equivalence.**
The consumer source revision and executable benchmark harness were not
available in the checked-out go-logx repository, so the owner-provided results
below cannot be independently tied to an exact consumer build here.

The supplied 10,000-record, five-alternating-repetition comparison reports:

| Payload | Lumberjack | go-filesink direct record | Ratio |
| --- | ---: | ---: | ---: |
| 128 B | 1,657 ns/record | 16,023 ns/record | 9.67x |
| 1 KiB | 4,709 ns/record | 16,637 ns/record | 3.53x |
| 4 KiB | 14,586 ns/record | 26,758 ns/record | 1.83x |

The supplied allocation comparison is 544 B and 4 allocations per go-filesink
record versus 17 B and 1 allocation for Lumberjack. The supplied profile
attributes much of the go-filesink overhead to `os.File.Stat`, `os.Lstat`, and
path conversion. These results have no raw output or harness/revision manifest
available in the current go-filesink checkout, and the reported CPU/filesystem
does not match the available canonical runtime. Treat the values as a strong
consumer signal, not independently reproduced release evidence.

The consumer notes that 8 KiB cannot hold two 4 KiB JSON records after JSON
overhead, while 32/64 KiB buffering recovers much of the delivery cost and
reaches one allocation per record. These exact 32/64 KiB numbers were not
available for reproduction here. Native record buffering is a candidate
configuration-level optimization to test for this workload, not an accepted
universal default or a request to change go-logx configuration now.

## Reproduced direct-stream comparison

Five paired raw-write measurements (ns/op; values shown in run order):

| Size | v0.3/current main | v0.2.0 | Median current | Median v0.2.0 |
| --- | --- | --- | ---: | ---: |
| 128 B | 797, 768, 808, 807, 845 | 822, 850, 932, 835, 964 | 807 | 850 |
| 1 KiB | 1,679, 2,178, 1,855, 2,303, 1,665 | 2,269, 1,571, 1,595, 1,803, 1,974 | 1,855 | 1,803 |
| 4 KiB | 3,797, 6,454, 6,507, 4,891, 4,798 | 6,098, 4,300, 5,057, 4,484, 4,871 | 4,891 | 4,871 |

The medians are close (about -5%, +3%, and under +1%, respectively) with
substantial run-to-run variation, especially at 4 KiB. This experiment does
not establish a general direct-stream regression. It also does not refute the
owner-provided full slog/record figures: record mode performs extra safety
checks, while default stream mode does not.

## Reproduced record and buffer costs

Current-main single-producer benchmark medians at `GOMAXPROCS=1`:

| Write unit | Direct record: median ns/op, B/op, allocs/op | 8 KiB native record buffer, completed delivery: median ns/op, B/op, allocs/op |
| --- | --- | --- |
| 128 B | 2,765; 512; 3 | 429; 8; 0 |
| 1 KiB | 3,851; 512; 3 | 1,514; 66; 0 |
| 4 KiB | 6,312; 513–514; 3 | 4,952; 265–266; 1 |

These are raw fixed write units; the 4 KiB case can fit two such units in 8
KiB. They do not model JSON expansion, so expect less batching when encoded
records exceed 4 KiB. The existing slog JSON benchmark used one small fixed
record (not the three payload sizes): direct record median was 3,077 ns/op,
512 B/op, 3 allocs/op; 8 KiB native record buffer with final delivery was
527 ns/op, 3 B/op, zero allocs/op. Do not compare this small-record result to
the supplied variable-payload consumer run.

The benchmarked record mode adds one `File.Stat` and one path `Lstat` to the
successful write path, plus error/path bookkeeping. The record mode holds
`activeMu` then `storeMu` while proving active handle identity, published path
identity, expected size and health. On a partial write it verifies the partial
state, truncates only after that proof, and verifies restored identity/size.
These checks protect against rollback of a replaced or externally modified
file and support fail-stop if ownership cannot be proven. Removing or caching
them would need a contract-level safety argument, not only a faster benchmark.

A 3-second `GOMAXPROCS=1` allocation profile of the 1 KiB direct-record
benchmark attributed 40.91% of allocated space to `os.(*File).Stat`, 39.20%
to `os.lstatNolog`, and 18.68% to path conversion (`syscall.ByteSliceFromString`).
The CPU profile was dominated by kernel syscalls; the measured workload spent
83.58% of sampled CPU in `RawSyscall6`. Profile artifacts are private:

- `/workspace/gfsc6-private/gfsm01/record-mode.cpu` — SHA-256
  `dad74b658e31455b677ffbb138ea58baf84f51dbdba3b3ed4b97697518666e8b`
- `/workspace/gfsc6-private/gfsm01/record-mode.mem` — SHA-256
  `d4ed4d3c75a02a3a43bd0e8bc7c75efaaa1fca744dc4088b2e41bdc113860181`

These are allocation and sampled CPU profiles, not retained-heap or end-user
latency measurements.

## Buffer memory and partial-consumption cost

The existing bound test confirms the worst case for an 8 KiB buffer: 8,192
one-byte units permit 8,192 integer boundaries. On 64-bit systems that is
64 KiB of boundary payload plus an 8 KiB byte buffer, excluding slice headers
and allocator overhead. The boundary count is bounded by the byte capacity,
but can be much larger than the number of typical log records.

The isolated existing compaction benchmark repeatedly consumed one byte from a
buffer of one-byte units. Five 5-iteration samples had medians about 30.8 µs
(128 units), 467.6 µs (1,024), and 31.6 ms (8,192). This synthetic repeated
partial-consumption path exposes quadratic copying/reindexing. It is not a
successful full-batch workload and does not establish a production bottleneck.

Increasing a native buffer to 32/64 KiB can amortize record verification when
several records fit, but the one-byte worst-case boundary payload grows to
256/512 KiB per sink on 64-bit systems (plus payload bytes and overhead).
Multiply that by the number of independent sinks when estimating process
memory. Keep these quantities distinct:

- **Configured payload capacity** bounds the pending byte slice, not all
  memory attributable to a sink.
- **Boundary metadata** is a separate `[]int`; its entry count is bounded by
  nonempty accepted units and no greater than the configured byte capacity.
- **Retained heap** includes the live byte and boundary slice capacities until
  they are released at Close, plus the rest of the sink and worker state.
- **Transient allocations** include per-record `FileInfo`, path conversion,
  encoding and runtime allocations. The allocation profile measures cumulative
  allocation volume, not bytes retained at a moment in time.
- **Process memory** additionally includes all sink instances, goroutine
  stacks, runtime metadata, mappings and other application allocations. RSS,
  peak process memory and cross-sink scaling were not measured in this
  checkpoint.

`MaxDelay` adds a delivery worker; this checkpoint did not measure process-wide
resource growth or maintenance contention.

## Correctness and validation performed

The focused record/buffer/rollback/boundary regression selection passed under
the race detector with `-count=3`. It covered successful record rollback,
zero-byte errors, rollback failure, buffered partial prefixes and suffixes,
segment equivalence, replacement rejection, rotation, and the 8 KiB boundary
bound. No test or production source was edited for this checkpoint.

Commands (from `/repo`, in the pinned Nix shell):

```sh
nix develop --no-update-lock-file path:/repo# --command \
  go test -race -count=3 -run '^(TestBufferedSegmentsMatchDirectWriteUnits|TestBufferedPartialStreamRetainsOnlyUnwrittenSuffix|TestBufferedPartialUnitSurvivesZeroByteRetryInSameSegment|TestBufferedRecordPartialWriteRollsBackOnlyIncompleteUnit|TestBufferedRecordPartialBatchPreservesCompletedPrefixAtEveryPosition|TestBufferedRecordZeroWriteVerifiesStateBeforeRetry|TestRecordModeRollbackAfterAutomaticRotation|TestRecordModeDoesNotTruncateReplacementPath|TestRecordModeRollsBackPartialUnitAndContinues|TestRecordModeFailsClosedWhenRollbackCannotBeProven|TestRecordModeReportsTruncateErrorWhenSizeWasRestored|TestRecordModeFullWriteWithErrorPreservesCountAndAllowsRetry|TestRecordModeRejectsInvalidFileWriteCount|TestRecordModeRejectsReplacementBeforeWriting|TestRecordModeZeroByteFailureIsRetryable|TestRecordModeStatFailureStopsBeforeWriting|TestBufferedBytesAndBoundaryMetadataStayWithinConfiguredCapacity)$' .
```

Representative benchmark commands:

```sh
GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkCompatDelivery$' -benchtime=1s -count=1 -benchmem
GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkDeliveryPaths/(128B|1024B|4096B)/(RecordRollback|NativeRecordBufferComplete)$' -benchtime=1s -count=5 -benchmem
GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkJSONDeliveryPaths/(RecordRollback|NativeRecordBufferComplete)$' -benchtime=1s -count=5 -benchmem
GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkPartialBufferCompaction$' -benchtime=5x -count=5 -benchmem
```

All six canonical gates, full suite, native matrix and storage-exhaustion tests
were not rerun: this was a bounded research checkpoint on unchanged source,
not an implementation acceptance run. The new E07 native partial-append and
rollback scenarios were not exercised against actual ENOSPC in this runtime.

## Follow-up once the consumer harness is available

Run the same 10,000-record workload against the exact GLX-06.7 consumer source
and benchmark harness. Alternate candidate modes under comparable runtime and
filesystem conditions, and include:

1. Direct `WriteModeRecord` delivery.
2. Native record buffering at 8, 32, and 64 KiB.
3. The actual encoded record size distribution, including JSON overhead.
4. Exact record delivery and integrity verification for every run.
5. Completed-delivery throughput with explicit final `Flush`; report buffered
   acknowledgement latency separately.
6. Producer-side and delivery-side latency distributions and sample counts.
7. Allocations and bytes allocated per record, plus allocation profiles where
   useful.
8. Per-sink retained memory and aggregate memory for the actual bounded sink
   count; report process/RSS separately if measured.
9. Matching Go toolchain, CPU quota, `GOMAXPROCS`, filesystem, mount
   conditions, and benchmark parameters.

This is the next evidence-gathering step after the consumer source is
available. It does not activate issue #38, authorize an optimizer, or delay
GLX-06 integration.

## Decision

**Do not change production code at this checkpoint.** The performance cost in
record mode is real and is explained by safety-critical per-write filesystem
metadata checks. The matching v0.2.0 comparison shows no material direct-stream
regression in the available environment. Existing native buffering can reduce
per-record verification frequency when its capacity actually groups records;
8 KiB is insufficient for some larger encoded records, while larger capacity
has a clear per-sink metadata-memory tradeoff.

When GLX-06.7 source is available, use the follow-up matrix above to decide
whether the consumer should select a 32/64 KiB buffer. Keep the existing safety
checks. Select capacity only from that consumer's latency and memory
requirements; native buffering is not an accepted universal default.

For code optimization, require a separately approved candidate that preserves
path/handle/size validation and fail-stop behavior, then run C5 correctness and
native rollback qualification before adoption. If no such safe candidate is
shown, retain the current record-mode path. No new issue, PR, commit or release
was created; v0.3.0 remains unchanged.

## Scope integrity check

Relative to the verified main base, the only research-branch change is this
untracked checkpoint document. No production Go file, API, `go.mod`, `go.sum`,
Nix file or input, `flake.lock`, CI file, test, or existing safety contract was
changed. `flake.lock` remains SHA-256
`87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`. Issue
#38 was not edited or activated. The original `/workspace/go-filesink`
worktree remains clean.
