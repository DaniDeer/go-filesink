# Concurrency and ownership

This page describes the implemented C1–C4 synchronization model. It does not
promise lock-free operations, fairness, bounded latency, or bounded shutdown.

## Synchronization domains

| Domain | Owns | Rules |
| --- | --- | --- |
| Lifecycle (`lifeMu`) | Open/closing/closed state, admission, admitted-operation count, single-flight `Maintain`, cached `Close` result. | Released before filesystem work or operation-lock acquisition. `Close` closes admission, wakes queued maintenance callers, drains admitted work, and publishes one cleanup result. |
| Active (`activeMu`) | Active handle, canonical path, accepted size. | Serializes `Write`, `Sync`, `Close` cleanup, and the complete rotation transaction. |
| Store (`storeMu`) | Published active identity and terminal health, archive root and marker, sequence, reservations and archive namespace state. | Maintenance validates current identities here. The only nested order is active then store. |

```mermaid
flowchart TD
  accTitle: Synchronization ownership and lock order
  accDescr: lifeMu owns lifecycle admission and drain accounting and is released before filesystem work. activeMu owns the active file. storeMu owns archive identities and namespace. The only nested operation-lock order is activeMu then storeMu; maintenance uses storeMu alone and never acquires activeMu while holding it.

  Life["Lifecycle · lifeMu<br/>Admission · in-flight count<br/>Single-flight Maintain · Close result"]
  Active["Active file · activeMu<br/>Handle · path · accepted size<br/>Write · Sync · Rotate · Close cleanup"]
  Store["Archive store · storeMu<br/>Current identity · terminal health<br/>Root · marker · sequence · reservations"]
  Stream["Long compression / recovery stream<br/>Neither operation lock held"]

  Active -->|only nested order| Store
  Store -. "maintenance phases" .-> Stream
```

*`lifeMu` is not held during filesystem work. Maintenance never takes `activeMu` while holding `storeMu`.*

The zero-value `Sink` is closed and cannot be reopened. `Open` returns a new
instance. Terminal active health is distinct from lifecycle closure. Ordinary
non-rotating `Write` and `Sync` use an in-memory health check; they do not add
path identity syscalls to these fast paths.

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
  accTitle: Maintain phases and lock ownership
  accDescr: Maintain is admitted once, captures a finite verified work set, and reserves verified files under storeMu. Compression or recovery comparison streams outside both operation locks. Commit revalidates identities before no-replace publication and conservative cleanup. Final inventory and retention run as a separate serialized transaction.

  actor Caller
  participant Life as lifeMu
  participant Maint as Maintain
  participant Store as storeMu
  participant Active as activeMu / active file
  participant FS as Archive filesystem

  Caller->>Life: Admit one Maintain
  Life-->>Maint: Admission granted; release lifeMu
  Maint->>Store: Hold storeMu; validate health and current identity
  Maint->>FS: Capture finite work set; reserve selected segment; open verified handles and exclusive stage
  Note over Maint,FS: Release storeMu before streaming. Compression or raw/gzip comparison runs with neither operation lock held.
  par During the stream
    Caller->>Active: Write / Sync / Rotate
    Active-->>Caller: May progress, serialized by activeMu
  and
    Caller->>Life: Close starts; stop admission
    Life-->>Caller: Wait for admitted Maintain
  and
    Maint->>FS: Compress or compare bytes
  end
  Maint->>Store: Reacquire storeMu; revalidate health, identities, reservation
  Maint->>FS: No-replace publish; remove only verified aliases / raw
  Maint->>Store: Hold storeMu for final inventory, retention plan, deletions, assessment
  Maint-->>Life: Release admission after owned handles and reservations drain
```

*Setup and namespace transitions are serialized. Long compression and recovery comparison run outside both operation locks; final retention is a separate serialized transaction.*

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

`Close` waits for admitted operations, including maintenance streams, to
finish or safely stop. It closes the active handle once and returns the same
cached cleanup result on repeated calls. It does not cancel maintenance, sync,
or schedule more work.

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
  accDescr: During a long compression or recovery stream outside operation locks, Write, Sync, and Rotate may progress. Setup, commit, scans, and retention are serialized and may contend. Close rejects new admissions and waits for admitted Maintain to finish or stop safely.

  actor Caller
  participant Maint as Admitted Maintain
  participant Active as Active-operation path
  participant Life as lifeMu
  participant Store as Serialized store phases

  Maint->>Store: Validate and reserve
  Maint->>Maint: Stream outside operation locks
  par During the stream
    Caller->>Active: Write / Sync / Rotate
    Active-->>Caller: May complete
  and
    Maint->>Maint: Compress or compare bytes
  and
    Caller->>Life: Close begins; admission closes
    Life-->>Caller: Waits for admitted Maintain
  end
  Maint->>Store: Revalidate and commit
  Maint->>Store: Final inventory and retention assessment
  Note over Caller,Maint: Close waits for this admitted pass; no fairness or latency bound is promised.
```

*This illustrates a progress path during streaming, not lock-free execution, fairness, or a latency bound.*
