# Roadmap

Each phase requires owner authorization; C6 is measured and at owner review. Use
the [acceptance matrix](ACCEPTANCE.md) as the test backlog. Record exact revisions,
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
| C2 | Add archive/store synchronization, ownership, identity coordination, reservations and failure publication while retaining full operation serialization. | Merged in PR #12; accepted head `4fb3249d88791d5424bc969238de8817ec6ebe73`, tree `48dee5bb8b0e72b3f77d6b18a552435b4d0ad815`; all five hosted checks passed. No C4 streaming progress was introduced. |
| C3 | Add finite maintenance work sets, final-inventory retention, approved eligibility rules and `ErrRetentionUnsatisfied`, initially retaining full operation serialization. | Merged in PR #13 at `69b69307690f65ab73f15b99661f44290ce509ed`, tree `ba0a818814c5106aa296293413cf0b428180fdbc`; all five hosted checks passed. Merged main is `c0e5121baeb6df3a8e174266b259cff582645777`; merged-main workflow 49027575153 passed all five checks. |
| C4 | Activate concurrent maintenance by moving long compression and raw/gzip recovery-comparison streaming outside operation locks. | Merged PR #14 at `5131e7215f85bbae7f7521157a64a224537e18b9`, tree `a88f74b858bef8f7fc4e911a16a15c74ec4e67de`; all five PR checks and merged-main workflow `49035522937` passed. |
| C5 | Complete correctness, security, ownership, recovery, interruption, race and native-platform acceptance. | Initial PR #15 head `8c910f247b7217efc3a8b71c026c610ad8190026` passed all five checks in workflow `49039489679`. Storage-test follow-up `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five in workflow `49089950747`. Actual bounded metadata `ENOSPC` was reproduced on a private 16 MiB/128-inode tmpfs. Alternative C remains unaccepted until C5, C6 and final owner review. |
| C6 | Characterize candidate C against Alternative A for performance and resource use. | Measured on 2026-12-13 from verified A/C5 baselines; private report and checksums retained. PR #16 implementation candidate passed all five hosted checks in workflow `49102324243`; owner review remains pending. Inventory/reservation scans show material cost at high backlog. No numerical target is invented. C5 is accepted; C6 evidence and final owner review are required before C is accepted for production. |
| GFS-E04 | Consumer Integration Design before GFS-11. Design only; do not modify go-logx. | Record exact go-logx consumer baseline; buffering/durability policy; caller-owned maintenance scheduling and retry; diagnostics separate from failed handler invocations; managed sink sync/shutdown; legacy archive migration; and whether a future observation API is justified. Not started; requires separate authorization. |
| GFS-11 | Separately approved go-logx integration after C acceptance and E04 review. | Preserve factory signature, zero-sink behavior, independent levels and static enrichment. Validate cleanup reporting and migration inputs with native and integrated regressions before removing the old dependency. Not started. |

## Recommended next task

C5 passed final technical review and PR #15 was merged. C6 characterization is complete at the measurement level and is at owner review; no production optimization was made. GFS-E04 remains unstarted and requires separate authorization before GFS-11. Release publication remains separately approved.

## C5 bounded-storage follow-up — 2026-12-13

The initial C5 row's metadata-exhaustion limitation was closed by a real
Linux test in a separate private tmpfs (16 MiB, 128 inodes). Actual native
rotation allocation `ENOSPC`, append partial-write `ENOSPC`, and gzip-stage
`ENOSPC` passed with recovery after releasing only test-owned fillers.
Storage-test head `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five
hosted checks in workflow `49089950747`. At this historical C5 follow-up checkpoint, final owner review remained the stop
point and C6 had not yet started.
