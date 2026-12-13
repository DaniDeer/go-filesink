# Concurrency and ownership

This page describes the implemented C1–C4 synchronization model. It does not
promise lock-free operations, fairness, bounded latency, or bounded shutdown.

## Synchronization domains

| Domain | Owns | Rules |
| --- | --- | --- |
| Lifecycle (`lifeMu`) | Open/closing/closed state, admission, admitted-operation count, single-flight `Maintain`, cached `Close` result. | Released before filesystem work or operation-lock acquisition. `Close` closes admission, wakes queued maintenance callers, drains admitted work, and publishes one cleanup result. |
| Active (`activeMu`) | Active handle, canonical path, accepted size. | Serializes `Write`, `Sync`, `Close` cleanup, and the complete rotation transaction. |
| Store (`storeMu`) | Published active identity and terminal health, archive root and marker, sequence, reservations and archive namespace state. | Maintenance validates current identities here. The only nested order is active then store. |

![Three synchronization domains: lifeMu admits work and drains it at Close; activeMu owns active-file operations; storeMu owns archive identities and namespace. Nested order is activeMu then storeMu; maintenance does not acquire activeMu while holding storeMu.](../assets/diagrams/lock-ownership.svg)

*Lifecycle admission is separate from filesystem serialization. The only nested operation-lock order is `activeMu` then `storeMu`.*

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

![Maintain admits one caller, captures a finite verified work set, reserves and opens each segment under storeMu, streams outside operation locks, then revalidates and publishes or recovers under storeMu before final inventory and retention.](../assets/diagrams/maintenance-phases.svg)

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

![Illustrative timeline: while maintenance streams an archive without operation locks, Write, Sync, and Rotate can proceed; short setup, publication, inventory, and retention phases may contend; Close waits for admitted maintenance.](../assets/diagrams/concurrent-timeline.svg)

*This illustrates an available progress path, not fairness, lock-free operation, or a latency bound. Close waits for admitted maintenance to finish or stop safely.*
