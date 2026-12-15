# Operations, errors, and shutdown

`Open` leaves maintenance scheduling and error reporting to the caller. The
opt-in `OpenManaged` constructor owns one fixed-delay maintenance worker for
that sink. The candidate E07 delivery policy is separate: a configured
`Buffer.MaxDelay` owns one instance-local delivery timer, while a zero delay
leaves buffered delivery to explicit operations. Neither scheduler is global,
and neither mode runs implicit initial or final maintenance.

The zero value of `MaintenanceDiagnostics` reports no observed maintenance
failure. `OpenManaged` rejects an interval less than or equal to zero before
acquiring the active file. E07 delivery APIs described below are implemented
on `main` for the unpublished v0.3.0 candidate; they are not in the published
v0.2.0 module.

| Method | Contract |
| --- | --- |
| `Write(p)` | With zero buffer capacity, returns the file API's accepted prefix. With buffering, complete `Write` units are copied into sink-owned bounded memory and acknowledged before file delivery; an oversized unit bypasses the buffer and returns the file API count. Record mode attempts verified rollback of a partial unit. No mode replays accepted file bytes. |
| `Flush()` | Unreleased v0.3.0 E07 API. Delivers pending buffered units to the active file without separately synchronizing the active file. If delivery triggers automatic rotation, the outgoing segment is synchronized as part of that rotation. In direct mode it performs no file write, while still applying lifecycle and terminal-health checks. |
| `Sync()` | Delivers pending buffered units first, then requests active-file synchronization. It holds `activeMu` to keep the owned handle stable, checks terminal health under `storeMu` before and after the OS call, and does not hold `storeMu` across that call. It does not sync directory metadata. |
| `Rotate()` | Delivers pending buffered units first. Delivery may itself rotate one or more completed units before a later delivery error; such an error prevents only this explicit rotation from starting. Otherwise it syncs and publishes a nonempty active segment using no-replace publication, then acquires a replacement. Empty rotation is a no-op. It does not run maintenance. |
| `Maintain()` | Synchronously recovers recognized interrupted gzip states, compresses eligible members of the finite initial work set, validates final inventory, applies retention, and returns the final policy result. It is single-flight per sink. It does not flush active buffered units. |
| `OpenManaged(config, interval)` | Acquires the same `*Sink` as `Open`, then schedules a synchronous `Maintain` after each fixed delay. The interval must be positive. The first pass starts after one interval; each later delay starts after the preceding scheduled pass completes. |
| `MaintenanceDiagnostics()` | Returns a race-safe value snapshot of admitted failed maintenance executions. The saturating count, first error, and latest error persist across successful passes and `Close`. |
| `DeliveryDiagnostics()` | Unreleased v0.3.0 E07 API. Returns a race-safe saturating count and first/latest errors for failed buffered delivery attempts. It remains available after `Close`; the count is not a lost-byte or lost-record count. |
| `Close()` | Stops admission, stops and joins enabled workers, drains admitted operations, attempts final buffered delivery when configured, closes the active handle once, and returns the same cached result. In buffered mode the result joins final delivery and cleanup errors; pending bytes that still fail delivery are discarded when ownership ends. It does not separately synchronize the active file or maintain. Final delivery that triggers automatic rotation synchronizes the outgoing segment as part of that rotation. |

The E07 APIs in this table are merged and implemented on `main` but remain
unpublished. The published v0.2.0 module remains the authoritative API for
installed consumers until a later release is separately approved and
published.

## Integrity and acknowledgment modes

`WriteModeStream` is the zero value and preserves existing `io.Writer`
accepted-prefix semantics. A positive partial count is the prefix accepted by
the file API; callers may retry only the unaccepted suffix. Retrying the whole
input can duplicate data.

`WriteModeRecord` treats each nonempty call to `Write` as one format-neutral
unit. Before writing, it verifies the active handle, published path identity,
terminal health, and expected size. After a partial append it proves the
resulting size and identity, truncates only the newly appended prefix, and
verifies the original size again. A verified rollback returns `(0, err)` and
the caller may retry the whole unit. If ownership, size, or rollback state
cannot be proven, the sink enters terminal `ErrFailed`; the returned count is
only the prefix initially accepted by the file API and the final on-disk state
is uncertain. Later operations are rejected. No record is automatically
replayed.

On Windows, the append handle does not provide the access right required for
truncation. Record rollback therefore opens a second non-append handle and
verifies that it identifies the same active file before truncating. The caller
must provision permissions that allow this operation. Windows sharing rules
may also prevent replacing the active path while the sink owns its handle.

This rollback is an in-process recovery step, not a transaction. Process
termination between append and rollback can leave a partial record. The
format-neutral sink has no framing or startup rule for identifying and
truncating that record after reopen, and it makes no power-loss atomicity
claim.

When `Buffer.MaxBytes` is positive, `Write` copies units before returning. A
successful return acknowledges sink-owned memory only, not the file API or
durable storage. Boundary metadata is bounded by the maximum number of
nonempty one-byte units that can fit in the configured byte capacity. Units
larger than the capacity bypass the buffer; they are not falsely reported as
memory-accepted. Capacity-triggered or explicit delivery failure does not
accept the current new unit if the earlier pending batch could not be flushed.

The buffer groups whole `Write` units only when they fit the current segment.
Its pending units are delivered in order and it uses the same rotation path as
direct writes. A stream-mode partial batch retains only the unwritten suffix;
record mode preserves completed units and attempts rollback only for the
incomplete unit. If that rollback cannot be proved, the sink fails closed.

With `MaxDelay > 0`, one sink-owned timer attempts a flush after the oldest
pending unit has waited for the configured interval. This is a scheduling
objective, not a deadline. Later writes joining the same nonempty buffer do
not move that oldest-unit deadline. Once a batch empties, a later batch gets a
new deadline, even if the worker has not processed an earlier empty-state
notification. Timer notifications are coalesced wakeups; the active-domain
deadline is authoritative. A failed timed attempt schedules one retry after a
fixed delay from that attempt's completion. Explicit delivery operations may
also retry pending bytes. Terminal `ErrFailed` and `Close` stop the worker
through a separate one-way signal that cannot be overwritten by coalesced
pending-state updates. A delayed timer or lock wait can exceed the requested
interval. With
`MaxDelay == 0`, low-volume data can remain pending until `Flush`, `Sync`,
`Rotate`, a capacity flush, or `Close`.

`DeliveryDiagnostics` counts admitted delivery requests that fail while
buffered units are pending, including a request blocked by a previously
published terminal failure. It excludes direct `Write` failures, admission
rejections, standalone `Sync` failures after successful delivery, maintenance
failures, and cleanup failures. One underlying failure can appear at more than
one boundary: for example, a capacity flush can fail during a `slog.Handler`
call and also increment backend delivery diagnostics; a final delivery error
can appear both from `Close` and in the historical snapshot. These are
observation counts, not lost-record or lost-byte counts, and must not be added
to infer loss. The first and last retained errors preserve standard Go error
inspection. The number of retained references is bounded, but arbitrary error
objects can retain an unbounded amount of memory through their own graphs.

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
`Sync` also releases `storeMu` while the OS synchronizes the active handle, so
store-only maintenance transitions are not held behind that syscall.
Active append calls hold `storeMu` while ordering their result against terminal
health publication; a filesystem append that blocks can therefore delay
store-only maintenance until it returns. Setup, identity scans, publication,
cleanup, and final retention also serialize and can delay active operations.
Large archive inventories increase validation cost. No fairness, latency,
shutdown-time, or overload bound is promised; see
[performance results](performance.md).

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
file synchronization. Automatic rotation synchronizes the outgoing segment as
part of its publication transaction. `Close` releases resources and does not
separately synchronize the active file. Process-interruption
recovery handles documented persisted namespace states while the OS remains
running. These guarantees do not establish end-to-end or power-loss
durability. See [storage and recovery](storage-recovery.md).

For buffered configuration, acceptance instead means the input bytes were
copied into the bounded sink buffer until delivery completes. A process
interruption can lose this memory-only data. Call `Flush` to request file API
delivery and `Sync` if the application requires file synchronization; neither
changes the stated power-loss limitation.
