# Qualification record

This record links the accepted C0–C6 work to exact source revisions and hosted
evidence. The standalone Alternative C architecture was accepted by the owner
on 2026-12-13 within the limitations recorded here and published as v0.2.0
after separate owner release approval. It does not constitute go-logx
integration approval.

## Current v0.3.0 acceptance status

The E07 record-integrity and buffered-delivery implementation was accepted and
merged through [PR #36](https://github.com/DaniDeer/go-filesink/pull/36), and
published as v0.3.0 at commit `6e8d48f3608a62b76b2065c082b23ab7bf5e5a2b`,
tree `8119aa8de564be5a9bace122880e88617272780d`. Final PR head
`080f868885bd38734c852362cd1b2cba30b57c54` has tree
`7a35e87401f9ad80f8f51afa17a7c1bdd9ad801a`; merge commit
`be6b63b16be93427c62cba01789f2a93badb3595` has the same tree. The current
release main workflow
[49525175037](https://github.com/DaniDeer/go-filesink/actions/runs/49525175037)
passed the canonical six-gate Linux job, Go 1.26.2 compatibility, native Linux
ARM64, Windows AMD64, and macOS ARM64 jobs, followed by successful Pages
deployment. The canonical race suite reported 90.3% statement coverage. The
opt-in bounded-storage test skipped because its explicit private tmpfs
acknowledgement was not set. CodeQL workflow
[49525174772](https://github.com/DaniDeer/go-filesink/actions/runs/49525174772)
also passed. These release results supersede the earlier PR #36 rows
below that say corrected-head checks were pending. Historical rows retain the
evidence and limitations at the revisions they describe.

The existing canonical workflow does not opt into destructive bounded-storage
tests. E07's byte-exhaustion tests were run separately in the verified private
Linux tmpfs and passed for the exercised direct append, record rollback,
buffered suffix recovery, and gzip-stage cases. The native inode-exhaustion
subtest was skipped because the available isolated filesystem had no
suitably bounded inode limit. Extended native handle/resource and long-
duration measurements remain incomplete; broad repeated 8 MiB compression
and recovery benchmarks are unsupported by the collected evidence. These are
qualification limitations, not evidence that the implementation fails its
accepted contracts.

## Accepted milestone revisions

| Stage | Accepted source | Hosted evidence |
| --- | --- | --- |
| C0 / GFS-10 baseline | Main `1fe302517435dd7bd8677ca7cab41ead6e46f4b8`, tree `2e55807ccacc52910f7e83a417d45f2f5a34b2bd`; PR #10. | Owner-reviewed baseline. |
| C1 | PR #11 head `642013ba51b813af6d660ee609f283e4c0d9d1b0`; merged main `58351d56b31e55e2ce98c757ce354cbfeff169fd`, tree `4c50ed89238e7f9d800aafd9b92f8f872c00c2b6`. | Merged-main workflow [49012125139](https://github.com/DaniDeer/go-filesink/actions/runs/49012125139) passed all five checks. |
| C2 | PR #12 head `4fb3249d88791d5424bc969238de8817ec6ebe73`, tree `48dee5bb8b0e72b3f77d6b18a552435b4d0ad815`; merged main `a3def0aefa8e646b53ea69c162fee2ec53700341`. | Merged-main workflow [49022391017](https://github.com/DaniDeer/go-filesink/actions/runs/49022391017) passed all five checks. |
| C3 | PR #13 head `69b69307690f65ab73f15b99661f44290ce509ed`, tree `ba0a818814c5106aa296293413cf0b428180fdbc`; merged main `c0e5121baeb6df3a8e174266b259cff582645777`. | Merged-main workflow [49027575153](https://github.com/DaniDeer/go-filesink/actions/runs/49027575153) passed all five checks. |
| C4 | PR #14 head `5131e7215f85bbae7f7521157a64a224537e18b9`, tree `a88f74b858bef8f7fc4e911a16a15c74ec4e67de`. | Merged-main workflow [49035522937](https://github.com/DaniDeer/go-filesink/actions/runs/49035522937) passed all five checks. |
| C5 | PR #15 head `0229af8ec05722f490cc5e129fe2b641f1b86474`, tree `4900966039988e84be56fc2e9ee88d0a1fd8534f`; merged main `ce9aa95e221b2191e89c45a655a30a0451d8c4a5`. | All five checks passed in workflow [49090742272](https://github.com/DaniDeer/go-filesink/actions/runs/49090742272). Bounded-storage follow-up `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five in [49089950747](https://github.com/DaniDeer/go-filesink/actions/runs/49089950747). |
| C6 | PR #16 head `eeb6eea2bfd05f41a48e8899db6dff3725a5bc35`, tree `447180aab3f61197ff8fffcf1f9d14d02dc74a61`; merged main `15f551e64a3d0dbb89eed1273c2b038e5db2adfa`. | All five checks passed in workflow [49102557891](https://github.com/DaniDeer/go-filesink/actions/runs/49102557891); merged-main workflow [49103380706](https://github.com/DaniDeer/go-filesink/actions/runs/49103380706) also passed. |
| Documentation review | PR #17 corrected head `acea29a0a3eb08a0cc07037b01d9054ab5e1594c`; merged main `bd4edcb75432e0a84b33fe8dfaa576ee85df9aae`, tree `eca199f91c97d1b25d9bf20362f84247d410a226`. | Merged-main workflow [49107160614](https://github.com/DaniDeer/go-filesink/actions/runs/49107160614) passed all five checks. |
| GFS-E05.2 / v0.2.0 | PR #31 managed-maintenance implementation; published tag commit `f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`, tree `f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`. | Main workflow [49338649512](https://github.com/DaniDeer/go-filesink/actions/runs/49338649512) passed all five checks and Pages deployment. Owner-approved external consumer and distribution verification is recorded below. |

## Native correctness and storage evidence

Hosted jobs ran native tests on Linux ARM64, Windows AMD64, and macOS ARM64;
the canonical Linux AMD64 job ran the six Nix gates and three race-enabled
suite repetitions. A separate Linux AMD64 job validated Go 1.26.2. Native
Windows tests cover drive paths, path aliases, symlinks, file identity,
no-replace hard links, sharing denial, read-only files, cleanup and recovery.
Unix targets cover local paths, file identity, hard links, sync, process
interruption and resource cleanup. Hosted correctness is not native
performance evidence.

C5's bounded-storage test used a separate non-privileged rootless container
with a private 16 MiB tmpfs limited to 128 inodes. Mount isolation and limits
were checked before execution. It observed native Linux `ENOSPC` in three
distinct cases:

- Append accepted a positive prefix of 524,288 bytes from a 2,097,140-byte
  request and verified exact prefix accounting.
- Gzip-stage streaming exhausted storage, preserved the raw archive, and
  succeeded after test-owned space was released.
- Rotation metadata allocation failed before mutation. Manual rotation
  preserved active identity, bytes, and inventory; threshold rotation
  accepted zero bytes. Later append and retry, maintenance, close and reopen
  succeeded after releasing only test-owned fillers.

This qualifies that bounded Linux tmpfs configuration, not every filesystem.
Cleanup/unlink-specific actual `ENOSPC` was not separately reproduced. The
test remains opt-in and requires explicit operator confirmation of a private,
disposable mount; capacity and emptiness alone do not prove isolation.

## C6 comparative characterization

C6 compared Alternative A at `1967302ef97bb96c71a90aa9104a32a60843f774`
(tree `9fe0db8950f343353e34df9478a87f4bba6c056c`) with Alternative C at the
accepted C5 tree above. It used the same pinned Linux AMD64/Nix 2.34.0/Go
1.26.12 environment, synthetic inputs, and isolated harness for both versions.
It included small append records, structured logging, concurrent producers,
rotation, retention, compression/recovery at increasing sizes including
100 MiB, sustained workloads, and bounded multi-sink scenarios. Exact
measurement summaries and limitations are in
[performance characterization](performance.md); private raw data is not
stored in this repository.

The principal measured result was materially better writer progress during
long compression and recovery streams in C. Normal-write overhead was mixed.
Repeated inventory/reservation validation cost increased with large archive
backlogs. One-sink sustained throughput increased in the measured workload;
three independently owned sinks had similar aggregate throughput. These
observations are descriptive measurements, not universal rankings or
statistically significant claims. No consumer latency threshold was approved.

## Security evidence

Production imports remain standard-library-only. The canonical hosted quality
gate includes `govulncheck` for native and Windows build contexts. The prior
release record noted an `encoding/json` module-level advisory that was not
reachable through imported symbols, and a later local C6 database fetch
timed out through the configured proxy while TLS verification remained on.
For the v0.2.0 release baseline, `verify-security.sh` completed both native
Linux AMD64 and Windows AMD64 analyses against the pinned database (updated
2026-12-11). Both reported **No vulnerabilities found**; no reachable,
imported-package, module-only, or feed/network findings were reported. The
historical advisory and timeout are not current scan results.

## Engineering provenance and attribution

The engineering foundation was adapted from the go-logx export at commit
[`47b3a26712b6a982bb0cee4ec9805428042ec736`](https://github.com/DaniDeer/go-logx/tree/47b3a26712b6a982bb0cee4ec9805428042ec736).
The 18-file reference export is retained in the original go-filesink baseline
at commit
[`434834d940a0e1a952f291219cc87cd042cbe31c`](https://github.com/DaniDeer/go-filesink/tree/434834d940a0e1a952f291219cc87cd042cbe31c/reference/go-logx).
It was adapted rather than vendored. The product imports only the Go standard
library. Nix inputs, development-container components, GitHub Actions, and
documentation tooling are build-time tools and remain subject to their own
licenses and source terms. Zensical 0.1.6 is obtained from its pinned PyPI
source distribution and Cargo vendor inputs in the repository's Nix
packaging; its Python dependency set comes from the already locked
`nixpkgs-go` input, with no flake input or Go toolchain pin change. Zensical is
MIT-licensed. Its pinned UI package uses an unpkg fallback for Mermaid if no
global Mermaid object exists. Our Nix packaging narrowly patches that fallback
to resolve the local versioned bundle against Zensical's site-root URL. The
pinned Zensical UI package installs the standalone Mermaid 12.4.1 bundle from
the exact npm source archive and SHA-256 pin in
[`nix/mermaid-runtime.nix`](https://github.com/DaniDeer/go-filesink/blob/main/nix/mermaid-runtime.nix)
beside the patched UI bundle. Zensical 0.1.6 copies packaged theme assets into
the generated site; the documentation gate verifies that the generated runtime
and notices exactly match the pinned package. This avoids source-tree staging
and requires no lifecycle wrapper. The selected browser bundle has no static
or dynamic module imports; its optional Worker path is used by ELK layouts,
which these flowchart and sequence diagrams do not request. The separate ESM
distribution has chunks and is not used. On 2026-12-14, all six current
diagrams were rendered from revision `aa08846cae8eefe4ef708190a14af2441d9ac136`
in Chromium 156.0.8078.79 on Linux. The local preview server sent this policy:

```text
default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; object-src 'none'; base-uri 'self'
```

This blocked external script and connection requests. The browser loaded the
versioned Mermaid bundle and Zensical assets from the local preview only; the
six diagrams rendered without an external Mermaid request. Desktop rendering
was checked at the default viewport in light and dark themes. A narrower layout
was inspected at 175% browser zoom, reducing the CSS viewport to roughly 680
pixels; this is a narrow-width check, not mobile-device emulation. Mermaid's
MIT license and its published third-party notice are preserved
in [`third-party/mermaid-LICENSE.txt`](third-party/mermaid-LICENSE.txt) and
[`third-party/mermaid-THIRD_PARTY_NOTICES.txt`](third-party/mermaid-THIRD_PARTY_NOTICES.txt).
Future third-party material must retain its applicable notices. The project
itself is MIT-licensed under the root
[`LICENSE`](https://github.com/DaniDeer/go-filesink/blob/main/LICENSE), added in PR #9 and merged at
`70237cff28a47c53b39fc86feac7ca153538c5ec`. License selection is distinct
from release-publication approval.

PR #42 replaces source-tree staging with declarative package integration. The
pinned Zensical UI derivation installs the exact Mermaid bundle alongside its
patched JavaScript assets. Zensical 0.1.6 copies packaged theme assets into
generated sites; the documentation gate compares the output bundle, MIT
license, and third-party notices byte-for-byte with the pinned runtime package.
The candidate build left the documentation source tree free of staged runtime
assets. Chromium rendered the concurrency diagram from a nested generated-site
page and requested the versioned runtime from the local site asset path. This
was a desktop dark-theme view only and does not establish mobile rendering.

The local six-gate run was executed before commit creation with repository HEAD
`7aa65ed300a5b29781d384fc8cb046ffc5e0c402` and the candidate's eight tracked
changes in the worktree. Those exact tracked sources form tree
`901c30e625295d2d5337bf77241c2cb6ecfa68c2`, later committed as
`6d26099c42d95434ecbfdff911f7174c84116152`; there were no additional source
changes in the tested checkout. The command was
`nix develop --no-update-lock-file path:/repo# --command ./scripts/verify-all.sh`
with Nix 2.34.0 and Go 1.26.12 on Linux AMD64. All six gates passed, race tests
reported 90.3% statement coverage, lint reported zero issues, and native and
Windows vulnerability analysis found no vulnerabilities. The opt-in bounded
tmpfs test was not part of this documentation-tooling qualification.

Hosted workflow [49592563855](https://github.com/DaniDeer/go-filesink/actions/runs/49592563855)
on `6d26099c42d95434ecbfdff911f7174c84116152` passed canonical quality, Go
1.26.2 compatibility, Linux ARM64, and Windows AMD64. Its macOS ARM64 job was
**cancelled** after 15 minutes; this is not native macOS acceptance. Both CodeQL
analyses passed. CodeRabbit reviewed that head and identified the shared
`site/` output collision for concurrent local builds. Zensical 0.1.6's build
help exposes no output-directory option; the current verification also checks
paths under the configured `site/`. Concurrent site-generating commands in one
checkout are therefore explicitly unsupported. Use separate checkouts for
parallel work; no lock, process supervisor, or per-run staging is used. Hosted
jobs have separate workspaces. This workflow qualifies only the named tree; every later PR revision needs
its own hosted checks.

## Canonical engineering checks

The maintained command is
`nix develop --no-update-lock-file --command ./scripts/verify-all.sh`.
It validates infrastructure, formatting, static analysis, race-enabled tests
and coverage, vulnerability findings, and documentation lint, local links,
and the strict site build. The locked canonical Go is 1.26.12; Go 1.26.2 is
qualified separately by hosted Linux AMD64 CI. The canonical checks keep
module operations read-only and `GOTOOLCHAIN=local`. CI is pinned to full
action commit SHAs and validates native Linux ARM64, Windows AMD64, and
macOS ARM64 correctness. It does not characterize performance on those
platforms.

## Accepted limitations

- Trusted existing local directory and one owner per active path across
  aliases are required. Concurrent hostile directory mutation and
  cross-process coordination are not covered.
- Hard-link no-replace operations and stable identities are required on the
  target filesystem. Other filesystem types need separate qualification.
- Retention limits are assessed after maintenance and are not a physical
  storage quota. Raw plus staged gzip output and metadata require additional
  space.
- C4 proves progress during long streams, but inventory, setup, publication,
  cleanup, rotation, and final retention may still contend. High archive
  backlogs increase scan cost.
- Native performance outside Linux AMD64, long-duration backlog convergence,
  phase-specific final-retention latency, fairness, bounded shutdown, and
  power-loss durability are not established.

Standalone Alternative C is accepted within this scope. The open
[go-logx integration design](integration/go-logx.md) and its consumer
decisions are separate. Publication and external distribution evidence are in
the [release record](release.md).

## GFS-E05.2 managed maintenance

PR #31 added `OpenManaged(config, interval)` over the existing `*Sink` and a
bounded `MaintenanceDiagnostics` snapshot. At that release baseline, manual
`Open` without the later E07 timed-delivery option created no worker. The v0.3.0
delivery policy can separately start a delivery timer when `Buffer.MaxDelay` is
positive. The managed worker is periodic-only, fixed-delay, and instance-local; it does
not run an initial or final pass, react to rotations, or use a global
scheduler. The corrected PR head was
[`0eaaf497c99a215ee9ea0b9a7bef43cb4dd5880e`](https://github.com/DaniDeer/go-filesink/commit/0eaaf497c99a215ee9ea0b9a7bef43cb4dd5880e),
tree `9c29475bf0b2809befbfd97d15b06559af25d2f3`. It merged as
`39821522f358bb6b7cb389ff110070f13ba525f4` with the same tree.

| Check | Local evidence | Result |
| --- | --- | --- |
| Focused managed lifecycle and C4 streaming/Close regressions | Focused `go test -race` selection in the qualified mounted Nix runtime | PASS; 100 repetitions |
| Complete race-enabled regression suite | `./scripts/verify-tests.sh` through `./scripts/verify-all.sh`; three full repetitions | PASS; 90.4% statement coverage |
| Go 1.26.2 compatibility | `GOTOOLCHAIN=local CGO_ENABLED=1 ./scripts/verify-native.sh` using the official Go 1.26.2 archive with its published SHA-256 verified | PASS on Linux AMD64 |
| Worker completion | Fifty managed Open/Close cycles each waited for that sink's `maintenanceDone` channel | PASS for tested worker exits; this did not independently measure process goroutines, descriptors, or native handles |
| Managed acquisition/close cost | `BenchmarkManagedOpenCloseOverhead`, five runs of 100 iterations, Go 1.26.12, Linux AMD64, Nix 2.34.0, four-CPU quota; manual median 25.215 µs/op, managed median 26.836 µs/op. Managed cases used 46 vs 39 allocations/op and about 550 additional bytes/op. | Measured descriptive startup/join cost only; not a steady-state or statistical claim |
| Bounded-storage exhaustion | The opt-in `TestBoundedStorageExhaustion` was skipped because this runtime did not provide a separately verified disposable bounded filesystem. Existing C5 bounded-storage evidence is unchanged. | NOT RUN for this milestone |
| Local canonical verification | Nix 2.34.0 / Go 1.26.12 on Linux AMD64; `nix develop --no-update-lock-file path:/repo# --command ./scripts/verify-all.sh` | PASS; all six gates, 90.4% coverage, no vulnerabilities found. A subsequent documentation-only rerun passed Markdown lint, local links, and the strict site build using the then-current Mermaid staging approach. PR #42 replaces that staging approach with a pinned Zensical UI asset integration; see the current documentation-tooling note above. |
| Hosted final PR checks | PR #31 head `0eaaf497c99a215ee9ea0b9a7bef43cb4dd5880e`, workflow [49311136558](https://github.com/DaniDeer/go-filesink/actions/runs/49311136558) | PASS: canonical quality, Go 1.26.2 Linux AMD64, native Linux ARM64, Windows AMD64, and macOS ARM64. CodeQL and CodeRabbit passed; Pages was correctly skipped on the feature branch. |
| Merged-main validation | Main commit `39821522f358bb6b7cb389ff110070f13ba525f4`, tree `9c29475bf0b2809befbfd97d15b06559af25d2f3`; workflow [49316927289](https://github.com/DaniDeer/go-filesink/actions/runs/49316927289) | PASS: canonical quality, Go 1.26.2 compatibility, all three native platform jobs, and GitHub Pages deployment. |

The initial local implementation run's vulnerability-feed timeout was
superseded by the successful six-gate run above. The first PR macOS run caught
an unresolved temporary-directory symlink; the fixture was corrected with
`filepath.EvalSymlinks` and the corrected native job passed. The managed
50-cycle test proves worker exit only; it does not independently measure
process goroutine or native-handle stability. Historical v0.1.0 and C0–C6
qualification evidence above remains unchanged.

## GFS-E06 structured error architecture

Owner accepted the existing idiomatic Go error contract for v0.2.0 after
review of main commit `39821522f358bb6b7cb389ff110070f13ba525f4`. Retain
`ErrFailed`, `ErrRetentionUnsatisfied`, standard-library path and filesystem
errors, native causes, wrapping, and `errors.Join`. No typed error API,
additional sentinel taxonomy, or stable operation enumeration is introduced.
Future operation classification and observer/statistics designs remain
deferred until concrete consumer requirements are established. This is an
architecture disposition, not an implementation change or release blocker.

## v0.2.0 publication and distribution acceptance

The owner published v0.2.0 on 2026-12-14. Its tag and main point to commit
`f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`, tree
`f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`. Release identity was verified
against the published GitHub Release, tag, and remote main. The release is
neither a draft nor a prerelease. The v0.1.0 tag remains at
`2952a873c7ac999bd4e395ba689e0928c551303b`.

The owner completed consumer, independent distribution, and Go Reference
verification in the go-logx GitHub Codespace. These are owner-executed results,
not claims that public downloads succeeded in the Codex Cloud Nix container.
The consumer selected v0.2.0 in a fresh isolated module, verified modules,
passed manual and managed file-content smoke tests, and observed zero managed
maintenance failures after Close. Independent proxy and checksum evidence,
checksums, exact environment, and Go Reference API-entry evidence are recorded
in the [release record](release.md). These checks verify public distribution
and API consumption; they do not repeat GFS-E05 qualification or test
scheduled-maintenance timing.

This completes standalone v0.2.0 acceptance. GFS-E04 consumer design and
GFS-11 remain separate; the deferred research issues listed in the
[roadmap](roadmap.md) remain open.

## GFS-E07.2–E07.4 candidate qualification (historical checkpoint)

This table records the pre-final-review candidate checkpoint. Its pending
statuses are superseded by the current merged-main acceptance at the beginning
of this document. The E07.2–E07.4 feature branch added opt-in record-unit
rollback and bounded segment-aware buffering without changing default stream
delivery. The published v0.2.0 tag and its consumer behavior remain unchanged.
The additive `Config` fields are source-compatible with keyed literals;
external unkeyed `Config` literals require updating.

| Requirement area | Evidence | Status |
| --- | --- | --- |
| Stream default and successful-write compatibility | Existing direct-write, rotation, recovery, managed lifecycle, Sync, terminal failure, and cached Close tests remain in the full suite. Separate compatibility benchmarks ran against v0.2.0 and the candidate with the same harness. | Local PASS; hosted native status pending. |
| Record partial-write integrity | Tests cover positive prefixes, zero-byte errors, short writes, full writes with errors, post-rotation writes, path replacement before/after a write, failed Stat, invalid file counts, and verified rollback. | Local PASS; focused race selection passed 100 repetitions. |
| Buffered unit ownership and segment boundaries | Tests cover caller-slice reuse, direct/buffered exact segment equivalence, concurrent records, capacity and boundary metadata, oversized bypass and rotation, partial batch suffix retry, a positive-prefix/zero-byte/success retry sequence within one segment, record rollback, and final Close failure. | Local PASS; focused race selection passed 100 repetitions. |
| Flush lifecycle and diagnostics | Tests cover capacity, explicit, timed, Sync, Rotate, and Close delivery; maintenance independence; saturating snapshots; nonterminal retry; terminal timer stop; stale-tick drain; new-batch timer rearming; and diagnostics after Close. | Local PASS; focused race selection passed 100 repetitions. |
| Worker and handle lifecycle | Direct Open without timed delivery creates no delivery timer. Fifty timed Open/Close cycles each wait for that sink's worker `done` channel. `TestLifecycleReturnsFileOwnership` verifies owned handles close and checks fixture descriptors on Linux. | Local PASS for these scoped checks only. An earlier process-wide goroutine-count assertion was removed because it was scheduling-sensitive; no process-wide goroutine stability claim is made. |
| Actual bounded-storage exhaustion | The isolated rootless container's private 64 MiB tmpfs was verified before running the opt-in test. Record mode observed native ENOSPC after the file API accepted a positive 528,359-byte prefix, verified rollback to the exact pre-write bytes, and then succeeded after releasing only test-owned fillers. Existing append and gzip-stage exhaustion subtests also passed. | Local Linux PASS. The rotation inode-exhaustion subtest skipped because this tmpfs has 4,363,247 inodes and no restrictive inode limit. |
| Comparative performance | Five 1,000-operation repetitions at GOMAXPROCS 1 and 2 compared v0.2.0 with candidate source `0c810eaa73d7e28d087fc11a0e116ff53a285437`. The corrected paired harness includes final flush in `ByteBufferComplete`; candidate-only paths were rerun on the same candidate source. | Measured, descriptive only. Prior complete-buffer values with excluded final flush are superseded; exact environment, ranges, and limitations are in [performance](performance.md), with raw logs and checksums private. |
| Focused race regressions | `go test -race -count=100` over the record-mode, buffer, delivery timer, flush, and related lifecycle tests in the qualified mounted Nix runtime. | PASS; 100 repetitions. |
| Complete race suite and coverage | `./scripts/verify-tests.sh` as part of the canonical run, three complete race-enabled repetitions. | PASS; 90.0% statement coverage on the final canonical run. |
| Go 1.26.2 compatibility | Downloaded the official Linux AMD64 Go 1.26.2 archive over verified TLS; SHA-256 `990e6b4bbba816dc3ee129eaeaf4b42f17c2800b88a2166c265ac1a200262282` matched the official download metadata. `./scripts/verify-native.sh` ran with `CGO_ENABLED=1`, `GOTOOLCHAIN=local`, and the canonical Nix compiler. | PASS on Linux AMD64: dependency verification, build, vet, and three race-enabled suite repetitions. |
| Canonical six-gate validation | Locked Nix 2.34.0 / Go 1.26.12 on the actual mounted implementation checkout; `nix develop --no-update-lock-file path:/repo# --command ./scripts/verify-all.sh`, with current proxy variables and the read-only Cloud CA bundle forwarded for security verification. | PASS: infrastructure, formatting, static analysis (0 lint findings), race tests/coverage (90.0%), security (native and Windows analyses found no vulnerabilities), and documentation lint/local links/strict Zensical build. The opt-in `TestBoundedStorageExhaustion` was skipped because its explicit private tmpfs acknowledgement was not set. |
| Hosted checks before focused review corrections | PR #36 head `f7fe697d2a41b3e4995ef34ebcc541574f4a4cf0`, workflow [49396273690](https://github.com/DaniDeer/go-filesink/actions/runs/49396273690). | Canonical quality, Go 1.26.2, Linux ARM64, Windows AMD64, and CodeQL passed. macOS ARM64 was cancelled after 15 minutes without executing a job step; this is not native test evidence. A new run is required for the corrected head. |
| Hosted checks on corrected head | Not yet run. | PENDING: canonical Linux AMD64, Go 1.26.2 compatibility, native Linux ARM64, Windows AMD64, and macOS ARM64. |

The first canonical security-gate attempt used a host CA path that overrode the
container's verified Cloud CA bundle and failed certificate verification. The
successful full run forwarded session proxy variables while using the
read-only `/run/cloud-ca-bundle.crt` trust path with TLS verification enabled.
At this historical checkpoint, the initial hosted Windows run on the first E07 candidate commit exposed that
Windows append handles do not grant the access right used by `os.File.Truncate`;
record rollback therefore failed with native access denied. The second run
confirmed that the test wrapper also needed to forward truncation and that a
sharing-failure fixture must close its sink before `TempDir` cleanup. The
correction opens a second non-append handle, verifies that it identifies the
owned active file, then truncates through it and preserves handle-close errors.
The Windows rotation and compression tests assert native sharing violations.
The replacement fixture in `sink_test.go` accepts any removal error and only
confirms that the still-owned active file remains usable; it does not identify
the removal error as a sharing violation. Windows passed on pre-correction head
`f7fe697`; that result remains evidence for that revision only. The first two
failed Windows results remain historical and are not counted as acceptance.
At that historical review point, focused timer/retry revalidation and final
native results were still pending. The macOS job on `f7fe697` was cancelled
after 15 minutes without executing steps. Native Windows and macOS results for
the corrected head were later accepted on merged main as recorded above. The
v0.3.0 implementation does not establish a bounded delivery deadline,
buffer persistence across process termination, record-level
crash atomicity, power-loss durability, or a byte-level bound on arbitrary
retained diagnostic error objects. The implementation is now owner-accepted;
this section's earlier checkpoint preceded separate v0.3.0 release approval.

## GFS-E07.5 final hardening evidence (historical review record)

This section records the final hardening evidence as it was reviewed; the
merged-main acceptance above supersedes its pending statuses. Earlier rows
remain historical evidence for their stated revisions. The reviewed work was
on PR #36,
`feature/record-integrity-buffered-delivery`, based on
`64352d715c9263d8c2a4ec809e26070e5b36d5b8`. Production changes were in
`f8fb0b854ca8b6b5b2f9a21584641cf579b4a0e9` (tree
`d93037bdf26eaaf95a2ae38a037fa7e36cb0d952`); subsequent commits added tests,
benchmarks, and documentation. The APIs were later accepted, merged, and
published in v0.3.0; they are not part of v0.2.0.

| Area | Evidence on this candidate | Status |
| --- | --- | --- |
| Record, buffered retry, and maintenance progress | Existing rollback and suffix tests plus `TestBufferedRecordPartialBatchPreservesCompletedPrefixAtEveryPosition`, `TestBufferedStreamPartialOversizedUnitStaysInItsOriginalSegment`, `TestBufferedWriteRechecksHealthBeforeAcknowledgingMemory`, and `TestRecordDeliveryProgressDuringBlockedMaintenanceStreams` for direct/buffered record writes during compression and recovery comparison. | PASS: focused record/timer selection under race detector, 100 repetitions; record-mode streaming overlap test also passed 100 repetitions. |
| Timer batch transitions | Absolute oldest-pending deadline is authoritative; coalesced notifications wake the worker. `TestTimedDeliveryRearmsForNewPendingBatch` and `TestOldTimerTickDoesNotFlushReplacementBatchEarly` exercise new batches and stale events. The latter test seeds current state when deliberately starting its worker late. Assertions do not set a minimum real-time remainder. | PASS: focused race selection, 100 repetitions. Timer expiry is a delivery attempt, not a hard deadline or delivery guarantee. |
| Diagnostics and shutdown | Delivery failures are observed once per admitted buffered-delivery attempt, before releasing the active operation; admission rejection, direct Write errors, maintenance errors, and Close cleanup remain distinct. Tests cover terminal-health-blocked delivery, terminal integrity failure, terminal rotation failure (`TestTerminalRotationFailureStopsTimedDeliveryWorker`), retained history, worker join, and pending Close delivery. A one-way stop signal is separate from coalesced pending-state updates. | PASS: focused timer/terminal selection under race detector, 100 repetitions, plus full race suite. Diagnostics are not lost-record counters. |
| `slog` integration | `TestSlogJSONHandlerDeliveryModesPreserveIndependentSegments` exercises JSONHandler with derived loggers, concurrent identifiable records, record and stream modes, buffering, explicit operations, compression, and retention. `ExampleOpenManaged` compiles and runs against the public candidate API. | PASS in full canonical race suite. Logger convenience methods still do not return Handler errors. |
| Delivery worker and scoped handles | Fifty timed Open/Close cycles each wait for the sink's delivery-worker completion signal. `TestLifecycleReturnsFileOwnership` checks owned file handles and fixture-scoped Linux descriptors. The previous process-wide goroutine-count assertion was removed as scheduling-sensitive. | PASS for worker completion and scoped handle checks only; no process-wide goroutine stability claim, general leak-freedom claim, or native-handle measurement on other OSes. |
| Direct-mode performance | Alternating five-run comparisons and candidate path benchmarks are documented in [performance](performance.md). Medians vary in both directions; several ranges are broad and overlap. | Measured, descriptive; no reproducible regression established, no statistical claim. |
| Buffer memory and partial-prefix work | The 8 KiB payload cap can retain up to 8,192 integer boundaries (64 KiB on 64-bit systems), plus payload and allocation overhead. Synthetic one-byte repeated partial consumption exposes quadratic compaction cost at the configured maximum. | Bounded by configuration, but not a byte-level total-memory bound or constant-time partial-drain guarantee. No more complex data structure was justified by end-to-end evidence. |
| Windows record rollback | The implementation uses a second non-append handle, verifies file identity, truncates without `O_TRUNC`, and closes owned handles. The replacement-path fixture establishes that the owned file remains usable after removal failure but does not classify that native removal error as a sharing violation. | Native Windows checks passed on merged main in workflow [49525175037](https://github.com/DaniDeer/go-filesink/actions/runs/49525175037). The fixture's narrower error-classification limitation remains. |
| Actual E07 storage exhaustion | The opt-in `TestBoundedStorageExhaustion` was explicitly run against the verified container-private `/dev/shm` tmpfs: 64 MiB total, initially all free, 4,363,247 inodes (not exhausted), Docker IPC mode `private`, non-privileged container. It observed native ENOSPC for direct stream append (524,288-byte positive prefix), record append (528,359-byte prefix then exact verified rollback), buffered stream delivery (524,288-byte prefix, exact 1,572,864-byte retained suffix, retry and subsequent rotation), and gzip-stage creation/streaming with raw preservation and retry. | PASS for the exercised byte-exhaustion paths. The optional rotation inode-exhaustion subtest skipped because no safely bounded small-inode mount was configured; the millions of `/dev/shm` inodes were not consumed. The canonical suite still skips this opt-in test unless its explicit environment acknowledgement is set. |
| Full local canonical suite | On the actual mounted `/repo` checkout with locked Nix 2.34.0 / Go 1.26.12, `GOTOOLCHAIN=local`, read-only modules, and `flake.lock` SHA-256 `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`. `./scripts/verify-all.sh` ran all six gates, including the complete race suite three times. | PASS: infrastructure, formatting, static analysis (0 findings), tests/coverage (90.0%), security (no vulnerabilities found by native or Windows analysis), and docs (Markdown lint, local links, strict Zensical build and exact generated Mermaid runtime/license checks; the Mermaid asset staging implementation used at that historical revision is replaced by PR #42). The opt-in storage-exhaustion test explicitly skipped because no private bounded tmpfs acknowledgement/environment was available. |
| Go 1.26.2 | Official Linux AMD64 Go 1.26.2 archive SHA-256 `990e6b4bbba816dc3ee129eaeaf4b42f17c2800b88a2166c265ac1a200262282` was verified before extraction. `GOTOOLCHAIN=local GOFLAGS=-mod=readonly CGO_ENABLED=1 ./scripts/verify-native.sh` ran inside the canonical Nix environment with Go 1.26.2 explicitly first in `PATH`. | PASS: dependency verification, build, vet, and three race-enabled test repetitions on Linux AMD64. |
| Hosted checks | The initial owner-reviewed head `aa5d62c27606c3e7b995b96382c2cd18ccf99006` and earlier revisions have their own workflow records above. | Current merged-main acceptance is workflow 49525175037 and is summarized at the top of this qualification record; earlier-head results are not substituted for it. |

The opt-in bounded-storage run was executed at source commit
`cf8b467cadd6e4f018c6a1d540a31e781822aa4f`, tree
`c75ff6d59d52bc23d402a81a8acb7e731837f023`, with
`GO_FILESINK_C5_BOUNDED_TMPFS=/dev/shm` and
`GO_FILESINK_C5_BOUNDED_TMPFS_PRIVATE_ACK=private-disposable-verified`:

```sh
nix develop --no-update-lock-file path:/repo# --command go test -race -v -count=1 \
  -timeout=3m -run '^TestBoundedStorageExhaustion$' .
```

The command was run in the existing non-privileged container whose Docker IPC
mode is `private` and whose `/dev/shm` is a private 64 MiB tmpfs. The exact
output and environment record are retained privately under
`/workspace/gfsc6-private/e075-hardening-40fa7e4/storage-e07`; its
`SHA256SUMS` manifest SHA-256 is
`7eed787e4338d237232c32ff5ad5b19c9e06270438398681d27f69a9ff22055d`.

The focused and canonical statuses above are intentionally revision-specific.
The accepted implementation does not promise sink-owned recovery for bytes
that were never copied into its buffer, transactional record atomicity,
automatic startup repair, bounded delivery latency, power-loss durability, or
a physical disk quota. Use the current release workflow cited above for
present hosted acceptance. The v0.3.0 publication is recorded in
[release.md](release.md).

### Final review hardening follow-up

CodeRabbit's final review on PR head `40fa7e456890191c9ae82e10c4a0767b4a813a5a`
identified that `Sync` retained `storeMu` across the OS synchronization call,
and that the bounded maintenance benchmark instructions did not identify the
fixture-corrected source. The Sync path now holds `activeMu`, checks health
under `storeMu`, releases `storeMu` for the OS call, and checks terminal health
again before returning. `TestMaintenanceCanProgressWhileActiveFileSyncIsBlocked`
reproduced the old blocking behavior and passed 100 race-enabled repetitions
after the correction in commit `6b42e6d332a1ee5b1547c07d1e896c3a57e7f24e`.
The focused Sync A/B run and its exact source are described in
[performance](performance.md). The new follow-up benchmark instructions use the
fixture-corrected source; the aggregate 10,000-iteration maintenance run remains explicitly
excluded after it was stopped before repeated 8 MiB compression/recovery.
The earlier `40fa7e4` head passed all five required hosted checks in workflow
[49489619632](https://github.com/DaniDeer/go-filesink/actions/runs/49489619632)
with Pages correctly skipped. Its CodeRabbit review then surfaced these
findings; that result did not qualify the later correction commit or current
PR head. The eventual final-head and merged-main results are summarized at
the beginning of this document.

The same review removed a process-wide goroutine-count assertion from the
resource test because unrelated runtime scheduling can affect that count. The
test still checks sink-owned file handles and fixture-scoped Linux descriptors;
managed worker completion is checked through each sink's completion channel.
No process-wide goroutine-stability or cross-platform native-handle claim is
made.

On the correction checkout at that time, the focused set covering Sync progress,
record and stream partial retries, timer batch transitions, terminal worker
shutdown, and `slog` segment integrity passed under `-race -count=100`. The
canonical run's infrastructure, formatting, static-analysis, and complete
race-test/coverage gates passed, with 90.3% statement coverage. Local security
database retrieval timed out at `vuln.go.dev` through the configured proxy, so
the local six-gate command did not complete; TLS verification was not
weakened. Documentation validation is run separately. The opt-in E07 bounded
storage test passed for the exercised byte-pressure cases in the verified
private tmpfs described above. Its rotation inode-exhaustion subtest remains
NOT RUN because no safely bounded small-inode mount was configured. C5's
earlier evidence is not substituted for that unexecuted subtest. The current
hosted native and canonical evidence is the final merged-main workflow at the
beginning of this document, not the earlier `40fa7e4` workflow.
