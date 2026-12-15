# go-filesink

[![CI](https://github.com/DaniDeer/go-filesink/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/DaniDeer/go-filesink/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/DaniDeer/go-filesink.svg)](https://pkg.go.dev/github.com/DaniDeer/go-filesink)
[![MIT License](https://img.shields.io/github/license/DaniDeer/go-filesink)](LICENSE)

An explicitly owned rotating file writer for Go. It provides accurate
`io.Writer` byte counts, no-replace rotation, archive recovery, compression,
and retention. The published v0.2.0 release adds opt-in managed maintenance
while retaining the manual `Open` API. The E07 record-integrity and
buffered-delivery implementation has been accepted and merged to `main` for
the unreleased v0.3.0 candidate; v0.2.0 remains the latest published version.
Production code uses only the Go standard library.

## Install

Install the published v0.2.0 release with:

```sh
go get github.com/DaniDeer/go-filesink@v0.2.0
```

The earlier v0.1.0 release remains available and supports the manual API with
caller-managed maintenance.

The unreleased v0.3.0 candidate adds optional record-integrity and buffered
delivery APIs. They are not available from the published v0.2.0 module or the
install command shown here. See the [v0.3.0 release preparation](docs/release.md#v030-release-preparation-draft)
for the candidate API and its limits.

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
With the published v0.2.0 API, `Write` reports bytes accepted by the file API;
it never replays a partial write. `Sync` requests synchronization of the active
file. `Close` releases the handle and returns its cached cleanup result; it
does not call `Sync` or `Maintain`.

## Capabilities

- Append to a regular file without truncating existing content.
- Rotate before a write would cross the configured size threshold, or call
  `Rotate` explicitly.
- Preserve write boundaries across segments, including oversized writes.
- Run compression recovery, streaming gzip, and retention synchronously with
  explicit `Maintain` calls, or opt in to fixed-delay passes with
  `OpenManaged` and inspect bounded failure history with
  `MaintenanceDiagnostics`.
- Permit active writes, syncs, and rotations during long compression or
  recovery-comparison streams.
- Use as an `io.Writer`, including with `slog.NewJSONHandler`.

The unreleased v0.3.0 candidate adds optional record-unit rollback and bounded
native segment-aware buffering without changing the zero-value direct-delivery
mode. Buffered `Write` acknowledgment means bytes were copied into sink-owned
memory, not that they reached the file or durable storage. See the accepted
candidate contracts on the [usage](docs/usage.md) and
[operations](docs/operations.md) pages; they are not part of v0.2.0.

## Operating limits

- The parent directory must exist and remain trusted. Use one process owner
  across path aliases; hostile concurrent directory mutation and
  cross-process coordination are outside the contract.
- Rotation and gzip publication require same-filesystem no-replace hard-link
  support. Unsupported operations fail safely.
- Manual `Open` leaves maintenance scheduling and errors to the caller.
  `OpenManaged` owns one maintenance worker per sink. An optional candidate
  `Buffer.MaxDelay` adds a separate delivery timer. `Close` stops and joins
  enabled sink-owned workers, including timed delivery workers. Neither mode
  performs implicit initial or shutdown maintenance.
- With manual `Open`, stop and join every caller-owned maintenance scheduler
  before calling `Close`. `Close` stops and joins sink-owned workers enabled
  by the configuration, but cannot stop caller-owned schedulers.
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
- [Published v0.2.0 Go API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0)
- [Historical v0.1.0 Go API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
- [Contributing](CONTRIBUTING.md)

Run the locked verification suite with `nix develop --no-update-lock-file
--command ./scripts/verify-all.sh`. See [development guidance](CONTRIBUTING.md)
for the supported toolchain.

## License

MIT. See [LICENSE](LICENSE).
