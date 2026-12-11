# Status — 2026-12-11

## GFS-08 checkpoint

- [PR #5](https://github.com/DaniDeer/go-filesink/pull/5) merged at
  `277e0f37517c4446a4dd3d64927101270e65dc12` from the approved head
  `1102fe8b91164eb543c29c236d57fc08f60c34b8`.
  All five checks passed on the [PR head](https://github.com/DaniDeer/go-filesink/actions/runs/48849253984/attempts/2)
  and the [merged revision](https://github.com/DaniDeer/go-filesink/actions/runs/48850768743).
  The merged revision is the base of `gfs-08-consumer-integration`.
- Independent JSON handlers exercise structured writes through `io.Writer`.
  The tests compare exact records and archive inventories across concurrent
  writes, automatic and manual rotation, explicit synchronization,
  compression, retention, close, and reopen.
- The [consumer guide](../README.md#use-with-structured-logging) documents
  configuration defaults and units, operation guarantees, caller-managed
  maintenance scheduling, cleanup and error handling. The implementation and
  public API remain unchanged.
- The [acceptance matrix](ACCEPTANCE.md#gfs-08-consumer-evidence) records
  error propagation, including errors from `Handler.Handle`, and the focused
  gzip recovery checks. A failed reader open or close preserves archive
  evidence and defers pruning. Existing process-interruption tests run with
  the operating system still alive. Power-loss durability remains unverified.

## Verification

- All six locked Nix gates passed locally with Go 1.26.12 on Linux AMD64.
  The full race suite passed three times with zero skips, including the
  append, rotation, retention, and gzip process-interruption tests.
  Statement coverage was 89.3%. The 90% release target remains open.
- Go 1.26.2 independently passed the Linux AMD64 build, vet, and three
  race-enabled repetitions. Linux and Windows build-context vulnerability
  scans reported zero reachable findings.
- Use the GFS-08 pull request's CI run for hosted platform acceptance.

The next checkpoint is GFS-08 PR review. GFS-09 awaits separate approval.
