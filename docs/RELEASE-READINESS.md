# GFS-10 standalone release acceptance

## Release summary

Proposed version **v0.1.0**. This would be the first tagged standalone Go
module release with the agreed file-sink API. Major version zero allows
compatibility lessons from early consumers before committing to a v1 API.
The module is `github.com/DaniDeer/go-filesink`, the package is `filesink`,
and its minimum Go version is 1.26.2. The canonical toolchain is Go 1.26.12.

The sink provides eager regular-file acquisition, exact append accounting,
serialized operations, explicit file synchronization, no-replace rotation,
and explicit maintenance for gzip and retention. Its recovery tests cover
recorded process-interruption boundaries while the OS remains running. The
[consumer guide](../README.md) explains when to sync, maintain and close.

**Public distribution status — NOT RELEASE READY.** The owner selected MIT,
and the complete terms are in the repository-root [LICENSE](../LICENSE).
The license decision is resolved; separate owner
approval to publish a release remains outstanding. This licensing change does
not publish or approve a release. See the [license provenance note](PROVENANCE.md).

## Source and execution record

- [PR #7](https://github.com/DaniDeer/go-filesink/pull/7) was merged from
  approved head `7b37aa0c91d4fe4be7f19bb2f5c96419c016b9d4`. Its source
  tree matches merged `main` at commit
  `6535cdb82f6d5de54c7be273f431e49f364e15b4`, tree
  `7d67f186bc2b7b8f100331ac473b725f69d8679b`. The workspace was clean
  before branching. The [merged CI run](https://github.com/DaniDeer/go-filesink/actions/runs/48860108187)
  has five successful jobs.
- The GFS-10 candidate changes documentation only. Its pull request body
  records the exact head, the hosted checkout commit and tree, the CI
  job results, the coverage artifact, and observed runner environments.
  Use the job links to validate the record against GitHub's published logs.
- The [release acceptance matrix](ACCEPTANCE.md#gfs-10-release-acceptance)
  maps every GFS-R01–R18 requirement to implementation and behavioral
  evidence. Coverage is a supplemental measure. The
  [GFS-09 characterization](CHARACTERIZATION.md) remains the performance
  and resource reference.

## Native acceptance

The following baseline jobs all tested merged commit
`6535cdb82f6d5de54c7be273f431e49f364e15b4`. Runner image names and versions
come from the setup logs. The logs do not identify the filesystem backing
the hosted temporary fixtures. Hard-link behavior is verified on those
fixtures. Filesystem family and mount-wide qualification remain unknown.

| Platform | Toolchain and observed runner image | Executed evidence | Baseline result |
| --- | --- | --- | --- |
| Linux AMD64 | Go 1.26.12, locked Nix, Ubuntu 24.04 image `20261129.29.1` | All six gates, native race suite, coverage, native hard-link probe, Unix path, FIFO and mode tests, sync and cleanup, process-interruption recovery, and fixture descriptor checks. | [Pass](https://github.com/DaniDeer/go-filesink/actions/runs/48860108187/job/150248410423) |
| Linux ARM64 | Go 1.26.12, locked Nix, Ubuntu 24.04 ARM image `20261207.207.1` | Native build, vet, and race suite. Unix path, FIFO and mode tests, hard-link identity and publication, sync, process interruption, and Linux fixture descriptors. | [Pass](https://github.com/DaniDeer/go-filesink/actions/runs/48860108187/job/150248410557) |
| Windows AMD64 | Go 1.26.12, Windows Server 2025 image `windows-2025-vs2026`, version `20261207.335.1` | Native build, vet, and race suite. Drive/path aliases, case, symlinks, file identity, hard-link no-replace, record and gzip recovery, sync, real sharing denial, read-only preservation, and handle cleanup. | [Pass](https://github.com/DaniDeer/go-filesink/actions/runs/48860108187/job/150248410138) |
| macOS ARM64 | Go 1.26.12, macOS 15 ARM image `20261207.0585.1` | Native build, vet, and race suite. Unix path, FIFO and mode tests, hard-link identity and publication, sync, process interruption, and observed handle cleanup. | [Pass](https://github.com/DaniDeer/go-filesink/actions/runs/48860108187/job/150248409984) |
| Linux AMD64, minimum Go | Go 1.26.2, Ubuntu 24.04 image `20261129.29.1` | Independent module integrity, build, vet and three native race repetitions. | [Pass](https://github.com/DaniDeer/go-filesink/actions/runs/48860108187/job/150248409447) |

Native jobs run the file operations on the target OS and architecture.
Static Windows vet and the Windows-context vulnerability scan on Linux
provide additional static evidence. Unix permission fixtures exercise
mode bits. Native Windows tests qualify the sharing, symlink, case and
read-only fixtures they create. They do not exhaust inherited ACL behavior
or all reparse-point types.

The local canonical gate used Go 1.26.12 and Nix 2.34.0 in the Linux AMD64
container, with temporary fixtures on OverlayFS. All six gates passed
with 90.5% statement coverage and zero reported skips. The independent
Go 1.26.2 Linux AMD64 build, vet and three race runs also passed.

## Security and dependencies

`go list -m all` resolves only the root module. A read-only
`go list -deps` review of Linux AMD64, Linux ARM64, Windows AMD64, and
macOS ARM64 found only the root package and standard-library packages.
Module verification passed. `log/slog` is used in tests and examples.
The production dependency graph excludes go-logx and Lumberjack.

Pinned `govulncheck` 1.3.0 with Go 1.26.12 found zero reachable
vulnerabilities and zero vulnerable imported packages in Linux AMD64 and
Windows AMD64 build contexts. The verbose scan against the database updated
2026-12-10 21:46:02 UTC reported one standard-library module-level finding,
[GO-2026-7038](https://pkg.go.dev/vuln/GO-2026-7038), involving
`encoding/json` decoding. The report lists Go 1.27.5 as fixed. The
production graph does not reach the affected package or symbols. This is
an observation for the pinned toolchain and graph. Consumers should
evaluate their own complete graph on the toolchain they ship.

The acceptance diff contains only documentation. Existing subprocess
fixtures use four narrowly scoped static-analysis annotations for launching
the current test binary. The pinned scanner configuration, gate scripts,
native workflow, and test conditions stay at their baseline revisions.

## Operating conditions and limitations

- Reserve a trusted, existing local parent directory and one owner for
  each active path across aliases. The filesystem must provide stable
  identities and same-filesystem no-replace hard links for rotation and
  gzip publication. An unsupported link operation returns an error.
  Cross-process coordination, hostile concurrent mutations, network
  filesystems, UNC paths and arbitrary mount layouts are outside this scope.
- An accepted byte count comes from the file write. `Sync` reports the
  OS request result for the active file. Rotation syncs its old handle,
  and compression syncs staged output. These operations do not establish
  power-loss survival of filesystem metadata or end-to-end durability.
- A maintenance pass can hold up writers for the duration of its work.
  Retention constrains published logical bytes and finished archives after
  a successful pass. Allow for raw input and complete gzip staging at the
  same time, along with storage metadata and incomplete passes. The
  4,096-entry root cap includes unknown names and the format marker. A
  full volume can prevent compression and delay pruning. Investigate an
  ambiguous store before making changes.
- Applications own explicit operation scheduling, error observation and
  cleanup. Stop producers and scheduled maintenance, wait for in-flight
  work, perform any required flush and sync, then close and record the
  cleanup result. The [integration handoff](GO-LOGX-HANDOFF.md) evaluates
  the decisions left for GFS-11.

## Reproduce the final gate

```sh
nix develop --no-update-lock-file --command ./scripts/verify-all.sh
```

In a separate Linux AMD64 shell with the Go 1.26.2 SDK and a C compiler on
`PATH`, run the minimum-version gate.

```sh
test "$(go env GOVERSION)" = go1.26.2
GOTOOLCHAIN=local CGO_ENABLED=1 ./scripts/verify-native.sh
```

The first command runs all six gates, including the three race repetitions
and every process-interruption case, readonly dependency verification,
pinned Linux and Windows-context scans, documentation lint, offline links,
and atomic coverage. The second runs the minimum-Go build, vet and three
race repetitions. The HTML, summary and profile are generated in
`dist/coverage`. Verify the exact candidate SHA and checkout tree in the
hosted run, review skips and findings, and compare coverage with the 90%
release target.
