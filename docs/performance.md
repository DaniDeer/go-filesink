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
