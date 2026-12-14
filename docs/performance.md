# Performance and resource characterization

## C6 comparison

C6 compared historical Alternative A (`1967302ef97bb96c71a90aa9104a32a60843f774`,
tree `9fe0db8950f343353e34df9478a87f4bba6c056c`) with Alternative C at the
accepted C5 tree (`4900966039988e84be56fc2e9ee88d0a1fd8534f`). Runs used the
same Linux AMD64/Nix 2.34.0/Go 1.26.12 environment, standard-library
benchmark harness and synthetic records. Performance runs were not
race-instrumented.

The environment was a shared cloud guest with a four-CPU cgroup quota,
`GOMAXPROCS=4`, 32 GiB memory limit and temporary OverlayFS. Append and
structured-log matrices used five repetitions; compression, recovery,
open-loop and sustained cases used three. Inventory scaling used descriptive
single-run probes. No statistical-significance claim is made. Private raw
JSONL, environment records and checksums remain outside the public repository.
The reproducible harness is in the
[`benchmarks/c6` module](https://github.com/DaniDeer/go-filesink/tree/main/benchmarks/c6).

## Findings

- Alternative C materially improved active-writer progress during long gzip
  compression and interrupted recovery comparison, including the 100 MiB
  cases. C4's progress guarantee applies during streaming, not during
  inventory, setup, publication, cleanup or final retention.
- Normal non-rotating write results were mixed: many low-producer cases were
  near Alternative A, with slower C cases under some buffered and high
  producer conditions. No production defect or universal advantage was
  demonstrated.
- One-sink sustained throughput increased in the measured C workload; three
  independent sinks had similar aggregate throughput. The short runs do not
  establish service capacity or overload behavior.
- Repeated inventory and reservation validation cost increased with archive
  count and transformation work-set size. Avoiding a large archive backlog
  is the current operational mitigation. Identity checks and conservative
  recovery must not be weakened for speed.
- Compression streamed with low-single-digit MiB live heap in the exercised
  8–100 MiB producer-free fixtures. Linux process RSS was approximately
  5–9 MiB in those runs. These are bounded observations, not universal memory
  guarantees; process startup, filesystem cache, caller-owned data and other
  processes are distinct.
- Temporary disk usage can approach raw plus staged output for incompressible
  data. Retention applies after safe maintenance and cannot reclaim a raw
  source before successful compression.

## Limits

Native performance on Windows, macOS, and Linux ARM64 was not measured. The
campaign did not isolate every final-inventory phase, long-duration backlog
convergence, or all Rotate/Sync latency during every stream phase. The
functional and native correctness evidence is summarized in
[qualification](qualification.md). No numeric p99, throughput, memory,
fairness, latency, hard-quota, or power-loss target is claimed.

## E07 delivery and integrity characterization

The final-head E07 rerun compared published v0.2.0 at commit
`f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`, tree
`f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`, with candidate PR #36 commit
`0c810eaa73d7e28d087fc11a0e116ff53a285437`, tree
`9d2e6d79055b5616e8a3b5b088b24c9095988ca1`. Both sides used the same corrected
`delivery_compat_benchmark_test.go` (SHA-256
`5775a592429f5c57747df51c6a4720b3b02b1c7e4c5037486c5658f6454025eb`);
candidate-only tests covered record mode, native buffering, JSON logging, and
automatic rotation. The correction restarts timing around the final external
buffer flush. Earlier compatibility “complete” measurements excluded that
flush and are superseded below. Earlier candidate working-tree samples whose
source-tree hash was not captured also remain superseded.

Environment: Linux AMD64, kernel `6.18.64`, AMD EPYC 9V45 host CPU, cgroup
quota 4 CPUs, memory limit 32 GiB, `GOMAXPROCS=1` or `2`, Nix 2.34.0, Go
1.26.12, `GOTOOLCHAIN=local`, read-only modules, and the locked flake
(`flake.lock` SHA-256
`87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`).
Benchmark fixtures used isolated `testing.TempDir` directories on the Cloud
container's OverlayFS. Runs were not race-instrumented and did not explicitly
call `Sink.Sync`; the automatic-rotation benchmark includes each rotation's
internal synchronization of the outgoing segment. No measurement is a
synchronization completion latency. Each matrix point used five
1,000-operation repetitions. Go's `ns/op` is a run average, not an
individual-write percentile. Ranges are across repetitions, not confidence
intervals. The shared guest caused outliers, especially with two runnable
processors.

The paired runs used the following command shape in each exact source
checkout; v0.2.0 ran only the common `BenchmarkCompat*` subset. Candidate-only
measurements used the second command:

```sh
GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOMAXPROCS=1 go test -run '^$' \
  -bench '^(BenchmarkCompatDelivery|BenchmarkCompatConcurrentDirect|BenchmarkCompatJSONDirect|BenchmarkDeliveryPaths|BenchmarkDeliveryConcurrent|BenchmarkJSONDeliveryPaths|BenchmarkSegmentAwareRotation)$' \
  -benchmem -count=5 -benchtime=1000x .
```

```sh
GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOMAXPROCS=1 go test -run '^$' \
  -bench '^(BenchmarkDeliveryPaths|BenchmarkDeliveryConcurrent|BenchmarkJSONDeliveryPaths|BenchmarkSegmentAwareRotation)$' \
  -benchmem -count=5 -benchtime=1000x .
```

### Direct-mode regression check

The paired compatibility harness ran five 1,000-operation repetitions per
point at `GOMAXPROCS=1` and `2`. Median average `ns/op` with repetition range
in parentheses:

| Record | GOMAXPROCS | v0.2.0 direct | Candidate direct |
| --- | ---: | ---: | ---: |
| 128 B | 1 | 353 (342–526) | 365 (333–495) |
| 1 KiB | 1 | 494 (449–643) | 784 (470–1,512) |
| 4 KiB | 1 | 896 (844–1,243) | 874 (838–3,769) |
| 128 B | 2 | 340 (329–864) | 393 (363–526) |
| 1 KiB | 2 | 534 (467–2,942) | 667 (598–1,427) |
| 4 KiB | 2 | 1,040 (894–8,831) | 1,624 (1,280–3,570) |

Results are mixed. Most repetitions overlap, while the 4 KiB/two-processor
median differed amid wide, overlapping ranges. Shared-overlay outliers were
substantial; these measurements do not support a stronger performance claim.

### Paired external-buffer delivery

The common harness compared acknowledgment-only `bufio.Writer` writes with
completed delivery, including the final buffer flush. Values are median
average `ns/op` with the five-run range in parentheses:

| Record | GOMAXPROCS | v0.2.0 ack | Candidate ack | v0.2.0 complete | Candidate complete |
| --- | ---: | ---: | ---: | ---: | ---: |
| 128 B | 1 | 24 (23–209) | 25 (22–94) | 24 (23–40) | 22 (22–23) |
| 1 KiB | 1 | 160 (155–378) | 182 (155–202) | 156 (153–158) | 154 (150–169) |
| 4 KiB | 1 | 632 (623–1,785) | 597 (596–1,333) | 597 (589–608) | 585 (578–702) |
| 128 B | 2 | 25 (24–45) | 95 (28–492) | 38 (29–40) | 31 (28–34) |
| 1 KiB | 2 | 164 (158–205) | 261 (174–717) | 159 (156–161) | 259 (201–294) |
| 4 KiB | 2 | 818 (720–888) | 869 (725–2,575) | 711 (636–918) | 746 (686–872) |

The 2-processor candidate ranges include substantial shared-guest outliers.
These are descriptive run averages, not per-write distributions or
significance tests. `Ack` excludes file delivery; `Complete` times its final
flush, does not call `Sink.Sync`, and validates exact stored byte counts.

### Candidate delivery paths

Median average `ns/op` at `GOMAXPROCS=1` / `2`, with a fixed 8 KiB byte
buffer. “Ack” stops timing after successful memory acceptance and excludes
the final flush. “Complete” includes the final `Flush` and does not call `Sync`.

| Input | Direct | Record rollback | External byte buffer, complete | Native buffer, ack | Native buffer, complete | Native buffer + record, complete |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 128 B | 352 / 357 | 1,501 / 1,622 | 24 / 33 | 80 / 105 | 81 / 92 | 100 / 123 |
| 1 KiB | 480 / 492 | 1,615 / 1,646 | 155 / 169 | 216 / 220 | 211 / 209 | 350 / 337 |
| 4 KiB | 899 / 902 | 1,918 / 1,897 | 619 / 619 | 864 / 648 | 663 / 657 | 1,179 / 1,170 |

“Complete” times the final `Flush`; “Ack” stops timing after
successful in-memory acceptance and flushes outside the timed interval. Record
mode pays for active identity and size checks even when a write succeeds.
Native buffering improves measured acknowledgement latency over direct
delivery, while complete delivery remains similar to a direct write for larger
units. A plain external `bufio.Writer` is faster for these small synthetic
units. Native buffering additionally preserves Write-unit and segment
boundaries, which ordinary byte buffering does not.

Candidate median allocated bytes per operation, again ordered by the path
columns above (\`GOMAXPROCS=1\` / \`2\`):

| Input | Direct | Record rollback | External complete | Native ack | Native complete | Native + record |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 128 B | 0 / 0 | 512 / 512 | 0 / 0 | 17 / 17 | 17 / 17 | 25 / 25 |
| 1 KiB | 0 / 0 | 512 / 512 | 0 / 0 | 15 / 15 | 15 / 15 | 81 / 81 |
| 4 KiB | 0 / 0 | 512 / 512 | 0 / 0 | 12 / 12 | 12 / 12 | 276 / 276 |

\`allocs/op\` was zero for the listed paths except record rollback (3) and
4 KiB native-buffer plus record mode (1). These are Go benchmark amortized
allocation reports, not process allocation rates.

### Concurrent and structured writes

Median average `ns/op` for 1 KiB writes by the stated producer count. The
native “complete” case includes one final flush after all producers join.

| GOMAXPROCS | Producers | v0.2.0 direct | Candidate direct | Native buffer ack | Native buffer complete |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 456 | 457 | 205 | 242 |
| 1 | 4 | 453 | 453 | 217 | 214 |
| 1 | 16 | 457 | 452 | 229 | 216 |
| 2 | 1 | 466 | 478 | 232 | 222 |
| 2 | 4 | 816 | 596 | 264 | 260 |
| 2 | 16 | 808 | 734 | 273 | 343 |

Two-processor runs were more variable and do not establish significance. The
paired standard `slog.JSONHandler` direct benchmark measured 554/554 ns
(v0.2.0/candidate) at `GOMAXPROCS=1` and 563/648 ns at `GOMAXPROCS=2`.
Candidate record-integrity writes measured 1,501/1,622 ns and native buffered
complete delivery measured 247/265 ns at `GOMAXPROCS=1`/`2`. The buffered
complete case includes the final flush and validates exact stored JSON bytes;
logger convenience methods still do not expose handler errors.

Automatic-rotation measurements used 512-byte units, a 16 KiB threshold, and
an 8 KiB native buffer. At `GOMAXPROCS=1`, direct and native buffered medians
were 16.9 and 16.4 µs/op; at `GOMAXPROCS=2`, 14.8 and 15.5 µs/op. Both
reconstructed all bytes into complete units, averaged 0.032 segments per
Write, and filled segments to 97.66% on average. This synthetic setup does
not establish a general rotation speedup or archive-utilization guarantee.

Reported `B/op` and `allocs/op` are amortized benchmark measurements. For
successful stream and buffer writes they were near zero per operation; record
mode showed about 512 B and 3 allocations per 1 KiB direct write in the
one-processor run. The configured 8 KiB buffer also owns an `int` boundary
for each pending nonempty unit: metadata is bounded by the byte capacity, but
the worst case of 8,192 one-byte units can use substantially more memory than
the byte slice itself. A positive `MaxDelay` adds one worker per sink; direct
mode adds none. Worker exit and Linux fixture-descriptor cleanup were tested
over repeated cycles, but process RSS, CPU time, and native handle counts on
Windows/macOS were not independently measured here.

These microbenchmarks omit explicit `Sink.Sync` calls, compression/retention service capacity,
multi-sink contention, end-to-end slog error reporting, and storage-device
flush costs. They do not set a consumer latency target. They support retaining
the small optional feature for its delivery and segment-integrity semantics,
not a universal performance claim.

The final-head raw outputs and checksummed environment manifest are retained
outside the public repository under
`/workspace/gfsc6-private/e07-record-delivery-20261214/final-head-0c810eaa`.
Each matrix point has five 1,000-operation repetitions; the ranges are the
observed run-average `ns/op` values, not confidence intervals or per-write
latencies. The private manifest records source identities and all raw SHA-256
values; no raw dataset is published here.
