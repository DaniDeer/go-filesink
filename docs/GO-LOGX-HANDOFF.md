# GFS-11 go-logx integration handoff

The standalone acceptance record qualifies the file-sink contract. This
handoff is input to a separately approved integration. It covers the
transitional Lumberjack adapter with an 8 KiB buffer, 100 MiB rotation,
five backups, and a 30-day age policy. Verify the adapter's effective
settings before migration, including compression, filename handling and
cleanup behavior.

## Configuration and acquisition

| Consumer setting | go-filesink field | Units and migration |
| --- | --- | --- |
| Active file | `Config.Filename` | Required. Preserve the existing path. Relative paths resolve at `Open`. Use a trusted existing parent and one owner across aliases. |
| 100 MiB size | `Config.MaxBytes = 100 * 1024 * 1024` | Bytes. Zero disables automatic rotation. An oversized record can occupy one segment. |
| Five backups | `Retention.MaxBackups = 5` | Completed archive count. Zero disables the limit. |
| 30-day age | `Retention.MaxAge = 30 * 24 * time.Hour` | Elapsed duration since the recorded rotation timestamp. Zero disables expiry. |
| Published byte budget | `Retention.MaxTotalBytes` | Logical bytes in completed archives. Zero leaves the budget disabled unless a consumer policy supplies one. |
| Compression | `Config.Gzip` | Set from the effective consumer policy. The default is false and completed gzip recovery still runs during maintenance. Standalone compression happens only during explicit maintenance. |
| 8 KiB buffer | Caller-owned, if retained | The sink writes directly. Preserve the adapter contract by explicitly choosing buffering, flush timing and how to observe flush errors. |

`Open` eagerly opens or exclusively creates the active file. Existing
regular-file contents are preserved and count toward the threshold. A
failure returns a nil sink and a wrapped cause. Propagate that result from
logger construction. During partial initialization, close every resource
already acquired and retain independent cleanup errors. Preserve the
factory signature, a valid zero-sink logger, independent sink levels,
console behavior and static enrichment.

## Lifecycle and delivery

- The sink implements `io.Writer` and `io.Closer`. A successful count
  represents bytes accepted by the file API. When retrying after a
  partial write, account for the reported prefix and any caller-side
  buffering. `slog.Logger` methods discard handler errors. Observe
  write, flush and maintenance errors at an explicit boundary and report
  them through a route independent of the affected sink.
- `Sync` requests synchronization of the active file. If an adapter
  buffers data, flush it before requesting sync. `Rotate` moves a
  nonempty active file into the raw archive store, and thresholds are
  checked before a write. Neither operation schedules maintenance.
  Directory metadata and power-loss durability remain outside the
  standalone synchronization guarantee.
- `Maintain` reconciles interrupted gzip states, compresses raw archives
  when enabled, and applies retention synchronously. An archive-operation
  error can leave the sink writable and earlier writes accepted. Record
  the error, inspect ambiguous or resource-exhausted stores, and use
  `errors.Is` and `errors.As` to decide whether to retry.
  An error matching `filesink.ErrFailed` signals terminal loss of active
  ownership. Close that sink before attempting a new `Open`, and
  address the preserved cause. Replaying a whole write can duplicate an
  accepted prefix.
- During shutdown, stop producers and maintenance scheduling, wait for
  in-flight operations, flush caller-owned buffers, and request `Sync`
  according to the agreed delivery contract. Always attempt `Close`
  and record its result even if earlier work failed. Repeated `Close`
  returns the cached cleanup result. A shutdown maintenance pass, if the
  consumer policy requires one, is an explicit operation before close.

## Archive migration and scheduling

The sink creates a private sibling directory named `.<basename>.filesink`
with a versioned `format` marker. Segment directories encode sequence and
UTC rotation time, and use `raw`, `raw.gz` and `raw.gz.tmp` file names.
Lumberjack's timestamped archives remain in their existing namespace.
Plan their inventory, access and disposition explicitly. They do not count
toward the standalone limits. Leave them outside the private store unless
an owner-approved migration defines how to preserve bytes, identities and
age policy. Switch the active path only after the previous writer stops,
flushes and closes. Preserve the active file and avoid overlapping owners.

The consumer owns a maintenance trigger and error-reporting policy.
Agree on how scheduled passes meet the count, age and compression
requirements even with automatic rotation. Moving `Maintain` to a
separate goroutine still contends for the same sink mutex. GFS-09 measured
approximately 18–24 ms in the run means for a write waiting behind
1 MiB gzip on one Linux OverlayFS environment. Confirm acceptable latency
under the parent workload. Bounded queueing, retry, and shutdown policies
are integration choices. Avoid trading away compression, retention or
error observation to meet a latency objective.

Keep space for the raw archive and full staged output. Limits apply after
successful maintenance. The archive root has a 4,096-entry safety cap
including the marker and unknown entries. Above-cap or ambiguous stores
need inspection. A full volume can prevent compression before pruning.
Test concurrent logging, initialization failure, visible delivery and
cleanup errors, retained file inventory, migration with preexisting active
bytes and archives, and shutdown on the supported native targets before
switching adapters.

See the [consumer contract](../README.md), [architecture](ARCHITECTURE.md),
and [characterization](CHARACTERIZATION.md) for the evidence and limits.
