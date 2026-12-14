# v0.1.0 release readiness

**Publication is pending separate explicit owner approval.** This is a
standalone Go module release. The unresolved go-logx integration design is
separate and does not block the standalone release.

## Readiness checklist

- [x] MIT license, module path, package name, and Go 1.26.2 minimum verified.
- [x] Production module has no third-party Go dependencies.
- [x] Standalone Alternative C qualification, platform assumptions, recovery
  limits, and performance findings are documented.
- [x] Main revision reviewed on 2026-12-14:
  `69c7370a95e9061ce5764cb19b7eb7f70c1dbd6d`
  (tree `f330663626acd9d475f7644eedb8e043ac196663`) passed the five required
  hosted checks and GitHub Pages deployment in workflow
  [49253536028](https://github.com/DaniDeer/go-filesink/actions/runs/49253536028).
- [x] Zensical documentation is published at
  [danideer.github.io/go-filesink](https://danideer.github.io/go-filesink/).
- [x] The canonical security gate passed on that baseline.
- [x] No open pull requests were present when this review began. This release
  readiness update is prepared separately in a documentation-only PR.
- [x] Release notes and post-publication verification steps are prepared below.
- [ ] Merge the release-readiness documentation PR and verify its merged-main
  checks and Pages deployment.
- [ ] Obtain explicit owner approval before creating tag `v0.1.0` or publishing
  a GitHub Release.
- [ ] After publication, run the disposable-consumer, module proxy, and
  pkg.go.dev checks below.

## Evidence and attribution

The main revision, tree, merged PRs, public repository metadata, lack of open
pull requests at review start, and workflow results above were independently
checked through Git and GitHub. Workflow 49253536028 completed the canonical
quality gate, Go 1.26.2 compatibility, native Linux ARM64, Windows AMD64, and
macOS ARM64 checks, then deployed Pages successfully. This supersedes the
earlier report that its macOS job was cancelled.

GitHub independently reports `main` as the default branch, the public
description, homepage, and repository topics are configured, and the
`Protect main` ruleset is active. Alert enumeration through the current GitHub
connection returned 403.

## Repository setup evidence

The owner confirms that the active `Protect main` ruleset has an empty bypass
list, requires pull requests and all five status checks, requires up-to-date
branches, and blocks force pushes and branch deletion. The owner also confirms
private vulnerability reporting, dependency graph, Dependabot alerts and
security updates, malware alerts, CodeQL Default Setup, Secret Protection, and
Push protection are enabled; alert auto-dismissal, unattended merging, Copilot
Autofix, agentic Autofix, and extra AI security scans are disabled. The owner
reports zero open vulnerability and secret alerts. These account settings and
alert counts were not independently enumerable through the current GitHub
connection (the alert APIs returned 403); they are owner-confirmed, not
independently inspected evidence.

The owner confirms Dependabot and CodeQL were configured as approved; both
update/security workflows ran successfully on the reviewed main revision.

## GitHub Release notes

### go-filesink v0.1.0

`go-filesink` is an explicitly managed rotating file sink for Go applications.
It uses only the Go standard library in its production module and implements
`io.Writer`, including use with `slog.NewJSONHandler`.

Install after this release is published:

```sh
go get github.com/DaniDeer/go-filesink@v0.1.0
```

This first standalone release provides:

- Append acquisition that preserves existing file content and reports accepted
  byte counts without replaying partial writes.
- Manual and size-threshold rotation while preserving individual write
  boundaries across file segments, including writes larger than the threshold.
- Explicit active-file synchronization through `Sync`.
- Caller-scheduled, synchronous maintenance for streaming gzip compression,
  tested process-interruption recovery states, and archive retention.
- Concurrent writes, synchronization, and rotation during long compression
  or recovery-comparison streams, with conservative identity validation and
  no-replace archive publication.

`Open` acquires the active regular file and requires an existing parent
directory. A single owner must control the active path, including aliases, in a
trusted local directory on a supported local filesystem. Network shares and
UNC paths are outside the qualified conditions. Supported native test targets
are Linux AMD64, Linux ARM64, Windows AMD64, and macOS ARM64; archive publication
also requires stable file identities and same-filesystem no-replace hard-link
support.

The caller schedules `Maintain` and handles its errors; the library starts no
background workers. `Write` reports bytes accepted by the file API, `Sync`
requests synchronization of the active file, and `Close` releases resources
and returns its cached cleanup result. `Close` does not implicitly call
`Sync` or `Maintain`. A `slog.Logger` convenience method may discard handler
errors; use an error-observing boundary when delivery errors must be reported.

Retention limits are assessed after maintenance and are not a physical disk
quota. Callers must allow space for raw archives, temporary gzip stages, and
metadata. Hostile concurrent directory manipulation and cross-process
coordination are outside the supported contract. Process-interruption recovery
and file synchronization do not guarantee power-loss durability. Inventory
scans and namespace transitions can contend with active operations; the
project makes no latency, fairness, or shutdown-time guarantee.

See the [usage guide](https://danideer.github.io/go-filesink/usage/),
[operations guide](https://danideer.github.io/go-filesink/operations/),
[architecture](https://danideer.github.io/go-filesink/architecture/),
[storage and recovery](https://danideer.github.io/go-filesink/storage-recovery/),
[qualification record](https://danideer.github.io/go-filesink/qualification/),
and [Go API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink).

## Post-publication verification

Run these checks only after the owner has approved publication and tag `v0.1.0`
exists. Use an independent temporary consumer module, not the go-filesink
repository root:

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

# Verify the public module proxy serves the tagged source archive.
GOMODCACHE="$proxy_cache" GOPROXY=https://proxy.golang.org GONOPROXY=none \
  go mod download -json github.com/DaniDeer/go-filesink@v0.1.0
```

Then verify the exact tag and GitHub Release URL and confirm that the
[pkg.go.dev v0.1.0 page](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
shows the indexed package. Do not claim module-proxy availability or Go
Reference indexing before publication.
