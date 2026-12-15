# Usage and configuration

## Install

```sh
go get github.com/DaniDeer/go-filesink@v0.3.0
```

The module path is `github.com/DaniDeer/go-filesink`; import it as package
`filesink`. The [published v0.3.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.3.0)
documents the current API. The earlier published v0.1.0 release supports
`Open`, `Write`, `Sync`, `Rotate`, `Maintain`, and `Close`, with maintenance
scheduling exclusively caller-managed. The v0.2.0 release added
`OpenManaged` and `MaintenanceDiagnostics`.

## Acquire a sink

`Open` validates configuration and filesystem ownership before returning a
usable `*Sink`. It preserves existing regular-file bytes and opens the file
for append; if the active file is absent, it creates it exclusively. The
parent directory must already exist.

```go
sink, err := filesink.Open(filesink.Config{
	Filename: "service.jsonl",
	MaxBytes: 100 << 20,
	Retention: filesink.RetentionPolicy{
		MaxBackups:    5,
		MaxAge:        30 * 24 * time.Hour,
		MaxTotalBytes: 0,
	},
	Gzip: true,
})
```

These values illustrate explicit configuration. `Config` does not apply the
go-logx legacy policy as defaults: `MaxBytes`, all retention limits, and gzip
are disabled unless supplied.

| Field | Meaning |
| --- | --- |
| `Filename` | Required active path. Relative paths resolve when `Open` runs. |
| `MaxBytes` | Active-file rotation threshold in bytes; zero disables automatic rotation. |
| `Retention.MaxBackups` | Maximum completed archive count; zero disables the limit. |
| `Retention.MaxAge` | Expiration duration measured from each archive's rotation timestamp; zero disables it. |
| `Retention.MaxTotalBytes` | Logical bytes in completed archives; zero disables it. |
| `Gzip` | Enables raw archive compression during explicit or scheduled `Maintain`; default false. |

Published v0.3.0 adds `WriteMode` and `Buffer` fields. They are not present in
the v0.2.0 API. The v0.2.0 installation retains stream-mode, unbuffered
delivery.

## Managed maintenance

Managed maintenance first appeared in v0.2.0 and is included in v0.3.0. See
the [current v0.3.0 Go API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.3.0).

`Open` remains fully manual and creates no maintenance worker. A positive
`Buffer.MaxDelay` separately enables a delivery timer; it does not schedule
maintenance. To opt in to instance-local fixed-delay maintenance, use
`OpenManaged` with a positive interval. Its first pass starts after one
interval; the next delay begins after the previous pass completes. There is no
default interval, initial pass, rotation trigger, or shutdown pass. Explicit
`Maintain` remains available in either mode. A sink may use both managed
maintenance and timed buffered delivery; these are separate workers with
independent schedules.

```go
import (
	"errors"
	"io"
	"time"

	filesink "github.com/DaniDeer/go-filesink"
)

func runManaged(config filesink.Config, record []byte) error {
	sink, err := filesink.OpenManaged(config, 5*time.Minute)
	if err != nil {
		return err
	}
	n, writeErr := sink.Write(record)
	if writeErr == nil && n != len(record) {
		writeErr = io.ErrShortWrite
	}
	closeErr := sink.Close() // joins any admitted maintenance pass
	diagnostics := sink.MaintenanceDiagnostics()
	return errors.Join(writeErr, diagnostics.First, diagnostics.Last, closeErr)
}
```

The snapshot contains a saturating failure count and the first and most recent
wrapped errors from admitted `Maintain` executions. A successful pass does
not clear prior failures, and the snapshot remains available after Close.
Admission rejections are not executions. The number of retained error values
is bounded; arbitrary error values do not have a byte-level memory bound.
`Close` does not report maintenance failures. In buffered mode it may return a
final-delivery error as well as a resource-cleanup error; pending bytes that
still fail delivery are discarded when ownership ends. In direct mode, `Close`
only releases resources. It does not separately `Sync` or call `Maintain`.

Negative limits are invalid. An oversized `Write` may occupy a whole segment;
the next nonempty write rotates first.

## Direct writes and use `slog`

In the published v0.2.0 zero-buffer mode, the sink implements `io.Writer`
without an internal buffer. A successful `Write` count is the byte prefix
accepted by the file API. When handling a partial write, retry only the
unaccepted suffix. Automatic rotation occurs before a request would cross the
threshold, so a successful JSON handler record stays in one segment.

```go
handler := slog.NewJSONHandler(sink, nil)
logger := slog.New(handler)
logger.Info("request completed", "status", 200)
```

The standard handler writes each JSON record in one `Write`. Convenience
methods such as `logger.Info` do not return handler errors. If delivery errors
must be observed, call `handler.Handle` at an explicit boundary or wrap the
writer with an application-owned error-reporting path.

## v0.3.0 record integrity and native buffering

These APIs are included in published v0.3.0; the v0.2.0 module does not
include them. `WriteModeStream` remains the zero value.
`WriteModeRecord` treats each `Write` call as one whole unit and attempts to
truncate an unresolved partial append back to the verified pre-write size.
It returns `(0, err)` only when the old size is re-established. If file
identity, size, or rollback cannot be proved, it returns an error matching
`ErrFailed`; the reported count is only the prefix initially accepted by the
file API, and later operations fail closed. No record is replayed
automatically. This rollback is in-process only and cannot repair a partial
record after process termination. An oversized unit that bypasses the buffer
keeps the selected mode's semantics: stream mode returns the file API's
accepted prefix and does not retain the suffix; record mode attempts verified
rollback. The sink cannot recover bytes that it did not copy into its own
buffer.

`Buffer.MaxBytes` enables a bounded sink-owned byte buffer. Successful writes
are copied before returning, preserving caller slice reuse and each Write
boundary. `Buffer.MaxDelay` optionally adds a separate per-sink delivery timer;
it is a scheduling objective, not a deadline. Use `MaxDelay: 0` only when
explicit flushing or another operation is an acceptable delivery schedule.
An individual unit larger than the capacity bypasses the buffer and keeps the
selected write mode's count semantics.

| Field | Zero value | Unit and effect |
| --- | --- | --- |
| `WriteMode` | `WriteModeStream` | `WriteModeRecord` enables verified in-process rollback for one `Write` unit. |
| `Buffer.MaxBytes` | `0` | Bytes. Zero preserves direct delivery; positive values bound pending copied payload bytes. |
| `Buffer.MaxDelay` | `0` | `time.Duration`. Positive values add a joined timed-flush worker and require positive `MaxBytes`. |

```go
sink, err := filesink.Open(filesink.Config{
	Filename: "service.jsonl",
	WriteMode: filesink.WriteModeRecord,
	Buffer: filesink.BufferPolicy{
		MaxBytes: 8 << 10,
		MaxDelay: time.Second,
	},
})
if err != nil {
	return err
}
defer func() { err = errors.Join(err, sink.Close()) }()

n, err := sink.Write(serializedRecord)
if err != nil {
	return err
}
if n != len(serializedRecord) {
	return io.ErrShortWrite
}
if err := sink.Flush(); err != nil {
	return err
}
```

For buffered writes, `n == len(p)` acknowledges a sink-owned copy, not file
delivery. `Flush` requests delivery but not synchronization. `Sync` flushes
then requests file synchronization; `Rotate` flushes before rotating;
`Maintain` does not flush; `Close` attempts final delivery and reports joined
delivery/cleanup errors. Pending data that still fails during `Close` is
discarded when the sink releases ownership. `DeliveryDiagnostics` retains a
saturating count and first/latest errors for failed delivery attempts, not a
record-loss count. It is separate from maintenance diagnostics and is
available after `Close`. A successful explicit `Flush` means the then-pending
units were accepted by the file API; it does not mean they were synchronized.
After a failed flush, pending units remain owned for later explicit or timed
retry unless the active state has become terminal. A failed `Close` reports
that final delivery failure before discarding remaining pending bytes; a
successful `Close` does not conceal pending data because final delivery must
have completed.

## Caller-owned buffering

If the v0.2 application adds `bufio.Writer`, that buffer owns bytes until it is
flushed. Flush it before `Sync`, `Rotate`, `Maintain`, or `Close` when those
operations must include buffered records. Propagate `Flush` errors separately.
The sink's `Write` count covers bytes it receives, not data still buffered by
the caller.

See [operation contracts](operations.md),
[shutdown and durability](operations.md#shutdown), and the
[go-logx integration draft](integration/go-logx.md).
