# Roadmap and current status

## Standalone releases

v0.1.0 is published and qualified within the scope in the
[qualification record](qualification.md). Its tag points to
`2952a873c7ac999bd4e395ba689e0928c551303b`, tree
`5794587d9096b43695637c0796fc34811b6cf0e7`; final qualification and Pages
passed in [workflow 49272076851](https://github.com/DaniDeer/go-filesink/actions/runs/49272076851).

v0.2.0 is in release preparation. Merged main
`39821522f358bb6b7cb389ff110070f13ba525f4`, tree
`9c29475bf0b2809befbfd97d15b06559af25d2f3`, includes managed maintenance
from PR #31. The merged-main workflow
[49316927289](https://github.com/DaniDeer/go-filesink/actions/runs/49316927289)
passed canonical, Go 1.26.2, all native checks, and Pages. This preparation
does not publish or tag v0.2.0; owner publication approval remains separate.
See [release readiness](release.md).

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

## GFS-11: integration implementation

Not started. Proceed after the E04 owner decisions. It does not require new
standalone library features as a prerequisite. go-filesink does not modify
go-logx or hyperv-connect.

## Deferred research

Large archive inventories can increase maintenance validation cost. Future
profiling and any further workload qualification should use real consumer
requirements; no latency, fairness, convergence, or physical storage-quota
guarantee is implied. Stable public operation classification and optional
observer/statistics APIs are also deferred until a concrete consumer need is
established. See the [performance characterization](performance.md).
