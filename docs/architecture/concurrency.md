# Concurrency and ownership

This page describes the accepted C1–C4 synchronization model, managed
maintenance, and the merged E07 delivery implementation. E07 is accepted on
`main` for the unpublished v0.3.0 candidate; it does not promise lock-free
operations, fairness, bounded latency, or bounded shutdown.

## Synchronization domains

| Domain | Owns | Rules |
| --- | --- | --- |
| Lifecycle (`lifeMu`) | Open/closing/closed state, admission, admitted-operation count, single-flight `Maintain`, maintenance and delivery diagnostic snapshots, cached `Close` result, worker handles. | Released before filesystem work, timer waits, or worker joins. `Close` closes admission, wakes queued maintenance callers, stops/joins enabled workers, drains admitted work, and publishes one cleanup result. |
| Active (`activeMu`) | Active handle, canonical path, accepted size, optional bounded delivery bytes and write-unit boundaries. | Serializes `Write`, `Flush`, `Sync`, `Close` cleanup, and the complete rotation transaction. `Sync` retains this lock while the OS synchronizes the owned handle, but releases `storeMu` around that call. A failed delivery records diagnostics under `lifeMu` before releasing `activeMu`. |
| Store (`storeMu`) | Published active identity and terminal health, archive root and marker, sequence, reservations and archive namespace state. | Maintenance validates current identities here. The only nested order is active then store. |

```mermaid
flowchart TD
  accTitle: Synchronization ownership and lock order
  accDescr: lifeMu owns lifecycle admission and drain accounting and is released before filesystem work. activeMu owns the active file. storeMu owns archive identities and namespace. The only nested operation-lock order is activeMu then storeMu; maintenance uses storeMu alone and never acquires activeMu while holding it.

  Life["Lifecycle · lifeMu<br/>Admission · in-flight count<br/>Single-flight Maintain · diagnostics · Close result"]
  Active["Active file · activeMu<br/>Handle · path · accepted size<br/>Optional bounded buffer and boundaries"]
  Store["Archive store · storeMu<br/>Current identity · terminal health<br/>Root · marker · sequence · reservations"]
  Stream["Long compression / recovery stream<br/>Neither operation lock held"]

  Active -->|only nested order| Store
  Store -. "maintenance phases" .-> Stream
```

*`lifeMu` is not held during filesystem work, operation-lock acquisition, or worker joins. Maintenance never takes `activeMu` while holding `storeMu`.*

For delivery failures, the owning operation briefly acquires `lifeMu` while it
still holds `activeMu`, after the filesystem attempt has returned. This keeps
`DeliveryDiagnostics.Last` in serialized attempt order. No path holds `lifeMu`
while acquiring `activeMu` or `storeMu`.

The zero-value `Sink` is closed and cannot be reopened. `Open` returns a new
instance. Terminal active health is distinct from lifecycle closure. In the
default stream mode, ordinary non-rotating `Write` and `Sync` use an in-memory
health check and add no path identity syscalls. Record mode performs identity
and size validation before a write so a partial append can be rolled back
safely. Direct stream appends hold `storeMu` across the health check,
automatic rotation when needed, and the active-file append. This prevents a
store-only terminal-health verdict from racing a successful `Write` result. A
filesystem append that blocks can therefore delay store-only maintenance
phases until it returns; no append or maintenance latency bound is promised.

`Sync` checks terminal health under `storeMu`, releases it for the potentially
slow active-file synchronization while retaining `activeMu`, then checks
terminal health again before returning. Thus a blocked OS sync does not hold
the archive/store lock across the syscall; maintenance can perform store-only
phases while the already-owned active handle is being synchronized. A
concurrent terminal failure observed at completion is returned to the caller.

`Open` with `Buffer.MaxDelay == 0` creates no delivery scheduling resources.
A positive `Buffer.MaxDelay` starts one instance-local delivery timer after
acquisition. `OpenManaged` separately starts one maintenance timer only after
acquisition and lifecycle initialization succeed. Scheduled and explicit calls share lifecycle admission and the same
single-flight maintenance path. A scheduled pass begins after one interval;
the next delay begins after it completes. No ticks accumulate during a pass.
The worker retries nonterminal errors at the next interval and stops after
one of its own scheduled executions returns an error matching `ErrFailed`. An
explicit `Maintain` call returning `ErrFailed` does not directly stop the
worker; its next scheduled pass can observe and record another terminal
failure.

Optional buffered delivery is independent from maintenance scheduling. A
positive `Buffer.MaxBytes` enables the buffer; a positive `Buffer.MaxDelay`
adds one instance-local timer that admits a normal flush operation. It is not
the maintenance timer and does not poll the filesystem. Capacity-triggered,
explicit, timed, `Sync`, `Rotate`, and final `Close` delivery all use the same
active-file append path. `Maintain` does not flush. Delivery errors are
recorded separately from maintenance diagnostics. Terminal failure and `Close`
stop the delivery worker through a separate one-way signal; ordinary coalesced
pending-state notifications cannot erase it.

In `WriteModeRecord`, `activeMu` remains held while the sink acquires `storeMu`
and keeps both through active identity/size verification, the single file
write, and any verified truncation rollback. This prevents maintenance from
publishing terminal health between the check and destructive rollback. The
critical section contains one caller write and identity checks; long archive
compression and recovery streams still run without either operation lock.

## Rotation

`Rotate` holds `activeMu` and then `storeMu` across identity validation,
allocation, active sync and close, no-replace archive publication, old-name
removal, replacement acquisition, and publication of the replacement
identity. Allocation scans recognize matching live transformation
reservations. Rotation cannot adopt, recover, or delete an artifact reserved
by maintenance.

## Maintenance phases

At pass start, `Maintain` captures one finite set of verified segment
identities and expected transformation states under `storeMu`. New archives
do not join that work set. For normal compression, maintenance validates the
current active identity and selected archive, registers a reservation, opens
verified handles, creates an exclusive stage, and publishes its identity
under `storeMu`. It then releases both operation locks while it streams,
closes the encoder, syncs the stage, and closes owned handles.

Before publishing, maintenance reacquires only `storeMu` and revalidates the
current active identity, health, reservation, archive identities, and completed
stage. It uses no-replace hard-link publication; it removes the stage alias
before removing raw. Reservations remain live until handles are closed and
namespace transitions finish or stop safely.

Interrupted raw/gzip comparison is a separate reserved phase. It compares
decoded bytes and validates checksum, EOF, size, a single gzip member, and no
trailing data outside both operation locks. It closes comparison handles
before revalidating and performing destructive namespace transitions.
Recognized raw-plus-stage recovery without a published gzip need not release
the store lock for a long comparison.

```mermaid
sequenceDiagram
  accTitle: Separate compression and recovery maintenance paths
  accDescr: Maintain captures a finite set for recovery and compression. Normal compression creates an exclusive stage and streams into it outside both operation locks before no-replace publication. Published-gzip recovery instead compares existing raw and gzip files outside both locks, then performs verified cleanup. Final retention uses a separate current inventory.

  participant Maint as Admitted Maintain
  participant Store as storeMu
  participant FS as Archive filesystem

  Maint->>Store: Validate current state and capture finite set
  alt Normal compression
    Maint->>Store: Verify and reserve raw. Open raw and create exclusive stage
    Note over Maint,Store: Release storeMu. Stream outside both locks.
    Maint->>FS: Compress. Close encoder, sync stage, close handles
    Maint->>Store: Revalidate current health and identities
    Store->>FS: No-replace hard-link publish gzip. Remove stage alias, then raw
  else Published-gzip recovery
    Maint->>Store: Verify and reserve existing raw and gzip. Open both
    Note over Maint,Store: Release storeMu. Compare outside both locks.
    Maint->>FS: Compare decoded gzip with raw, then close handles
    Maint->>Store: Revalidate current health and identities
    Store->>FS: Remove verified names after exact match
  end
  Note over Maint,FS: Raw plus stage recovery reconciles names and creates no stage or gzip.
  Maint->>Store: Final inventory and retention use current completed archives
  Maint-->>Maint: Release admission after handles and reservations drain
```

*Compression and published-gzip comparison use different streaming paths. Only normal compression creates a stage and publishes gzip. Raw-plus-stage recovery reconciles an already interrupted layout. Final retention is a separate transaction over the current completed archive inventory.*

If rotation publishes terminal failure during streaming, maintenance stops
before another destructive transition or retention, closes owned handles,
releases the reservation, and preserves ambiguous evidence. Independent
streaming and terminal causes remain discoverable.

## Retention and close

After the finite transformation set succeeds, maintenance holds `storeMu`
continuously across current identity validation, separate final inventory,
planning, eligible deletions, and post-deletion assessment. Later raw archives
count toward enabled limits. With gzip enabled they are not deletion-eligible
before compression. Age-expired entries are considered first; count and
logical-byte limits retain the newest fitting sequence suffix. An ineligible
older required archive blocks bypass deletion of newer history.

`Close` changes lifecycle state and broadcasts under `lifeMu`, then releases
it before signaling and joining the worker. A worker waiting for the
single-flight slot wakes and is rejected; a worker whose pass is already
admitted completes through the normal maintenance path. `Close` then drains
admitted operations, closes the active handle once, and publishes the cached
cleanup result. It does not cancel filesystem work, sync, or schedule another
pass. The worker has no callback or path that can recursively call Close.

`MaintenanceDiagnostics` retains a saturating count plus the first and latest
error from admitted failed executions. The snapshot is copied under `lifeMu`
and remains readable after Close. Rejected calls do not count, and successful
passes do not clear historical failures. Only two error references are
retained; arbitrary error implementations can still retain unbounded data.

## Remaining contention

Active operations progress during long compression and recovery streams.
They may still wait during inventory scans, setup, publication, cleanup,
rotation, and final retention. C6 found materially higher validation cost as
archive and transformation inventories grow. Avoid an unnecessarily large
backlog; see [performance characterization](../performance.md). No
continuous quota or latency guarantee follows from these synchronization
contracts.

```mermaid
sequenceDiagram
  accTitle: Active operations during maintenance
  accDescr: During a long compression or recovery stream outside operation locks, already-admitted Write, Sync, and Rotate operations may progress. Setup, commit, scans, and retention are serialized and may contend. Once Close begins, new operations are rejected and Close waits for admitted Maintain to finish or stop safely.

  actor Caller
  participant Close as Close method
  participant Maint as Admitted Maintain
  participant Active as Active-operation path
  participant Life as lifeMu
  participant Store as Serialized store phases

  Maint->>Store: Validate and reserve
  Maint->>Maint: Stream outside operation locks
  Caller->>Life: Admit Write, Sync, or Rotate while admission is open
  Life-->>Active: Grant admission and release lifeMu
  par Already-admitted work and Close
    Caller->>Active: Write, Sync, or Rotate
    Active-->>Caller: May complete
  and
    Maint->>Maint: Compress or compare bytes
  and
    Caller->>Close: Close() once
    Close->>Life: Stop admission, wake queued Maintain callers
    Note over Close,Life: Close waits for admitted operations to drain with lifeMu released.
  end
  Note over Life,Caller: Requests arriving after Close begins are rejected with fs.ErrClosed.
  Maint->>Store: Revalidate and commit
  Maint->>Store: Final inventory and retention assessment
  Maint-->>Life: Release admission after handles and reservations drain
  Life-->>Close: Admitted-operation drain completes
  Close->>Active: Close owned active handle exactly once
  Active-->>Close: Cleanup result
  Close->>Life: Publish closed state and cached cleanup result
  Close-->>Caller: Return cached cleanup result
```

*This illustrates a progress path during streaming, not lock-free execution, fairness, or a latency bound.*
