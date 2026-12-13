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

## GFS-01 requirements assessment

The requirement IDs above remain the traceability baseline. The [architecture proposal](ARCHITECTURE.md) and [acceptance matrix](ACCEPTANCE.md) apply the following owner-approved interpretations. Native qualification remains required for D4.

| Requirements | Decision needed | Proposed interpretation |
| --- | --- | --- |
| GFS-R02–R03, GFS-R10 | Path ownership and safe archive admission need a trust boundary. Filename patterns alone allow accidental deletion. | Require a caller-controlled parent, regular-file append and a versioned private archive namespace with identity checks. Leave invalid or ambiguous artifacts for inspection. |
| GFS-R04–R06, GFS-R14 | Compression and retention failures can occur after a caller's bytes have been accepted. Alerting through a logger is insufficient because `slog.Logger` discards handler errors. | Report write acceptance and pre-write rotation errors through `Write`. Return maintenance failures through an explicit `Maintain`, with cleanup errors observable through `Close`. The caller controls scheduling and reporting. |
| GFS-R05, GFS-R08 | Preserving one write in a single segment conflicts with a strict size cap for oversized requests. | Treat the size limit as a rotation threshold. Permit one oversized request in an empty segment and rotate before its next nonempty append. |
| GFS-R08–R09, GFS-R12–R15 | No-overwrite publication, single-step active replacement and power-loss durability are different properties with different platform support. | Qualify same-filesystem no-replace publication on native targets. Define explicit recoverable name states, terminal failure on uncertainty and a file-level sync contract. Treat process interruption and power loss as separate verification scopes. |
| GFS-R10–R13, GFS-R16 | Counting by age or bytes needs an ordering, accounting units and a policy for interrupted compression, clock movement and temporary overhead. | Use sequence order, wall-clock rotation timestamps and published byte sizes after successful recovery/compression. Bound file-count bookkeeping and buffers. Treat compression time and temporary disk usage as workload-dependent. |
| GFS-R17–R18 | A production dependency on logging integrations would conflict with library independence. Release gates and downstream integration approval occur at different milestones. | Test `slog` interoperability with test-only imports and qualify the standalone library on the four native targets in GFS-10. Run the go-logx factory regression in GFS-11 before its integration ships. |

The [architecture decisions](ARCHITECTURE.md#architecture-decisions) record the approved package layout and contracts. The owner-selected MIT terms are in the root [LICENSE](../LICENSE); license selection is separate from approval to publish a release. Go 1.26.2 compatibility has separate evidence. Initial scope excludes multi-process coordination, network filesystems without qualification, time-triggered rotation and power-loss recovery guarantees.

## C3 implementation clarifications

The approved C3 implementation retains full filesystem-operation serialization and caller-owned synchronous maintenance. Each pass captures one clock value and a finite set of verified segment identities and expected recovery/compression states. Later inventory entries are not adopted into that transformation set. Recovery may hand the same verified segment to compression. After successful transformations, a separate verified final inventory accounts for all completed archives, including later raw archives. Each archive is charged once by published gzip size or raw size; active files, stages, metadata and allocated-block overhead are excluded.

Retention evaluates age from each recorded rotation timestamp independently of sequence and deletes eligible expired entries first in ascending sequence order. Count and logical-byte limits then preserve the newest sequence suffix. Gzip-enabled raw archives outside the initial work set count but cannot be deleted until compressed; a required ineligible oldest entry blocks deletion of newer history. Gzip-disabled raw archives are ordinarily eligible. `ErrRetentionUnsatisfied` is returned only when the final post-deletion assessment remains over an enabled limit because safe deletions are blocked by eligibility. It is discoverable with `errors.Is`, nonterminal, and distinct from native I/O, ambiguous ownership, `ErrFailed`, and `Close` cleanup errors. The policy is assessed at one serialized transaction point, not enforced as a continuous quota.

## C4 concurrent maintenance clarifications

Maintenance remains explicit, synchronous to its caller, and single-flight. It captures the C3 finite work set under `storeMu`; for compression and published-gzip recovery it registers a reservation and opens verified handles under that lock, then releases both operation locks during long streaming or exact-byte comparison. It closes owned handles before reacquiring `storeMu` to validate current terminal health, published active identity, reservation and archive identities before publication or deletion. A live streaming stage may change size and modification time while its file identity remains stable.

`Rotate` remains protected for its full transaction by `activeMu` followed by `storeMu`. `Write` and `Sync` use `activeMu` and a brief store health check. These active operations can progress during blocked archive streaming. They can still contend during store-only scans, setup, publication, cleanup and continuous final-inventory/retention assessment. A rotation after final assessment may create temporary policy overshoot. `Close` rejects queued unadmitted streaming maintenance and drains admitted operations before closing the active handle. C4 adds no fairness, cancellation, bounded-latency, bounded-shutdown, continuous-quota or power-loss guarantee.

## C5 correctness acceptance evidence

C5 preserves the accepted C1–C4 implementation and adds regression tests for terminal rotation failure during successful compression, terminal failure after successful recovery comparison, simultaneous recovery and terminal errors, and process interruption after concurrent Write/Sync/Rotate progress. The subprocess test reopens and recovers twice and checks active bytes, decoded archive bytes, archive inventory and completed archive identity. The focused set passed 100 race-enabled repetitions; the full race suite passed three repetitions. The six local Nix gates passed with Go 1.26.12 and 90.2% statement coverage.

An opt-in Linux test on the rootless development container's private 64 MiB `/dev/shm` tmpfs observed append and gzip-stage `ENOSPC`; metadata exhaustion was intentionally not attempted there because it has millions of inodes. A separate bounded rootless container used a private 16 MiB tmpfs with 128 inodes and reproduced native rotation reservation `ENOSPC` before filesystem mutation. It verified active identity and bytes, archive inventory, zero accepted bytes for threshold-triggered rotation, continued append usability, and successful retry, maintenance, close and reopen after removing only test-owned fillers. A deterministic 4 MiB incompressible archive caused stage `ENOSPC` on the same boundary and compressed after space was released. The tests require the operator's explicit `private-disposable-verified` acknowledgment; an empty/capacity-limited filesystem alone is not evidence of isolation. These outcomes qualify this Linux tmpfs configuration, not all filesystems. Cleanup/unlink-specific actual ENOSPC remains untested. Process-interruption tests do not establish power-loss durability.

### C5 bounded-storage follow-up — 2026-12-13

The preceding 64 MiB `/dev/shm` observation was superseded by a separate rootless container with a private 16 MiB tmpfs and an enforced 128-inode count. The opt-in regression observed native rotation-reservation `ENOSPC`, preserved the active identity and archive inventory on both manual and threshold-triggered pre-mutation failure, reported zero accepted bytes for the threshold write, allowed a later append, and successfully rotated, maintained, closed, reopened, and recovered after test-owned filler removal. The same run observed native append and stage `ENOSPC`; the positive append count was 524,288 bytes of 2,097,140. This is filesystem-specific evidence and does not claim that all filesystems fail metadata allocation the same way. The test requires an operator acknowledgment that the mounted tmpfs is private and disposable; capacity and emptiness alone do not prove this.

Storage-test head `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five
hosted checks in workflow `49089950747`, including native Linux ARM64, Windows
AMD64 and macOS ARM64. This completes the C5 hosted matrix. C6 and owner acceptance are now complete for the standalone architecture; consumer integration acceptance remains outstanding.
