# Usage and configuration

## Install

The v0.1.0 release is not published yet. After its tag exists:

```sh
go get github.com/DaniDeer/go-filesink@v0.1.0
```

The module path is `github.com/DaniDeer/go-filesink`; import it as package
`filesink`. See the [API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink).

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
| `Gzip` | Enables raw archive compression during explicit `Maintain`; default false. |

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
