# go-filesink

A Go file sink with explicit file ownership and byte acceptance. The core
supports regular-file append, exclusive creation, synchronization, size-based
and manual rotation, and concurrency-safe close. Call `Open` with `Config{Filename: path}`, write through
the returned sink, and call `Sync` when synchronization is required before
`Close`. The parent directory must already exist. The caller must control it and
own the file across path aliases.

Set `Config.MaxBytes` to rotate before a write crosses the size threshold, or
call `Rotate` explicitly. A write larger than the threshold can occupy an
entire segment. Archives are published as raw files under the sibling
`.<basename>.filesink` directory. Rotation requires a representable archive
directory and same-filesystem hard-link support. A valid active file can
still be opened when its archive directory name exceeds the component limit.
Explicit rotation fails without changing the active file. With automatic
rotation enabled, the triggering write returns zero bytes and the error.
Writes that fit the current segment can still proceed.

Configure `Config.Retention` to limit archive count, age, or bytes. Enable
`Config.Gzip` to compress raw archives. Call `Maintain` explicitly to recover
interrupted compression, compress when enabled, and apply retention to
completed archives. Rotation publishes raw archives. Zero disables each
retention limit.

Compression streams into an exclusive staging file and publishes a complete
gzip member by a no-replace hard link. Recovery checks published bytes against
surviving raw data before discarding the raw name. The recovery guarantee
covers process interruption with the OS running.

## Use with structured logging

Pass the sink as the `io.Writer` to `slog.NewJSONHandler`. Each JSON record
is a single write. Automatic rotation occurs before a record would cross the
configured threshold, so a successful record stays in one segment. See the
[runnable example](example_test.go).

| Setting | Default and units |
| --- | --- |
| `Filename` | Required. Relative paths resolve when opened. |
| `MaxBytes` | Bytes in the active file. Zero disables automatic rotation. |
| `Retention.MaxBackups` | Number of completed archives. Zero disables the count limit. |
| `Retention.MaxAge` | A `time.Duration` measured from rotation. Zero disables expiration. |
| `Retention.MaxTotalBytes` | Logical bytes in completed raw or gzip files. Zero disables the byte limit. |
| `Gzip` | False. Enable it to compress raw archives during maintenance. |

| Operation | Guarantee |
| --- | --- |
| `Write` | Reports bytes accepted by the file API. Consider only the unaccepted suffix for a retry. |
| `Sync` | Requests synchronization of the active file and reports the result. Directory metadata and power-loss durability are outside this guarantee. |
| `Maintain` | Synchronously recovers interrupted compression, optionally compresses, then applies retention. An error stops the pass and preserves completed progress. |
| `Close` | Releases the active handle once. Repeated calls return the original cleanup result. Synchronization and maintenance are explicit operations. |

`slog.Logger` methods discard handler errors. If delivery errors matter,
call `Handler.Handle` and check its result, or supply an `io.Writer` wrapper
that observes and reports write errors through a separate destination.
`Open`, `Sync`, `Maintain`, and `Close` return their own errors directly.

Run `Maintain` after explicit rotation or on an application-owned schedule
for automatic rotation. Choose the interval according to archive growth,
temporary disk space, and how long writes can wait during maintenance.
On shutdown, stop producers and the scheduler, wait for their outstanding
work, call `Sync` if needed, and call `Close` even if an earlier operation
failed. Report cleanup errors separately from accepted writes.

## Development

The canonical toolchain is Go 1.26.12 from the locked Nix flake. With Nix flakes
enabled, run this command from the repository root.

```sh
nix develop --no-update-lock-file --command ./scripts/verify-all.sh
```

GitHub Codespaces uses [.devcontainer](.devcontainer/devcontainer.json) to
bootstrap the same flake. The canonical gate runs formatting, static analysis,
race tests, coverage, vulnerability checks, and offline documentation validation.
Coverage output is generated under `dist/coverage`. The release target is at
least 90%. The CI workflow reports coverage without enforcing a numeric threshold.

See the [engineering guide](docs/ENGINEERING.md), [approved
architecture](docs/ARCHITECTURE.md), and [milestone status](docs/STATUS.md).
