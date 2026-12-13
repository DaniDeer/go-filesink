# C6 benchmark harness

This standalone module measures the go-filesink C6 workload families. It uses
only the Go standard library and a local go-filesink replacement. Its module is
separate from the production module and does not add production dependencies.
The current resource probes use Linux `/proc` and `getrusage`; run them in the
canonical Linux Nix environment. Results are workload observations, not
statistical claims or universal performance guarantees.

From the repository root, run a workload against the current checkout:

```sh
./benchmarks/c6/run.sh -mode=append -backend=sink -reps=5 -out=/tmp/c6-append.jsonl
./benchmarks/c6/run.sh -mode=slog -backend=sink -reps=5 -out=/tmp/c6-slog.jsonl
./benchmarks/c6/run.sh -mode=compression -backend=sink -reps=3 -out=/tmp/c6-compression.jsonl
./benchmarks/c6/run.sh -mode=recovery -backend=sink -reps=3 -out=/tmp/c6-recovery.jsonl
./benchmarks/c6/run.sh -mode=scaling -backend=sink -reps=1 -out=/tmp/c6-scaling.jsonl
./benchmarks/c6/run.sh -mode=sustained -backend=sink -reps=3 -out=/tmp/c6-sustained.jsonl
```

Compare the historical Alternative A worktree by setting
`GFS_C6_SOURCE=/absolute/path/to/alternative-a-worktree` for the same command.
Use `-backend=os-file` for direct `os.File` append and structured-handler
baselines where supported. The harness writes synthetic data only in temporary
directories and removes them after each case. Preserve JSONL outputs privately
and record checksums with the exact source revision and environment.

The `compression` mode samples writes after the stage appears and separately
times `Maintain`. The `openloop` mode uses a bounded fixed-rate producer. The
`sustained` mode runs four structured producers per sink with 8 KiB caller
buffering and an external 500 ms maintenance cadence. `memory` isolates a
single producer-free compression pass in a fresh process:

```sh
./benchmarks/c6/run.sh --memory -backend=C -mib=100 -compressible=false
```

The workload binary supports `append`, `slog`, `sync`, `lifecycle`, `rotation`,
`compression`, `openloop`, `recovery`, `scaling`, `sustained`, and `all`. Its
flags are emitted by `-h`. Repeat representative cases at least five times.
The committed harness is not a CI performance gate; it does not create latency
thresholds. For comparable A/B runs, use identical flags, fresh output files,
source snapshots, and a quiet, bounded environment.
