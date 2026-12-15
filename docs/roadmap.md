# Roadmap and current status

## Standalone releases

v0.1.0 is published and qualified within the scope in the
[qualification record](qualification.md). Its tag points to
`2952a873c7ac999bd4e395ba689e0928c551303b`, tree
`5794587d9096b43695637c0796fc34811b6cf0e7`; final qualification and Pages
passed in [workflow 49272076851](https://github.com/DaniDeer/go-filesink/actions/runs/49272076851).

v0.2.0 is published. Its tag points to
`f2f037f0eb8cb5232137b9a3bf565fb17e1eac2d`, tree
`f2a1ce21dd9f11b2ef8a20e09ef9c932af28a81a`. Main workflow
[49338649512](https://github.com/DaniDeer/go-filesink/actions/runs/49338649512)
passed canonical quality, Go 1.26.2 compatibility, all three native checks,
and GitHub Pages deployment. The owner-approved consumer and distribution
acceptance is recorded in [qualification](qualification.md); release details
are in the [release record](release.md).

## GFS-E04: go-logx integration design

The design is at owner review. Integration decisions remain outstanding. The
pinned go-logx `QUALITY.md` is authoritative for LF01–LF10; the draft maps
those requirements without duplicating them in
[`integration/go-logx.md`](integration/go-logx.md). Managed maintenance is
now available in go-filesink; the consumer still must choose its cadence,
buffering, error observation, and shutdown policy.

## GFS-E05.2: managed maintenance

Implemented and merged by PR #31 at head
`0eaaf497c99a215ee9ea0b9a7bef43cb4dd5880e`; merge commit
`39821522f358bb6b7cb389ff110070f13ba525f4`. The accepted design retains
manual `Open`, one `Sink` owner, periodic-only fixed-delay scheduling, and
the existing Alternative C synchronization. Hosted checks and Pages passed.
See the [qualification record](qualification.md).

## GFS-E06: structured error architecture

Owner accepted the existing idiomatic Go error contract for v0.2.0: existing
sentinels, standard-library path/filesystem errors, native causes, wrapping,
and `errors.Join`. No typed error API, sentinel taxonomy, or stable operation
enumeration is added. Operation classification and observer/statistics designs
remain deferred until concrete consumer requirements are established.

## GFS-E07.2–E07.4: record integrity and buffered delivery

The E07.1 recommendation to retain direct delivery was superseded by the
owner's explicit authorization to develop optional record integrity and
segment-aware buffering. PR #36's unreleased candidate adds opt-in
`WriteModeRecord`, bounded `Config.Buffer`, `Flush`, and
`DeliveryDiagnostics` while preserving zero-value direct stream delivery.
Candidate APIs and examples are not part of published v0.2.0. Standalone
acceptance, native hosted qualification, and any v0.3.0 publication remain
subject to PR review and separate owner release approval.

The direct-versus-candidate microbenchmark evidence and its limits are in
[performance](performance.md). The latest local acceptance matrix is in
[qualification](qualification.md); pending hosted checks are identified
there. Buffered acknowledgment is memory acceptance, not durability, and
record rollback is in-process only.

## GFS-11: integration implementation

Not started. Proceed after the E04 owner decisions. It does not require new
standalone library features as a prerequisite. go-filesink does not modify
go-logx or hyperv-connect.

## Deferred research

These issues remain deferred pending concrete consumer requirements:

- [#25 Inventory and reservation scalability](https://github.com/DaniDeer/go-filesink/issues/25).
- [#26 Operational statistics](https://github.com/DaniDeer/go-filesink/issues/26).
- [#27 Time-based rotation](https://github.com/DaniDeer/go-filesink/issues/27).
- [#28 Sustained maintenance and storage pressure](https://github.com/DaniDeer/go-filesink/issues/28).
- [#33 Operation observer](https://github.com/DaniDeer/go-filesink/issues/33).
- [#34 Stable operation and failure classifications](https://github.com/DaniDeer/go-filesink/issues/34).

Large archive inventories can increase maintenance validation cost. Future
profiling and workload qualification should use real consumer requirements;
no latency, fairness, convergence, or physical storage-quota guarantee is
implied. See the [performance characterization](performance.md).
