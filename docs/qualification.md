# Qualification record

This record links the accepted C0–C6 work to exact source revisions and hosted
evidence. The standalone Alternative C architecture was accepted by the owner
on 2026-12-13 within the limitations recorded here. It does not constitute
go-logx integration or release-publication approval.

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
On this consolidation candidate, `verify-security.sh` completed both native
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
documentation gate stages the standalone Mermaid 12.4.1 bundle from the exact
npm source archive and SHA-256 pin in
[`nix/mermaid-runtime.nix`](https://github.com/DaniDeer/go-filesink/blob/main/nix/mermaid-runtime.nix)
before lint and site generation. The selected browser bundle has no static or
dynamic module imports; its optional Worker path is used by ELK layouts, which
these flowchart and sequence diagrams do not request. The separate ESM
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
decisions are separate. Release preparation is in [release readiness](release.md).

## GFS-E05.2 managed maintenance

The design adds `OpenManaged(config, interval)` over the existing `*Sink` and
a bounded `MaintenanceDiagnostics` snapshot. Manual `Open` remains worker-free.
The managed worker is periodic-only, fixed-delay, and instance-local; it does
not run an initial or final pass, react to rotations, or use a global
scheduler. These results apply to the implementation at code commit
[`fc83622235d92502d10f9cd4560944a6a0693b97`](https://github.com/DaniDeer/go-filesink/commit/fc83622235d92502d10f9cd4560944a6a0693b97),
tree `682e35bfda693af1bd64969cb22225f9e02b1d3e`; documentation-only updates
followed it on the feature branch.

| Check | Local evidence | Result |
| --- | --- | --- |
| Focused managed lifecycle and C4 streaming/Close regressions | Focused `go test -race` selection in the qualified mounted Nix runtime | PASS; 100 repetitions |
| Complete race-enabled regression suite | `./scripts/verify-tests.sh` through `./scripts/verify-all.sh`; three full repetitions | PASS; 90.4% statement coverage |
| Final-review canonical rerun | `nix develop --no-update-lock-file path:/repo# --command ./scripts/verify-all.sh` on the corrected working tree, Nix 2.34.0 / Go 1.26.12, Linux AMD64 | PASS; all six gates, 90.4% coverage; security scans reported no vulnerabilities; documentation lint, links, strict site build, and Mermaid runtime staging passed |
| Go 1.26.2 compatibility | `GOTOOLCHAIN=local CGO_ENABLED=1 ./scripts/verify-native.sh` using the official Go 1.26.2 archive with its published SHA-256 verified | PASS on Linux AMD64 |
| Worker completion | Fifty managed Open/Close cycles each waited for that sink's `maintenanceDone` channel | PASS for tested worker exits; this did not independently measure process goroutines, descriptors, or native handles |
| Managed acquisition/close cost | `BenchmarkManagedOpenCloseOverhead`, five runs of 100 iterations, Go 1.26.12, Linux AMD64, Nix 2.34.0, four-CPU quota; manual median 25.215 µs/op, managed median 26.836 µs/op. Managed cases used 46 vs 39 allocations/op and about 550 additional bytes/op. | Measured descriptive startup/join cost only; not a steady-state or statistical claim |
| Bounded-storage exhaustion | The opt-in `TestBoundedStorageExhaustion` was skipped because this runtime did not provide a separately verified disposable bounded filesystem. Existing C5 bounded-storage evidence is unchanged. | NOT RUN for this milestone |
| Documentation | Markdown lint, local links, strict clean Zensical build, Mermaid runtime staging | PASS on the final documentation content |
| Vulnerability analysis on the earlier implementation run | `verify-security.sh` could not fetch `https://vuln.go.dev/index/modules.json.gz`; the configured proxy timed out. TLS verification remained enabled. | BLOCKED at that earlier revision; superseded by the successful final-review rerun above |
| Hosted acceptance before final-review corrections | PR #31 head `fe7405c3a3ba74cd6ad0b7906e4d7b49adf6a0db`, CI workflow [49301093116](https://github.com/DaniDeer/go-filesink/actions/runs/49301093116), CodeQL runs 49301082385 / 151693646930 | PASS on that earlier head: canonical quality, Go 1.26.2 Linux AMD64, native Linux ARM64, Windows AMD64, macOS ARM64, and CodeQL. Pages correctly skipped on the feature branch. This is historical evidence, not acceptance of the corrected head. |

The earlier implementation run did not complete all six canonical gates
because its vulnerability-feed request timed out. The final-review rerun
completed all six gates successfully, including both security scans. The Nix
environment was Nix 2.34.0 / Go 1.26.12 on Linux AMD64, kernel 6.18.64,
overlayfs, 4 CPUs, and a 4-CPU / 32-GiB cgroup limit. `flake.lock` remains at
SHA-256
`87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
The canonical release coverage target of 90% is met locally. On PR #31, the
first macOS run exposed a test fixture that had not resolved its temporary
directory symlink. The fixture now uses `filepath.EvalSymlinks`, matching the
established cross-platform test helper; the corrected macOS job passed on the
head recorded above. This qualification does not alter the historical v0.1.0
or C0–C6 evidence above; managed maintenance remains subject to CodeRabbit
completion and owner review.
