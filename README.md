# go-filesink

A Go file sink with explicit file ownership and byte acceptance. The core
supports regular-file append, exclusive creation, synchronization, and
concurrency-safe close. Call `Open` with `Config{Filename: path}`, write through
the returned sink, and call `Sync` when synchronization is required before
`Close`. The parent directory must already exist. The caller must control it and
own the file across path aliases.

The current checkpoint supports append-only operation. Rotation, retention,
and gzip settings require their respective milestones.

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
