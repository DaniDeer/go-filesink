# v0.1.0 release preparation

**Status: not published. Release publication requires separate explicit owner
approval.** This is a standalone Go module release; unresolved go-logx
integration decisions remain a separate readiness item, not an implicit
standalone API dependency.

## Checklist

- [x] MIT license is present with the approved copyright notice.
- [x] Module identity is `github.com/DaniDeer/go-filesink`; package is
  `filesink`.
- [x] `go.mod` declares Go 1.26.2; hosted compatibility validation passed.
- [x] Production dependency policy is standard-library-only.
- [x] Standalone Alternative C was accepted within the
  [qualification scope](qualification.md).
- [x] Hosted native correctness jobs cover Linux ARM64, Windows AMD64, and
  macOS ARM64; canonical Linux AMD64 validation passed.
- [x] Operating assumptions, error behavior, durability limits and C6
  performance limitations are documented.
- [x] Final documentation consolidation and strict Zensical build pass on the
  release candidate.
- [ ] GitHub Pages settings and deployment are verified, if the owner chooses
  to make the site a release prerequisite.
- [x] Re-run the canonical security gate against the current vulnerability
  database and classify any reachable, imported-package, module-only or feed
  errors in the candidate record.
- [ ] Prepare final release notes and verify the exact main commit and all
  five hosted checks.
- [ ] Obtain separate owner approval before creating a tag or publishing.

The last merged-main check set passed in workflow
[49107160614](https://github.com/DaniDeer/go-filesink/actions/runs/49107160614).
On this consolidation candidate, `verify-security.sh` completed native Linux
AMD64 and Windows AMD64 analyses against the pinned database updated
2026-12-11. Both reported **No vulnerabilities found**. The earlier C6
database-fetch timeout and `encoding/json` module advisory are historical
results, not findings from this candidate scan.

## Owner-managed GitHub settings

No repository settings are changed by this branch. Before public release, the
owner can review this short checklist:

- To enable Pages from a phone, open the repository in a mobile browser (use
  **Desktop site** if the settings navigation is hidden). In **Settings →
  Pages → Build and deployment**, set **Source** to **GitHub Actions**. No
  repository variable is required. After this PR is merged, a push to `main`
  builds and deploys the site only after documentation validation and all
  native jobs pass. A manual run can be started from **Actions → CI → Run
  workflow** by selecting `main`; only runs targeting `main` can deploy.
  Feature branches do not deploy.
- Protect `main` and require `Canonical Quality Gate`,
  `Go 1.26.2 Compatibility (Linux AMD64)`, and the Linux ARM64, Windows AMD64,
  and macOS ARM64 native jobs. Keep unattended merging disabled.
- Review Dependabot alerts and private vulnerability reporting settings.
- Add the GitHub project homepage and useful topics. Disable unused wiki or
  project features only if the owner wants them off.

The repository audit observed no configured homepage or topics, no rulesets,
and `allow_auto_merge=false`. Classic branch-protection and Pages settings
were inaccessible to the available connection; Dependabot-alert and private
vulnerability-reporting status was not verified. These remain owner checks.

## Proposed release notes

### Draft release notes: v0.1.0

`go-filesink` is a standard-library-only Go library for explicitly owned,
rotating file output. It provides append byte accounting, manual and
threshold-based rotation, explicit file synchronization, streaming gzip,
retention, restart recovery for tested process-interruption states, and
`io.Writer` compatibility including `slog.NewJSONHandler`.

Maintenance is synchronous and caller-scheduled. `Close` releases resources
but does not call `Sync` or `Maintain`. Retention is assessed after
maintenance and is not a hard storage quota. Rotation and gzip publication
require local filesystem identity and no-replace hard-link support. Sync and
process-interruption recovery do not promise power-loss durability. See the
documentation for supported conditions and performance limitations.

## Post-publication verification

Do not run these checks until the owner has approved publication and the
`v0.1.0` tag exists. Verify installation from a disposable consumer module,
not from the go-filesink repository, so the repository is not treated as the
main module being requested:

```sh
set -eu
consumer="$(mktemp -d)"
proxy_cache="$(mktemp -d)"
trap 'rm -rf "$consumer" "$proxy_cache"' EXIT
cd -P "$consumer"
export GOWORK=off

go mod init example.com/go-filesink-release-check
go get github.com/DaniDeer/go-filesink@v0.1.0
test "$(go list -m -f '{{.Version}}' github.com/DaniDeer/go-filesink)" = v0.1.0

cat >main.go <<'GO'
package main

import (
	"errors"
	"fmt"
	"os"

	filesink "github.com/DaniDeer/go-filesink"
)

func run() (err error) {
	sink, err := filesink.Open(filesink.Config{Filename: "smoke.log"})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sink.Close()) }()
	_, err = sink.Write([]byte("v0.1.0 consumer smoke test\n"))
	return err
}

func main() {
	if err := run(); err != nil {
		panic(err)
	}
	data, err := os.ReadFile("smoke.log")
	if err != nil {
		panic(err)
	}
	if string(data) != "v0.1.0 consumer smoke test\n" {
		panic("unexpected file contents")
	}
	fmt.Println("consumer module compiled and ran")
}
GO

go run .

# Check that the module proxy serves the full archive, not only metadata.
GOMODCACHE="$proxy_cache" GOPROXY=https://proxy.golang.org GONOPROXY=none \
  go mod download -json github.com/DaniDeer/go-filesink@v0.1.0
```

Also inspect the exact tag and GitHub Release URL, and confirm that the
[pkg.go.dev v0.1.0 page](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
shows the indexed package. The trap removes the disposable consumer module on
exit. Do not claim module availability or Go Reference indexing before
publication.
