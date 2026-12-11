# Status — 2026-12-11

## GFS-03 and GFS-04 checkpoint

- GFS-01 and GFS-02 were accepted. [PR #1](https://github.com/DaniDeer/go-filesink/pull/1)
  merged at `0f9b17ea56e4385bb2168d54ee0bf8ea387b94a6` after all five hosted CI
  jobs passed. Hosted Codespaces runtime validation remains outstanding.
- Development branch `gfs-03-04-core` starts at that merge. GFS-03 implements
  configuration checks, trusted regular-file acquisition, exclusive create,
  identity verification, and append without changing existing permissions.
  New Unix files request mode `0600` subject to umask. Windows uses inherited
  ACLs and drive-letter paths. Device namespaces and ambiguous Windows
  path syntax are rejected.
- GFS-04 implements `Open`, `Write`, `Sync` and terminal, repeatable `Close`
  with one lifecycle mutex. Partial writes report their accepted count and
  preserve the native error. File close and sync failures remain observable.
- Acquisition assumes a caller-controlled parent directory and one writer
  across aliases. The validation checks known file types and identities.
  It cannot guarantee safety against concurrent external path manipulation.
- The [approved roadmap](ROADMAP.md) places rotation, archive publication,
  and rotation-specific recovery in GFS-05. Positive rotation and retention
  settings and enabled gzip return `fs.ErrInvalid` before acquisition at this
  append-only checkpoint. Retention and compression remain GFS-06 and GFS-07.

## Validation

- Test-first runs failed on the missing acquisition and lifecycle entry
  points. Focused Linux tests then passed with the race detector. The GFS-03
  tests cover collisions, identity changes, permissions and cleanup faults.
  GFS-04 tests cover partial writes, serialized cleanup, concurrent records,
  and termination after synchronization with the OS still running.
- All six canonical Nix gates passed on Linux AMD64 with Go 1.26.12.
  The race suite ran three times without local skips. Statement coverage was
  93.2% for the current package. Linux and Windows build-context vulnerability
  scans reported zero reachable findings. The Go 1.26.2 Linux AMD64 build,
  vet, and race suite also passed independently.
- The existing native workflow runs these tests on Linux AMD64/ARM64, Windows
  AMD64 and macOS ARM64. Hosted outcomes for this branch are separate from
  local evidence. The first Windows run exposed lazy file ID resolution in
  Go's Windows `Lstat` result. Acquisition now resolves the ID before opening
  for append. The replacement regression checks that the rejected handle
  closes and that both files retain their bytes. Broader Windows ACL and
  reparse-point qualification and all rotation acceptance checks remain
  outstanding.

See the [acceptance matrix](ACCEPTANCE.md) for traceability. The next
implementation milestone is GFS-05, after review and approval.
