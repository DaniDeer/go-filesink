# Operations, errors, and shutdown

The caller owns operation scheduling and error reporting. The sink has no
background worker, timer, internal buffer, callback, or implicit maintenance.

| Method | Contract |
| --- | --- |
| `Write(p)` | Appends and reports the number of bytes accepted. It does not sync. A failed pre-write rotation accepts zero bytes. Partial accepted prefixes are never replayed. |
| `Sync()` | Requests synchronization of the active file and returns that result. It does not sync directory metadata. |
| `Rotate()` | Syncs and publishes a nonempty active segment using no-replace publication, then acquires a replacement. Empty rotation is a no-op. It does not run maintenance. |
| `Maintain()` | Synchronously recovers recognized interrupted gzip states, compresses eligible members of the finite initial work set, validates final inventory, applies retention, and returns the final policy result. It is single-flight per sink. |
| `Close()` | Stops admission, waits for admitted operations, closes the active handle once, and returns the same cached cleanup result on repeated calls. It does not sync or maintain. |

## Rotation and maintenance

`MaxBytes` is a threshold, not a strict file-size cap. The sink preserves each
individual `Write` boundary and rotates before a nonempty write that would
cross the threshold. A request larger than the threshold can occupy an empty
segment.

Call `Maintain` after explicit rotation or from an application-owned
scheduler. Choose cadence using archive growth, temporary disk capacity, and
the acceptable contention of inventory and retention transactions. A
maintenance pass captures a finite verified transformation set; later
archives are not added to that set. They are still counted by the final
retention inventory. With gzip enabled, those raw archives are not eligible
for deletion until compressed.

Retention is assessed after safe deletions at a single final transaction
point. It is not a continuous quota. If an ineligible archive blocks a
required deletion, `Maintain` returns an error matching
`ErrRetentionUnsatisfied`; the sink is not terminally failed. I/O and
ownership errors retain their native causes and are not relabeled as policy
errors.

Long compression and interrupted gzip comparison run outside both operation
locks, allowing `Write`, `Sync`, and `Rotate` to progress during those streams.
Setup, identity scans, publication, cleanup, and final retention still
serialize and can delay active operations. Large archive inventories increase
validation cost. No fairness, latency, shutdown-time, or overload bound is
promised; see [performance results](performance.md).

## Error handling

Use `errors.Is` and `errors.As` to inspect returned causes and classifications.
`ErrFailed` means terminal active-file ownership or health is lost; close the
sink and investigate before opening a replacement. `ErrRetentionUnsatisfied`
is nonterminal. Replaying a whole write after an error can duplicate an
accepted prefix; account for the returned count.

`slog.Logger` convenience methods discard handler errors. Report write,
flush, maintenance, sync, and close errors through an application-owned path
that does not recursively log through the same failing sink.

## Shutdown

Stop producers and scheduled maintenance first, then wait for their outstanding
work. Flush any caller-owned buffer. Call `Sync` if the application's delivery
policy requires it. Always call `Close` and retain its cleanup result, even if
an earlier operation failed. A shutdown maintenance pass is also explicit and
must occur before `Close` if the caller's policy requires it.

`Write` acceptance means the file API accepted those bytes. `Sync` requests
file synchronization. `Close` releases resources. Process-interruption
recovery handles documented persisted namespace states while the OS remains
running. These guarantees do not establish end-to-end or power-loss
durability. See [storage and recovery](storage-recovery.md).
