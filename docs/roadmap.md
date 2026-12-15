# Roadmap and current status

## Published releases

v0.1.0 and v0.2.0 are published, qualified standalone Go module releases. Their
tag identities, module distribution evidence, and historical checks remain in
the [release record](release.md). The latest published version is v0.2.0.

## v0.3.0 candidate

The E07 record-integrity and buffered-delivery implementation was accepted and
merged through [PR #36](https://github.com/DaniDeer/go-filesink/pull/36).
Its reviewed head was `080f868885bd38734c852362cd1b2cba30b57c54`, tree
`7a35e87401f9ad80f8f51afa17a7c1bdd9ad801a`; merge commit was
`be6b63b16be93427c62cba01789f2a93badb3595`, tree
`7a35e87401f9ad80f8f51afa17a7c1bdd9ad801a`. The accepted implementation
adds opt-in record rollback, bounded segment-aware buffering, `Flush`,
`DeliveryDiagnostics`, and an optional delivery timer while preserving direct
stream behavior by default. Detailed revision-specific evidence and limits
are in the [qualification](qualification.md) and
[performance](performance.md) records.

The v0.3.0 candidate is on `main` but has not been published. The current
preparation baseline is `107f78811743a0940d4fb727cd4987f54844468f`, tree
`f6550647e06741ba9fdc0a314ef196f678907c05`. Its merged-main workflow
[49509792209](https://github.com/DaniDeer/go-filesink/actions/runs/49509792209)
passed canonical quality, minimum-Go compatibility, all three native jobs,
and Pages deployment. Publication still requires separate owner approval.
See [release preparation](release.md#v030-release-preparation-draft).

## Consumer integration

GFS-E04 go-logx integration design remains at owner review, with consumer
decisions outstanding. The authoritative LF01–LF10 requirements are linked
from the [integration draft](integration/go-logx.md). The standalone release
is independent of that integration decision. No go-logx or hyperv-connect
changes are included here.

GFS-11/GLX-06 consumer implementation has not started. It remains separate
work after the owner resolves E04; this standalone release preparation does
not authorize consumer changes.

## Deferred research backlog

Open issues are research inputs, not implementation authorization. Activate
them only when the stated consumer evidence and owner approval exist.

- [#25 Inventory and reservation scalability](https://github.com/DaniDeer/go-filesink/issues/25): profile full-inventory and reservation validation against an approved archive backlog. Record verification adds filesystem metadata work.
- [#26 Operational statistics](https://github.com/DaniDeer/go-filesink/issues/26): evaluate only concrete pull-snapshot requirements; existing delivery and maintenance diagnostics remain the bounded history APIs.
- [#27 Time-based rotation](https://github.com/DaniDeer/go-filesink/issues/27): caller-owned rotation remains available; no internal rotation scheduler is planned.
- [#28 Sustained maintenance and storage pressure](https://github.com/DaniDeer/go-filesink/issues/28): characterize service capacity, blocking active appends, long-duration/native resource behavior, and compression/recovery workloads from consumer assumptions.
- [#33 Operation observer](https://github.com/DaniDeer/go-filesink/issues/33) and [#34 stable classifications](https://github.com/DaniDeer/go-filesink/issues/34): remain deferred until a concrete consumer need exceeds standard Go error inspection and current diagnostics.
- [#38 Buffered boundary metadata and partial-drain compaction](https://github.com/DaniDeer/go-filesink/issues/38): measure the 8 KiB example buffer’s possible 8,192 integer boundaries and repeated small partial-consumption cost before considering optimization.

Current qualification limits include an E07 inode-exhaustion subtest skipped
because no safely bounded inode mount was available, incomplete extended native
resource/long-duration measurements, and unsupported broad repeated 8 MiB
compression/recovery performance measurements. Crash-safe record atomicity and
durable acknowledgment of buffered memory are outside the contract. These are
documented evidence gaps and workload candidates, not demonstrated release-
blocking defects. See [performance](performance.md) and
[qualification](qualification.md) for precise classifications.
