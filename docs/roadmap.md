# Roadmap and current status

## Published releases

v0.1.0, v0.2.0, and v0.3.0 are published, qualified standalone Go module
releases. Their tag identities, module distribution evidence, and historical
checks remain in the [release record](release.md). The latest accepted release
is v0.3.0.

## Maintenance status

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

The v0.3.0 release is accepted for standalone use and ready for go-logx
integration. The project is in consumer-driven maintenance mode: defect
corrections, security updates, justified dependency maintenance, and separately
approved consumer-driven improvements are in scope. Release identity and
post-publication evidence are in the [release record](release.md#v030-release-record).

## Consumer integration

GFS-E04 go-logx integration design remains at owner review, with consumer
decisions outstanding. The authoritative LF01–LF10 requirements are linked
from the [integration draft](integration/go-logx.md). The standalone release
is independent of that integration decision. No go-logx or hyperv-connect
changes are included here.

go-logx GLX-06 integration remains separate work. This repository's release
does not authorize changes to go-logx or hyperv-connect.

## Deferred research backlog

Open issues are research inputs, not implementation authorization. Activate
them only when the stated consumer evidence and owner approval exist.

- [#25 Inventory and reservation scalability](https://github.com/DaniDeer/go-filesink/issues/25): profile full-inventory and reservation validation against an approved archive backlog. Record verification adds filesystem metadata work.
- [#26 Operational statistics](https://github.com/DaniDeer/go-filesink/issues/26): evaluate only concrete pull-snapshot requirements; existing delivery and maintenance diagnostics remain the bounded history APIs.
- [#27 Time-based rotation](https://github.com/DaniDeer/go-filesink/issues/27): evaluate a distinct rotation policy only if caller-owned `Rotate` is insufficient. Existing delivery and managed-maintenance timers do not schedule rotation; no internal time-based rotation trigger exists.
- [#28 Sustained maintenance and storage pressure](https://github.com/DaniDeer/go-filesink/issues/28): distinguish buffered delivery backlog (pending caller writes in the sink's bounded buffer) from archive-maintenance backlog (finite transformations and retention). Characterize both service capacities, their interaction, blocking active appends, long-duration/native resources, and compression/recovery using consumer workloads. Manual or managed maintenance does not drain the delivery buffer as a substitute for `Flush`.
- [#33 Operation observer](https://github.com/DaniDeer/go-filesink/issues/33) and [#34 stable classifications](https://github.com/DaniDeer/go-filesink/issues/34): remain deferred until a concrete consumer need exceeds method results, delivery and maintenance diagnostics, and standard Go error inspection. Include explicit/timed `Flush`, rollback and write outcomes, rotation side effects, and shutdown in any consumer evidence; avoid duplicating backend state.
- [#38 Buffered boundary metadata and partial-drain compaction](https://github.com/DaniDeer/go-filesink/issues/38): measure the 8 KiB example buffer’s possible 8,192 integer boundaries and repeated small partial-consumption cost before considering optimization.
- [#40 Explicit durability and synchronization policies](https://github.com/DaniDeer/go-filesink/issues/40): deferred design research for a concrete consumer durability requirement; distinguish file `Sync`, metadata and directory synchronization, process interruption, and power-loss claims.
- [#41 Crash-resilient record delivery and persistent recovery](https://github.com/DaniDeer/go-filesink/issues/41): deferred architecture research for a concrete requirement for durable record acknowledgement or restart-time repair. The current record rollback is in-process only and does not provide transactional crash atomicity.

Adaptive buffering has no separate issue: current configuration already provides a fixed bounded buffer and optional delay, while #38 covers a measured metadata/compaction question. No consumer evidence currently justifies adaptive policy or its additional scheduling complexity.

These nine research issues remain deferred, not release blockers. Activation
requires the concrete consumer evidence stated above and separate owner-approved
design/implementation scope. No additional feature work is implied by
maintenance mode.

Current qualification limits include an E07 inode-exhaustion subtest skipped
because no safely bounded inode mount was available, incomplete extended native
resource/long-duration measurements, and unsupported broad repeated 8 MiB
compression/recovery performance measurements. Crash-safe record atomicity and
durable acknowledgment of buffered memory are outside the contract. These are
documented evidence gaps and workload candidates, not demonstrated release-
blocking defects. See [performance](performance.md) and
[qualification](qualification.md) for precise classifications.
