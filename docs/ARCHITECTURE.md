# Architecture

## Executive summary

Use one synchronous sink per active path. Append directly to an owned file, rotate before accepting a write that would cross the configured size threshold, and keep retention and gzip in explicit maintenance. Use exclusive filesystem operations, a private versioned archive namespace, and conservative recovery that preserves ambiguous data. Production uses the Go standard library.

The current implementation has completed C1 lifecycle admission, C2 ownership coordination, C3 finite maintenance work sets and final-inventory retention, C4 concurrent archive streaming, and C5 correctness/native/resource acceptance. Active-file operations and the complete rotation transaction use `activeMu`; nested acquisition of `storeMu` is permitted only after `activeMu`. Maintenance uses `storeMu` alone for identity, reservation and namespace phases, releasing both operation locks during long compression or recovery comparison. The owner accepted C6 and selected Alternative C as the final standalone go-filesink architecture on 2026-12-13, within the qualification scope recorded in [ACCEPTANCE.md](ACCEPTANCE.md). Alternative A remains historical evidence and fallback, not an active parallel implementation. Consumer integration and consumer production acceptance are separate. See [CONCURRENT-MAINTENANCE.md](CONCURRENT-MAINTENANCE.md) for the implemented lock model and remaining limitations.

D4's no-replace hard-link publication is qualified on the hosted native targets and remains limited to supported local filesystems. D6's entry and allocation limits are internal safeguards, not storage quotas.

At runtime, `Write` appends accepted bytes to the owned active file. `Rotate`
publishes a nonempty active file into its private archive namespace and creates
the replacement. `Maintain` explicitly processes a finite recovery/compression
work set, validates a separate final inventory, and applies retention. Long
archive streaming runs outside operation locks under a live identity
reservation; namespace transitions remain serialized. `Sync` reports the
active-file synchronization request; `Close` releases the active handle after
all admitted operations drain. The implemented C1-C4 coordination model is
described in [CONCURRENT-MAINTENANCE.md](CONCURRENT-MAINTENANCE.md).

## Approved initial public API

```go
package filesink

import "time"

type Config struct {
    Filename  string
    MaxBytes  int64
    Retention RetentionPolicy
    Gzip      bool
}

type RetentionPolicy struct {
    MaxBackups    int
    MaxAge        time.Duration
    MaxTotalBytes int64
}

type Sink struct {
    // Unexported state.
}

// ErrFailed identifies a terminal loss of a provably writable active file.
var ErrFailed error

// ErrRetentionUnsatisfied identifies a nonterminal retention policy shortfall.
var ErrRetentionUnsatisfied error

func Open(config Config) (*Sink, error)
func (s *Sink) Write(p []byte) (int, error)
func (s *Sink) Rotate() error
func (s *Sink) Maintain() error
func (s *Sink) Sync() error
func (s *Sink) Close() error
```

- `Filename` is required. Resolve relative paths against the working directory at `Open` and retain the absolute path. Require an existing directory and a regular active file, or create the active file exclusively and open it for append. Validate the opened handle against the checked path. Reject directory, symbolic-link, device, FIFO and other unsupported targets before opening. Use platform-specific validation where needed, including native tests for Windows path aliases and reparse points. Reject symlinked path components. The caller must control directory mutation and use one owner across aliases, hard links and case variants. Concurrent external writes, renames, permission changes and hostile directories are outside this contract.
- New files and archive directories request Unix modes `0600` and `0700` respectively, subject to umask. Existing files retain permissions. On Windows, use ACLs inherited from the caller-controlled directory. Require the caller to provision that directory appropriately. Archive hard links retain the source file's identity and permissions.
- Negative limits are invalid. Zero disables the corresponding policy. `MaxBytes=0` still allows manual rotation. `Gzip=false` creates raw archives and permits maintenance of existing gzip archives. The zero-value `Sink` behaves as closed. A live sink must be used through its pointer and must never be copied.
- Use wrapped operation errors with `errors.Is` and `errors.As`, including `fs.ErrInvalid` for invalid configuration and `fs.ErrClosed` for operations after close. Return the underlying I/O cause where available and expose an `ErrFailed` classification for terminal loss of a provably writable active file. Include operation and path where they help diagnosis. Join independent cleanup errors with `errors.Join`. Public error text is unstructured.

## Lifecycle and byte acceptance

Lifecycle (open, closing, closed) is distinct from active-file health (healthy or terminally failed). `Open` returns a fully initialized sink or an error and attempts to close all handles it acquired. Each public operation acquires lifecycle admission and releases the gate before operation locks or filesystem work. The first `Close` closes admission, wakes queued `Maintain` callers, waits for admitted operations, then closes the handle once under `activeMu`. It publishes the cleanup result with the closed state under the lifecycle gate. Concurrent and repeated `Close` calls return the same cached cleanup result. It performs neither maintenance nor an implicit sync. A failed sink retains its cause for admitted operations and remains eligible for cleanup through `Close`; lifecycle rejection takes precedence after closing starts. A zero-value sink is closed. `Open` returns a new instance and never reopens a closed instance. A fresh `Open` rechecks the filesystem.

## C2 ownership and lock order

`activeMu` owns the active handle, canonical path and accepted size. It serializes `Write`, `Sync`, `Close` cleanup and the full `Rotate` transaction. `storeMu` owns terminal active health and its cause, the published active-file identity, archive-root and marker identities, sequence allocation, live transformation reservations and archive namespace state. `Open` initializes published identities after acquisition. A normal `Write` or `Sync` takes `activeMu` and briefly checks in-memory terminal health under `storeMu`; it does not add a path or handle identity syscall to the append/sync path. Rotation holds both locks through active-name replacement and publishes the new active identity before releasing them. Maintenance validates the current published active identity under `storeMu`, without consulting the active handle. It takes no `activeMu`; it releases `storeMu` only for long compression and raw/gzip comparison streams. `Close` drains lifecycle admission before taking `activeMu` to close the handle.

When locks are nested, the only permitted order is `activeMu` followed by `storeMu`; no code acquires `activeMu` while holding `storeMu`. The lifecycle gate is released before either operation lock is acquired. There is no global serialization lock. A mismatch in active, archive-root, marker, or reserved file identity stops the operation before an unsafe mutation. Terminal active health and its native cause have one source of truth under `storeMu`.

Compression and interrupted gzip recovery register in-memory reservations under `storeMu` containing root, marker, segment, raw, stage, published identities and phase. Archive scans validate each reservation against an observed segment, including empty and missing states, and classify an exact match as live work, not abandoned recovery or a retention candidate. The reservation protects the segment while owned handles stream without operation locks. A streaming stage may change size and modification time; scans require stable file identity and the expected live phase. Reservations are removed only after transformation-owned handles close, on success, error or ambiguity. Releasing a reservation does not remove or adopt disk artifacts.

## C3 finite maintenance and retention

At the start of each admitted `Maintain`, capture one clock value and one finite work set from the validated inventory. Each item stores the segment path and directory identity, the expected raw/stage/published file identities, and whether it requires recovery, compression, or both. Recovery of a captured stage-only segment may hand its still-verified raw identity to compression in the same pass. Reused names or sequence values do not qualify a replacement segment. Later inventory entries are never added to this transform set.

After the work set succeeds, build a separately validated final inventory while holding `storeMu`. It includes every verified completed archive, including completed raw archives that were not in the initial work set. Count one logical archive once: published gzip size when complete gzip exists, otherwise raw size. Exclude active, stage, marker, and filesystem allocation overhead. A gzip-enabled raw archive outside the transform set counts but is ineligible for deletion; gzip-disabled raw is canonical and ordinarily eligible.

Plan age-expired deletions first, by ascending sequence using each segment's recorded timestamp independently of sequence. Then choose the newest sequence suffix that fits count and logical-byte limits. Stop at an older required ineligible archive; preserve it and newer history instead of bypassing it. Revalidate current active/root/marker and per-archive identities at mutation boundaries. Keep `storeMu` continuously across final inventory, planning, deletions and post-deletion assessment. A pass can succeed with pending ineligible raw when all enabled limits are met. Otherwise return `ErrRetentionUnsatisfied` only when eligibility blocks required deletions; it is nonterminal and discoverable through `errors.Is`. Native I/O, ownership ambiguity, `ErrFailed` and cached `Close` cleanup errors remain separate.

## C4 concurrent maintenance

`Maintain` is admitted for its entire synchronous pass and remains single-flight. For each compression item, it acquires `storeMu`, verifies current terminal health and the published active path, checks the captured work-set identity, registers a live reservation, opens the verified raw file, exclusively creates the stage, and publishes the stage identity and streaming phase. It then releases `storeMu`. The raw-to-gzip stream, byte-count check, encoder close, stage sync, and owned-handle closes run without `activeMu` or `storeMu`. Maintenance reacquires only `storeMu` and revalidates current health, active identity, reservation, archive root, marker, segment, raw and stage identity before no-replace publication. It removes the verified stage alias before raw. It does not read back a normal gzip result.

Interrupted raw-plus-published-gzip recovery follows a separate path. Under `storeMu`, maintenance validates the recognized persisted state, registers a recovery reservation and opens both verified files. It releases the lock for exact decoded-byte comparison, gzip checksum/EOF and trailing-data checks, then closes both handles. It reacquires `storeMu` and revalidates health and identities before removing stage/raw names. Raw-plus-stage recovery without published gzip has no long comparison and may reconcile under `storeMu`.

Rotation remains an indivisible `activeMu -> storeMu` transaction, including active identity validation, allocation, sync/close, no-replace raw link, old-name removal, exclusive replacement acquisition and active identity publication. Archive scans accept a matching live reservation and tolerate expected streaming size/modification-time changes only while file identity remains stable. Rotation cannot recover or delete live transformation artifacts. A legitimate rotation may change the active identity while streaming; commit checks the currently published identity under `storeMu`, not a stale pass-start snapshot.

If rotation publishes terminal `ErrFailed` during a stream, maintenance stops before another namespace mutation, closes owned handles, releases the reservation and preserves raw/stage evidence. It returns independently inspectable streaming and terminal causes. It does not attempt cleanup solely to make the archive layout tidy. `Close` closes admission, rejects queued `Maintain` callers without filesystem work, waits for admitted maintenance to finish or safely stop, and then closes the active handle once. No cancellation, fairness or bounded shutdown guarantee is added.

The final retention inventory, planning, identity validation, deletions and policy assessment still hold `storeMu` continuously. Rotations completed during initial streaming are included in this final inventory; later raw archives count toward limits but remain ineligible when gzip is enabled. Retention does not chase rotations that occur after the final transaction releases `storeMu`.

Residual contention remains during store-only scans, transformation setup, publication and cleanup, plus the full rotation and final-retention transactions. A `Write` or `Sync` can wait briefly for a store health check while holding `activeMu`, and rotation can queue behind a concurrent active operation. C4 proves progress across blocked archive streaming; it does not claim lock-free operation, bounded latency, fairness, or absence of lock convoy effects. C6 measured materially higher validation cost with large archive inventories and transformation work sets; see [CHARACTERIZATION.md](CHARACTERIZATION.md#c6-performance-and-resource-characterization--2026-12-13). C5 correctness/native/resource acceptance and C6 characterization are complete. The owner accepted Alternative C on 2026-12-13 within the documented standalone scope; consumer-specific acceptance remains separate.

C3 established finite work-set and final-inventory policy behavior. C4 permits rotation during streaming while keeping the final inventory, deletion transaction and assessment under continuous `storeMu` protection. The quota applies at that final assessment point and is not a continuous size cap.

C4 was merged in PR #14 with all five hosted checks passing. C5 adds no architecture or production behavior changes; it hardens the accepted lifecycle, byte-integrity, reservation, failure and interruption contracts with regression evidence. A separate rootless container with a private 16 MiB tmpfs and 128-inode limit reproduced native metadata `ENOSPC` during rotation reservation, alongside append and gzip-stage exhaustion. The initial C5 PR head and the storage-test follow-up at `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five hosted checks; the latter passed in workflow `49089950747`. These outcomes qualify this Linux tmpfs configuration, not every filesystem.

- `Write` treats an empty slice as a successful no-op on an active sink. On an active, nonempty file, rotate before a nonempty write if the existing size plus the request would exceed `MaxBytes`, using overflow-safe arithmetic. An exact boundary fits. An oversized request stays whole in its own empty segment and causes the next nonempty write to rotate. An existing oversized file follows the same pre-write rule. Empty manual rotation is a no-op.
- A failed pre-write rotation returns `(0, err)`, even if the rollover reached disk before the failure. Once append starts, return the actual accepted byte count and file write error. Convert an unexplained short write into `io.ErrShortWrite`. Account for the accepted prefix even on error and never automatically replay it. A caller that retries must consider only the remaining suffix. A successful write is contained within one segment and may be split into system calls internally. Other sink operations cannot interleave with it.
- `Maintain` handles interrupted gzip, gzip conversion, and retention. `Write`, `Rotate` and `Close` never call it. Maintenance errors go to the caller of `Maintain` and cannot contaminate the result of a successful append. Long compression/comparison streams permit concurrent writes, syncs and rotations, while scans, setup, publication, cleanup and final retention may still contend. Applications opt into invoking maintenance, for example after explicit rotation or on an application-managed schedule. Production has no worker, timer, buffering layer, callback or telemetry dependency.
- `Sync` calls the active file's sync operation and reports errors. Successful writes mean bytes accepted by the file API. Rotation syncs and closes the old handle before moving its name. Closing without an earlier successful `Sync` supplies only close semantics. File sync and gzip staging sync do not establish persistence of directory updates or end-to-end power-loss durability.

## Archive namespace and ownership

Reserve the sibling directory `.<basename>.filesink` lazily on the first nonempty rotation. Require an exclusively created directory with a small, versioned ownership marker tied to the active basename and format. Validate any existing directory and marker before using it. A missing, unsupported or malformed marker requires an explicit error and operator inspection. An interrupted initialization may leave that reserved directory behind. Preserve it and its contents.

Allocate an exclusive directory per segment. Use a strict, versioned name with a fixed-width sequence and UTC rotation time. The sequence orders the retained segments and is assigned above the largest recognized sequence still in the store. A fully empty store can start again at the initial sequence. The timestamp records rotation time for age policy. Use bounded allocation attempts and report sequence exhaustion. Within each recognized directory, reserve fixed raw, gzip and gzip staging names. Treat an empty recognized directory as an interrupted reservation or completed removal. Clean it only using nonrecursive removal. Limit directory enumeration and marker size before allocation. Files outside the namespace never qualify.

The ownership proof depends on the caller's control of the private directory, the validated marker, strict names/types and the operation history inferred from the states below. A matching filename supplies only one part of that proof. Preserve unknown entries, reject malformed or unexpected content inside recognized segment directories, and compare file identity using the platform's same-file facilities before destructive operations. Exclude active-file aliases and unexpected aliases between candidates. Revalidate relevant identities while making destructive changes. These checks cover static invalid layouts and interruptions by the sink itself. They cannot establish provenance in a directory another actor can mutate or populate with valid-looking records.

## Rotation and restart recovery

Prefer same-filesystem, no-replace hard-link publication via `os.Link` on tested filesystems. It creates a complete archive name for the old inode without first deleting the active name. Close the active handle before the link/unlink sequence for Windows sharing compatibility. Creating the archive name, removing the active name, and creating its replacement are separate operations. Readers may see both names or a temporarily missing active name. There is no overwrite-capable rename or copy/truncate fallback.

| Step | Contract on failure or interruption |
| --- | --- |
| Reserve segment, sync and close active handle | Preserve active bytes. On sync failure retain the known handle. After close failure use a fresh, validated append handle only if old identity and writable state can be verified and resource ownership is determinate. Otherwise fail the sink. Attempt cleanup of an empty reservation and aggregate cleanup errors. |
| Link old active file to raw archive name | Existing destination is never replaced. On failure return the operation error. Resume through a validated append handle for the original active file if the archive outcome is clear. Otherwise fail closed. |
| Unlink old active name | On restart when active and exactly one raw archive reference the same file, roll back that incomplete rotation by removing only the verified raw alias. Preserve the active link. If aliases are ambiguous or cleanup fails, return an error and refuse append. |
| Create a fresh active file exclusively | A missing active file with a valid raw archive permits fresh active creation on restart. If replacement creation fails in-process after the old name was removed, preserve the archive and fail the sink. An unexpected occupant is preserved and never opened as a rollback target. |
| Finish rotation with distinct raw and active files | Reopen appends to the validated active file. The raw archive remains eligible for later maintenance. |

On a new `Open`, scan and validate an existing namespace before creating or reopening the active file. Resolve only the expected raw/active alias and empty segment states. If active is absent, create exclusively after validation. If active exists, verify it before any alias cleanup. Validate gzip layouts but leave recognized gzip recovery states for explicit `Maintain`; `Open` does not reconcile interrupted gzip publication. Unknown entries outside recognized segments can remain in place. Conflicting states inside recognized segments block destructive actions and require investigation.

## Compression, retention and work limits

- `Maintain` first reconciles interrupted gzip states and then compresses raw segments if enabled. Stream raw data into an exclusive staging file in the same segment directory. Check reads, writes, gzip encoder close, staging sync, and every owned file close. Publish the completed gzip via a no-replace hard link. Remove the staging link after publication. Remove the raw link only after successful publication, staging cleanup, and validation of the expected identities. Any failure through these steps preserves raw data and reports context. After link publication, gzip may remain alongside raw.
- A staging entry with no published gzip is removable only when the expected raw file survives and the staging entry is recognized and safe to unlink. Otherwise preserve it and report ambiguity. Recover a published gzip with raw present by streaming and comparing exact decoded bytes against raw through EOF. Require a single complete member, valid checksum and length, and no trailing data. Bound decompression by the expected raw length plus a probe for excess data. If staging and final names also exist, require them to refer to the same file before staging cleanup. A mismatch, corrupt member or conflicting staging file preserves all evidence. A lone published gzip without staging is a completed archive under the private-store assumption and need not be decompressed on every scan. Final and staging names present without raw are an unexpected state. Preserve both and report it.
- Sample the clock once per maintenance pass. After successful reconciliation/compression, remove archives whose age meets or exceeds the enabled limit. A future timestamp is ineligible for age expiration until the clock catches up. Apply count and byte limits to the remainder by pruning in ascending sequence order until both fit. Count one logical segment per finished archive. Charge actual bytes of its published raw or gzip file, excluding the active file and temporary files. Use overflow-safe accounting. A single archive above the byte limit can be pruned. Delete only the confirmed archive and then its empty directory. Stop and report the first failed segment operation, plus any cleanup errors, without undoing completed work. If compression fails, skip pruning for that pass. A full disk may require external space relief before gzip can complete.
- Propose a hard limit of 4,096 entries in the archive root, including the marker and unexpected entries, and at most three known child entries per segment. Bound name selection to 16 attempts and stream enumeration in fixed batches. Refuse a rotation that would exceed the root cap before touching active bytes. At the cap, maintenance can still prune. If external changes exceed it, refuse archive work and require operator recovery. Keep scans off the steady-state append path. Compression and comparison use fixed buffers. Total I/O scales with archive bytes and may take arbitrarily long on slow storage. The cap bounds bookkeeping and file-count work, while enabled retention limits take effect after successful maintenance and are not an instantaneous disk quota.

## Platform and failure boundaries

- Target Linux AMD64/ARM64, Windows AMD64 and macOS ARM64. Test local filesystems and same-volume hard links, including Windows NTFS and macOS APFS where available. Regression tests must show no destructive fallback for unsupported links, mount boundaries, access denial or sharing violations. Network filesystems and arbitrary mount layouts need separate qualification.
- Unix rename can replace a destination. Go does not promise atomic rename on non-Unix platforms. A hard-link step offers no-replace publication on the tested filesystems, with recovery defined for the multi-step sequence. If native evidence rejects this approach, revisit the platform contract with the owner before changing publication semantics.
- Subprocess termination tests cover restart after deliberate interruption points on a still-running OS. They do not measure writeback after a machine reset, filesystem corruption or loss of directory metadata. File sync errors must remain observable. Filesystem privileges, ACL inheritance, inode identity and sharing need native evidence.

## Architecture decisions

| ID | Approved decision | Qualification |
| --- | --- | --- |
| D1 | Single owner of a trusted local directory, existing parent, regular append file, restrictive Unix creation modes and inherited Windows ACL. | Cross-process locks or hostile-directory protection would require a separately designed ownership contract. |
| D2 | Zero disables limits, rotate before a write, keep oversized writes whole and allow empty rotation to do nothing. | Rejecting oversized writes would enforce a stricter size limit and break large writes. |
| D3 | Explicit synchronous `Maintain`, with no implicit scheduling or close-time maintenance. Expose lifecycle and wrapped I/O errors. | C4 keeps `Maintain` caller-owned and single-flight while moving only long archive streams outside operation locks. Consumer-owned maintenance and error handling are designed separately before GFS-11 because `slog.Logger` discards handler errors. |
| D4 | Versioned private namespace, same-filesystem hard-link publication, bounded allocation and conservative recovery. | GFS-10 hosted native tests passed on their runner filesystems; this does not qualify every local filesystem. An unsupported filesystem fails safely. Any alternative publication primitive requires owner review. See [release acceptance](RELEASE-READINESS.md#native-acceptance). |
| D5 | Sync old file during rotation, explicit active-file sync, process interruption recovery with qualified filesystem support. | Power-loss guarantees would require a separate per-platform metadata protocol and crash harness. |
| D6 | Age, then oldest-first count and charged bytes after gzip. Initial internal safeguards of 4,096 entries and 16 allocation attempts. | A byte quota at every instant or bounded wall-clock time would need different admission and compression policies. |
| D7 | Root module `github.com/DaniDeer/go-filesink`, package `filesink`, standard-library-only production dependencies, and Go 1.26.12 baseline. | Go 1.26.2 compatibility is separately verified. The owner-selected MIT terms are in the root [LICENSE](../LICENSE); license selection does not authorize release publication. The release coverage target is at least 90%, with no numeric CI threshold during foundation work. |

See the [acceptance matrix](ACCEPTANCE.md) and [implementation roadmap](ROADMAP.md).
