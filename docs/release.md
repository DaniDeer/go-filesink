# Release records

go-filesink v0.1.0 is published as a standalone Go module. Its publication
does not depend on the separate go-logx integration design or GFS-11. The
[published GitHub Release](https://github.com/DaniDeer/go-filesink/releases/tag/v0.1.0)
and its release notes are unchanged.

## v0.1.0 release record

### Release identity and qualification

- Tag: `v0.1.0`
- Commit: `2952a873c7ac999bd4e395ba689e0928c551303b`
- Tree: `5794587d9096b43695637c0796fc34811b6cf0e7`
- [Final qualification workflow 49272076851](https://github.com/DaniDeer/go-filesink/actions/runs/49272076851): all five quality checks and GitHub Pages deployment passed.

### Post-publication verification

- **Independent consumer:** passed from a disposable module with workspace
  mode disabled. It acquired v0.1.0, compiled and ran the documented smoke
  program, closed the sink, and verified the exact 27-byte file contents.
- **Public module proxy:** `proxy.golang.org` served the module archive in a
  fresh module cache with checksum database verification enabled. Module
  checksum: `h1:hRM7gs2oKM9m663TMEcbZhZrAXYEbC2zngoZ4+ROjuk=`. go.mod checksum:
  `h1:EITvK1BrtVGx/wkNiTiR02Dd4Ga7JKMlvtKFbXx+hlE=`.
- **Go Reference:** checked on 2026-12-14 at
  [the v0.1.0 package page](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0).
  It identifies the module and `filesink` package, lists the public API,
  displays v0.1.0, and reports the MIT license.

### Historical preparation

The original pre-publication checklist and release-time preparation are
preserved in the [v0.1.0 source](https://github.com/DaniDeer/go-filesink/blob/v0.1.0/docs/release.md)
and Git history. They are historical evidence, not outstanding publication
steps. This page records the completed release and post-publication checks.

## v0.2.0 release record

The owner published the standalone v0.2.0 release on 2026-12-14. The
[published GitHub Release](https://github.com/DaniDeer/go-filesink/releases/tag/v0.2.0)
is neither a draft nor a prerelease.

- Tag and main commit: `f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`.
- Tree: `f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`.
- Main qualification workflow [49338649512](https://github.com/DaniDeer/go-filesink/actions/runs/49338649512): canonical quality, Go 1.26.2 compatibility, Linux ARM64, Windows AMD64, and macOS ARM64 all passed; GitHub Pages deployment passed.
- The tag's module is `github.com/DaniDeer/go-filesink`, requires Go 1.26.2, is MIT-licensed, and declares no production module requirements.
- The [v0.2.0 release notes](https://github.com/DaniDeer/go-filesink/releases/tag/v0.2.0) describe managed maintenance, bounded maintenance diagnostics, shutdown semantics, and operational limits.

### Owner-executed consumer acceptance

The owner ran this acceptance in the go-logx GitHub Codespace, outside this
repository: Linux AMD64, Go 1.26.12, Nix 2.36.0, disposable consumer module,
fresh isolated module cache, `GOWORK=off`, `GOTOOLCHAIN=local`,
`GOPROXY=https://proxy.golang.org`, `GONOPROXY=none`,
`GOSUMDB=sum.golang.org`, `GONOSUMDB=none`, and no local replacement.

- Exact selected version `v0.2.0`; `go mod verify` reported all modules verified.
- Manual `Open`/`Write`/`Sync`/`Close` succeeded and produced the exact
  25-byte expected file.
- Managed `OpenManaged`/`Write`/`Close` succeeded and produced the exact
  26-byte expected file. `MaintenanceDiagnostics()` after `Close` returned
  `Count=0`, `First=nil`, and `Last=nil`.
- The consumer smoke test passed, and the go-logx working tree remained clean.

This confirms the published API and distribution can be consumed. It does not
repeat GFS-E05 qualification or test scheduled-maintenance timing. These are
owner-executed Codespaces results; the earlier Codex container proxy timeout
is not presented as a successful run.

### Independent module and checksum verification

A separate fresh consumer module and module cache acquired the exact tag with
the same explicit proxy, workspace, and checksum settings. The public module
proxy returned HTTP 200 for version metadata, `go.mod`, and the ZIP. The
checksum database lookup and Merkle tile both returned HTTP 200. Its proxy
forwarding support endpoint returned HTTP 404; the Go toolchain then contacted
`sum.golang.org` successfully. Direct checksum-database access is expected and
is distinct from a direct VCS module-download fallback, which remained
unconfigured.

| Value | Owner-verified result |
| --- | --- |
| Module | `github.com/DaniDeer/go-filesink@v0.2.0` |
| Module `Sum` | `h1:fjPWtkbcLCmlCu7LzJ7GFhg+5wEaKP0y4uXcC+zKL4g=` |
| `GoModSum` | `h1:EITvK1BrtVGx/wkNiTiR02Dd4Ga7JKMlvtKFbXx+hlE=` |
| ZIP size | 160111 bytes |
| ZIP SHA-256 | `40a962339ea6a12eb870798ce633c8788a89d88036578879ad1a130aa3a82235` |

The module definition is `module github.com/DaniDeer/go-filesink` with
`go 1.26.2` and no production module requirements. Preserve checksum and TLS
verification for all later downloads.

### Go Reference

The owner verified HTTP 200 for the
[v0.2.0 Go Reference page](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0).
The returned HTML contained entries for `OpenManaged`, the
`MaintenanceDiagnostics` type, and `Sink.MaintenanceDiagnostics`, plus a
version-specific license link. The tagged source confirms MIT; the supplied
HTML evidence did not independently establish the rendered license name.

The v0.1.0 release, tag, and historical qualification remain unchanged; see
[its release record](https://github.com/DaniDeer/go-filesink/releases/tag/v0.1.0)
and the [historical v0.1.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0).

## v0.3.0 release record

The owner published v0.3.0 on 2026-12-15. It is the accepted standalone
release and is ready for go-logx integration; that integration remains a
separate project decision.

- Release: [v0.3.0](https://github.com/DaniDeer/go-filesink/releases/tag/v0.3.0)
- Published: `2026-12-15T11:16:53Z` (published release; not a draft or prerelease).
- Tag and main commit: `6e8d48f3608a62b76b2065c082b23ab7bf5e5a2b`.
- Tree: `8119aa8de564be5a9bace122880e88617272780d`.
- Main qualification workflow [49525175037](https://github.com/DaniDeer/go-filesink/actions/runs/49525175037): canonical quality, Go 1.26.2 compatibility, Linux ARM64, Windows AMD64, macOS ARM64, and GitHub Pages all passed.
- CodeQL workflow [49525174772](https://github.com/DaniDeer/go-filesink/actions/runs/49525174772) passed.
- Module identity is `github.com/DaniDeer/go-filesink`, minimum Go is 1.26.2, license is MIT, and production code has no third-party module dependencies.

### Release notes

**go-filesink v0.3.0** adds optional record-integrity delivery and bounded
segment-aware buffering while preserving direct `io.Writer` stream delivery
as the zero-value default.

#### Added

- `WriteModeRecord` treats each `Write` call as one format-neutral unit and
  attempts verified in-process rollback after a partial append. If ownership,
  size, or rollback cannot be proved, the sink fails closed with `ErrFailed`.
- `BufferPolicy` provides bounded sink-owned buffering, and `Flush` requests
  delivery without requesting synchronization. A positive `MaxDelay` enables
  an instance-local timed delivery worker. Capacity and time scheduling do
  not promise a delivery deadline.
- `DeliveryDiagnostics` provides a bounded snapshot of failed buffered
  delivery attempts. Its count is not a lost-record or lost-byte count.
- Existing explicit and managed maintenance APIs remain available on the
  same `Sink` lifecycle. Delivery and maintenance workers are separate and
  are stopped and joined by `Close`.

#### Compatibility and operation

- Module path remains `github.com/DaniDeer/go-filesink`; minimum Go version is
  1.26.2. Production dependencies remain standard-library-only.
- Keyed `Config` literals remain source-compatible. Adding exported fields can
  break external unkeyed composite literals; convert those to keyed literals.
- Memory acknowledgment is not file delivery. `Flush` is not `Sync`; `Sync`
  requests synchronization only after pending delivery succeeds. Automatic
  rotation may synchronize the outgoing segment.
- Record rollback is an in-process integrity mechanism, not transactional
  crash atomicity. There is no automatic startup record repair or universal
  power-loss durability guarantee. Buffered data still pending at `Close` is
  discarded only with an observable final-delivery error.
- Conservative filesystem ownership, hard-link publication, trusted parent
  directory, maintenance scheduling, storage capacity, and platform
  limitations remain as documented. No physical quota, bounded latency,
  fairness, universal performance improvement, or comprehensive leak-freedom
  claim is made.

#### Qualification

The release passed the canonical six-gate workflow, Go 1.26.2 compatibility,
native Linux ARM64, Windows AMD64, and macOS ARM64 checks on main workflow
[49525175037](https://github.com/DaniDeer/go-filesink/actions/runs/49525175037).
The race suite reported 90.3% statement coverage. The opt-in bounded-storage
test was skipped on that workflow because its explicit private-tmpfs
acknowledgement was not set. Earlier E07 byte-exhaustion tests passed in the
verified private Linux tmpfs for direct append, record rollback, buffered
suffix recovery, and gzip-stage cases; the bounded inode-exhaustion subtest
was skipped because a safely bounded inode mount was unavailable. Extended
native resource and long-duration measurements, and broad repeated 8 MiB compression/recovery performance
measurements, remain incomplete. Paired performance results are descriptive
and do not establish universal improvement. See the
[qualification](qualification.md) and [performance](performance.md) records.

#### Owner-executed distribution verification

The owner independently verified publication from the go-logx Codespace
(Go 1.26.12, Linux AMD64) using disposable consumer modules, fresh isolated
module caches, `GOWORK=off`, `GOTOOLCHAIN=local`,
`GOPROXY=https://proxy.golang.org`, `GONOPROXY=none`,
`GOSUMDB=sum.golang.org`, `GONOSUMDB=none`, and no local replacement or direct
VCS download fallback.

- Exact v0.3.0 acquisition and `go mod verify` passed. The public proxy served
  `.info`, `.mod`, and `.zip` with HTTP 200. Checksum database lookup and
  Merkle tile requests returned HTTP 200. The proxy checksum-forwarding
  endpoint returned HTTP 404; direct `sum.golang.org` verification then
  succeeded. This was checksum database traffic, not VCS fallback.
- Module `Sum`: `h1:4mVTG9X9PS0O3qb9fyVsdHEz0KoBJCRP0s0ZNhlCxtY=`.
  `GoModSum`: `h1:EITvK1BrtVGx/wkNiTiR02Dd4Ga7JKMlvtKFbXx+hlE=`.
- Module ZIP: 226287 bytes; SHA-256
  `e6daa94c8c02037d56e9f7b6fee41d982a99d9c01eff5b203ed565465b088434`.
- The owner extracted the smoke program below from the checksum-verified
  module's `docs/release.md` and ran it unchanged with
  `go run -mod=readonly .`. It passed and verified 100 total output bytes:
  `stream.log` 14, `record.log` 14, `buffered.log` 16, `slog.jsonl` 48, and
  `managed-v0.3.log` 8. This covered exact file contents, accepted writes,
  explicit Flush and Sync, slog JSONHandler, managed acquisition, and zero
  failure diagnostic snapshots after Close. It does not repeat internal
  fault-injection qualification or scheduled-maintenance timing tests.
- The owner checked the versioned [v0.3.0 Go Reference page](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.3.0): HTTP 200 and HTML entries for `WriteModeRecord`, `BufferPolicy`, `Flush`, `DeliveryDiagnostics`, `OpenManaged`, and `MaintenanceDiagnostics`, plus version and MIT text checks. This is owner-executed HTML availability and symbol/text evidence; it does not claim stronger rendered-page or license metadata inspection.

#### Reusable post-publication verification

For a future release, set `version` to the exact published tag and run these
checks only after publication. The v0.3.0 values above are completed evidence,
not pending steps. Run each version's program in its own fresh consumer
module and temporary directory. Keep each cleanup trap active through that
program's `go run .`; exiting its subshell removes only that procedure's
module directory and cache. Use the same TLS and
checksum settings, fresh external module directory and module cache, and
`GOWORK=off`, `GOTOOLCHAIN=local`. Do not add a `replace` directive or a
`,direct` fallback. Verify the exact selected version, `go mod verify`, module
proxy `.info`, `.mod`, and `.zip` responses, checksum-database lookup and tile,
`Sum`, `GoModSum`, ZIP size and SHA-256. Keep direct checksum database traffic
distinct from direct VCS module retrieval.

In the consumer module, use the exact published version and assert selection:

```sh
version=v0.3.0
go get "github.com/DaniDeer/go-filesink@$version"
test "$(go list -m -f '{{.Version}}' github.com/DaniDeer/go-filesink)" = "$version"
go mod verify
```

In that consumer, compile and run a small public-API acceptance program that:

1. Uses default direct stream mode and `WriteModeRecord`, checking accepted
   byte counts and exact file bytes for each.
2. Uses `BufferPolicy{MaxBytes: 8192}` with record mode, checks that `Write`
   acknowledges the full copied unit, calls `Flush`, then `Sync`, and verifies
   exact bytes after `Close`.
3. Writes a structured record through `slog.NewJSONHandler` with the generated
   time attribute removed, then compares the exact JSON line.
4. Acquires another sink with `OpenManaged` and a positive interval, writes and
   closes it, then reads `DeliveryDiagnostics` and
   `MaintenanceDiagnostics` after `Close`. Require zero counts and nil
   retained errors for this no-failure smoke path; verify the exact file
   contents. Do not claim that this waits for a scheduled maintenance pass.

Also verify that the downloaded `go.mod` reports the module identity and Go
1.26.2 minimum with no production requirements; check the version-specific
Go Reference page for `WriteModeRecord`, `BufferPolicy`, `Flush`,
`DeliveryDiagnostics`, `OpenManaged`, `MaintenanceDiagnostics`, and the MIT
license. Indexing may lag publication; record pending status rather than
recreating a tag. Do not repeat the internal fault-injection campaign in this
consumer smoke program.

This program is the public-API portion of that procedure; run it from the
disposable consumer module after acquiring the exact tag with `go get`:

```go
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"log/slog"

	filesink "github.com/DaniDeer/go-filesink"
)

func writeAndClose(sink *filesink.Sink, want []byte, flush, syncFile bool) error {
	n, err := sink.Write(want)
	if err == nil && n != len(want) {
		err = fmt.Errorf("Write accepted %d of %d bytes", n, len(want))
	}
	if err == nil && flush {
		err = sink.Flush()
	}
	if err == nil && syncFile {
		err = sink.Sync()
	}
	return errors.Join(err, sink.Close())
}

func checkFile(path string, want []byte) error {
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%s: got %q, want %q", path, got, want)
	}
	return nil
}

func run() error {
	for name, mode := range map[string]filesink.WriteMode{
		"stream": filesink.WriteModeStream,
		"record": filesink.WriteModeRecord,
	} {
		path := name + ".log"
		want := []byte(name + " direct\n")
		sink, err := filesink.Open(filesink.Config{Filename: path, WriteMode: mode})
		if err != nil {
			return err
		}
		if err := writeAndClose(sink, want, false, false); err != nil {
			return err
		}
		if err := checkFile(path, want); err != nil {
			return err
		}
	}

	bufferedWant := []byte("buffered record\n")
	buffered, err := filesink.Open(filesink.Config{
		Filename: "buffered.log", WriteMode: filesink.WriteModeRecord,
		Buffer: filesink.BufferPolicy{MaxBytes: 8192},
	})
	if err != nil {
		return err
	}
	if err := writeAndClose(buffered, bufferedWant, true, true); err != nil {
		return err
	}
	if d := buffered.DeliveryDiagnostics(); d.Count != 0 || d.First != nil || d.Last != nil {
		return fmt.Errorf("unexpected delivery diagnostics: %+v", d)
	}
	if err := checkFile("buffered.log", bufferedWant); err != nil {
		return err
	}

	jsonWant := []byte("{\"level\":\"INFO\",\"msg\":\"slog smoke\",\"request\":7}\n")
	jsonSink, err := filesink.Open(filesink.Config{
		Filename: "slog.jsonl", WriteMode: filesink.WriteModeRecord,
	})
	if err != nil {
		return err
	}
	handler := slog.NewJSONHandler(jsonSink, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return attr
		},
	})
	record := slog.NewRecord(time.Unix(1, 0), slog.LevelInfo, "slog smoke", 0)
	record.AddAttrs(slog.Int("request", 7))
	if err := handler.Handle(context.Background(), record); err != nil {
		return errors.Join(err, jsonSink.Close())
	}
	if err := jsonSink.Close(); err != nil {
		return err
	}
	if err := checkFile("slog.jsonl", jsonWant); err != nil {
		return err
	}

	managedWant := []byte("managed\n")
	managed, err := filesink.OpenManaged(filesink.Config{Filename: "managed-v0.3.log"}, time.Hour)
	if err != nil {
		return err
	}
	if err := writeAndClose(managed, managedWant, false, false); err != nil {
		return err
	}
	if d := managed.DeliveryDiagnostics(); d.Count != 0 || d.First != nil || d.Last != nil {
		return fmt.Errorf("unexpected delivery diagnostics after Close: %+v", d)
	}
	if d := managed.MaintenanceDiagnostics(); d.Count != 0 || d.First != nil || d.Last != nil {
		return fmt.Errorf("unexpected maintenance diagnostics after Close: %+v", d)
	}
	return checkFile("managed-v0.3.log", managedWant)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

## Reusable post-publication verification

Use this procedure only after a release tag is published. Set `version` to the
exact published tag; the examples use `v0.2.0`. For a later release, update
that value and the version-specific Go Reference URL. Do not run these checks
before publication.

Run the consumer setup and smoke steps in one dedicated Bash subshell. Keep it
open through `go run .`, then exit so its trap removes only that procedure's
directory and module cache. Run the independent checksum step in a separate
subshell and exit it after completion.

1. In the consumer subshell, initialize a new module outside the repository,
   acquire the published version, and verify exact selection. Keep the subshell
   open for step 2 so cleanup runs after the smoke program finishes.

   ```sh
   set -eu
   version=v0.3.0
   work="$(mktemp -d "${TMPDIR:-/tmp}/go-filesink-module-smoke.XXXXXX")"
   work="$(cd -P "$work" && pwd -P)"
   module_cache="$work/.module-cache"
   export GOMODCACHE="$module_cache"
   export GOWORK=off
   export GOTOOLCHAIN=local
   mkdir -p "$GOMODCACHE"
   cleanup() {
     result=$?
     cleanup_status=0
     GOWORK=off GOTOOLCHAIN=local go clean -modcache || cleanup_status=$?
     rm -rf "$work" || cleanup_status=$?
     if test "$cleanup_status" -ne 0; then exit "$cleanup_status"; fi
     exit "$result"
   }
   trap cleanup EXIT
   cd -P "$work"
   go mod init example.com/go-filesink-smoke
   export GOPROXY=https://proxy.golang.org
   export GONOPROXY=none
   export GOSUMDB=sum.golang.org
   export GONOSUMDB=none
   go env GOWORK GOPROXY GONOPROXY GOSUMDB GONOSUMDB GOTOOLCHAIN
   go get "github.com/DaniDeer/go-filesink@$version"
   test "$(go list -m -f '{{.Version}}' github.com/DaniDeer/go-filesink)" = "$version"
   ! grep -Eq '^[[:space:]]*replace[[:space:]]' go.mod
   test ! -f go.work
   ```

2. Save the consumer smoke program shown below as `main.go` in that module
   and run `go run .` before exiting the subshell. It checks manual and managed
   acquisition, accepted byte counts, explicit `Sync`, `Close`, diagnostics
   after `Close`, and exact contents. It does not wait for scheduled
   maintenance. On write or sync failure it joins the operation and cleanup
   errors.

   ```go
   package main

   import (
       "bytes"
       "errors"
       "fmt"
       "os"
       "path/filepath"
       "time"

       filesink "github.com/DaniDeer/go-filesink"
   )

   func writeRecord(sink *filesink.Sink, want []byte) error {
       n, err := sink.Write(want)
       if err != nil {
           return fmt.Errorf("Write: %w", err)
       }
       if n != len(want) {
           return fmt.Errorf("Write accepted %d of %d bytes", n, len(want))
       }
       return nil
   }

   func verify(path string, want []byte) error {
       got, err := os.ReadFile(path)
       if err != nil {
           return err
       }
       if !bytes.Equal(got, want) {
           return fmt.Errorf("file contents %q do not match %q", got, want)
       }
       return nil
   }

   func run() error {
       manualPath := filepath.Join(".", "manual.log")
       manualWant := []byte("manual go-filesink smoke\n")
       manual, err := filesink.Open(filesink.Config{Filename: manualPath})
       if err != nil {
           return fmt.Errorf("manual Open: %w", err)
       }
       if err := writeRecord(manual, manualWant); err != nil {
           return errors.Join(err, manual.Close())
       }
       if err := manual.Sync(); err != nil {
           return errors.Join(fmt.Errorf("manual Sync: %w", err), manual.Close())
       }
       if err := manual.Close(); err != nil {
           return fmt.Errorf("manual Close: %w", err)
       }
       if err := verify(manualPath, manualWant); err != nil {
           return fmt.Errorf("manual contents: %w", err)
       }

       managedPath := filepath.Join(".", "managed.log")
       managedWant := []byte("managed go-filesink smoke\n")
       managed, err := filesink.OpenManaged(filesink.Config{Filename: managedPath}, time.Hour)
       if err != nil {
           return fmt.Errorf("managed Open: %w", err)
       }
       if err := writeRecord(managed, managedWant); err != nil {
           return errors.Join(err, managed.Close())
       }
       if err := managed.Close(); err != nil {
           return fmt.Errorf("managed Close: %w", err)
       }
       diagnostics := managed.MaintenanceDiagnostics()
       if diagnostics.Count != 0 || diagnostics.First != nil || diagnostics.Last != nil {
           return fmt.Errorf("unexpected managed diagnostics after Close: %+v", diagnostics)
       }
       if err := verify(managedPath, managedWant); err != nil {
           return fmt.Errorf("managed contents: %w", err)
       }
       return nil
   }

   func main() {
       if err := run(); err != nil {
           fmt.Fprintln(os.Stderr, err)
           os.Exit(1)
       }
   }
   ```

3. In a separate subshell, verify proxy and checksum database access using a
   new module without prior `go.sum` entries and a new module cache. The
   `GOPROXY` contains no `,direct` fallback. Direct HTTPS requests to
   `sum.golang.org` are expected checksum-database traffic, not VCS fallback.

   ```sh
   (
   set -eu
   version=v0.3.0
   verify="$(mktemp -d "${TMPDIR:-/tmp}/go-filesink-module-checksum.XXXXXX")"
   verify="$(cd -P "$verify" && pwd -P)"
   export GOMODCACHE="$verify/.module-cache"
   export GOWORK=off
   export GOTOOLCHAIN=local
   mkdir -p "$GOMODCACHE"
   cleanup() {
     result=$?
     cleanup_status=0
     GOWORK=off GOTOOLCHAIN=local go clean -modcache || cleanup_status=$?
     rm -rf "$verify" || cleanup_status=$?
     if test "$cleanup_status" -ne 0; then exit "$cleanup_status"; fi
     exit "$result"
   }
   trap cleanup EXIT
   cd -P "$verify"
   go mod init example.com/go-filesink-checksum
   export GOPROXY=https://proxy.golang.org
   export GONOPROXY=none
   export GOSUMDB=sum.golang.org
   export GONOSUMDB=none
   test ! -f go.sum
   go env GOWORK GOPROXY GONOPROXY GOSUMDB GONOSUMDB GOTOOLCHAIN
   go mod download -x -json "github.com/DaniDeer/go-filesink@$version" \
     > download.json 2> download.trace
   grep -F 'proxy.golang.org/' download.trace
   grep -F "/@v/$version." download.trace
   grep -F 'sum.golang.org/lookup/' download.trace
   grep -F 'sum.golang.org/tile/' download.trace
   grep -F '"Path": "github.com/DaniDeer/go-filesink"' download.json
   grep -F "\"Version\": \"$version\"" download.json
   grep -E '"(Zip|GoMod|Sum|GoModSum)"' download.json
   escaped_module='github.com/!dani!deer/go-filesink'
   zip_path="$GOMODCACHE/cache/download/$escaped_module/@v/$version.zip"
   mod_path="$GOMODCACHE/cache/download/$escaped_module/@v/$version.mod"
   test -s "$zip_path"
   test -s "$mod_path"
   printf 'Module ZIP bytes: '; wc -c < "$zip_path"
   sha256sum "$zip_path"
   )
   ```

   Record proxy metadata, `.mod`, and ZIP requests; the checksum database
   lookup and tile; `Sum`; `GoModSum`; ZIP size and SHA-256; and the explicit
   environment settings. Go proxy traces may URL-encode exclamation marks as
   `%21`; the checks match the proxy host and version endpoint without
   requiring a literal encoding. The single-quoted `escaped_module` is
   expanded through a variable for filesystem checks, avoiding interactive
   Bash history expansion. Preserve TLS and checksum verification. Do not use
   direct VCS module-download fallback or local replacements.

4. Verify the version-specific Go Reference page at
   `https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.3.0` (replace with
   the exact version for a later release). Confirm module identity, version,
   public API, and the displayed license name; a version-specific license link
   alone does not establish the rendered license name. If indexing is
   unavailable, record that rather than creating another tag.

5. Remove only the disposable directories and caches created by these checks.
   Preserve unrelated files.
