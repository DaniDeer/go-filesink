# Status — 2026-12-11

## GFS-06 checkpoint

- [PR #3](https://github.com/DaniDeer/go-filesink/pull/3) merged at
  `1873f80e78b58ca0b7a621d36198cc4142285c6e` from the approved head
  `534a0a737d78954a251b26f6e95c165b45654fbb` after
  [all five hosted checks passed](https://github.com/DaniDeer/go-filesink/actions/runs/48831639338).
  This is the base of `gfs-06-retention`.
- GFS-06 implements synchronous, explicit `Maintain` for age, count, and
  published-byte limits. Zero disables each limit. Age uses the rotation
  timestamp and a single clock sample. Age-expired archives are removed
  first, then the oldest remaining sequences are pruned until both capacity
  limits fit. Published bytes are the logical length of the completed raw
  or gzip file. The active file, unrelated entries, and temporary files are
  excluded.
- Maintenance validates store ownership, rejects ambiguous layouts before
  pruning, and checks active and archive identities before removal. A lone
  published gzip name can be counted as an existing completed archive.
  Unfinished compression stops the pass for later reconciliation. This
  milestone adds no compression and rejects `Config.Gzip`.
- Each removal unlinks one verified archive and then removes its empty
  directory. A failure stops the pass and preserves completed progress.
  A subsequent maintenance pass or reopen can remove an empty reservation.
  At the namespace cap, maintenance can prune eligible entries to free
  slots. Unknown entries count toward the cap and are preserved. A scan
  beyond the cap fails and requires operator inspection.
- Rotation, no-replace archive publication, and terminal lifecycle rules
  remain in force. Maintenance is serialized with writes and rotation.
  Trusted-directory ownership is a prerequisite. Interruption recovery
  covers process exit with the OS running.

## Verification

- Regression-first tests initially failed because retention was absent.
  See the [acceptance matrix](ACCEPTANCE.md) for policy, fault, capacity,
  and process-interruption fixtures. Hosted results are separate from
  local verification.
- All six canonical Nix gates passed on Linux AMD64 with Go 1.26.12.
  The race suite passed three times with no local skips, and statement
  coverage was 89.9%. Linux and Windows build-context vulnerability scans
  reported zero reachable findings. The Go 1.26.2 build, vet, and race
  suite passed independently on Linux AMD64.

The next checkpoint is GFS-06 PR review. GFS-07 awaits separate approval.
