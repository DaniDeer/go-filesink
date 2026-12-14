# Usage and configuration

## Install

```sh
go get github.com/DaniDeer/go-filesink@v0.1.0
```

The module path is `github.com/DaniDeer/go-filesink`; import it as package
`filesink`. The [published v0.1.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
covers `Open`, `Write`, `Sync`, `Rotate`, `Maintain`, and `Close`; maintenance
scheduling is exclusively caller-managed in that release. The v0.2.0
candidate adds `OpenManaged` and `MaintenanceDiagnostics`. They are not
available from v0.1.0. After v0.2.0 is published, install it with
`go get github.com/DaniDeer/go-filesink@v0.2.0` and use the
[v0.2.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0).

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

## Managed maintenance

The following API and example are included in the v0.2.0 release candidate;
they require that release or a newer version and cannot be compiled against
the published v0.1.0 tag. The implementation is documented in
[`managed_maintenance.go`](https://github.com/DaniDeer/go-filesink/blob/main/managed_maintenance.go).

`Open` remains fully manual and creates no timer or worker. To opt in to
instance-local fixed-delay maintenance, use `OpenManaged` with a positive
interval. Its first pass starts after one interval; the next delay begins
after the previous pass completes. There is no default interval, initial
pass, rotation trigger, or shutdown pass. Explicit `Maintain` remains
available in either mode.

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
`Close` reports resource-cleanup errors only.

Negative limits are invalid. An oversized `Write` may occupy a whole segment;
the next nonempty write rotates first.

## Write records and use `slog`

The sink implements `io.Writer` without an internal buffer. A successful
`Write` count is the byte prefix accepted by the file API. When handling a
partial write, retry only the unaccepted suffix. Automatic rotation occurs
before a request would cross the threshold, so a successful JSON handler
record stays in one segment.

```go
handler := slog.NewJSONHandler(sink, nil)
logger := slog.New(handler)
logger.Info("request completed", "status", 200)
```

The standard handler writes each JSON record in one `Write`. Convenience
methods such as `logger.Info` do not return handler errors. If delivery errors
must be observed, call `handler.Handle` at an explicit boundary or wrap the
writer with an application-owned error-reporting path.

## Caller-owned buffering

If the application adds `bufio.Writer`, that buffer owns bytes until it is
flushed. Flush it before `Sync`, `Rotate`, `Maintain`, or `Close` when those
operations must include buffered records. Propagate `Flush` errors separately.
The sink's `Write` count covers bytes it receives, not data still buffered by
the caller.

See [operation contracts](operations.md),
[shutdown and durability](operations.md#shutdown), and the
[go-logx integration draft](integration/go-logx.md).
