# go-filesink

[![CI](https://github.com/DaniDeer/go-filesink/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/DaniDeer/go-filesink/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/DaniDeer/go-filesink.svg)](https://pkg.go.dev/github.com/DaniDeer/go-filesink)
[![MIT License](https://img.shields.io/github/license/DaniDeer/go-filesink)](LICENSE)

An explicitly owned rotating file writer for Go. It provides accurate
`io.Writer` byte counts, no-replace rotation, archive recovery, compression,
and retention. The v0.2.0 release candidate adds opt-in managed maintenance
while retaining the manual `Open` API. Production code uses only the Go
standard library.

## Install

The v0.1.0 published release provides caller-managed maintenance. Install that
version with:

```sh
go get github.com/DaniDeer/go-filesink@v0.1.0
```

Managed maintenance was added after v0.1.0 and is part of the v0.2.0 release
candidate. After the v0.2.0 tag is published, install it with:

```sh
go get github.com/DaniDeer/go-filesink@v0.2.0
```

## Quick start

```go
package main

import (
	"errors"
	"io"
	"log"

	filesink "github.com/DaniDeer/go-filesink"
)

func run() (err error) {
	sink, err := filesink.Open(filesink.Config{
		Filename: "app.log",
		MaxBytes: 100 << 20,
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sink.Close()) }()

	record := []byte("service started\n")
	n, err := sink.Write(record)
	if err != nil {
		return err
	}
	if n != len(record) {
		return io.ErrShortWrite
	}
	return sink.Sync()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
```

`Open` requires an existing trusted parent directory and acquires the file
immediately. A single owner must control that active path, including aliases.
`Write` reports bytes accepted by the file API; it never replays a partial
write. `Sync` requests synchronization of the active file. `Close` releases
the handle and returns its cached cleanup result; it does not call `Sync` or
`Maintain`.

## Capabilities

- Append to a regular file without truncating existing content.
- Rotate before a write would cross the configured size threshold, or call
  `Rotate` explicitly.
- Preserve write boundaries across segments, including oversized writes.
- Run compression recovery, streaming gzip, and retention synchronously with
  explicit `Maintain` calls, or opt in to fixed-delay passes with
  `OpenManaged` and inspect bounded failure history with
  `MaintenanceDiagnostics` (v0.2.0 candidate).
- Permit active writes, syncs, and rotations during long compression or
  recovery-comparison streams.
- Use as an `io.Writer`, including with `slog.NewJSONHandler`.

## Operating limits

- The parent directory must exist and remain trusted. Use one process owner
  across path aliases; hostile concurrent directory mutation and
  cross-process coordination are outside the contract.
- Rotation and gzip publication require same-filesystem no-replace hard-link
  support. Unsupported operations fail safely.
- `Open` has no worker and leaves maintenance scheduling and errors to the
  caller. `OpenManaged` owns one maintenance worker per sink. Neither mode
  performs implicit initial or shutdown maintenance.
- With manual `Open`, stop and join every caller-owned maintenance scheduler
  before calling `Close`. `Close` only stops the worker created by
  `OpenManaged`.
- Retention limits apply to completed archives at the final maintenance
  assessment. They are not a physical storage quota; allow room for raw and
  staged gzip data.
- File `Sync` and process-interruption recovery do not promise power-loss
  durability. Large archive inventories increase validation and maintenance
  contention. No latency or fairness bound is claimed.
- `slog.Logger` convenience methods discard handler errors. Use a boundary
  that observes delivery errors when they must be reported.

## Documentation and development

- [Usage and configuration](docs/usage.md)
- [Operations, errors, and shutdown](docs/operations.md)
- [Architecture](docs/architecture.md)
- [Storage and recovery](docs/storage-recovery.md)
- [Qualification and performance](docs/qualification.md)
- [Published v0.1.0 Go API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
- [`OpenManaged` candidate source documentation](https://github.com/DaniDeer/go-filesink/blob/main/managed_maintenance.go)
- [Contributing](CONTRIBUTING.md)

Run the locked verification suite with `nix develop --no-update-lock-file
--command ./scripts/verify-all.sh`. See [development guidance](CONTRIBUTING.md)
for the supported toolchain.

## License

MIT. See [LICENSE](LICENSE).
