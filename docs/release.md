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

This documentation PR prepares the candidate only. v0.1.0 remains the latest
published tag until the owner separately approves publication. The release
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
- Stop scheduled retries after an admitted maintenance pass reports terminal
  `ErrFailed`; nonterminal maintenance errors are retried at the next fixed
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

1. In a disposable directory outside this repository, initialize a consumer
   module and disable workspace mode:

   ```sh
   mkdir go-filesink-v020-smoke
   cd go-filesink-v020-smoke
   go mod init example.com/go-filesink-v020-smoke
   export GOWORK=off
   export GOPROXY=https://proxy.golang.org
   export GOSUMDB=sum.golang.org
   export GOTOOLCHAIN=local
   go get github.com/DaniDeer/go-filesink@v0.2.0
   test "$(go list -m -f '{{.Version}}' github.com/DaniDeer/go-filesink)" = v0.2.0
   ```

2. Compile and run the disposable consumer's file-content smoke test. Verify
   successful acquisition, an accepted write count, `Close`, and exact bytes
   on disk. For example, save this as `main.go` and run `go run .`; do not use
   a local module replacement:

   ```go
   package main

   import (
       "bytes"
       "fmt"
       "os"
       "time"

       filesink "github.com/DaniDeer/go-filesink"
   )

   func main() {
       path := "smoke.log"
       sink, err := filesink.OpenManaged(filesink.Config{Filename: path}, time.Hour)
       if err != nil {
           panic(err)
       }

       want := []byte("go-filesink v0.2.0 smoke test\n")
       n, err := sink.Write(want)
       if err != nil || n != len(want) {
           _ = sink.Close()
           panic(fmt.Errorf("write accepted %d of %d bytes: %v", n, len(want), err))
       }
       if err := sink.Close(); err != nil {
           panic(err)
       }

       got, err := os.ReadFile(path)
       if err != nil {
           panic(err)
       }
       if !bytes.Equal(got, want) {
           panic(fmt.Errorf("file contents %q do not match %q", got, want))
       }
   }
   ```

3. Use a separate fresh module cache and force the public proxy, with checksum
   verification still enabled:

   ```sh
   mkdir .fresh-modcache
   GOMODCACHE="$PWD/.fresh-modcache" GOPROXY=https://proxy.golang.org \
     GOSUMDB=sum.golang.org go mod download -json \
     github.com/DaniDeer/go-filesink@v0.2.0 > download.json
   cat download.json
   ```

   Confirm the JSON reports the `Zip`, `Sum`, and `GoModSum` values, and that
   the complete archive and module file exist under `.fresh-modcache/cache`.
   Record both checksums; do not disable checksum-database or TLS validation.
4. Verify the indexed package at
   [pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0).
   Confirm the version, module identity, public API, and MIT license. If
   indexing is pending, report that rather than creating another tag.
5. Remove only the disposable consumer directory and cache created for this
   check. Preserve all unrelated files.

For supported operating conditions and limitations, see
[storage and recovery](storage-recovery.md),
[operations](operations.md), and the
[qualification record](qualification.md).
