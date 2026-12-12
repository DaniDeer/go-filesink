# go-filesink

A Go file sink with explicit file ownership and byte acceptance. The core
supports regular-file append, exclusive creation, synchronization, size-based
and manual rotation, and concurrency-safe close. Call `Open` with
`Config{Filename: path}` to acquire the active file immediately. On failure it
returns a nil sink and an error. Use an existing, trusted local parent
directory and a regular active file. Assign one owner across path aliases and
leave directory mutations to that owner. Existing active bytes are preserved
and new files are created exclusively. On Windows, use a drive-letter path
and provide appropriate inherited ACLs.

## Concurrency status

The lifecycle gate admits operations only while the sink is open, tracks
in-flight calls, makes `Maintain` single-flight, and makes `Close` wait for
admitted work before releasing the active handle. The zero-value sink remains
closed, and a closed instance is never reopened. C2 separates active-file and
archive/store ownership. The active lock still serializes every filesystem
operation; `Rotate` and `Maintain` also hold the store lock in the documented
`active -> store` order. A synchronous `Maintain` can therefore delay writes
until recovery, compression, and retention finish.

The store lock owns active-file identity and terminal health, archive-root and
marker identities, sequence allocation, and live transformation reservations.
Scans recognize matching live reservations. C2 retains full operation
serialization and does not permit a concurrent scan during a transform. C3–C6
remain unimplemented; C4 is the later milestone that may release operation
locks during reserved streaming. See the
[concurrent maintenance architecture](docs/CONCURRENT-MAINTENANCE.md) for the
implemented boundary and future acceptance requirements.

Set `Config.MaxBytes` to rotate before a write crosses the size threshold, or
call `Rotate` explicitly. A write larger than the threshold can occupy an
entire segment. Archives are published as raw files under the sibling
`.<basename>.filesink` directory. Rotation requires a representable archive
directory and same-filesystem hard-link support. A valid active file can
still be opened when its archive directory name exceeds the component limit.
If the archive directory cannot be represented, a nonempty rotation fails
before changing the active file. With automatic rotation enabled, the
triggering write returns zero bytes and the error. Writes that fit the
current segment can still proceed.

Configure `Config.Retention` to limit archive count, age, or bytes. Enable
`Config.Gzip` to compress raw archives. Call `Maintain` explicitly to recover
interrupted compression, compress when enabled, and apply retention to
completed archives. Rotation publishes raw archives. Zero disables each
retention limit. Maintenance expires archives by age first, then removes
the oldest sequences until the count and published-byte limits fit. Those
limits apply after maintenance. Reserve space for the raw archive and the
full staged gzip output during compression. A slow or full filesystem can
delay maintenance and retain more data than the configured limits.

Compression streams into an exclusive staging file and publishes a complete
gzip member by a no-replace hard link. Recovery checks published bytes against
surviving raw data before discarding the raw name. The recovery guarantee
covers process interruption with the OS running.

Use a local filesystem with stable file identities and same-filesystem
hard links for rotation and gzip publication. UNC paths, arbitrary
mount layouts, cross-process coordination, and hostile concurrent directory
changes are outside the supported operating conditions. See the
[release acceptance record](docs/RELEASE-READINESS.md).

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
| `Rotate` | Syncs and publishes the nonempty active file as a raw archive, then creates the replacement. An empty active file stays in place. |
| `Maintain` | Synchronously recovers interrupted compression, optionally compresses, then applies retention. It can block writes. An error stops the pass and preserves completed progress. |
| `Close` | Releases the active handle once. Repeated calls return the original cleanup result. Synchronization and maintenance are explicit operations. |

`slog.Logger` methods discard handler errors. If delivery errors matter,
call `Handler.Handle` and check its result, or supply an `io.Writer` wrapper
that observes and reports write errors through a separate destination.
`Open`, `Sync`, `Maintain`, and `Close` return their own errors directly.
Inspect wrapped causes with `errors.Is` and `errors.As`, including
`*fs.PathError` where present. An error matching `filesink.ErrFailed`
means the sink is terminally failed. Close it and investigate the cause
before acquiring a replacement. A maintenance error on a live sink leaves
the result of previously accepted writes intact. After close, operations
other than repeated cleanup report `fs.ErrClosed`.

Run `Maintain` after explicit rotation or on an application-owned schedule
for automatic rotation. Choose the interval according to archive growth,
temporary disk space, and how long writes can wait during maintenance.
On shutdown, stop producers and the scheduler, wait for their outstanding
work, call `Sync` if needed, and call `Close` even if an earlier operation
failed. Report cleanup errors separately from accepted writes.

## Development

The canonical toolchain is Go 1.26.12 from the locked Nix flake. The module
minimum is Go 1.26.2, verified separately on Linux AMD64. With Nix flakes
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

## License

This project is distributed under the [MIT License](LICENSE).
