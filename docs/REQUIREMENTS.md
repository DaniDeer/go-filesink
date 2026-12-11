# Requirements — initial design baseline

Owner approved an independent implementation on 2026-12-11 after evaluating three alternatives. The following requirements are the proposed acceptance baseline; individual API and policy decisions need review in GFS-01.

## Purpose and scope

A reusable file sink for logging, audit, diagnostic and other continuous byte output. It is not a storage database or a durable transactional journal. Initial scope: single process, one owner per active path, multiple goroutines, size-based and manual rotation, retention, optional gzip, explicit resource lifecycle. Linux AMD64/ARM64, Windows AMD64, macOS ARM64. No multi-process coordination, cloud shipping, encryption, network listeners, exporters or time-based scheduling in the initial scope.

| ID | Requirement | Acceptance evidence |
| --- | --- | --- |
| GFS-R01 | Explicit open; return configuration and acquisition errors | Invalid target directory, parent file, invalid type; no partially usable sink |
| GFS-R02 | Preserve existing data; append without accidental truncation | Existing content unchanged on open; exact appended bytes |
| GFS-R03 | Explicit path ownership and permissions | Reject unsupported file types; decide symlink policy; restrictive defaults; platform-specific behavior |
| GFS-R04 | Native io.Writer and io.Closer semantics | Partial write counts and errors correct; no ambiguous retry after bytes accepted |
| GFS-R05 | Serialize writes, rotation, sync and shutdown | Race and concurrency tests; no split successful write across segments |
| GFS-R06 | Terminal close; repeated and concurrent close complete consistently | No new handles or workers after close; persistent cleanup result; all closers attempted |
| GFS-R07 | No unmanaged workers or resource leaks | Repeated open/write/close, worker and descriptor validation |
| GFS-R08 | Size and manual rotation without silent overwrite | Boundary writes, oversized write policy, collision and bounded search tests |
| GFS-R09 | Recover safely from file operation failures | Inject open, rename, close and sync failures; retain existing bytes; define failed state |
| GFS-R10 | Retention restricted to owned archives | Never delete active file or unrelated files; count and age policies; deterministic order |
| GFS-R11 | Total archive byte budget | Define scope, ordering and transient overshoot; never promise a hard filesystem quota |
| GFS-R12 | Safe optional gzip | Exclusive temporary file, check all write and close results, publish safely; source retained on failure |
| GFS-R13 | Safe recovery of interrupted compression | Existing nonempty archive is not proof of equivalence; corrupt or conflicting archive cannot trigger source deletion |
| GFS-R14 | Observable maintenance and cleanup errors | Native wrapped errors; no stderr-only handling or recursive logging; explicit maintenance result |
| GFS-R15 | Explicit durability semantics | Direct writes initially; Sync separate from write; distinguish process crash from power loss |
| GFS-R16 | Bounded memory and work | Streaming compression; bounded naming attempts; no unbounded background queue; benchmark latency and throughput |
| GFS-R17 | Independent standard-library production build | Dependency graph verification; no forced downstream build tags |
| GFS-R18 | Native platform acceptance | Race tests on four runners, fault tests, integration with slog and go-logx; distinguish simulated failure from native evidence |

## Compatibility

The eventual go-logx integration should preserve `New(Config) (*slog.Logger, Cleanup, error)`, independent sink levels, console behavior and static enrichment. Existing file behavior uses 100 MiB, five backups, 30 days and gzip; these are migration inputs, not necessarily go-filesink defaults. A zero-sink logger remains valid. Existing 8 KiB buffering is not a required default for the new sink. No change to go-logx is authorized by this document.
