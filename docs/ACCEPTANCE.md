# Acceptance test matrix

This matrix tracks the approved GFS-01 contracts and staged C architecture. GFS-03 through C5 cover acquisition, lifecycle, rotation, retention, recovery, compression, concurrency and correctness/native/resource acceptance. The owner accepted C6 and selected Alternative C as the final standalone architecture on 2026-12-13, within the measured and hosted-validated scope below. Consumer integration and consumer production acceptance remain separate. Run filesystem-mutating tests in isolated temporary directories using synthetic content. Use a deterministic clock, channel barriers and narrow instance-local fault injection. Native tests exercise OS behavior alongside injected failures.

| Requirement | Cases and pass criteria | First gate |
| --- | --- | --- |
| GFS-R01 | Table-test empty filename, each negative limit, absent/non-directory parent, inaccessible path and invalid target. Return a nil sink and the expected classified error. On a failure after acquiring a handle, verify cleanup runs and any cleanup error survives. | GFS-03 |
| GFS-R02 | Open an existing seeded file, compare its bytes and identity before writing, append records, close and reopen using a relative path resolved at acquisition. Verify exact concatenation and no truncation. Exercise exclusive create collision. | GFS-03 |
| GFS-R03 | Verify restrictive creation modes under a controlled Unix umask, existing mode preservation, Windows inherited access and case-alias behavior. Test path-component and final symlinks, Unix FIFO/socket rejection without blocking, Windows reparse points where fixtures can be created, archive root and active-file identity guards. Confirm unsupported targets and sharing denials leave all existing bytes intact. | GFS-03, GFS-05 |
| GFS-R04 | Inject full success, partial write plus error, unexplained short write, zero-progress error and full count plus file error. Assert exact count, error cause and size after each. Verify caller suffix retry and next-write rotation threshold from accepted bytes. Zero-length writes on an active sink leave file and archives unchanged. Compile-time `io.WriteCloser` assertion. | GFS-04, GFS-05 |
| GFS-R05 | Race writes with uniquely tagged records against rotation, sync, maintenance and close. Count each accepted record once across all files, verify no record crosses segments and reject writes after close. With barriers, hold a rotation or maintenance step and verify competing operations serialize. | GFS-04, GFS-08 |
| GFS-R06 | Race repeated close callers with in-flight operations. Verify cleanup runs once, waits for current work, reports joined causes and yields the same result every time. Check closed and failed operations, zero-value behavior, and closing after partial initialization or terminal rotation failure. Assert close does not call sync or maintenance. | GFS-04, GFS-05 |
| GFS-R07 | Repeat acquisition, failed acquisition, rotate and failed maintenance/close. Use operation spies to balance handles and native resource checks appropriate to each OS. Ensure the library starts no workers. Repeat under the race gate. | GFS-04, GFS-09 |
| GFS-R08 | Exercise disabled limit, exactly-at-limit, crossing by one byte, pre-existing oversized file, oversized writes on empty and nonempty files, manual and empty rotations, arithmetic/sequence exhaustion, bounded retries and archive-root cap. Preserve a seeded destination on collision. Confirm configured retention can be run at capacity before retrying rotation. | GFS-05, GFS-06 |
| GFS-R09 | Inject reserve, sync, close, link, unlink, replacement-create, reopen and cleanup failures at each boundary. Assert `Write` reports zero when pre-rotation fails, bytes and identities match the recovery table, unknown replacement stays intact, and further operations work only with proven active ownership. Check native unsupported links and Windows sharing denial independently. | GFS-05, GFS-08 |
| GFS-R10 | Seed malformed marker, foreign files, symlinks, malformed segment directory, known-archive aliases and active alias. Preserve unrelated bytes and fail before unsafe pruning. With controlled clock, exercise exact age boundary, future timestamps, clock rollback and sequence ordering across mixed formats. Test nonrecursive removal and repeated passes after deletion failures. | GFS-06, GFS-07 |
| GFS-R11 | Verify oldest-first pruning under simultaneous count/byte constraints using published sizes, including compressed sizes, exact budget, one oversized archive, disabled limits and overflow boundaries. Confirm temporary and active bytes are excluded from the charge and report overshoot before maintenance. | GFS-06, GFS-07 |
| GFS-R12 | Round-trip binary and large incompressible input. Inject raw read, stage create, gzip write/close, stage sync/close, raw close, publish and unlink errors. Compare raw bytes after each failure, assert a conflicting destination survives, and assert only complete gzip is visible under the final name. | GFS-07 |
| GFS-R13 | Restart from staged-only with raw, any staging without raw, valid published+raw, corrupt/truncated gzip, different same-length decoded data, trailing data, extra member, decompression beyond source length and staging/final identity conflict. Keep all data on ambiguity. For a verified pair, assert exact decoding and idempotent convergence to one published archive. | GFS-07, GFS-08 |
| GFS-R14 | Force maintenance failure after a successful write and verify the accepted count remains complete, the explicit operation reports the wrapped cause, and repeat calls preserve data and resume safely. Check partial-progress outcomes, joined cleanup errors and absence of direct stderr logging. | GFS-04, GFS-08 |
| GFS-R15 | Verify successful writes invoke no implicit sync, explicit sync errors propagate, rotation syncs the old handle before publication, and gzip closes/syncs staging before publication. Use a helper subprocess and deterministic stop points after each namespace mutation. Reopen on the same live OS and account for every accepted record in the expected files. | GFS-05, GFS-07, GFS-08 |
| GFS-R16 | Benchmark append, automatic rotation and maintenance at representative sizes with allocation reporting. Exercise directory and staging caps, large incompressible input and corrupt excessive expansion. Verify bounded buffers and entry storage and record throughput, allocations, maintenance latency and blocking impact. | GFS-05, GFS-07, GFS-09 |
| GFS-R17 | Inspect `go list -mod=readonly -deps -json ./...` on target builds for only the module's own packages and the standard library. Verify build, vet, lint, dependency integrity and vulnerability scan. Confirm the Go 1.26.12 baseline and exercise 1.26.2 independently. Measure release coverage against the 90% target after production code exists. | GFS-02, GFS-10 |
| GFS-R18 | Require native race-enabled runs on Linux AMD64/ARM64, Windows AMD64 and macOS ARM64. Record Go version, OS, architecture, filesystem and skipped cases. Test `slog.NewJSONHandler` using the sink as an `io.Writer` in a test. In the separately approved go-logx integration, verify factory signature, cleanup/error observation, zero-sink logger, console/file levels, static enrichment and migration policy. | GFS-08, GFS-10, GFS-11 |

A failing behavior must have a regression test that fails for the intended reason before the fix. Record passed, failed, skipped and unrun cases separately. Test fixtures that are unavailable on a runner leave the affected platform claim unverified. A cross-vet result provides compile-time evidence. A native race run provides runtime evidence for that OS and architecture. The GFS-02 hard-link probe qualifies only the basic filesystem primitive in the test directory. GFS-05 covers native Windows sharing and interrupted raw rotation. GFS-07 covers native gzip publication and recovery. Process interruption tests provide recovery evidence with the OS still running. Neither simulation nor subprocess termination exercises power loss.

## GFS-03 and GFS-04 execution evidence

| Requirements | Executed locally on Linux AMD64 | Remaining qualification |
| --- | --- | --- |
| GFS-R01–R03 | Configuration and parent checks, symlink and FIFO rejection, Unix permission bounds and preservation, exact append, exclusive-create collision, and injected acquisition/cleanup faults. The identity-change test verifies both files survive and the rejected handle closes. | The first hosted Windows run passed name, case-alias, and symlink fixtures. Rerun the replacement regression after resolving the original Windows file ID before append. Broader inherited ACL and reparse-point qualification remains open. |
| GFS-R04–R07 | Fault-injected write counts and suffix retry, in-flight write and concurrent close, real record-level write/sync/close concurrency, terminal state, repeated open/write/close, and single cleanup. | Repeat the suite under the native race gate on every supported runner. Rotation and maintenance concurrency remain later gates. |
| GFS-R14–R15 | File sync and close errors remain observable. A child process appends and syncs, then the parent terminates it before close and verifies exact bytes after reopening. | This exercises interruption with the OS running. Rotation mutation points and power-loss claims are outside the evidence recorded here. |

Hosted results for the current branch are tracked separately from Linux cloud
runs and Windows cross-vet. See [project status](STATUS.md).

## GFS-05 rotation evidence

| Requirements | Regression and fault coverage | Qualification |
| --- | --- | --- |
| GFS-R04–R06, GFS-R08 | Boundary and oversized writes, one segment per write, empty and manual rotation, terminal failed/closed states, bounded collision retries, root capacity, and sequence exhaustion. A pre-write rotation failure accepts zero bytes. | Retention at capacity is GFS-06. |
| GFS-R09, GFS-R15 | No-replace collision with real hard links, injected sync, close, link, unlink and replacement failures, joined cleanup errors, and restart across five persisted namespace boundaries. Exact active and archive bytes and the archive inventory are checked across two reopens. | The subprocess tests leave the OS running. Filesystem metadata durability across power loss is outside this contract. |
| GFS-R03, GFS-R10, GFS-R18 | Ambiguous aliases are preserved. Windows tests cover native sharing denial at unlink, recovery after the reader closes, and preservation of both names and the read-only attribute when recovery refuses to unlink. | Use the hosted native job outcomes for platform acceptance. The trusted-directory contract and broader filesystem qualification still apply. |

The archive-name limit regression discovers the native component limit. It
checks both append-only and threshold-enabled acquisition, verifies that
failed rotation preserves the original file and accepts zero bytes on an
automatic trigger, and checks append and close behavior after the failure.

## GFS-06 retention evidence

| Requirements | Regression and fault coverage | Qualification |
| --- | --- | --- |
| GFS-R05–R06, GFS-R14 | Explicit maintenance is serialized with writes. Closed sinks reject it. Injected unlink and directory errors stop the pass and leave the sink writable. | Maintenance can block writers for the duration of a pass. |
| GFS-R08, GFS-R10–R11 | Exact age and byte boundaries, clock rollback, mixed completed archive names, deterministic age and sequence ordering, disabled limits, overflow-safe byte accounting, and pruning at the 4,096-entry cap. Tests check active identity and exact archive and unrelated-file bytes. | Charges use logical published file size. The cap still counts unknown entries. Above-cap stores require operator inspection. |
| GFS-R09–R10, GFS-R15 | Validate the whole store before pruning. Preserve symlinks, active aliases, bad markers, foreign children, and unfinished compression states. Recheck archive identity before deletion. Subprocess tests interrupt after file unlink and directory removal, then verify exact bytes, identity and inventory across two reopens. | Tests exercise process interruption on a live OS. They do not measure power-loss durability. |
| GFS-R03, GFS-R18 | Native Windows coverage checks that a read-only archive keeps both its bytes and attribute after a refused removal. | Use hosted native job outcomes for platform acceptance. The trusted-directory contract still applies. |

## GFS-07 compression evidence

| Requirements | Regression and fault coverage | Qualification |
| --- | --- | --- |
| GFS-R10–R12, GFS-R16 | Exact binary round trip with a large incompressible archive. Source and encoder faults, stage create, write, sync and close faults, hard-link publication failure, both unlink failures, and occupied stage and final names. No-replace publication preserves the original and the occupant. | Streaming uses bounded buffers and temporary disk space. A failed compression pass skips retention. |
| GFS-R13–R15 | Reject truncation, checksum failure, different same-length decoded bytes, excess decoded data, trailing bytes, extra members, and identity changes. Test interruption after stage creation, completed stage, hard link, stage removal and raw removal. Check exact bytes, identity and inventory across two reopens. | Tests cover process interruption with the OS running. They do not measure power-loss durability. |
| GFS-R03, GFS-R11, GFS-R18 | Retention uses completed published sizes after compression. Recovery runs with new compression disabled. Native Windows tests cover removal with a reader holding the raw name and preservation of read-only raw bytes and attributes. | Hosted native results qualify the tests on runner filesystems. The trusted-directory contract applies. |

## GFS-08 consumer evidence

| Requirements | Regression and integration coverage | Qualification |
| --- | --- | --- |
| GFS-R04–R05, GFS-R08, GFS-R10–R12, GFS-R18 | A runnable external-package example delivers structured JSON through `slog.NewJSONHandler` and an `io.Writer`. Independent handlers write unique records at an exact size boundary and concurrently with rotation, sync and maintenance. Compare full records across the active file, raw archives and decoded gzip archives, then verify exact newest-archive retention and unchanged active identity after reopening. | Concurrent log order follows the sink lock. Hosted native tests qualify the behavior on the runner filesystems. |
| GFS-R01, GFS-R06, GFS-R09, GFS-R14 | A refused archive store reports the underlying cause through `Maintain`, `Handler.Handle` on a failed pre-write rotation, and a later `Open`. Accepted and unrelated bytes survive. Injected terminal rotation failure preserves its cause through the handler. Concurrent or repeated cleanup and calls after closure exercise the public lifecycle. | Applications using `slog.Logger` methods need their own error observation if delivery errors matter. |
| GFS-R12–R15 | Invalid gzip headers and failures opening or closing the comparison readers preserve the raw, published and staging files and defer pruning. Fault-free retry converges to the verified gzip. The full suite reruns the append, rotation, retention and gzip subprocess interruption harnesses. | Recovery is qualified for process exit with the OS running. |

## GFS-09 characterization evidence

| Requirements | Executed coverage | Qualification |
| --- | --- | --- |
| GFS-R01, GFS-R05–R07, GFS-R09, GFS-R14 | Repeat acquisition, append, sync, rotation, compression, recovery, and close with real file handles and faults. Check retained file objects after release, check fixture descriptors under Linux, and compare goroutine counts after warm-up. | OS descriptor enumeration covers the Linux fixture paths. Cross-platform assertions cover the file handles exposed to the test. |
| GFS-R03, GFS-R08, GFS-R10, GFS-R13 | Reject marker aliases, duplicate sequence numbers, overfull segments, raw identity changes before open, and root identity changes before source unlink. Check precise preserved content and inventory. | These are static and deliberately injected filesystem states. Caller ownership and a trusted directory remain prerequisites. |
| GFS-R11, GFS-R15–R18 | Repeat append, parallel, JSON, rotate, sync, retention, gzip, recovery, and contention benchmarks. Record allocation traffic, process RSS, staging size, timing, dependency isolation and vulnerability results. | Measurements are scoped to one Linux AMD64 OverlayFS environment. Native CI qualifies behavior on its runners. |

See the [characterization report](CHARACTERIZATION.md) for results, methodology
and limitations.

## GFS-10 release acceptance

The table maps the standalone requirements to the implementation and the
named validation cases run by the final gate. A pass applies within the
stated operating conditions. See the [release record](RELEASE-READINESS.md)
for native runner evidence, security results and the distribution decision.

| Requirement | Implementation | Validated evidence | Qualification |
| --- | --- | --- | --- |
| GFS-R01 | [acquire.go](../acquire.go), `Open` in [sink.go](../sink.go) | `TestAcquireInvalidConfig`, `TestAcquireInvalidPaths`, `TestAcquirePreservesStatAndCleanupErrors`, and `TestJSONHandlerObservesWriteAndLifecycleErrors` verify nil acquisition and classified errors. | `Filename` is required. Zero disables each limit. Gzip defaults to false. |
| GFS-R02 | [acquire.go](../acquire.go), `recoverArchives` in [archive.go](../archive.go) | `TestAcquireAppendAndCreate`, `TestAcquireExclusiveCollision`, `TestOpenResolvesRelativePath`, and `TestRotationWithUnrepresentableArchivePath` verify append, exclusive creation, and preservation at the component limit. | The parent exists at acquisition. A representable archive location is needed for nonempty rotation. |
| GFS-R03 | `resolveFilename`, `captureIdentity` and `checkOpenedFile` in [acquire.go](../acquire.go) | `TestAcquireSymlinks`, `TestAcquireRejectsReplacementAndClosesHandle`, Windows path and case fixtures, and Unix FIFO and permission fixtures. | The caller owns a trusted directory and all aliases of the active file. Windows requires a drive-letter path and inherited ACLs. Broad ACL and reparse-point variants are unqualified. |
| GFS-R04 | `Write` and `Close` in [sink.go](../sink.go) | `TestWriteResults`, `TestWriteSuffixRetry`, and `TestWriteDoesNotAcceptBytesWhenPreRotationFails` verify native byte counts, short writes, and retry boundaries. | A reported partial count is an accepted prefix. Retry decisions belong to the caller. |
| GFS-R05 | Active-file serialization and store ownership in [sink.go](../sink.go), [rotation.go](../rotation.go), [retention.go](../retention.go) and [compression.go](../compression.go) | Existing concurrent write/rotation tests plus C4 barrier tests verify whole writes and Write/Sync/Rotate progress during blocked compression and recovery streams. `Rotate` remains a complete `activeMu -> storeMu` transaction. | Store-only inventory, setup, publication, cleanup and final retention may still contend with active operations. No latency or fairness bound is claimed. |
| GFS-R06 | `Close` and `operationError` in [sink.go](../sink.go), `failRotation` in [rotation.go](../rotation.go) | `TestSyncAndTerminalClose`, `TestConcurrentCloseWaitsForWrite`, `TestRotateFailedUnlinkRecoveredByOpen`, and `TestRotateExclusiveReplacementConflict` verify terminal behavior, the original cause, and repeatable cleanup. | Close is explicit and returns the stored result. Sync and maintenance are separate calls. |
| GFS-R07 | Handle acquisition in [acquire.go](../acquire.go), rotation cleanup in [rotation.go](../rotation.go), compression cleanup in [compression.go](../compression.go) | `TestLifecycleReturnsFileAndWorkerOwnership` and `TestRepeatedAcquireWriteClose` check close behavior on success and faults, and compare goroutine counts. | Native handle observations cover exercised operations. Descriptor enumeration is Linux fixture-scoped. |
| GFS-R08 | `Write` in [sink.go](../sink.go), `Rotate` and `reserveArchive` in [rotation.go](../rotation.go) | `TestRotationThreshold`, `TestManualRotationAndEmptyFile`, `TestRotateOccupiedArchiveDoesNotReplaceIt`, `TestReserveBoundsCollisionRetries`, and `TestArchiveLimitAndSequenceExhaustion`. | Size is a pre-write threshold. An oversized write may occupy one segment. Publication requires same-filesystem no-replace hard links. |
| GFS-R09 | `rotateLocked` in [rotation.go](../rotation.go), `recoverArchives` in [archive.go](../archive.go) | Link, sync, close, unlink, replacement and reopen fault tests, plus `TestRotationRecoversAfterProcessInterruption`. Windows tests exercise real sharing denial and preserve active and archive bytes. | Failed identity, unexpected occupants and ambiguous stores can require operator inspection. |
| GFS-R10 | Archive admission in [archive.go](../archive.go), pruning in [retention.go](../retention.go) | `TestRetentionAgeThenSequenceCountAndBytes`, `TestRetentionRefusesAmbiguousStore`, `TestRetentionRevalidatesReplacementBeforePruning`, and `TestRetentionPreservesDuplicateSequencesAndOverfullSegments`. | Scope is verified archive entries in the owned store. Unrelated paths and the active file stay outside retention. |
| GFS-R11 | `retentionCutoff` in [retention.go](../retention.go) | `TestRetentionByteBudgetAvoidsOverflow`, `TestCompressionRetentionUsesPublishedSize`, and `TestRetentionAtArchiveCapacityFreesRotationSlot`. | Published logical bytes are counted after successful maintenance. The active file, staging, filesystem overhead and transient overshoot remain outside the byte budget. |
| GFS-R12 | `compress` and `finishPublication` in [compression.go](../compression.go) | `TestMaintainCompressesRotatedBinaryArchive`, `TestCompressionFailuresPreserveRawAndSkipRetention`, and `TestCompressionDoesNotOverwriteStageOrPublishedName`. | Synchronous staging needs space for a complete gzip output in addition to the raw archive. |
| GFS-R13 | `reconcile` and the gzip comparison in [compression.go](../compression.go) | Malformed member and ambiguous-state tests, `TestGzipRecoveryPreservesBothArchivesOnReaderCleanupFailure`, and `TestRecoveryRefusesStoreReplacedBeforeRawUnlink`. The process fixture checks exact bytes after two reopens. | A previously completed gzip without raw is trusted within the private archive store. Comparison of interrupted publications checks one complete member against the surviving raw. |
| GFS-R14 | Wrapped error paths in [sink.go](../sink.go), [acquire.go](../acquire.go) and [retention.go](../retention.go) | `TestAcquirePreservesStatAndCleanupErrors`, `TestSyncAndTerminalClose`, and `TestJSONHandlerObservesWriteAndLifecycleErrors` cover cause inspection, accepted bytes, persistent cleanup, and delivery errors. | Observe `errors.Is` and `errors.As`. Applications using `slog.Logger` methods need their own error observation. |
| GFS-R15 | `Sync` in [sink.go](../sink.go), publication order in [rotation.go](../rotation.go) and [compression.go](../compression.go) | All four process-interruption suites cover synced append and the recorded rotation, retention, and gzip mutation boundaries. They check exact bytes, file identity, or inventories as relevant to the boundary. | Process interruption leaves the OS running. File synchronization gives no end-to-end power-loss or directory durability guarantee. |
| GFS-R16 | Archive caps in [archive.go](../archive.go), streaming in [compression.go](../compression.go) | Allocation retry and overflow fixtures, `TestCompressionComparisonStopsAfterOneExcessByte`, and repeated measurements from [GFS-09](CHARACTERIZATION.md). | The cap and streaming buffers bound library-controlled bookkeeping. I/O time, process memory, kernel cache and disk occupancy have separate limits. |
| GFS-R17 | [go.mod](../go.mod), [verify-code.sh](../scripts/verify-code.sh), and [verify-security.sh](../scripts/verify-security.sh) | Read-only graph review for four targets, module verification, pinned native and Windows-context scans, and independent Go 1.26.2 build, vet, and race suite. | Canonical Go is 1.26.12. The minimum-version job is Linux AMD64. Security scanner results apply to the pinned toolchain and examined graph. |
| GFS-R18 | Public sink API in [sink.go](../sink.go), [native CI](../.github/workflows/ci.yml) | `ExampleOpen`, `TestJSONHandlerDeliversWholeRecordsThroughMaintenance`, and native race suites on four platforms. | Standalone `io.Writer` integration is validated. The [go-logx integration handoff](GO-LOGX-HANDOFF.md) belongs to GFS-11. |

## Alternative C staged implementation and target acceptance

The following rows map the implemented C1–C4 contracts to C5 correctness/native/resource and C6 performance evidence. C4 progress is demonstrated with deterministic channel barriers. The owner accepted C5 and C6 for standalone Alternative C use on 2026-12-13; qualifications below remain in force, and consumer integration/production acceptance is separate.

| Target requirement | Implemented evidence | Remaining C acceptance | State |
| --- | --- | --- | --- |
| C-R01: separate lifecycle admission and active health; zero-value closed `Sink`; `Open` returns a new instance; single-flight `Maintain`; `Close` barrier | Lifecycle admission, drain, repeated Close and ownership tests; C4 close-during-stream barriers. | No cancellation or bounded shutdown guarantee. | All five hosted C5 checks passed on storage-test head `5291ca0` in workflow `49089950747`; local C5 gates passed. |
| C-R02: store-owned active identity and terminal health; active-to-store lock order | Identity, reservation and current-identity tests; C4 rotation/scanning interleavings; C5 terminal-rotation-during-stream regressions. | Preserve no reverse lock order and identity checks. | All five hosted C5 checks passed on storage-test head `5291ca0` in workflow `49089950747`; local Linux AMD64 C5 pass. |
| C-R03: progress during long streaming and measured residual contention | `TestActiveOperationsProgressDuringCompressionAndRecovery` deterministically blocks both stream types and proves Write, Sync and Rotate complete. C6 measured normal writes, streaming overlap, recovery and inventory scaling. | Final-inventory phase-specific latency was not isolated; high-backlog scans are an operational limitation. No binding latency target. | ACCEPTED within measured scope; no bounded-latency claim. |
| C-R04: live identity reservations, finite transform work set, conservative recovery and no-replace publication | C2 reservations, C3 finite-set tests, C4 interleavings, C5 `TestCompressionInterruptionAfterConcurrentActiveProgress`; restart recovery twice verifies exact bytes and inventory. | Process interruption does not establish power-loss durability. | All five hosted C5 checks passed on storage-test head `5291ca0` in workflow `49089950747`; local Linux AMD64 pass. |
| C-R05: final-inventory retention transaction | C3 policy tests and C4 later-raw/retention-barrier tests remain unchanged and pass in the C5 full suite. | Later rotation may temporarily overshoot after final assessment. | All five hosted C5 checks passed on storage-test head `5291ca0` in workflow `49089950747`; local Linux AMD64 pass. |
| C-R06: terminal failure and independent error outcomes | Existing stream-failure test plus C5 successful-compression/terminal-failure, successful-recovery/terminal-failure, and dual-cause recovery regressions. Evidence and reservation release are asserted. | Native error behavior is qualified for the tested CI fixtures; other filesystem-specific errors remain platform-dependent. | All five hosted C5 checks passed on storage-test head `5291ca0` in workflow `49089950747`; local Linux AMD64 pass. |
| C-R07: capacity and storage pressure | `TestBoundedStorageExhaustion` on a separate rootless container with a private 16 MiB tmpfs and 128-inode limit observed native `ENOSPC` for positive-prefix append, gzip-stage streaming, and rotation directory allocation. Rotation asserts `errors.Is(syscall.ENOSPC)`, preserved active identity/bytes and archive inventory, zero accepted bytes on threshold rotation, subsequent usable append, and successful retry, maintenance, close and reopen after removing owned inode fillers. | Results qualify this Linux tmpfs configuration only. Other filesystems may fail allocation differently. Cleanup/unlink-specific actual ENOSPC is not separately reproduced. | Actual append, stage and metadata ENOSPC pass on Linux AMD64; not a universal filesystem guarantee. |
| C-R08: native correctness, resource ownership and recovery | C5 preserves C4 barrier, lifecycle, record-integrity, interruption, ownership and repeated lifecycle tests; Linux local full race suite passed. | Native performance outside Linux AMD64 was not measured; hosted native jobs validate correctness, not performance. | ACCEPTED for standalone architecture; C5 all-five hosted checks passed on PR #15 head `0229af8ec05722f490cc5e129fe2b641f1b86474`, workflow `49090742272`. |

## C5 local evidence snapshot

Executed on the actual mounted implementation checkout for the C5 PR #15
follow-up candidate: Nix 2.34.0, Go 1.26.12, Linux AMD64,
`GOTOOLCHAIN=local`. The six-gate command passed. The full race suite passed
three repetitions. Fourteen deterministic lifecycle, streaming, terminal
failure and retention tests passed 100 race-enabled repetitions. The
concurrent-progress subprocess interruption and consumer/resource regressions
passed three race-enabled repetitions. Coverage is 90.2%. The complete
six-gate run left the opt-in test disabled, so the bounded-storage test skipped
by default. A separate race-enabled opt-in run on the verified private
development-container `/dev/shm` passed append and stage exhaustion; its
metadata subtest skipped because that tmpfs has millions of inodes and must
not be exhausted. The dedicated metadata test passed on the 128-inode mount
described in `STATUS.md`. The initial C5 PR head and the storage-test follow-up
passed all five hosted checks; the follow-up result is workflow `49089950747`
on commit `5291ca01d2a614980592bfa67d57b71e59408cee`.

## Bounded-storage test operator contract

The opt-in test defaults to skipped. It accepts only the reviewed mount paths
`/dev/shm` and `/bounded`. Setting `GO_FILESINK_C5_BOUNDED_TMPFS` is
destructive to free capacity on that mount.
The operator must independently verify a private, disposable tmpfs mount;
capacity and emptiness alone do not prove isolation. The test requires the
explicit acknowledgment `GO_FILESINK_C5_BOUNDED_TMPFS_PRIVATE_ACK=private-disposable-verified`.
Set `GO_FILESINK_C5_BOUNDED_TMPFS_INODES` only when the mount's actual inode
limit has been verified; the test refuses limits above 1,024 and bounds
filler creation by that limit. The accepted test run used a separate
nonprivileged, network-isolated container, private IPC, a read-only root,
16 MiB tmpfs with 128 inodes, 128 MiB memory, one CPU and 32 processes. The
test-owned tmpfs started empty and was verified empty after cleanup.

## C6 performance and resource evidence — 2026-12-13

| Acceptance area | Evidence | Result | Remaining qualification |
| --- | --- | --- | --- |
| Exact A/C baseline and reproducibility | Alternative A commit `1967302ef97bb96c71a90aa9104a32a60843f774` / tree `9fe0db8950f343353e34df9478a87f4bba6c056c`; Alternative C merged C5 tree `4900966039988e84be56fc2e9ee88d0a1fd8534f`; standalone standard-library harness in [`benchmarks/c6`](../benchmarks/c6/README.md); private `REPORT.md`, manifest and checksums. | PASS, Linux AMD64 measurement scope | One virtualized OverlayFS environment; no significance claim. |
| Normal direct and structured writes | `benchmarks/c6/cmd/workload/main.go`; raw append/slog matrices: five repetitions each, 512/1,024/4,096 byte records, 1/4/16 producers, buffered/unbuffered, `os.File` reference. Integrity PASS in every row. | Measured; mixed overhead | No approved p99/throughput threshold; no production defect demonstrated. |
| Sync, lifecycle and rotation | Five repeated sync/lifecycle runs; three repetitions of manual and automatic (1 MiB and 100 MiB) rotation. Exact files/inventories passed. | Measured | Rotation/Sync latency during every concurrent streaming phase was not separately measured. |
| Compression overlap and throughput | Three repetitions at 8/25/100 MiB, compressible JSON-like and deterministic incompressible inputs, 1/4 concurrent writers. Stage observation starts overlap samples; `Maintain` return is the completion boundary. | Measured; exact archive verification PASS | Open-loop and sustained results are one OS/filesystem only. |
| Recovery overlap | Three repetitions each at 8/25/100 MiB with valid raw+published-gzip state and concurrent writes. | Measured; exact recovery integrity PASS | Phase-only comparison latency is not exposed separately from `Maintain`. |
| Producer-free memory scaling | Fresh process, three repetitions each at 8/25/100 MiB for both data types, exact decompressed SHA-256. | PASS for exercised fixtures | Linux RSS/heap samples do not cover kernel cache or other processes; no universal memory bound claim. |
| Inventory and transformation scaling | Single-run probes at 1–4,000 completed entries and 1–256 raw work-set members. | Measured; high-backlog scan cost identified | Descriptive single runs; no significance claim. Single-run probes found materially higher C scan cost as inventories and transform work sets grew. |
| Sustained, retention and multi-sink | Three repetitions, 1/3 independent sinks, 4 producers per sink, 8 KiB caller buffer, 100 MiB rotation, five backups, external 500 ms maintenance. Record reconstruction and retention accounting passed; zero failed writes. | PASS for exercised workloads | Short 2-second production windows; not a service-capacity or overload guarantee. |
| Native performance | No native performance run on Windows, macOS or Linux ARM64. C5 hosted native correctness checks remain separate evidence. | NOT RUN | Native performance evidence would require a separate supported benchmark environment. |
| Final inventory phase latency and long-term backlog convergence | Inventory scaling and whole-maintenance results retained; phase timing not instrumented. | NOT RUN / requires qualification | No bounded latency, fairness, continuous quota or power-loss durability claim. |
| Canonical verification on the final local C6 candidate | `nix develop --no-update-lock-file path:/repo# --command ./scripts/verify-all.sh`; infra, formatting, static analysis, and race/coverage tests passed; documentation gate passed separately. Coverage 90.9%; bounded-storage opt-in skipped by default. | Local gate run incomplete at security verification | `govulncheck` timed out connecting through the configured proxy to `vuln.go.dev`; TLS was not weakened. The final hosted canonical gate passed. |
| Initial hosted validation snapshot | PR #16 initial head `46844967a0d420664bdf020401f0138ee77d86db`, workflow `49102022306`; this earlier run was superseded. | Superseded | Not used for final acceptance. |
| Hosted validation of the final C6 head | PR #16 head `eeb6eea2bfd05f41a48e8899db6dff3725a5bc35`, tree `447180aab3f61197ff8fffcf1f9d14d02dc74a61`, workflow `49102557891`; Canonical Quality Gate, Go 1.26.2 Compatibility, Linux ARM64, Windows AMD64 and macOS ARM64 passed. | PASS | Hosted jobs are correctness/toolchain validation, not native performance measurements. |
| Overall standalone Alternative C acceptance | Owner decision recorded 2026-12-13. PR #16 merged as `15f551e64a3d0dbb89eed1273c2b038e5db2adfa` with accepted tree `447180aab3f61197ff8fffcf1f9d14d02dc74a61`; merged-main workflow `49103380706` passed all five checks. | ACCEPTED within documented scope | Mixed normal-write results, high-backlog scan cost, native performance outside Linux AMD64, and documented durability/quota/concurrency limits remain. Consumer integration/production acceptance is separate. |

C5 baseline acceptance: PR #15 head `0229af8ec05722f490cc5e129fe2b641f1b86474`, tree `4900966039988e84be56fc2e9ee88d0a1fd8534f`; all five hosted checks passed in workflow `49090742272`. Merged main is `ce9aa95e221b2191e89c45a655a30a0451d8c4a5` with the same tree.
