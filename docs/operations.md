# Operations, errors, and shutdown

`Open` leaves maintenance scheduling and error reporting to the caller. The
opt-in `OpenManaged` constructor owns one fixed-delay maintenance worker for
that sink. Neither mode uses a global scheduler, internal buffer, callback,
rotation trigger, or implicit initial or final maintenance pass.

The zero value of `MaintenanceDiagnostics` reports no observed maintenance
failure. `OpenManaged` rejects an interval less than or equal to zero before
acquiring the active file.

| Method | Contract |
| --- | --- |
| `Write(p)` | Appends and reports the number of bytes accepted. It does not sync. A failed pre-write rotation accepts zero bytes. Partial accepted prefixes are never replayed. |
| `Sync()` | Requests synchronization of the active file and returns that result. It does not sync directory metadata. |
| `Rotate()` | Syncs and publishes a nonempty active segment using no-replace publication, then acquires a replacement. Empty rotation is a no-op. It does not run maintenance. |
| `Maintain()` | Synchronously recovers recognized interrupted gzip states, compresses eligible members of the finite initial work set, validates final inventory, applies retention, and returns the final policy result. It is single-flight per sink. |
| `OpenManaged(config, interval)` | Acquires the same `*Sink` as `Open`, then schedules a synchronous `Maintain` after each fixed delay. The interval must be positive. The first pass starts after one interval; each later delay starts after the preceding scheduled pass completes. |
| `MaintenanceDiagnostics()` | Returns a race-safe value snapshot of admitted failed maintenance executions. The saturating count, first error, and latest error persist across successful passes and `Close`. |
| `Close()` | Stops admission, stops and joins a managed worker, drains admitted operations, closes the active handle once, and returns the same cached cleanup result on repeated calls. It does not sync or maintain. |

## Rotation and maintenance

`MaxBytes` is a threshold, not a strict file-size cap. The sink preserves each
individual `Write` boundary and rotates before a nonempty write that would
cross the threshold. A request larger than the threshold can occupy an empty
segment.

With `Open`, call `Maintain` after explicit rotation or from an
application-owned scheduler. Stop and join every such caller-owned scheduler
before calling `Close`; Close cannot stop a scheduler the caller created.
With `OpenManaged`, choose a positive interval
using archive growth, temporary disk capacity, and the acceptable contention
of inventory and retention transactions. Scheduled passes retry
a nonterminal failure at the next interval. The worker stops only after one
of its own scheduled executions returns an error matching terminal
`ErrFailed`; an explicit `Maintain` result does not directly stop it, and its
next scheduled pass may observe and record another terminal failure.
A maintenance pass captures a finite verified transformation set; later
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
flush, sync, and close errors through an application-owned path that does not
recursively log through the same failing sink. In managed mode, inspect
`MaintenanceDiagnostics` for admitted maintenance failures.

The public error contract remains idiomatic Go: `ErrFailed` identifies
terminal active-file failure, `ErrRetentionUnsatisfied` identifies a
nonterminal retention shortfall, and standard filesystem, path, I/O, and
native errors preserve their `errors.Is`/`errors.As` causes. Multiple cleanup
or operation failures use `errors.Join`. GFS-E06 review accepted this design
for v0.2.0; there is no additional typed error API or stable operation/phase
enumeration. Do not parse error messages or treat current `fs.PathError.Op`
strings as a stable phase vocabulary. Future operation classification and
observer/statistics requirements remain deferred until a concrete consumer
need is established.

## Shutdown

Stop producers first. In manual mode, stop and join the caller-owned
maintenance scheduler before `Close`. In managed mode, `Close` stops and joins
the sink's timer worker before draining admitted operations; it does not
cancel an active filesystem operation.
Flush any caller-owned buffer. Call `Sync` if the application's delivery
policy requires it. Always call `Close` and retain its cached cleanup result,
even if an earlier operation failed. A shutdown maintenance pass is never
implicit and must occur before `Close` if the caller's policy requires it.

`Write` acceptance means the file API accepted those bytes. `Sync` requests
file synchronization. `Close` releases resources. Process-interruption
recovery handles documented persisted namespace states while the OS remains
running. These guarantees do not establish end-to-end or power-loss
durability. See [storage and recovery](storage-recovery.md).
