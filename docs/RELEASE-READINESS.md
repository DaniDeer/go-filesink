# GFS-10 standalone release acceptance

## C4/C5 current architecture qualification

The platform tables below preserve GFS-10 / Alternative A history. C4 later
merged Alternative C streaming concurrency in PR #14 at
`5131e7215f85bbae7f7521157a64a224537e18b9`; the merged tree matches
`a88f74b858bef8f7fc4e911a16a15c74ec4e67de`, and merged-main workflow
`49035522937` passed all five checks. Therefore the historical statement that
maintenance holds up writers for the entire duration describes the pre-C4
baseline only. Under C4, writers can progress during long compression and
recovery-comparison streams, while setup, scans, publication, cleanup and
final retention still contend.

C5 local Linux AMD64 validation passed all six canonical gates, the full race
suite for three repetitions, and a 14-test deterministic focused selection
for 100 race-enabled repetitions. Coverage is 90.2%. A separate private
16 MiB/128-inode tmpfs reproduced native append, gzip-stage and rotation
metadata `ENOSPC`. The storage-test head passed all five hosted checks in
workflow `49089950747`. These outcomes qualify the tested systems, not every
filesystem. Process-interruption tests do not establish power-loss durability.
C6 resource/performance characterization and final owner review are complete. The owner accepted Alternative C for standalone use within the documented qualification scope; this does not establish consumer integration or authorize release publication.

## Post-merge record — 2026-12-12

GFS-10 PR #8 was merged from approved head
`30a805eeb4f9997289d1dbd3e21d946f233064fa` at main commit
`1967302ef97bb96c71a90aa9104a32a60843f774`. Its tree
`9fe0db8950f343353e34df9478a87f4bba6c056c` matches the approved GFS-E01
source tree; PR #8 changed documentation only. All five PR checks passed, and
the merged-main CI run
[48865000897](https://github.com/DaniDeer/go-filesink/actions/runs/48865000897)
completed successfully. The native acceptance below remains applicable
because the merged source tree is unchanged.

At the time of this GFS-10 record, the owner had selected MIT but main did not
yet contain license text. PR #9 later resolved that repository gap; the
separate license merge record below documents the change. Keep this release
**NOT READY** until release publication receives separate owner approval.

## License merge record — 2026-12-12

PR #9 merged approved head
`b61858c4a53f71b6695efd4dc1e1da8cd140c1d8` at main commit
`70237cff28a47c53b39fc86feac7ca153538c5ec`, tree
`6ac84ec19bd217933f0713f39d33c963d2664962`. The merge tree matches the
approved head tree and includes the complete MIT text. All five PR checks
passed; merged-main run
[48987748507](https://github.com/DaniDeer/go-filesink/actions/runs/48987748507)
completed successfully. This was a license and documentation change. It does
not alter the historical GFS-09/GFS-10 source evidence below and does not
approve release publication.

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
The license decision is resolved; separate owner approval to publish a release
remains outstanding. This license change does not publish or approve a release.
See the [license provenance note](PROVENANCE.md).

## Source and execution record

- [PR #8](https://github.com/DaniDeer/go-filesink/pull/8) was merged from
  approved head `30a805eeb4f9997289d1dbd3e21d946f233064fa`. Its tree matches
  merged main at `1967302ef97bb96c71a90aa9104a32a60843f774`, tree
  `9fe0db8950f343353e34df9478a87f4bba6c056c`. All five PR checks passed;
  the merged-main CI run is linked above.
- The GFS-10 change was documentation-only. The hosted checks and this
  release record qualify the unchanged GFS-09 product source. Use the job
  links to validate exact results and observed runner environments.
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

## C5 bounded-storage follow-up — 2026-12-13

This update supersedes the earlier C5 note above that actual rotation
metadata exhaustion remained unqualified. A separate nonprivileged rootless
container used private IPC, no network, a read-only root, a 128 MiB memory
limit, one CPU, a 32-process limit, and a private 16 MiB tmpfs with 128
inodes. `docker inspect`, `statfs` and `/proc/self/mountinfo` were checked
before the test. The regression consumed only its bounded inode allotment and
observed native `ENOSPC` on rotation namespace allocation. It verified manual
and threshold-triggered pre-mutation failures, unchanged active identity,
bytes and archive inventory, zero accepted threshold-write bytes, later append
usability, and successful retry, maintenance, Close and reopen after removing
test-owned fillers. The tmpfs was restored to full capacity and 127/128 free
inodes; the test container and temporary binary were removed.

The same isolated run observed actual append ENOSPC after a positive 524,288
byte prefix of 2,097,140 bytes and stage-compression ENOSPC on deterministic
incompressible input, followed by successful retry. These are native Linux
observations on the specified tmpfs, not guarantees about allocation behavior
on other filesystems. Cleanup/unlink-specific actual ENOSPC remains
unqualified. The opt-in test requires an explicit operator acknowledgment of
private, disposable tmpfs isolation; an empty mount or capacity value alone
does not prove isolation. The test still skips by default. The six canonical
gates passed on the mounted Linux AMD64 checkout with Nix 2.34.0 / Go
1.26.12; coverage was 90.2%, with zero lint findings and no vulnerabilities
reported. The complete canonical run left the bounded-storage opt-in unset,
so that test skipped by default. A separate opt-in race run on the private
development-container tmpfs passed append and stage checks and skipped only
the metadata subtest because that tmpfs has millions of inodes; the bounded
128-inode run passed all three subtests. Storage-test head
`5291ca01d2a614980592bfa67d57b71e59408cee` passed all five hosted checks in
workflow `49089950747`.

## C6 performance and resource review — 2026-12-13

C5 baseline is accepted at tree `4900966039988e84be56fc2e9ee88d0a1fd8534f`; PR #15 hosted workflow `49090742272` passed all five checks. C6 measured Alternative A (`1967302ef97bb96c71a90aa9104a32a60843f774`) against Alternative C on the same Linux AMD64/Nix 2.34.0/Go 1.26.12 runtime. The complete private report and checksums are retained at `/workspace/gfsc6-private`; public scope/results are summarized in `docs/CHARACTERIZATION.md`, and the repeatable standard-library harness is in `benchmarks/c6`.

Evidence shows materially better write progress during long compression/recovery streaming under C, mixed normal-write overhead, and higher repeated inventory/reservation scan cost at large archive counts. Record/archive integrity checks passed in exercised workloads. Producer-free streaming heap stayed in the low single-digit MiB range for 8–100 MiB fixtures, with process RSS around 5–9 MiB in this environment. A high archive backlog is the main documented operational limitation; no numeric latency target has been approved. C6 and standalone Alternative C are accepted by the owner within this scope. All five hosted checks passed on final PR #16 head `eeb6eea2bfd05f41a48e8899db6dff3725a5bc35` in workflow `49102557891`; the merged-main run `49103380706` also passed. This is not consumer-specific performance acceptance.

Final standalone Alternative C acceptance was granted by the owner on 2026-12-13. No release or tag is authorized. Power-loss durability, phase-specific final-retention latency, native non-Linux performance, and sustained multi-hour backlog convergence are not established by this campaign. Consumer integration and production acceptance remain outstanding.

Local C6 verification on the submitted candidate passed infrastructure, Go
format/import checks, static analysis, race/coverage tests (90.9% coverage),
and documentation validation. The default opt-in storage test skipped. The
full gate wrapper is incomplete locally because govulncheck timed out connecting
to the configured proxy for `vuln.go.dev`; a separate retry had the same result.
TLS verification remained enabled. The hosted Canonical Quality Gate is
required to close this environment-specific gap. The benchmark submodule passed
`go test -mod=readonly ./...` and `go vet -mod=readonly ./...`; A and C harness
smoke invocations passed. `flake.lock` SHA-256 is unchanged at
`87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.

PR #16 final head `eeb6eea2bfd05f41a48e8899db6dff3725a5bc35` passed all five hosted checks in workflow `49102557891`; it merged as `15f551e64a3d0dbb89eed1273c2b038e5db2adfa` and merged-main workflow `49103380706` passed all five. The local security gate could not download the vulnerability index through the configured proxy, with TLS verification intact. The hosted canonical gate passed. No tag or release is authorized by standalone architecture acceptance.
