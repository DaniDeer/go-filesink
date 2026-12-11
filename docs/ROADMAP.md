# Roadmap

Each phase requires its own approval. GFS-01 is approved with the [recorded qualifications](ARCHITECTURE.md#architecture-decisions). Use the [acceptance matrix](ACCEPTANCE.md) as the test backlog. Record actual commands, results, skips and remaining limitations at every gate.

| Phase | Deliverable | Independent exit evidence |
| --- | --- | --- |
| GFS-01 | Requirements assessment, API and safety contracts, engineering plan and acceptance matrix. | Owner approved D1–D7 with qualifications and authorized GFS-02. |
| GFS-02 | Root Go module and package scaffold, canonical locked Nix flake, Codespaces devcontainer, bootstrap, verification scripts and pinned CI. | Local module and tooling checks, one meaningful scaffold-level verification, cold and repeated locked bootstrap, nonempty coverage artifacts once testable code exists, and a linted native CI matrix. Report hosted checks as pending until an authorized workflow runs. |
| GFS-03 | Validated file acquisition, append, path/type checks and permissions. | Targeted GFS-R01–R03 tests on seeded files, invalid targets, create collision and permission boundaries. |
| GFS-04 | Byte counts, sync, serialized lifecycle and terminal close. | Fault tests for partial writes and cleanup errors, resource accounting and race-tested concurrent writes/close. |
| GFS-05 | Manual and size rotation, namespace reservation, no-replace publication and core restart recovery. | Native filesystem primitive checks and exact-byte tests for thresholds, collisions, sharing errors and each rotation mutation boundary. Revisit D4 if platform evidence disagrees. |
| GFS-06 | Explicit maintenance, retention identity, age/count/byte limits. | Deterministic clock and ordering tests, unrelated-file preservation and repeatable recovery from interrupted unlink/removal. |
| GFS-07 | Streaming gzip and conservative interrupted-state recovery. | Complete and corrupt fixtures, byte-for-byte recovery comparison, publish/unlink failures and restart tests. |
| GFS-08 | Integrated behavior and observability. | Concurrent churn under the race detector, subprocess interruption at each persisted step, explicit error observation and a test-only `slog` example. |
| GFS-09 | Resource, security and performance characterization. | Descriptor and worker accounting, allocation/latency/throughput measurements, coverage report and pinned vulnerability checks. |
| GFS-10 | Standalone release readiness. | Native test reports for four targets, documented supported filesystem conditions, final dependency scan and owner sign-off before publication. |
| GFS-11 | Separately approved go-logx integration. | Preserve factory signature, zero-sink behavior, independent levels and static enrichment. Validate cleanup reporting and migration inputs with native and integrated regressions before removing the old dependency and closing the parent milestone. |

## Recommended next task

After the owner accepts GFS-02, authorize GFS-03. Start with failing acquisition tests for GFS-R01–R03, then implement configuration validation, regular-file append and exclusive creation using the approved ownership contract. Keep the Go 1.26.12 baseline and defer rotation, gzip, retention, and the license decision to their respective checkpoints.
