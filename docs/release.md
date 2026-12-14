# v0.1.0 release record

go-filesink v0.1.0 is published as a standalone Go module. Its publication
does not depend on the separate go-logx integration design or GFS-11. The
[published GitHub Release](https://github.com/DaniDeer/go-filesink/releases/tag/v0.1.0)
and its release notes are unchanged.

## Release identity and qualification

- Tag: `v0.1.0`
- Commit: `2952a873c7ac999bd4e395ba689e0928c551303b`
- Tree: `5794587d9096b43695637c0796fc34811b6cf0e7`
- [Final qualification workflow 49272076851](https://github.com/DaniDeer/go-filesink/actions/runs/49272076851): all five quality checks and GitHub Pages deployment passed.

## Post-publication verification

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

## Historical preparation

The original pre-publication checklist and release-time preparation are
preserved in the [v0.1.0 source](https://github.com/DaniDeer/go-filesink/blob/v0.1.0/docs/release.md)
and Git history. They are historical evidence, not outstanding publication
steps. This page records the completed release and post-publication checks.

## v0.2.0 candidate preparation

The v0.2.0 candidate is based on merged main at commit
`39821522f358bb6b7cb389ff110070f13ba525f4`, tree
`9c29475bf0b2809befbfd97d15b06559af25d2f3`. It includes the accepted GFS-E05.2
implementation from PR #31. Merged-main workflow
[49316927289](https://github.com/DaniDeer/go-filesink/actions/runs/49316927289)
passed the canonical quality gate, Go 1.26.2 compatibility, all three native
platform jobs, and GitHub Pages deployment.

This documentation PR prepares the candidate only. At this point, v0.1.0 is
the preceding published release; the owner must separately approve v0.2.0
publication. The release
candidate introduces no further production API, dependency, toolchain, or CI
changes. The approved GFS-E06 disposition is to retain the current idiomatic
Go error architecture; it adds no error API. Future operation classification,
statistics, and observer designs remain deferred until a consumer need is
established. The unresolved GFS-E04 consumer decisions do not block this
standalone release.

### Release notes draft

> Draft only. Do not publish these notes until the owner approves release
> publication and the v0.2.0 tag exists.

#### go-filesink v0.2.0

This release adds optional managed maintenance while preserving manual sink
ownership and explicit maintenance. It requires Go 1.26.2 or newer and keeps
production dependencies in the Go standard library.

- Add `OpenManaged(config, interval)` returning the existing `*Sink`. The
  interval must be positive. One instance-local worker performs synchronous,
  fixed-delay maintenance; the next delay begins after the previous pass
  completes.
- Add `MaintenanceDiagnostics()`, a race-safe snapshot of admitted maintenance
  failures with a saturating count and the first and latest errors. History
  remains available after successful maintenance and `Close`.
- The managed worker stops scheduling further passes after one of its own
  scheduled maintenance executions returns an error matching `ErrFailed`. An
  `ErrFailed` returned by an explicit `Maintain` call does not directly stop
  the worker. Nonterminal scheduled failures are retried after the next fixed
  delay.
- Keep `Open` manual and worker-free. Explicit `Maintain` remains available in
  both modes. `Close` stops and joins the managed worker, drains admitted work,
  closes the active handle once, and returns its cached cleanup result. It does
  not run maintenance or implicitly sync.
- Preserve the existing error inspection contract: `ErrFailed`,
  `ErrRetentionUnsatisfied`, standard-library errors, native causes, and
  `errors.Join` remain inspectable through `errors.Is` and `errors.As`.

Maintenance is caller-scheduled with `Open`; `OpenManaged` opts into one
instance-local schedule. There is no initial, final, or rotation-triggered
pass. Retention limits are logical limits evaluated at a final assessment
point, not a physical disk quota. Filesystem scans and retention can contend
with writers; no fairness, bounded latency, or bounded shutdown time is
promised. The trusted-directory, single-owner, hard-link, and target-filesystem
requirements still apply. `Sync` and process-interruption recovery do not
promise power-loss durability.

Install after publication with:

```sh
go get github.com/DaniDeer/go-filesink@v0.2.0
```

### Publication checklist

Before a separate owner release approval, merge the release-preparation PR and
verify the resulting main commit and its hosted canonical, Go 1.26.2, native,
security, documentation, and Pages results. Confirm a clean tree, the
`github.com/DaniDeer/go-filesink` module identity, Go 1.26.2 minimum, MIT
license, standard-library-only production dependencies, runnable examples,
and the qualification record. Prepare a GitHub Release with the approved
notes. Do not create a tag or publish until that explicit approval is given.

### Post-publication verification procedure

After the owner publishes v0.2.0:

Run steps 1–2 in one dedicated subshell, keeping its cleanup trap active
through the consumer build and execution. Exit that subshell after `go run .`
so it cleans its own temporary directory and module cache. Run step 3 in a
separate subshell and exit it after the checksum check; its cleanup is limited
to that procedure's temporary directory and module cache.

1. In a disposable, physically resolved working directory outside this
   repository, initialize a consumer module and explicitly prevent inherited
   workspace, proxy, and checksum settings from changing the verification:

   ```sh
   set -eu
   work="$(mktemp -d "${TMPDIR:-/tmp}/go-filesink-v020-smoke.XXXXXX")"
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
     if test "$cleanup_status" -ne 0; then
       exit "$cleanup_status"
     fi
     exit "$result"
   }
   trap cleanup EXIT
   cd -P "$work"
   go mod init example.com/go-filesink-v020-smoke
   export GOPROXY=https://proxy.golang.org
   export GONOPROXY=none
   export GOSUMDB=sum.golang.org
   export GONOSUMDB=none
   go env GOWORK GOPROXY GONOPROXY GOSUMDB GONOSUMDB GOTOOLCHAIN
   go get github.com/DaniDeer/go-filesink@v0.2.0
   test "$(go list -m -f '{{.Version}}' github.com/DaniDeer/go-filesink)" = v0.2.0
   ! grep -Eq '^[[:space:]]*replace[[:space:]]' go.mod
   ```

2. Save this consumer smoke program as `main.go` in that module and run
   `go run .`. It checks manual and managed acquisition, exact accepted write
   counts, explicit `Sync`, `Close`, post-close managed diagnostics, and exact
   file bytes. On every write or sync failure it joins the operation and
   cleanup errors. The managed interval is explicit and positive; the test
   does not wait for a scheduled pass.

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

3. Perform independent checksum verification in a second disposable directory
   with a new module (and therefore no pre-existing go-filesink `go.sum`
   entries) and a fresh module cache. Apply the same explicit environment
   settings so inherited `GONOPROXY`, `GONOSUMDB`, or `GOPRIVATE` cannot bypass
   the proxy or checksum database:

   ```sh
   set -eu
   verify="$(mktemp -d "${TMPDIR:-/tmp}/go-filesink-v020-checksum.XXXXXX")"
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
     if test "$cleanup_status" -ne 0; then
       exit "$cleanup_status"
     fi
     exit "$result"
   }
   trap cleanup EXIT
   cd -P "$verify"
   go mod init example.com/go-filesink-v020-checksum
   export GOPROXY=https://proxy.golang.org
   export GONOPROXY=none
   export GOSUMDB=sum.golang.org
   export GONOSUMDB=none
   test ! -f go.sum
   go env GOWORK GOPROXY GONOPROXY GOSUMDB GONOSUMDB GOTOOLCHAIN
   go mod download -x -json github.com/DaniDeer/go-filesink@v0.2.0 \
     > download.json 2> download.trace
   grep -F 'proxy.golang.org/github.com/!dani!deer/go-filesink/@v/v0.2.0.' download.trace
   grep -F 'sum.golang.org/lookup/' download.trace
   grep -E '"(Zip|GoMod|Sum|GoModSum)"' download.json
   test -s "$GOMODCACHE/cache/download/github.com/!dani!deer/go-filesink/@v/v0.2.0.zip"
   test -s "$GOMODCACHE/cache/download/github.com/!dani!deer/go-filesink/@v/v0.2.0.mod"
   ```

   The separate module has no prior checksum entries, the fresh download trace
   must show the checksum database lookup, and the JSON and nonempty cache
   files establish the downloaded module ZIP and `go.mod`. Record `Sum` and
   `GoModSum`, the printed proxy and checksum-database trace lines, and the
   explicit `go env` settings in the release record. Preserve TLS and checksum
   verification; do not use direct-fetch fallback or local replacements.
4. Verify the indexed package at
   [pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0).
   Confirm the version, module identity, public API, and MIT license. If
   indexing is pending, report that rather than creating another tag.
5. Remove only the disposable consumer directory and cache created for this
   check. Preserve all unrelated files.

### Post-publication documentation reconciliation

After publication and successful public consumer acceptance, make a separate
documentation-only update on current `main`; never amend or move the release
tag. Reconcile the current README installation/version guidance, usage
instructions and API links, release record, qualification evidence, and
roadmap. Remove candidate-only warnings from current documentation and make
v0.2.0 the presented published release while retaining v0.1.0 as historical
qualification evidence. Record the actual v0.2.0 tag, commit and tree, hosted
qualification workflow, public consumer result, module `Sum` and `GoModSum`,
independent checksum-lookup evidence, and pkg.go.dev indexing status. Validate
and deploy that documentation update
through the existing documentation workflow. This is a separate post-publication
workflow step, not part of candidate preparation.

For supported operating conditions and limitations, see
[storage and recovery](storage-recovery.md),
[operations](operations.md), and the
[qualification record](qualification.md).
