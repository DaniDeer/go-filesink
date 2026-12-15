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

The prior E07 rerun compared published v0.2.0 at commit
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

## E07.5 direct-delivery and resource follow-up

To investigate the direct-mode medians that were slower in some earlier
paired rows, the common v0.2.0-compatible harness was rerun on published
v0.2.0 (`f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`, tree
`f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`) and PR #36 head
`13b71a748d5cfb8ba525e8b818d4c2123c816e86` (tree
`a967eae798432ac972660211869cb08e730e0d7f`). The production source in that
head is identical to commit `f8fb0b854ca8b6b5b2f9a21584641cf579b4a0e9`, tree
`d93037bdf26eaaf95a2ae38a037fa7e36cb0d952`; the later head changes in this
measurement set are tests and benchmarks only. The shared compatibility
harness SHA-256 is
`5775a592429f5c57747df51c6a4720b3b02b1c7e4c5037486c5658f6454025eb`.

Environment: Linux AMD64, kernel `6.18.64`, Intel Xeon Platinum 8573C, a
four-CPU cgroup quota, 32 GiB memory limit, and `/repo` on the container's
OverlayFS. The locked Nix 2.34.0 / Go 1.26.12 environment used
`GOTOOLCHAIN=local`, read-only modules, the existing `flake.lock` (SHA-256
`87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`), and
`GOMAXPROCS=1` or `2`. Benchmark rounds alternated candidate then baseline,
with five 10,000-operation runs per point. Runs were not race-instrumented.
The harness validates accepted byte totals and exact stored bytes. Values are
Go run-average `ns/op`, not per-write percentiles. The shared guest produced
outliers; these are descriptive medians and ranges, not significance tests.

The paired compatibility measurements were run in each exact source checkout
with the same `delivery_compat_benchmark_test.go` file and alternating
candidate/baseline rounds. Prepare detached checkouts and place the common
harness into the v0.2.0 checkout:

```sh
git worktree add --detach /tmp/go-filesink-v020 f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d
git worktree add --detach /tmp/go-filesink-e07 13b71a748d5cfb8ba525e8b818d4c2123c816e86
cp /tmp/go-filesink-e07/delivery_compat_benchmark_test.go /tmp/go-filesink-v020/
```

Run one 10,000-operation sample per invocation, alternating candidate then
baseline for five rounds at each `GOMAXPROCS` value:

```sh
for procs in 1 2; do
  for round in 1 2 3 4 5; do
    for checkout in /tmp/go-filesink-e07 /tmp/go-filesink-v020; do
      (cd "$checkout" && GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOMAXPROCS="$procs" \
        go test -run '^$' \
        -bench '^(BenchmarkCompatDelivery|BenchmarkCompatConcurrentDirect|BenchmarkCompatJSONDirect)$' \
        -benchmem -count=1 -benchtime=10000x .)
    done
  done
done
```

Candidate-only delivery, JSON, rotation, and `BenchmarkFilesink` paths used
five 10,000-operation runs at each `GOMAXPROCS` value:

```sh
for procs in 1 2; do
  (cd /tmp/go-filesink-e07 && GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOMAXPROCS="$procs" \
    go test -run '^$' \
    -bench '^(BenchmarkDeliveryPaths|BenchmarkDeliveryConcurrent|BenchmarkJSONDeliveryPaths|BenchmarkSegmentAwareRotation|BenchmarkFilesink)$' \
    -benchmem -count=5 -benchtime=10000x .)
done
```

The in-memory partial-compaction case used five 100-drain repetitions at
`GOMAXPROCS=1`:

```sh
(cd /tmp/go-filesink-e07 && GOTOOLCHAIN=local GOFLAGS=-mod=readonly GOMAXPROCS=1 \
  go test -run '^$' -bench '^BenchmarkPartialBufferCompaction$' \
  -benchmem -count=5 -benchtime=100x .)
```

### Paired direct writes and JSON delivery

Median average `ns/op` (range across five runs), baseline then candidate:

| Workload | GOMAXPROCS | v0.2.0 | Candidate |
| --- | ---: | ---: | ---: |
| 128 B direct | 1 | 712 (600–2,065) | 633 (578–680) |
| 1 KiB direct | 1 | 1,102 (949–1,131) | 985 (960–1,988) |
| 4 KiB direct | 1 | 2,292 (2,187–2,518) | 2,151 (1,830–2,480) |
| 128 B direct | 2 | 621 (615–706) | 634 (613–653) |
| 1 KiB direct | 2 | 1,156 (1,031–2,168) | 1,034 (953–1,966) |
| 4 KiB direct | 2 | 2,535 (2,157–4,545) | 3,375 (1,891–7,570) |
| `slog.JSONHandler` direct | 1 | 973 (914–1,213) | 1,021 (851–1,215) |
| `slog.JSONHandler` direct | 2 | 929 (852–1,184) | 996 (938–1,003) |

The 4 KiB/two-processor candidate median is slower, but its wide range
overlaps the baseline range. Other medians move in both directions. The
measurements do not establish a reproducible regression or a universal
improvement. The candidate holds `storeMu` across the short health-check,
automatic-rotation, and active-append transaction so a store-only terminal
verdict cannot race a successful stream write. Removing that serialization
would reopen an ownership race; it remains part of the safety contract.

### Concurrent direct writers

Median average `ns/op` for 1 KiB writes (range across five runs):

| GOMAXPROCS | Producers | v0.2.0 | Candidate |
| ---: | ---: | ---: | ---: |
| 1 | 1 | 1,101 (899–1,316) | 1,377 (1,066–1,697) |
| 1 | 4 | 956 (896–1,198) | 1,052 (919–1,773) |
| 1 | 16 | 812 (811–1,155) | 917 (890–1,603) |
| 2 | 1 | 1,171 (1,009–1,452) | 1,120 (1,045–2,641) |
| 2 | 4 | 1,487 (1,278–1,827) | 1,454 (1,142–3,137) |
| 2 | 16 | 1,341 (1,269–1,577) | 1,406 (1,279–5,206) |

The one-processor candidate medians are somewhat higher, while the two-
processor medians are mixed with much wider candidate outliers. This shared
guest cannot isolate mutex cost from scheduling interference. The ordinary
stream path adds a mutex operation but no per-write path identity or stat
syscall. No optimization is justified that would remove the terminal-health
serialization.

### Candidate delivery modes and rotation

Candidate-only measurements used the existing `BenchmarkDeliveryPaths` and
`BenchmarkFilesink` tests, with 10,000 operations and five repetitions. For a
1 KiB record at `GOMAXPROCS=1`, direct stream measured 971 ns/op (810–1,096),
direct record mode 2,656 ns/op (2,347–3,123; 512 B/op, three allocations),
native buffer acknowledgment 1,021 ns/op (423–1,326; 1 B/op), and completed
native buffering 340 ns/op (319–401; 1 B/op). Native record-buffer completion
measured 567 ns/op (510–624; 67 B/op). The acknowledged-buffer timing stops
before the final explicit flush but includes any capacity-triggered delivery;
the complete case includes its final flush. Neither case calls `Sync`.

The compatible automatic-rotation benchmark includes the outgoing segment's
internal `Sync` and the following write. At `GOMAXPROCS=1`, the median was
864 us/op (775–1,910) for the candidate and 1,781 us/op (861–1,847) for
v0.2.0; at `GOMAXPROCS=2`, 1,766 us/op (1,256–1,830) and 1,226 us/op
(888–1,992). The broad overlapping ranges do not establish a rotation
regression or speedup. Isolated explicit `Sync` medians were 379 us/op
(339–406) vs 402 us/op (365–608) at one processor and 351 us/op (282–444)
vs 356 us/op (336–437) at two processors. These storage-dependent values are
not a consumer latency guarantee.

### Bounded buffer memory and partial-prefix work

With an 8 KiB byte capacity, `TestBufferedBytesAndBoundaryMetadataStayWithinConfiguredCapacity`
fills the buffer with 8,192 one-byte units and verifies both slice capacities
stay within the configured maximum. On 64-bit targets the worst-case boundary
backing array is 8,192 `int` values (64 KiB), in addition to the 8 KiB payload
buffer and slice/allocation overhead. The byte limit does not imply the same
total-memory limit. Typical 128 B, 1 KiB, and 4 KiB benchmark units require
fewer boundaries; candidate allocation data is recorded above and in the
private raw results.

`BenchmarkPartialBufferCompaction` isolates repeated one-byte consumption
from an in-memory batch. At `GOMAXPROCS=1`, five runs of 100 complete drains
measured medians of 19.7 us for 128 units, 0.99 ms for 1,024 units, and
32.5 ms for 8,192 units. This fault-path synthetic workload excludes file I/O
and demonstrates quadratic copy/metadata adjustment when every retry advances
only one byte. Such repeated short progress is pathological; no additional
buffer-offset data structure was added without representative end-to-end
evidence. The configured byte capacity bounds the data involved, but callers
should not treat the current compaction path as constant-time.

Raw result files and exact environment manifest are retained privately at
`/workspace/gfsc6-private/e075-hardening-13b71a7`. The directory includes the
full five-run source outputs, ordering files, candidate-path measurements, and
the partial-compaction benchmark. Its `SHA256SUMS` file has SHA-256
`1c2002566bfa0f23c834fdbd963d16a6dfbe49e84359fba6bf6dc82b89d9edba`;
incomplete exploratory runs are separated under `incomplete/` and are
excluded from the reported tables. No private raw measurements are in the
public repository.
