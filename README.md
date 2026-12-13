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
archive/store ownership. C3 adds a finite maintenance work set and a separately
validated final-inventory retention transaction. In C4, `Write`, `Sync` and
the complete `Rotate` transaction serialize through the active lock; they
acquire the store lock second when needed. `Maintain` remains synchronous and
single-flight, but releases both operation locks during long archive streaming
after reserving and opening verified files under the store lock. It reacquires
the store lock to validate and publish or recover.

The store lock owns active-file identity and terminal health, archive-root and
marker identities, sequence allocation, and live transformation reservations.
Scans recognize matching live reservations, including a streaming stage whose
size and modification time may change while its file identity remains stable.
Rotations during streaming are included in final retention accounting but do
not extend the pass's finite transformation set. Setup, inventory scans,
publication, cleanup and final retention still contend on operation locks;
C4 does not promise lock-free operation or bounded latency. C5 native/resource
acceptance and C6 performance characterization remain open. See the
[concurrent maintenance architecture](docs/CONCURRENT-MAINTENANCE.md) for the
implemented boundaries and remaining acceptance requirements.

C4 has merged and passed all five hosted checks. The initial C5 PR head passed
all five hosted checks. The storage-qualification follow-up at
`5291ca01d2a614980592bfa67d57b71e59408cee` also passed all five hosted checks
in workflow `49089950747`. It covers actual append, compression-stage, and
rotation metadata exhaustion in bounded private tmpfs tests. See the
[acceptance matrix](docs/ACCEPTANCE.md) for the operator safety contract and
current evidence.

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
interrupted compression, compress eligible raw archives from its initial
identity work set, and apply retention to a separately validated final
inventory. It does not chase later raw archives into the transform set. Raw
archives outside that set still count toward enabled limits; with gzip enabled
they are not eligible for deletion until successfully compressed. If required
deletions are blocked by such an archive, `Maintain` returns an error matching
`ErrRetentionUnsatisfied` without terminally failing the sink. Age eligibility
uses each rotation timestamp independently of sequence and is processed first;
count and logical-byte limits then keep the newest sequence suffix. Gzip-disabled
raw archives are ordinarily eligible. Those limits apply after maintenance,
not as a hard disk quota. Reserve space for the raw archive and the full staged
gzip output during compression. A slow or full filesystem can delay maintenance
and retain more data than the configured limits.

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
| `Maintain` | Synchronously processes the finite initial work set, validates final inventory, then applies retention and assesses limits after deletions. Long compression and recovery comparison permit concurrent writes, syncs and rotations; setup, identity scans, publication and final retention still contend on operation locks. I/O and ownership errors retain their causes; `ErrRetentionUnsatisfied` is nonterminal. |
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

`ErrRetentionUnsatisfied` indicates that a configured retention limit remains
over its target because the required safe deletion is blocked by archive
eligibility. It matches `errors.Is` and does not classify the sink as
`ErrFailed`; the caller may continue using a healthy sink and retry maintenance
after the blocking archive becomes eligible.

Run `Maintain` after explicit rotation or on an application-owned schedule
for automatic rotation. Choose the interval according to archive growth,
temporary disk space, and how long writes can wait during maintenance.
C6 measurements found that writes progress during long compression and recovery streams, while repeated inventory validation becomes costly with large backlogs; neither a latency bound nor a hard storage quota is promised. See the [characterization record](docs/CHARACTERIZATION.md#c6-performance-and-resource-characterization--2026-12-13) for scope and limitations.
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
