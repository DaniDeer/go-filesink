# Roadmap

Each phase requires owner authorization; C2 is currently in implementation. Use the
[acceptance matrix](ACCEPTANCE.md) as the test backlog. Record exact revisions,
commands, outcomes, skips and remaining limitations at every gate. Alternative
A remains the production implementation until C1–C6 and final owner review are
complete.

| Phase | Deliverable | Independent exit evidence |
| --- | --- | --- |
| GFS-01 | Requirements assessment, API and safety contracts, engineering plan and acceptance matrix. | Owner approved D1–D7 with qualifications and authorized GFS-02. |
| GFS-02 | Root Go module and package scaffold, canonical locked Nix flake, Codespaces devcontainer, bootstrap, verification scripts and pinned CI. | Local module and tooling checks, meaningful scaffold verification, cold and repeated locked bootstrap, nonempty coverage artifacts once testable code exists, and native CI. |
| GFS-03 | Validated file acquisition, append, path/type checks and permissions. | Targeted GFS-R01–R03 cases on seeded files, invalid targets, create collision and permission boundaries. |
| GFS-04 | Byte counts, sync, serialized lifecycle and terminal close. | Fault tests for partial writes and cleanup errors, resource accounting and race-tested concurrent writes/close. |
| GFS-05 | Manual and size rotation, namespace reservation, no-replace publication and core restart recovery. | Native filesystem primitive checks and exact-byte tests for thresholds, collisions, sharing errors and each rotation mutation boundary. Revisit D4 if platform evidence disagrees. |
| GFS-06 | Explicit maintenance, retention identity, age/count/byte limits. | Deterministic clock and ordering tests, unrelated-file preservation and repeatable recovery from interrupted unlink/removal. |
| GFS-07 | Streaming gzip and conservative interrupted-state recovery. | Complete and corrupt fixtures, byte-for-byte recovery comparison, publish/unlink failures and restart tests. |
| GFS-08 | Integrated behavior and observability. | Concurrent churn under race detection, subprocess interruption at persisted steps, explicit error observation and a test-only `slog` example. |
| GFS-09 | Resource, security and performance characterization. | Descriptor and worker accounting, allocation/latency/throughput measurements, coverage report and pinned vulnerability checks. |
| GFS-10 | Standalone release readiness. | Native reports for four targets, documented supported filesystem conditions, final dependency scan and separate owner sign-off before publication. |
| C0 | Freeze and document Alternative C; align with licensed main and acceptance matrix. Documentation only. | Verify remote revision, PR #9, MIT text and source/tooling equivalence; owner reviews architecture and diagrams; applicable documentation checks pass. No C code. |
| C1 | Add lifecycle admission and Close barrier while retaining full operation serialization. Preserve the zero-value closed `Sink`. | Race-tested admission and shutdown barriers; rejected queued `Maintain` performs no filesystem I/O. Merged and accepted on main after all five hosted checks passed. C1 retains one serialization lock and has no reservation subsystem. |
| C2 | Add archive/store synchronization, ownership, identity coordination, reservations and failure publication while retaining full operation serialization. | Prove only `active -> store` nesting, no reverse acquisition, correct identity publication/mismatch handling, reservation lifecycle and classification, exact handle cleanup, and existing recovery/no-replace contracts. Current branch: `gfs-c2-archive-ownership`; local acceptance and hosted native validation are required before owner review. No C4 streaming progress is introduced. |
| C3 | Add finite maintenance work sets, final-inventory retention, approved eligibility rules and `ErrRetentionUnsatisfied`, still retaining full operation serialization. | Deterministic policy tests cover gzip modes, clock changes, later raw archives, ineligible oldest entries, exact assessment point and native error preservation. No concurrent overlap is activated. Requires separate authorization. |
| C4 | Activate concurrent maintenance by moving long compression and raw/gzip recovery-comparison streaming outside operation locks. | Channel barriers prove progress during blocked streams; reservations protect live artifacts; exact bytes, identity, terminal states and retention contracts remain correct. Requires separate authorization. |
| C5 | Complete correctness, security, ownership, recovery, interruption, race and native-platform acceptance. | Full race/fault suite, bounded isolated ENOSPC, every process-interruption boundary twice, and Linux AMD64/ARM64, Windows AMD64, macOS ARM64 pass. C remains unaccepted for production until C6 and final owner review. Requires separate authorization. |
| C6 | Characterize candidate C against Alternative A for performance and resource use. | Reproducible normal-write overhead, store-lock wait, retention-related write/rotation latency, compression/recovery, backlog, temporary storage and bounded multi-sink contention. Owner evaluates results; no numerical target is invented here. C5 and C6 plus final owner review are required before C is accepted for production. Requires separate authorization. |
| GFS-E04 | Consumer Integration Design before GFS-11. Design only; do not modify go-logx. | Record exact go-logx consumer baseline; buffering/durability policy; caller-owned maintenance scheduling and retry; diagnostics separate from failed handler invocations; managed sink sync/shutdown; legacy archive migration; and whether a future observation API is justified. Not started; requires separate authorization. |
| GFS-11 | Separately approved go-logx integration after C acceptance and E04 review. | Preserve factory signature, zero-sink behavior, independent levels and static enrichment. Validate cleanup reporting and migration inputs with native and integrated regressions before removing the old dependency. Not started. |

## Recommended next task

C2 is the current implementation milestone. After local gates and hosted native
checks pass, stop at owner review before beginning C3. GFS-E04 must be completed
and reviewed before GFS-11. Release publication remains separately approved.
