# Acceptance test matrix

This matrix tracks the approved GFS-01 contracts. GFS-03 and GFS-04 cover acquisition and lifecycle. GFS-05 covers raw rotation and recovery. GFS-06 covers explicit retention. GFS-07 covers streaming gzip and recovery. GFS-08 verifies consumer integration and error observation. Run all filesystem-mutating tests in isolated temporary directories using synthetic content. Use a deterministic clock, channel barriers and narrow instance-local filesystem fault injection. Native tests exercise the real OS behavior alongside injected failure tests.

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
