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
