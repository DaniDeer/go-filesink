# Status — 2026-12-11

## GFS-07 checkpoint

- [PR #4](https://github.com/DaniDeer/go-filesink/pull/4) merged at
  `a1ff7fda4cc9631048f6ccf399409d9eb5df8808` from the approved head
  `710eef859fd5240542061331c106bf34ab3bc7bb` after
  [all five PR checks passed](https://github.com/DaniDeer/go-filesink/actions/runs/48845846916).
  [All five checks also passed on the merged revision](https://github.com/DaniDeer/go-filesink/actions/runs/48847341731),
  which is the base of `gfs-07-gzip`.
- `Maintain` reconciles interrupted gzip states even when new compression
  is disabled. With `Config.Gzip` enabled, it streams raw archives into
  an exclusive staging file, finishes the encoder, syncs the stage, and
  closes owned handles before publishing through a no-replace hard link.
  It verifies the archive identities before removing the staging and raw
  names, in that order.
- Recovery discards an isolated stage only while its verified raw file
  survives. A published archive alongside raw must match the raw bytes
  exactly through EOF, including gzip checksum validation and absence of
  trailing bytes and extra members. Decoding stops after the expected raw
  length plus a probe for excess bytes. Ambiguous and unrelated entries
  are preserved.
- Retention runs after successful recovery and compression and uses the
  size of each completed published archive. Compression stays synchronous
  and can block writers. It needs temporary disk space, and an error
  stops the pass before pruning. Native Windows sharing and read-only
  restrictions can leave a completed gzip next to the original raw file.
- The existing trusted-directory contract applies. The process-interruption
  tests run with the OS still alive and do not establish power-loss
  durability.

## Verification

- Regression-first tests reproduced rejection of the gzip option and failure
  to complete an interrupted publication. See the [acceptance matrix](ACCEPTANCE.md)
  for round-trip, recovery, fault injection, ordering, and native fixtures.
- All six canonical Nix gates passed locally on Linux AMD64 with Go 1.26.12.
  The race suite passed three times with no skips. Statement coverage was
  89.0%; the release target remains at least 90%. Linux and Windows build-context
  vulnerability scans reported zero reachable findings. The build, vet,
  and race suite also passed independently with Go 1.26.2 on Linux AMD64.
- Use the GFS-07 pull request's CI run for hosted platform acceptance.

The next checkpoint is GFS-07 PR review. GFS-08 awaits separate approval.
