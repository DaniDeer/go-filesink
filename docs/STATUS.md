# Status — 2026-12-12

## Verified main and licensing

- C0 main commit was
  `1fe302517435dd7bd8677ca7cab41ead6e46f4b8`, tree
  `2e55807ccacc52910f7e83a417d45f2f5a34b2bd`, with `flake.lock` SHA-256
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- PR #10 merged that baseline after owner review. PR #11 merged C1 as commit
  `58351d56b31e55e2ce98c757ce354cbfeff169fd`; its tree is
  `4c50ed89238e7f9d800aafd9b92f8f872c00c2b6`, identical to the accepted C1
  head tree. Merged-main CI run `49012125139` passed. The MIT license and
  separate release-approval boundary remain unchanged.

## Historical GFS-09/GFS-10 evidence

The GFS-09/GFS-10 implementation, test, native-platform, security, coverage
and benchmark records remain in [RELEASE-READINESS.md](RELEASE-READINESS.md)
and [CHARACTERIZATION.md](CHARACTERIZATION.md), with their original tested
revisions and limitations. The PR #9 checks validate the license/documentation
branch and the merged main revision; they do not mean the historical GFS-09
measurements were rerun as C0 tests.

## C0 documentation candidate

- Alternative A is the implemented behavior. Alternative C is the approved,
  unimplemented target. C1–C6 remain separately authorized milestones.
- The C0 draft is documentation-only. It distinguishes baseline contracts,
  target concurrency rules, historical evidence, and future C acceptance.
- Local canonical validation cannot run in this Cloud environment: `nix` is
  absent and `/usr/bin/go` is not a Go SDK. The repository's locked flake,
  pinned toolchain and devcontainer configuration remain intact. No substitute
  Go executable is used as canonical validation. Hosted canonical validation
  is requested by the documentation PR.
- `git diff --check`, local Markdown-link checks, and Mermaid fence/source
  checks are run for this candidate. No production tests, native tests, or
  concurrency acceptance tests are claimed for C0. Mermaid rendering is
  reported separately if no renderer is available.
- At the time of C0, C1 had not started. GFS-E04 and GFS-11 have not started. No private E01–E03
  comparative or raw research is included in public documentation.

## C1 lifecycle admission

- Dedicated branch: `gfs-c1-lifecycle-admission`, based on the verified C0
  main tree above. C1 adds lifecycle admission, in-flight accounting,
  single-flight `Maintain`, queued-maintenance rejection, and a `Close` drain
  barrier. All filesystem operations still serialize under the existing
  operation mutex. No C2 store locks/reservations or public API changes were
  introduced in the C1 change.
- Regression-first evidence: `TestCloseStopsAdmissionAndDrainsAdmittedWrite`
  failed before the behavior change at the expected missing lifecycle-state
  barrier, then the complete test suite passed after implementation.
- Canonical runtime: Nix 2.34.0, Go 1.26.12, Linux AMD64, `GOTOOLCHAIN=local`.
  The focused `go test -race -count=3 ./...` passed. The canonical command
  `nix develop --no-update-lock-file path:/repo# --command ./scripts/verify-all.sh`
  passed all six gates: infrastructure, formatting, static analysis, tests,
  vulnerability verification, and documentation. Final coverage is 90.4%.
  The Linux run recorded no test skips; Windows/macOS/ARM64 native tests were
  not run in this Linux container and remain hosted acceptance work.
  Extended lint reported zero issues after two narrowly scoped gosec
  annotations for paths rooted in `t.TempDir`; native and Windows vulnerability
  checks reported no findings; Markdown lint and local-link validation passed.
- PR #11 was opened from this branch. Its initial hosted run is
  [49002595484](https://github.com/DaniDeer/go-filesink/actions/runs/49002595484);
  at this status update the canonical gate and Go 1.26.2 check are queued, and
  Linux ARM64, Windows AMD64 and macOS ARM64 jobs are running. Hosted acceptance
  and owner review remain pending. Fresh container provisioning is still
  unresolved; local verification used the previously qualified mounted Nix
  runtime.

## C1 focused review corrections

- Independent review of head `91abdd579601aa59167230e91b9b067d8bed120d`
  found that Linux ARM64 job `150723080918` failed because a `TryLock` failure
  was treated as proof that the lifecycle gate remained held, and macOS ARM64
  job `150723080973` failed because `t.TempDir` returned a path through
  `/var`, which the existing symlink-component validation correctly rejects.
- Corrections remove the scheduling-dependent lifecycle `TryLock` assertions,
  use the existing `testDir` helper to resolve test-owned temporary paths, and
  provide cleanup for blocked test fixtures. The existing operation-mutex
  assertion remains barrier-controlled around a blocked write.
- The C1 condition-variable loop no longer broadcasts when waiters arrive or
  wake. Notifications follow maintenance-slot release, transition to closing,
  and completion of admitted work. The test-only
  `maintainWaiters` field was removed. Close cleanup errors are collected under
  operation serialization and published with the closed state under `lifeMu`.
- New blocked-stat tests cover multiple Maintain callers progressing after the
  slot is released and returning `fs.ErrClosed` after Close begins. Focused
  lifecycle tests passed under race detection for 100 repetitions; the full
  race-enabled regression passed for three repetitions. All six local canonical
  gates passed on Linux AMD64 with Go 1.26.12 and Nix 2.34.0. Coverage is 90.3%;
  Linux recorded no test skips, lint reported zero issues, and native and
  Windows vulnerability scans reported no findings. The earlier hosted failures
  remain part of the acceptance history; final-head hosted results are required
  before C1's final hosted acceptance.

## C1 final merged acceptance

- PR #11 merged from `gfs-c1-lifecycle-admission` at
  `642013ba51b813af6d660ee609f283e4c0d9d1b0`; the merge commit is
  `58351d56b31e55e2ce98c757ce354cbfeff169fd`. All five PR checks passed on
  the reviewed head, and merged-main CI run `49012125139` passed. Hosted Linux
  ARM64 and macOS ARM64 failures from the initial review remain recorded above
  with their test-synchronization and path-fixture corrections.
- C1 remains the accepted lifecycle layer. C2 is now a separate implementation
  milestone. No production API change was part of C1.

## C2 archive ownership and coordination

- C2 branch `gfs-c2-archive-ownership` is based on merged-main commit
  `58351d56b31e55e2ce98c757ce354cbfeff169fd` and tree
  `4c50ed89238e7f9d800aafd9b92f8f872c00c2b6`. No production API, module
  dependency, toolchain, Nix, devcontainer, or CI change is in scope.
- `activeMu` owns the handle, path, accepted size, and full operation
  serialization. `storeMu` owns active identity and terminal health, root and
  marker identities, sequence allocation, and live transformations. Nested
  order is only `activeMu -> storeMu`; `Close` waits for lifecycle admission to
  drain, then closes the handle under `activeMu`. Both locks remain held through
  rotation and maintenance streaming; C4 concurrency is not enabled.
- Compression and gzip-recovery reservations track archive identities and
  phases. Matching scans classify them as live work, not abandoned recovery or
  retention candidates. Reservation release follows owned-handle cleanup on
  success and injected failures. Exact-byte, no-replace, interruption,
  retention, Windows-specific tests remain in the suite.
- Runtime preflight: rootless, non-privileged container
  `filesink-gfs02-nix` (ID `e422ec710f5814ac9494854819beed9d293fec0067aa74b289af694a30a687be`),
  image `nixos/nix@sha256:b9c9611c8530fa8049a1215b20638536e1e71dcaf85212e47845112caf3adeea`,
  mounted implementation checkout `/repo`; Nix 2.34.0, Go 1.26.12
  linux/amd64, `GOTOOLCHAIN=local`. `flake.lock` SHA-256 remained
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- Focused lifecycle, active/store identity, reservation classification and
  release tests passed with `go test -race -count=100` (14 tests). The full
  suite passed with `go test -race -count=3 ./...`; Linux reported no skips.
- `nix develop --no-update-lock-file path:/repo# --command
  ./scripts/verify-all.sh` passed all six gates: infrastructure and locked flake
  checks, Go formatting/imports, module/build/vet/windows-vet/lint, race tests
  and coverage, native plus Windows-context vulnerability scans, and Markdown
  and local-link validation. Coverage is 89.2%; the 90% release target remains
  open and no numeric CI threshold or coverage-only test was added. Extended
  lint reported 0 issues; vulnerability scans reported no findings; 14 Markdown
  files linted with 0 errors; local links had 88 OK, 0 errors and 13 excluded.
- Validation ran on Linux AMD64 only. Native Windows AMD64, Linux ARM64 and
  macOS ARM64 acceptance is delegated to the hosted PR checks and is not claimed
  locally. The C2 PR checks and owner review remain pending.

## Release status

**NOT RELEASE READY for public distribution.** MIT terms are present in the
repository, but separate owner approval is required for release publication.
