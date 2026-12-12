# Status — 2026-12-12

## Verified main and licensing

- C1 starts from accepted C0 main commit
  `1fe302517435dd7bd8677ca7cab41ead6e46f4b8`, tree
  `2e55807ccacc52910f7e83a417d45f2f5a34b2bd`, with `flake.lock` SHA-256
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- PR #10 merged this baseline after owner review. The MIT license and separate
  release-approval boundary remain unchanged.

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
  introduced.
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
  before C1 acceptance.

## Release status

**NOT RELEASE READY for public distribution.** MIT terms are present in the
repository, but separate owner approval is required for release publication.
