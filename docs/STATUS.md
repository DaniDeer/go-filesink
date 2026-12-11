# Status — 2026-12-11

## GFS-05 checkpoint

- [PR #2](https://github.com/DaniDeer/go-filesink/pull/2) merged at
  `69f6a7c33dd076b412910b8169e8e1792e5ee02a` after
  [all five hosted checks passed](https://github.com/DaniDeer/go-filesink/actions/runs/48797866791).
  This is the base of `gfs-05-rotation`.
- GFS-05 adds `Rotate`, the `MaxBytes` pre-write threshold, `ErrFailed`,
  the versioned raw archive namespace, and recovery during `Open`.
- D4 uses same-filesystem, no-replace hard-link publication. After the old
  handle is synced and closed, rotation links the raw archive, verifies
  identities, unlinks the old active name, and creates a replacement
  exclusively. No overwrite or copy/truncate fallback is used.
- `Open` validates the namespace before recovering an empty reservation
  or a single verified active/raw alias. Unknown root entries are
  preserved. Invalid markers, ambiguous layouts, and states beyond the
  supported bounds require operator inspection.
- Rotation requires a trusted parent and a single owner. The sibling
  archive directory name must fit the filesystem's path limits. A definite
  archive component length error during lookup does not prevent opening a
  valid active file. Unix checks the component relative to its parent.
  Windows checks the parent volume's component limit before treating an
  invalid-name error as a length failure. The first rotation attempt
  returns the filesystem
  error before mutating the active file. An automatic trigger accepts zero
  bytes, and the same sink can still append writes that fit. Permission,
  ambiguous-state, and other recovery errors still fail acquisition. Some
  Windows sharing modes can block unlink. Recovery refuses to remove
  a read-only regular link on Windows to preserve the surviving file's
  attributes.
- Retention, gzip, and `Maintain` remain later milestones. With retention
  inactive, an archive store filled with valid segments requires operator
  action. Archive publication and active replacement are separate steps.
  File sync does not establish power-loss durability.

## Verification

- Test-first rotation tests initially failed at compile time because the
  rotation API was absent. Focused race tests now exercise threshold and
  manual rotation, faults, cleanup, and byte preservation. The subprocess
  tests cover interruption after root reservation, segment reservation,
  hard-link creation, unlink, and exclusive replacement. After the second
  reopen, they recheck the active bytes, archive bytes, and inventory.
- All six canonical Nix gates passed on Linux AMD64 with Go 1.26.12.
  The race suite passed three times with no local skips. Statement coverage
  was 88.6%. Linux and Windows build-context vulnerability scans found
  zero reachable issues. Go 1.26.2 build, vet, and race tests passed
  separately on Linux AMD64.
- Hosted platform qualification is tracked independently of the local
  results. See the [acceptance matrix](ACCEPTANCE.md) for the rotation cases.

The next checkpoint is GFS-05 PR review. GFS-06 awaits separate approval.
