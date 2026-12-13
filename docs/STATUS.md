# Status — 2026-12-13

## Current standalone architecture acceptance

The owner accepted C6 and selected Alternative C as the final standalone
go-filesink architecture on 2026-12-13, within the qualification scope in
`docs/ACCEPTANCE.md`. C6 PR #16 head
`eeb6eea2bfd05f41a48e8899db6dff3725a5bc35` passed all five hosted checks in
workflow `49102557891`; it merged as `15f551e64a3d0dbb89eed1273c2b038e5db2adfa`
with tree `447180aab3f61197ff8fffcf1f9d14d02dc74a61`. Merged-main workflow
`49103380706` passed all five checks. Local vulnerability-feed access timed
out through the configured proxy, with TLS verification intact; hosted
canonical validation passed. This does not qualify native performance beyond
Linux AMD64 or establish bounded latency, fairness, a continuous storage
quota, power-loss durability, or a bounded shutdown time. The high-backlog
inventory/reservation scan cost remains documented. Consumer integration and
consumer production acceptance are separate from standalone acceptance.

GFS-E04 design is complete and at owner review; integration decisions remain
outstanding. The verified go-logx main baseline is commit
`3036ba971ee451dda34093f9a50685118740b299`, tree
`10243d142a82d1b7fa423e9febab8ca75c98bf44`; it follows lifecycle and
diagnostics commit `bb50e989a1b8fe7e228b1a64a5f3d006add88cfc` and is the MIT
license commit. LF01–LF10 definitions and reassessment are maintained in the
pinned go-logx [QUALITY.md](https://github.com/DaniDeer/go-logx/blob/3036ba971ee451dda34093f9a50685118740b299/QUALITY.md).
No go-logx source is modified. GFS-11 remains unstarted; release publication
requires separate owner approval.

## C5 correctness acceptance — local evidence

- C4 was merged through PR #14. Accepted head
  `5131e7215f85bbae7f7521157a64a224537e18b9` has tree
  `a88f74b858bef8f7fc4e911a16a15c74ec4e67de`; main merge commit is
  `b58f5cda2feaf03ffc1a486388d689d5d513e3fe` with the same tree. Merged-main
  workflow `49035522937` passed Canonical Quality Gate, Go 1.26.2
  Compatibility, Linux ARM64, Windows AMD64 and macOS ARM64.
- C5 branch `gfs-c5-correctness-native` starts at that verified main commit.
  PR #15 head `8c910f247b7217efc3a8b71c026c610ad8190026` passed all five
  hosted checks in workflow `49039489679`. Storage-test follow-up commit
  `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five checks in
  workflow `49089950747`: Canonical Quality Gate, Go 1.26.2 Compatibility,
  native Linux ARM64, Windows AMD64 and macOS ARM64. Production source,
  dependencies, Nix tooling, devcontainer and CI remain unchanged.
- On the actual mounted `/repo` checkout, Nix 2.34.0 / Go 1.26.12
  (`GOTOOLCHAIN=local`, Linux AMD64), 14 deterministic lifecycle, streaming,
  terminal-failure and retention tests passed `go test -race -count=100`.
  The concurrent-progress interruption, structured-logging and lifecycle
  resource regressions passed race x3. The complete race suite passed x3.
  The six canonical gates passed; coverage is 90.2%, with the opt-in bounded
  storage test skipped by default in the canonical run, zero lint findings,
  no vulnerabilities reported in native or Windows scan contexts, and 14
  Markdown files linted with zero
  errors. Local-link validation passed. `flake.lock` SHA-256 is unchanged at
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- The Linux-only opt-in bounded-storage test requires both a mount path and
  `GO_FILESINK_C5_BOUNDED_TMPFS_PRIVATE_ACK=private-disposable-verified`.
  Capacity and emptiness are not proof of isolation; the operator must
  independently verify the mount is private and disposable. The canonical
  run used the existing development container's private 64 MiB `/dev/shm`
  tmpfs for append and stage cases. It verified and restored all free space.
  The test requires the explicit acknowledgment and skips the metadata
  subtest unless a small verified inode count is supplied.
- Actual bounded metadata exhaustion passed in a separate rootless container
  using the same pinned image digest, `--network none`, private IPC,
  `Privileged=false`, dropped capabilities, no-new-privileges, read-only root,
  128 MiB memory, one CPU, 32-process limit, and a private tmpfs mounted at
  `/bounded` with `size=16m,nr_inodes=128`. Before execution,
  `docker inspect`, `statfs` and `/proc/self/mountinfo` confirmed those limits;
  the mount started empty with 127/128 inodes free. A 128-inode bounded filler
  created 120 owned files to reach zero free inodes. Manual rotation returned
  native `ENOSPC` through `errors.Is`, did not set `ErrFailed`, and preserved
  active file identity/bytes plus the existing archive inventory. A
  threshold-triggered write returned zero bytes with native `ENOSPC` and
  preserved the same evidence. An append remained usable. Removing only the
  test-owned fillers allowed rotation, maintenance, Close, reopen, maintenance
  and Close to succeed with exact archive bytes and inventory. The tmpfs
  returned to 127/128 free inodes and all 16 MiB free; the container and
  temporary test binary were removed.
- The actual partial append accepted a positive prefix: **524,288 of
  2,097,140 bytes** before native `ENOSPC`; the test checks and logs the
  positive count and exact accepted-prefix bytes. The deterministic 4 MiB
  incompressible archive also produced native stage `ENOSPC`, preserved raw
  bytes, and compressed successfully after filler removal. These results
  qualify the tested Linux tmpfs only. Cleanup/unlink-specific actual ENOSPC
  and behavior on other filesystem families remain unqualified; injected
  rotation and cleanup failures remain separate evidence.
- `TestTerminalRotationFailureDuringSuccessfulCompression` verifies no
  publication or cleanup after a successful stream when terminal failure is
  published. The recovery-comparison cases verify exact comparison can finish
  before terminal failure and that independent terminal and read errors stay
  discoverable. `TestCompressionInterruptionAfterConcurrentActiveProgress`
  interrupts after Write, Sync and Rotate progress during streaming; two
  subsequent reopen/Maintain cycles verify active bytes, archive bytes,
  inventory and completed archive identity. The result is process-interruption
  evidence only; it does not claim power-loss durability.
- The first quality-gate attempt found gosec issues only in test harness code;
  path and conversion checks were narrowed, the child executable was pinned to
  `os.Executable`, and deterministic non-compressible fixture bytes replaced
  `math/rand`. The rerun passed the full code/security gates. No production
  defect was demonstrated and no production implementation was changed.
- Review of C4/C5 blocking tests found the stream barriers use `t.Cleanup` to
  release channels, shared `awaitSignal`/`awaitValue` helpers with 5-second
  test watchdogs, and subprocess interruption tests with 30-second contexts.
  The new inode fixture has a 1,024-entry hard cap, registers filler and
  directory cleanup before exhaustion, and limits the executed configuration
  to 128 inodes. No arbitrary sleeps or production timeout guarantees were
  added.
- Workflow `49039159112` was triggered on PR #15 head
  `54eee3424ce6d41ade10f286b14beb33a545d68d`. At the latest check, Canonical
  Quality Gate, Go 1.26.2 Compatibility and Windows AMD64 were in progress;
  Linux ARM64 and macOS ARM64 were queued. No final-head hosted result is
  claimed yet. Native runtime behavior is only locally exercised on Linux
  AMD64. C6 and final owner review remain separate requirements before
  Alternative C production acceptance.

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
- At the initial C2 checkpoint, focused lifecycle, active/store identity,
  reservation classification and release tests passed with
  `go test -race -count=100` (14 tests). The full suite passed with
  `go test -race -count=3 ./...`; Linux reported no skips.
- `nix develop --no-update-lock-file path:/repo# --command
  ./scripts/verify-all.sh` passed all six gates: infrastructure and locked flake
  checks, Go formatting/imports, module/build/vet/windows-vet/lint, race tests
  and coverage, native plus Windows-context vulnerability scans, and Markdown
  and local-link validation. Coverage is 89.2%; the 90% release target remains
  open and no numeric CI threshold or coverage-only test was added. Extended
  lint reported 0 issues; vulnerability scans reported no findings; 14 Markdown
  files linted with 0 errors; local links had 88 OK, 0 errors and 13 excluded.
- Validation ran on Linux AMD64 only. Native Windows AMD64, Linux ARM64 and
  macOS ARM64 acceptance is delegated to hosted PR checks and is not claimed
  locally. The original C2 head passed all five checks in run `49015693820`;
  owner review then requested the focused corrections below.

## C2 focused review corrections

- R01 separates in-memory terminal-health checks from identity validation.
  Ordinary `Write` and `Sync` retain `activeMu` serialization and briefly check
  health under `storeMu` without path or handle identity calls. Tests instrument
  active-handle `Stat` and verify normal operations do not invoke it. Rotation,
  maintenance and destructive namespace boundaries retain identity checks.
- R02 makes rotation close ownership explicit. Identity mismatch cleanup closes
  the still-owned active handle once and preserves any close error in the
  terminal `ErrFailed` cause. `failRotation` no longer clears an arbitrary live
  handle; already consumed handles are set nil, so `Close` does not double-close
  them. Tests verify bytes, cleanup count, error causes and independent cached
  `Close` outcome.
- R03 passes reservations through every rotation allocation/retry scan and
  removes redundant full scans. `Open` reuses the verified recovery inventory
  after cleanup, then checks the saved root and marker identities rather than
  rescanning the entire store. Allocation validates the current store snapshot
  at each attempt and initializes root/marker identities when it creates the
  root.
- R04 maintenance validates the current store-published active identity under
  `storeMu` at entry and namespace mutation boundaries. It does not derive a
  one-time identity snapshot from the active handle for later checks; it also
  does not depend on active-handle `Stat` for store validation.
- R05 requires every live reservation to match an observed segment, including
  path, root, marker, segment, raw, stage, published identities and phase.
  Missing roots, segments or reserved entries, empty segments, replacements and invalid
  layouts return errors without adopting or deleting evidence. Valid prepared,
  streaming, recovering and published states remain live and count toward
  namespace capacity and sequence allocation. The raw identity is cleared from
  a reservation only after successful raw unlink, so the final published-only
  live state is represented accurately.
- R06 added focused tests for normal-write cost boundaries, terminal handle
  cleanup, root/marker and archive identities, reservation states and allocation
  accounting, including rejection of missing stage evidence and unknown
  reservation phases. Coverage is 90.6% on Linux AMD64; the 90% target is met through
  behavioral tests. No coverage-only threshold or production dependency was
  added.
- Lifecycle regressions now hold `storeMu` as a deterministic filesystem-work
  barrier after synchronously reserving admission. This preserves C1 single
  flight, queued rejection, Close drain and progress assertions without using
  handle `Stat` as the barrier or relying on goroutine scheduling. Focused tests
  passed under `-race -count=100`; the full race suite passed with three
  repetitions. Linux reported no skips.
- The canonical command
  `nix develop --no-update-lock-file path:/repo# --command
  ./scripts/verify-all.sh` passed all six gates inside the mounted Nix 2.34.0
  runtime with Go 1.26.12 and `GOTOOLCHAIN=local`. It used a temporary Git
  safe-directory file for `/repo` and forwarded current session proxy settings;
  TLS verification remained enabled. Coverage was 90.6%, lint reported 0
  issues, native and Windows vulnerability scans found none, 14 Markdown files
  had 0 lint errors, and local links had 88 OK, 0 errors and 13 excluded.
- Local execution was Linux AMD64 only. All five hosted checks must pass on the
  corrected PR head before C2 owner acceptance. C2 retains full filesystem
  serialization; C3 and C4 remain unimplemented.

## Release status

**NOT RELEASE READY for public distribution.** MIT terms are present in the
repository, but separate owner approval is required for release publication.

## C2 final merged acceptance

- PR #12 merged approved head
  `4fb3249d88791d5424bc969238de8817ec6ebe73` with tree
  `48dee5bb8b0e72b3f77d6b18a552435b4d0ad815`. Remote main is merge commit
  `a3def0aefa8e646b53ea69c162fee2ec53700341` with the same tree. Merged-main
  workflow `49022391017` passed all five checks.
- C2 retains full filesystem-operation serialization. C3 starts from this
  merged baseline and does not activate concurrent streaming.

## C3 finite maintenance and retention

- C3 was developed on `gfs-c3-finite-maintenance`, based on the then-current
  merged main `a3def0aefa8e646b53ea69c162fee2ec53700341`. PR #13 was accepted
  at head `69b69307690f65ab73f15b99661f44290ce509ed`, tree
  `ba0a818814c5106aa296293413cf0b428180fdbc`, and merged at
  `c0e5121baeb6df3a8e174266b259cff582645777`. All five PR checks and the five
  merged-main checks in workflow `49027575153` passed.
- C3 captures one pass clock and a finite work set of verified segment and
  archive identities. Recovery can hand the same identity to compression;
  later inventory entries are never adopted into the transform set. A separate
  final inventory is validated after transformations. Retention accounts for
  each completed archive once, applies age first by sequence and then the
  newest-fitting sequence suffix, stops at required ineligible entries, and
  assesses limits after completed deletions. Gzip-enabled raw archives outside
  the initial set count but are not deletion-eligible; gzip-disabled raw
  archives are ordinarily eligible. `ErrRetentionUnsatisfied` is nonterminal
  and distinct from native, ambiguous-layout and terminal active errors.
- At its accepted milestone, C3 retained full serialization through recovery
  and compression and held both locks for final retention. C4 below changes
  only the streaming boundary; C5/C6 acceptance and final owner review remain
  outstanding.
- Canonical runtime: mounted rootless/non-privileged Nix container
  `filesink-gfs02-nix`; Linux AMD64, Nix 2.34.0, Go 1.26.12,
  `GOTOOLCHAIN=local`. `flake.lock` SHA-256 remained
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- The expanded C3 policy, ownership and lifecycle regression selection passed
  with `go test -race -count=100`; the complete race suite passed with
  `go test -race -count=3 ./...`. Linux reported no test skips. The canonical
  command `nix develop --no-update-lock-file path:/repo# --command
  ./scripts/verify-all.sh` passed all six gates after using a temporary Git
  safe-directory file for `/repo` and forwarding current session proxy
  settings. TLS verification remained enabled. Coverage is 90.0%, meeting the
  release target. Extended lint reported zero issues; native and Windows
  vulnerability scans found no vulnerabilities; 14 Markdown files had zero
  lint errors; local links had 88 OK, zero errors and 13 excluded.
- At the C3 stop point, local execution covered Linux AMD64 only; the then-open
  PR required hosted native checks before owner review. C4 was not authorized
  until the owner later accepted and merged C3; C5, C6, GFS-E04 and GFS-11
  remain separate milestones.

## C4 concurrent maintenance — current implementation

- C3 PR #13 was merged at `c0e5121baeb6df3a8e174266b259cff582645777`; its tree
  is the accepted `ba0a818814c5106aa296293413cf0b428180fdbc`. Merged-main
  workflow `49027575153` passed all five checks. C4 branch
  `gfs-c4-concurrent-maintenance` is based on that verified main revision.
  Local implementation commit is `5ed34f9822b851e3077efa11400201a2f11d5506`,
  tree `8935095046d0cb33e211ddc26d9ce3827d1e19d1`.
- C4 changes maintenance to use store-only identity, setup and commit phases.
  Long compression and published-gzip comparison run without `activeMu` or
  `storeMu` after registering a live reservation and opening verified handles.
  Rotation remains a complete `activeMu -> storeMu` transaction. Newly
  rotated raw archives do not extend the finite transform set but enter the
  final retention inventory. Final inventory, planning, deletion and policy
  assessment remain one continuous `storeMu` transaction.
- Deterministic barrier tests cover Write, Sync and Rotate progress during
  blocked compression and recovery comparison; multiple rotations during a
  finite pass; final-inventory eligibility; terminal rotation failure and
  independent errors during streaming; ambiguous stage replacement evidence;
  reservation/handle cleanup; and Close draining with queued Maintain
  rejection. The focused C4 selection passed under race detection with 100
  repetitions using `go test -race -count=100 -run
  "TestWriteCompletesWhileCompressionStreamIsBlocked|TestActiveOperationsProgressDuringCompressionAndRecovery|TestFiniteMaintenanceAllowsMultipleRotationsAndRetentionBarrier|TestGzipDisabledLaterRawIsRetentionEligibleDuringRecovery|TestTerminalRotationFailureDuringStreamPreservesEvidenceAndCauses|TestCompressionPreservesAmbiguousStageReplacement|TestRecoverySetupFailureClosesRawAndReleasesReservation|TestRecoveryPreservesReplacementBeforeCommit|TestCloseDrainsStreamingMaintenanceAndRejectsQueuedMaintain"
  ./...`. The complete race suite passed with
  `go test -race -count=3 ./...`; Linux reported no test skips.
- The canonical command
  `nix develop --no-update-lock-file path:/repo# --command
  ./scripts/verify-all.sh` passed all six gates on the actual mounted checkout
  using Nix 2.34.0 and Go 1.26.12 (`GOTOOLCHAIN=local`). The container run used
  a temporary Git safe-directory configuration for `/repo` and forwarded the
  current session proxy settings; TLS verification stayed enabled. Coverage
  was 90.1%, meeting the target. Infrastructure, formatting, code, tests,
  security and documentation gates passed. Extended lint found 0 issues;
  native and Windows vulnerability scans found no vulnerabilities; 14
  Markdown files had 0 lint errors and local links had 89 OK, 0 errors and 13
  excluded. `flake.lock` SHA-256 remained
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- At the C4 local checkpoint, hosted checks were pending. PR #14 subsequently
  passed all five checks and merged to main; the new C5 record above reports
  the merged-main workflow. C4 retains contention during scans, setup, publication, cleanup and final
  retention. It makes no fairness, cancellation, bounded-latency, bounded
  shutdown, continuous-quota or power-loss claim. C5 native/resource
  acceptance and C6 characterization remain outstanding. Local execution is
  Linux AMD64 only; Windows AMD64, Linux ARM64 and macOS ARM64 require hosted
  validation for this branch's C5 checks.

## C5 final storage qualification follow-up

- The initially reviewed PR #15 head `8c910f247b7217efc3a8b71c026c610ad8190026`
  passed all five checks in workflow `49039489679`. Storage-test follow-up
  commit `5291ca01d2a614980592bfa67d57b71e59408cee` passed all five checks in
  workflow `49089950747`: Canonical Quality Gate, Go 1.26.2 Compatibility,
  native Linux ARM64, Windows AMD64 and macOS ARM64. This is native evidence
  for those runners, not for all filesystems.
- The managed Docker daemon was rootless. A separate disposable container
  used the existing pinned image digest with no network, private IPC, a
  read-only root, dropped capabilities, no-new-privileges, 128 MiB memory,
  one CPU, a 32-process limit, and private `/bounded` tmpfs at 16 MiB and 128
  inodes. Before testing, `docker inspect` reported `Privileged=false` and
  the expected isolation/resource settings; `statfs` showed 4,096 free
  4-KiB blocks and 127/128 free inodes; `/proc/self/mountinfo` confirmed
  `size=16384k,nr_inodes=128`. The mount was empty before and after the test.
- The complete `TestBoundedStorageExhaustion` run in that container passed:
  native append `ENOSPC` accepted 524,288 of 2,097,140 bytes and verified the
  exact accepted prefix; gzip-stage `ENOSPC` preserved raw data and succeeded
  after release; metadata exhaustion created 120 test-owned filler files and
  produced native rotation `ENOSPC`. Both manual and threshold-triggered
  rotation failures preserved active identity/bytes and archive inventory;
  the threshold write accepted zero bytes. A later append remained usable.
  Releasing fillers permitted rotation, Maintain, Close, reopen, Maintain and
  Close with exact archive contents. Container and binary were removed.
- The six canonical gates passed on the actual mounted checkout with Nix
  2.34.0 / Go 1.26.12 / Linux AMD64 / `GOTOOLCHAIN=local`, using
  `nix develop --no-update-lock-file path:/repo# --command
  ./scripts/verify-all.sh`. Coverage is 90.2%. Infrastructure, formatting,
  code, race/coverage, security and documentation gates passed; lint found
  zero issues; native and Windows-context vulnerability checks found none;
  14 Markdown files had zero errors and local links had 92 OK, zero errors.
  The opt-in bounded-storage test was unset and skipped by default in this
  complete run. A separate race-enabled opt-in run on the private development
  `/dev/shm` passed append and stage checks and skipped the metadata subtest
  because it has millions of inodes; metadata passed separately in the
  128-inode container. `flake.lock` SHA-256 remains
  `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`.
- The blocking-test review found channel barriers register cleanup release
  functions; shared waits have 5-second watchdogs and subprocess interruptions
  use 30-second contexts. Inode filler creation is capped at 1,024 entries
  and only executed with a verified 128-inode tmpfs. No arbitrary sleeps or
  production changes were introduced.

## C6 performance and resource characterization — 2026-12-13

- Verified merged C5 baseline: main merge commit `ce9aa95e221b2191e89c45a655a30a0451d8c4a5`, tree `4900966039988e84be56fc2e9ee88d0a1fd8534f`, equal to accepted PR #15 head `0229af8ec05722f490cc5e129fe2b641f1b86474`. C5 hosted workflow `49090742272` passed all five checks.
- Alternative A is commit `1967302ef97bb96c71a90aa9104a32a60843f774`, tree `9fe0db8950f343353e34df9478a87f4bba6c056c`. C6 used isolated source snapshots and a standard-library-only benchmark module; no third-party comparison dependency was added to the production graph.
- Measurements used the actual mounted Nix runtime: Linux AMD64, kernel 6.18.64, Nix 2.34.0, Go 1.26.12, `GOTOOLCHAIN=local`, `GOMAXPROCS=4`, four-CPU cgroup quota, 32 GiB memory limit and OverlayFS. `flake.lock` remains unchanged.
- Five repetitions covered append and `slog` matrices (512 B/1 KiB/4 KiB, 1/4/16 producers, buffered/unbuffered); three covered compression, recovery, open-loop and sustained cases. Producer-free memory sweeps used three fresh processes per 8/25/100 MiB and compressibility case. Inventory scaling was descriptive single-run evidence.
- Matched 100 MiB open-loop compression runs show write progress during streaming for C while A calls wait for synchronous maintenance. All offered requests were accepted by C in the exercised cases; archive and accepted-record integrity checks passed.
- C had mixed normal Write overhead, near A in many smaller/low-producer cells and slower in several cells. No production defect or optimization case was established. No numerical latency threshold was approved.
- Corrected sustained runs showed increased throughput for C with one sink and similar aggregate throughput with three sinks. One C single-sink repetition intentionally pruned older records under the five-backup policy; record reconstruction preserved contiguous surviving producer sequences.
- High archive-count and transformation scans are the main measured limitation: C showed materially higher single-run pass time as inventories and work sets grew. Avoid large archive backlogs; profile before proposing changes. Detailed comparative values remain in the private report.
- Producer-free 100 MiB streaming in fresh processes retained about 2–3.5 MiB live heap, with process high-water RSS around 8–9 MiB in tested cases. The measurement does not cover kernel cache or establish a universal total-memory bound. Temporary disk needs include simultaneous raw and gzip stage; incompressible 100 MiB data requires about 100 MiB stage space in addition to raw and concurrent active writes.
- The full private report, raw JSONL, environment, manifest and checksums remain at `/workspace/gfsc6-private` and are not committed. Public summary and methodology are in `docs/CHARACTERIZATION.md`; a reproducible Linux harness is in `benchmarks/c6`. Historical exploratory runs remain retained and labeled superseded.
- C6 and standalone Alternative C acceptance: **ACCEPTED by the owner on 2026-12-13**, within the scope in `docs/ACCEPTANCE.md`. The high-backlog scan limitation remains documented. Phase-specific final-retention latency, native performance on Windows/macOS/ARM64 and long-term backlog convergence remain unmeasured. No power-loss durability claim.
- Local validation on this C6 candidate: infrastructure, formatting, static analysis, and race/coverage tests passed; the race suite had no failures and coverage was 90.9%. The opt-in bounded-storage test skipped by default. Documentation lint/local links passed separately. The six-gate wrapper reached security verification but `govulncheck` could not fetch `https://vuln.go.dev/index/modules.json.gz` through the configured proxy (`172.31.5.45:8080` connection timed out); a direct security-gate retry failed the same way. TLS verification was not disabled. Therefore the local six-gate run is incomplete, not locally green. The benchmark submodule passed `go test -mod=readonly ./...` and `go vet -mod=readonly ./...`; current and Alternative A harness smoke runs passed. `git diff --check` passed, and `flake.lock` SHA-256 remains `87226b507e2c572753dca129852f012e69359c1a18acb7f10dc617862537fee4`. No production source, dependencies, Nix tooling, devcontainer or CI files changed. PR #16 final head `eeb6eea2bfd05f41a48e8899db6dff3725a5bc35` passed all five hosted checks in workflow `49102557891`; it merged as `15f551e64a3d0dbb89eed1273c2b038e5db2adfa` and merged-main workflow `49103380706` passed all five. The local security gate was incomplete because the vulnerability feed timed out through the configured proxy, with TLS verification intact. The hosted canonical gate passed.
