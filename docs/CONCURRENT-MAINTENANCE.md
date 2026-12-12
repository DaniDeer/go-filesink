# Concurrent maintenance architecture

## 1. System overview

Alternative C is the owner-approved architecture under staged implementation. C1 lifecycle admission and C2 ownership domains, identity coordination, and live reservations are implemented. C2 preserves full operation serialization: `activeMu` is acquired by every filesystem operation, and `Rotate` and `Maintain` also hold `storeMu` through their complete transactions, including gzip streaming and recovery comparison. A synchronous maintenance pass can still delay writers. C3–C6 and final owner acceptance remain outstanding, so applications must rely on fully serialized behavior.

C keeps the existing public API and synchronous caller-owned `Maintain`. C1 separated lifecycle admission. C2 added active-file and archive/store ownership and records live transformation reservations. C2 does not release either operation lock during streaming; C4 is the later milestone that may release locks after identities are reserved. No worker, timer, queue, callback or production dependency is introduced.

C is intended to reduce same-sink write contention during long compression and gzip recovery comparison. It does not promise a latency target, fairness, cancellation, a bound on filesystem calls or shutdown, a hard disk quota, cross-process coordination, hostile-directory protection or power-loss durability. See [ARCHITECTURE.md](ARCHITECTURE.md) for shared API and filesystem contracts.

## 2. Component responsibilities and ownership

A sink owns one active file handle and the private archive namespace derived from its path. The parent directory must exist and remain trusted. One owner coordinates aliases of the active path. Different sinks coordinate independently; they do not share a volume quota or maintenance scheduler.

```mermaid
flowchart LR
    Caller[Caller and scheduler]
    API[Sink API]
    Gate[Lifecycle admission gate]
    Active[Active-file domain]
    Store[Archive/store domain]
    File[Active handle and path]
    Root[Private archive root and marker]
    Segments[Segment identities and reservations]
    FS[Trusted filesystem]

    Caller -->|Write Sync Rotate Maintain Close| API
    API --> Gate
    API --> Active
    API --> Store
    Active --> File
    Store --> Root
    Store --> Segments
    File --> FS
    Root --> FS
    Segments --> FS
```

The boxes describe responsibilities, not proposed packages or exported types.

| Domain | Owns | Synchronization contract |
| --- | --- | --- |
| Lifecycle gate | Open/closing/closed admission, admitted-operation count, single-flight `Maintain`, queued maintainers and cached `Close` result. | Held only for in-memory admission, state changes and waits. Released before either operation lock or filesystem I/O. |
| Active domain (`activeMu`) | Active handle, canonical active path and cached accepted size. | C2 holds it across every filesystem operation, preserving full serialization without another operation mutex. |
| Archive/store domain (`storeMu`) | Terminal active health and its cause; published active-file identity; archive root and marker identities; sequence allocation; live reservations; namespace transitions and archive inventory. | Acquired only after `activeMu`. `Rotate` and `Maintain` hold it for complete transactions in C2, including streaming. C4 may later release it during reserved streaming. |

The terminal health state and published active-path identity have one source of truth under `storeMu`; there is no duplicate atomic health field. `Open` initializes the published identity after it acquires a new sink. Rotation publishes its replacement identity while holding `activeMu` followed by `storeMu`. `Maintain` checks the current published identity under `storeMu` directly. There is no separate active-generation refresh loop. An unexpected identity mismatch stops the pass before destructive mutation. C2 has no separate serialization mutex: `activeMu` is the all-filesystem-operation gate, and nested order is only `activeMu -> storeMu`.

## 3. Normal data flow and rotation

`Write` is admitted, locks `activeMu`, checks terminal health under `storeMu`, and appends the caller's bytes to the active file. When the request would cross `MaxBytes`, it runs the established rotation sequence before the append. A successful write remains in one segment; accepted bytes are returned exactly once and are never internally replayed. A failed pre-write rotation returns zero accepted bytes for that call.

```mermaid
sequenceDiagram
    participant C as Caller
    participant G as Lifecycle gate
    participant A as Active domain
    participant S as Store domain
    participant F as Active file
    C->>G: admit Write
    G-->>C: admitted; release gate
    C->>A: lock active
    A->>S: check terminal health
    S-->>A: healthy
    alt nonempty write crosses MaxBytes
        A->>S: reserve segment and rotate
        Note over A,S: Hold active then store protection through replacement identity publication
        S-->>A: replacement identity published
    end
    A->>F: append bytes once
    F-->>A: accepted count and I/O error
    A-->>C: unlock; return count/error
    C->>G: release admission
```

Rotation holds `activeMu`, then `storeMu`, across the active-path replacement transaction: validate the active identity, reserve a unique segment, sync and close the old handle, publish raw with same-volume no-replace hard-link, remove the old active name, exclusively create the replacement, and publish its identity. This prevents a concurrent archive scan from observing a partially completed live rotation. The existing failure and restart contract remains the one in [ARCHITECTURE.md, Rotation and restart recovery](ARCHITECTURE.md#rotation-and-restart-recovery).

An empty manual rotation is a no-op. No overwrite-capable rename or copy/truncate fallback is introduced. A proven pre-mutation failure can leave the sink usable under the existing contract; uncertain ownership after mutation remains terminal `ErrFailed` and preserves evidence.

## 4. Lifecycle, health and synchronization

**C1 implementation:** lifecycle state, admitted-operation accounting, single-flight `Maintain`, queued-maintenance rejection, and the `Close` barrier described below are implemented. The lifecycle gate is separate from both C2 operation domains.

**C2 implementation:** active-file and archive/store state have distinct owners. The active lock remains held throughout each filesystem operation. Rotation and maintenance also hold the store lock throughout their transaction; streaming does not overlap another operation. The reservation protocol is active, but is preparatory for future lock release rather than a concurrency promise.

Lifecycle/admission and active-file health are separate dimensions. A zero-value `Sink` is closed. `Open` returns a new acquired sink; it does not reopen an existing closed instance. A successfully opened instance moves from open to closing to closed. Health begins healthy and can become terminally failed. `Close` remains permitted after failure and does not restore health.

```mermaid
stateDiagram-v2
    [*] --> Closed: zero-value Sink
    [*] --> Open: Open succeeds; returns a new Sink
    Open --> Closing: Close closes admission
    Closing --> Closed: admitted operations drain; active handle closed
    note right of Closed: A closed instance is never reopened
```

```mermaid
stateDiagram-v2
    [*] --> Healthy: Open acquired active file
    Healthy --> Failed: active ownership is no longer provable
    Failed --> Failed: preserve terminal cause
    note right of Failed: Close remains allowed; it releases resources but does not restore health
```

Admission rules:

- Ordinary operations are admitted only while lifecycle is open. Admission increments the in-flight count under the gate, then releases the gate before work begins.
- At most one `Maintain` is admitted. Other callers wait at the gate and remain unadmitted. Each waiter rechecks lifecycle after waking.
- The first `Close` closes admission and wakes queued `Maintain` callers. A queued, unadmitted operation returns `fs.ErrClosed` without filesystem calls. Already admitted work may finish.
- `Close` waits for admitted operations to drain, closes the active handle once and caches the cleanup result. A C2 maintenance call releases its transformation reservations before its admitted operation completes, so the drain barrier still precedes active-handle cleanup. Concurrent and repeated `Close` calls return that result. `Close` need not wait for queued callers to finish returning after the broadcast.
- `Close` does not run maintenance or imply `Sync`. It has no cancellation or wall-clock completion bound.

```mermaid
sequenceDiagram
    participant M1 as Admitted Maintain
    participant M2 as Queued Maintain
    participant W as New Write
    participant G as Lifecycle gate
    participant C as Close
    M1->>G: occupy single-flight slot
    M2->>G: wait; not admitted
    C->>G: close admission and broadcast
    G-->>M2: fs.ErrClosed; no filesystem work
    W->>G: admission denied with fs.ErrClosed
    M1-->>G: finish and release admission
    C->>G: admitted count reaches zero
    C-->>C: close active handle once; cache result
```

### Lock order and remaining contention

The lifecycle gate is released before either operation lock is acquired. Every admitted filesystem operation serializes on `activeMu`; when both domains are needed, code then acquires `storeMu`. Ordinary `Write` and `Sync` take `storeMu` only for an in-memory terminal-health check, then perform the file operation under `activeMu`; they do not add filesystem identity calls to the normal path. Identity validation remains at Open, rotation, maintenance entry and relevant namespace mutation boundaries. Maintenance checks the currently published active identity under `storeMu`, rather than retaining a one-time handle-derived snapshot. `Rotate` and `Maintain` retain `storeMu` across their full namespace transaction. `Close` drains admission and takes only `activeMu` for handle cleanup. No code acquires `activeMu` while holding `storeMu`.

This is the C2 interim serialization mechanism; it does not add a third operation mutex. It intentionally retains the existing observable behavior that a long compression or recovery comparison blocks `Write`, `Sync`, `Rotate`, and `Close` after admitted work drains. Reservations are registered and validated under `storeMu`, but no competing archive scan runs while maintenance holds the store lock. C2 makes no progress, fairness, syscall-latency, cancellation, or shutdown-time promise.

C4 acceptance will measure progress during reserved streaming and residual contention during scans, publication, and final retention. Those are future measurements, not binding service objectives.

## 5. Reservations and future concurrent maintenance

`Maintain` remains explicit, synchronous to its caller, and single-flight per sink. C2 registers a live reservation for each compression or interrupted gzip recovery before the transformation begins. The reservation contains verified archive-root and marker identities, segment path and identity, expected raw/stage/published file identities, and current phase. Stage identity and publication phase are updated under `storeMu` as the operation proceeds.

In C2 the reservation is not used to release `storeMu`: both operation locks remain held through streaming. The reservation records ownership and prepares a validated handoff for a later milestone. The finite initial transformation work set and final-inventory retention transaction are C3 requirements, not claimed as C2 behavior.

Scans under `storeMu` validate that every in-memory reservation matches an observed recognized segment, then classify an entry as one of:

1. A verified completed archive: one recognized raw or gzip file with a valid segment identity and no conflicting state.
2. A live transformation/recovery reservation: the exact root, marker, segment path and identity, file identities and phase match the in-memory reservation. Missing roots or segments, empty reserved segments, identity replacements, invalid phases, and reservations absent from the inventory are errors that preserve remaining evidence. A valid live reservation is not an abandoned persisted state or a completed retention candidate. Its namespace entry still counts against capacity and sequence allocation.
3. A live rotation: rotation keeps `storeMu` across the full active-path replacement transaction. Other scans cannot observe its intermediate names. No rotation reservation is needed while that transaction remains indivisible under `storeMu`.
4. A recognized persisted interrupted compression state: it matches a documented raw/stage/gzip combination below and has no live reservation. `Maintain` may recover it after revalidating all identities.
5. Unknown or ambiguous state: names, types, identities, or combinations do not match these cases. Preserve it and return an error; never adopt or delete it.

Only one transformation runs per sink. Since C2 holds `activeMu` and `storeMu` throughout `Maintain`, rotation and competing scans cannot interleave with its transformation. Before each namespace transition, maintenance checks terminal health and revalidates root, marker, segment, source and destination identities. No rotation reservation is needed while rotation itself holds both locks through active-path replacement.

Reservations are released only after owned handles are closed on success, error or ambiguity. Releasing an in-memory reservation does not delete or adopt disk artifacts. If uncertain names remain, the next scan classifies them from persisted evidence and preserves them again. Process exit discards live reservations; `Open` uses only the documented rotation recovery, while `Maintain` handles documented gzip recovery.

The following sequence is the **future C4 target**, not current C2 behavior:

```mermaid
sequenceDiagram
    participant M as Maintain
    participant S as Store domain
    participant Z as Archive stream
    participant W as Write or Sync
    participant A as Active domain
    participant R as Rotate
    M->>S: snapshot identities; register reservation; open raw and exclusive stage
    S-->>M: release store domain
    M->>Z: stream or compare outside operation locks
    W->>A: acquire active domain; check health under store domain
    A-->>W: complete while archive stream is blocked
    R->>A: acquire active domain
    R->>S: reserve and publish next rotation transaction
    S-->>R: publish new active identity; release store domain
    R-->>A: release active domain
    Note over M,Z: Release stream barrier
    M->>Z: finish the initially reserved segment only
    Note over M,S: The later raw archive remains outside this transform work set
```

## 6. Archive publication and recovery

### Normal successful gzip publication

The normal compression path is not a recovery readback. The baseline implementation in `compression.go` verifies the segment/source identity, opens raw for reading, creates `raw.gz.tmp` exclusively, streams bytes through a gzip writer, checks the copied byte count against the raw size, closes the gzip encoder, syncs the stage, and checks both owned file closes. It then verifies the stage and store identities, publishes `raw.gz` using no-replace `os.Link`, removes the verified stage alias, revalidates, and removes raw last. It does not decompress and compare every normally generated gzip file before deleting raw.

The current C2 implementation retains `activeMu` and `storeMu` for this full operation. A later C4 implementation may place only the long stream outside operation locks using the reservation protocol above. Both preserve this operation order and proof: raw remains until all required checks, no-replace publication, stage cleanup, and identity revalidation succeed. The following sequence shows the future C4 synchronization boundary; C2 does not release the store lock there.

```mermaid
sequenceDiagram
    participant M as Maintain
    participant S as Store domain
    participant R as Verified raw
    participant T as Exclusive raw.gz.tmp stage
    participant G as gzip encoder
    participant P as Published raw.gz
    M->>S: verify segment and source; create stage; register identities
    S-->>M: release store domain for streaming
    M->>R: stream raw bytes
    M->>G: encode gzip member
    G->>T: write compressed bytes
    M->>G: close encoder; check copied length
    M->>T: sync and close stage; close raw
    M->>S: reacquire; check terminal state and identities
    S->>P: os.Link(stage, raw.gz), no replacement
    S->>T: revalidate and remove stage name
    S->>R: revalidate and remove raw name last
    S-->>M: release reservation; return result
```

### Persisted compression states and `Maintain` recovery

The on-disk segment names in the existing format are `raw`, `raw.gz.tmp` (stage), and `raw.gz` (published gzip). `scanSegment` in `archive.go` recognizes only those names and rejects unrecognized names, types, and ambiguous identity combinations. The following table describes the states `Maintain` can inspect; a live matching reservation is handled as live work, not as persisted recovery.

| Persisted names and identities | Meaning and safe action |
| --- | --- |
| `raw` only | Complete raw archive. With gzip enabled it may be compressed; with gzip disabled it is the canonical completed archive. |
| `raw` + `raw.gz.tmp`, no `raw.gz` | Interrupted stage creation/stream. Verify raw and stage identities, then remove only the recognized stage. If gzip remains enabled, the pass may then compress raw afresh. |
| `raw` + `raw.gz`, no stage | Publication may have completed before raw cleanup. Compare decoded gzip exactly against surviving raw; only then remove raw. |
| `raw` + `raw.gz.tmp` + `raw.gz`, stage and gzip same file | Interrupted after no-replace hard-link publication but before stage cleanup. Compare gzip with raw; then remove the verified stage alias and raw. |
| `raw.gz` only | Completed gzip archive under the trusted private-store assumption. It need not be fully read back on every scan. |
| Stage without raw; stage and gzip are different identities; gzip/stage without raw; unexpected names/types; or any other conflicting layout | Ambiguous. Preserve every entry and return an error. |

```mermaid
stateDiagram-v2
    state "raw" as Raw
    state "raw + raw.gz.tmp" as RawStage
    state "raw + raw.gz.tmp + raw.gz (same stage/gzip identity)" as PublishedWithStage
    state "raw + raw.gz" as PublishedWithRaw
    state "raw.gz only" as GzipOnly
    state "unknown or conflicting identities" as Ambiguous
    [*] --> Raw: verified raw archive
    Raw --> RawStage: exclusive stage creation
    RawStage --> PublishedWithStage: no-replace Link(stage, raw.gz)
    PublishedWithStage --> PublishedWithRaw: verify and remove stage name
    PublishedWithRaw --> GzipOnly: verify and remove raw name
    RawStage --> Raw: recovery verifies raw; removes incomplete stage
    PublishedWithStage --> Ambiguous: gzip/raw equivalence fails
    PublishedWithRaw --> Ambiguous: gzip/raw equivalence fails
    RawStage --> Ambiguous: missing raw or identity mismatch
    PublishedWithStage --> Ambiguous: stage and gzip identities differ
    PublishedWithRaw --> Ambiguous: unexpected layout or identity change
    GzipOnly --> [*]: completed archive
    Ambiguous --> [*]: preserve all evidence
```

This persisted-state diagram describes archive names and ownership transitions.
It is not a concurrency test sequence. Barrier, fault and interruption cases
that verify these transitions are listed in [ACCEPTANCE.md](ACCEPTANCE.md).

For interrupted publication with raw present, recovery opens and identity-checks both raw and gzip. `compareGzip` accepts exactly one member, compares decoded bytes with raw through the expected raw length, probes both streams for EOF (forcing length and checksum validation), and rejects any trailing byte or second member. If comparison, close, identity, or cleanup checks fail, preserve remaining evidence. This readback is required for recovery of an interrupted publication, not for every successful normal compression.

`Open` scans and validates the archive namespace and recovers the documented rotation alias states before returning a sink. In particular, when active and exactly one raw archive name are verified hard links to the same file after interrupted rotation, it removes only the raw alias and keeps active. `Open` validates but does not reconcile gzip states. `Maintain` reconciles the gzip states above, compresses raw when enabled, and then applies retention. See [ARCHITECTURE.md, Rotation and restart recovery](ARCHITECTURE.md#rotation-and-restart-recovery) for the authoritative rotation failure table.

Subprocess interruption tests establish recovery with the operating system still running. Neither file `Sync` nor stage synchronization promises directory-metadata durability or survival of power loss.

## 7. Retention and storage accounting

The following finite-work-set and final-inventory rules are the approved **C3 target**. C2 retains the existing serialized Alternative A retention behavior; it does not add `ErrRetentionUnsatisfied` or change retention eligibility. The current lock model prevents rotations from interleaving with maintenance.

- Count each verified archive once. For `MaxTotalBytes`, charge one logical payload: published gzip size if valid gzip exists, otherwise raw size. Exclude active, stage, metadata and allocated-block overhead.
- Capture one clock value for the pass. `MaxAge` eligibility is computed from each recorded rotation timestamp, independently of sequence order. Clock changes can make timestamps nonmonotonic with sequence.
- Process age-eligible removals first, in ascending sequence order. For the remaining archives, count and byte limits keep the newest sequence suffix and require deletion of the oldest prefix. Never replace age eligibility with a sequence cutoff.
- With gzip enabled, a raw archive created after the transform snapshot counts toward the limits but is not eligible for deletion before compression. If a required deletion is blocked by that raw or another ineligible oldest entry, preserve it and newer history and return nonterminal `ErrRetentionUnsatisfied`; do not skip the barrier to delete newer archives.
- With gzip disabled, raw is canonical and ordinarily retention-eligible. Recognized interrupted gzip states are still reconciled conservatively.
- A pass can succeed with post-snapshot raw still pending when enabled limits are satisfied. Success means the finite initial transform/recovery set completed without blocking I/O, ownership or ambiguity errors, and enabled limits were met at the final assessment point. It does not mean every raw present at return was compressed.

### C3 final assessment and deletion transaction

The owner-approved consistency point is inside the final store transaction. Hold `storeMu` across validated final inventory, deterministic retention planning, per-entry identity verification, eligible deletions, and final policy assessment. Revalidate each archive immediately before unlink. The assessment follows the deletions; it does not claim that the original inventory already satisfied limits.

This transaction may scan up to the entry cap and perform slow filesystem calls. It can delay rotation and can delay a `Write` or `Sync` at their `storeMu` health check while they hold `activeMu`. Once assessment releases `storeMu`, a later rotation may linearize after the assessment and create temporary overshoot before `Maintain` returns. Do not retry indefinitely to chase later rotations. This is not a continuous quota guarantee.

The following transaction diagram is the **C3 target**:

```mermaid
sequenceDiagram
    participant M as Maintain
    participant S as Store domain
    participant R as Concurrent Rotate
    M->>S: capture finite transform work set W0
    S-->>M: release store lock
    Note over M: Transform W0; R may publish new raw during streaming
    R->>S: hold lock across replacement transaction; publish new raw
    S-->>R: publish active identity; release lock
    M->>S: acquire final retention transaction
    S->>S: validate final inventory; plan age then oldest-prefix deletions
    S->>S: verify identities and delete eligible entries
    S->>S: assess policy after completed deletions
    alt enabled limits satisfied
        S-->>M: success at this assessment point; release store lock
    else required deletion blocked by an ineligible entry
        S-->>M: ErrRetentionUnsatisfied; preserve blocked and newer entries
    end
    R->>S: later rotation may proceed after assessment
    Note over M,S: Later rotation may cause temporary overshoot before method return
```

An ambiguous inventory or native I/O error is returned as such, not relabeled as policy-only. `ErrRetentionUnsatisfied` is the only approved additive public sentinel for the later implementation stage, is nonterminal, and must be discoverable with `errors.Is`. No such symbol is added in C0.

### Logical and physical storage

`MaxTotalBytes` is a logical post-maintenance policy, not a hard volume limit. Stage and raw can coexist; after publication, stage and gzip can be hard links to the same compressed file while raw still occupies storage. Incompressible gzip can be larger than raw. Block allocation, quotas, sparse files, metadata, copy-on-write, delayed writeback and other volume users affect physical usage.

The archive-entry cap bounds namespace bookkeeping; allocation retries bound collisions. Neither bounds bytes or I/O time. Oversized writes can exceed `MaxBytes`; active files and backlogs can grow; independent sinks can exhaust a shared volume. The library does not check/reserve free space, coordinate sinks, reject writes for a predicted quota, or automatically delete history. Consumers own schedule, retry, monitoring and OS-enforced quota decisions.

## 8. Errors, cleanup and shutdown

`ErrFailed` remains the terminal active-ownership classification. Native causes stay inspectable through `errors.Is` and `errors.As`. `ErrRetentionUnsatisfied` is nonterminal. No broader error hierarchy is approved. A maintenance failure does not revoke already accepted writes or alter the cached `Close` cleanup result. Callers observe `Maintain` errors and own retry/backoff; do not busy-loop.

If a later concurrent implementation allows rotation to publish terminal active failure while maintenance is streaming, maintenance must check that state before any later destructive transition. It must not reserve another segment or begin retention. It may finish non-destructive work on its already reserved segment only while ownership remains provable. On terminal failure or uncertainty it stops, preserves remaining evidence, closes owned handles, releases reservations, and joins independent causes without losing `errors.Is(err, ErrFailed)`. C2 cannot create this interleaving because it retains full operation serialization.

The following sequence describes the **future C4 failure interleaving**, not current C2 behavior:

```mermaid
sequenceDiagram
    participant M as Maintain
    participant S as Store domain
    participant R as Rotate
    participant A as Active domain
    M->>S: reserve current archive
    S-->>M: release store lock
    M->>M: stream outside operation locks
    R->>A: lock active
    R->>S: publish terminal failure; preserve uncertain files
    S-->>R: ErrFailed cause
    R-->>A: return failure
    M->>S: revalidate before next destructive step
    S-->>M: terminal cause plus independent maintenance cause
    Note over M,S: no new reservation or retention; keep remaining evidence
    M->>M: close owned handles and release live reservation
```

`Close` releases the active handle once and returns the same cached cleanup result to repeat callers. It performs neither maintenance nor implicit `Sync`. Successful `Write` means bytes accepted by the file API; `Sync` reports the OS request for the active file; `Maintain` is synchronous and reports its own outcome; `Close` reports resource cleanup. These guarantees are distinct and none establishes end-to-end power-loss durability.

## 9. Approved decisions, invariants and limitations

The following owner decisions AD-01 through AD-08 remain unchanged. This table records their effect on the target, not new decisions.

| Decision | Approved target contract |
| --- | --- |
| AD-01 — Concurrent maintenance | Three coordination domains; explicit synchronous single-flight `Maintain`; one transform at a time; long streaming/comparison outside active/store critical sections where ownership permits; no worker, timer, queue, callback or dependency. |
| AD-02 — Retention | Finite identity work set, final inventory includes completed later rotations, gzip-enabled post-snapshot raw is ineligible for deletion before compression, deterministic age-first/oldest-first policy, never skip an older required ineligible entry. |
| AD-03 — Successful `Maintain` | Initial work set completes without blocking errors and enabled limits are met at the final assessment transaction. Later rotation can cause temporary overshoot. |
| AD-04 — Gzip disabled | Raw is canonical and normally eligible for retention; recognized interrupted gzip states still recover conservatively. |
| AD-05 — Errors | Exactly one future additive sentinel, `ErrRetentionUnsatisfied`, nonterminal and `errors.Is`-discoverable. Preserve native causes, `ErrFailed`, and independent cached `Close` result. Do not add it in C0. |
| AD-06 — Capacity | Keep entry and allocation limits, oversized-write behavior, streaming and conservative identity checks. No emergency deletion, volume quota, free-space reservation, global coordinator or new storage-aware rejection. |
| AD-07 — Observability | No public stats/inventory API in C. Defer that decision to GFS-E04; retain native errors and existing operation results. No telemetry dependency. |
| AD-08 — Concurrency acceptance | Deterministic channel-barrier tests for progress, admission, terminal failure, reservation release and shutdown; preserve existing byte/recovery/native/no-replace/process-interruption contracts; require native four-platform and bounded isolated ENOSPC evidence. No fairness, syscall, cancellation, shutdown-time or power-loss promise. |

The target invariants are:

1. Accepted bytes are counted once; `Write` does not replay them and a successful call belongs to one segment.
2. Active handles, maintenance transformations and reservations have explicit owners; `Close` drains admitted work and releases owned resources.
3. Every destructive archive operation follows current identity and ownership checks. Unknown or ambiguous entries are preserved.
4. Rotation and gzip publication never replace an existing destination.
5. One maintenance pass and one transformation run per sink. Long streaming/comparison holds neither operation lock.
6. Admission gate is released before work; nested operation locks follow only `activeMu -> storeMu`.
7. Retention has a defined final assessment point; it is not a continuous quota.
8. Terminal failure, policy-unsatisfied, native maintenance I/O and close-cleanup errors remain distinguishable.

Platform assumptions remain those in [ARCHITECTURE.md](ARCHITECTURE.md): trusted existing local parent, one owner across aliases, stable identities, qualified same-filesystem no-replace hard links, inherited Windows ACLs, correct Windows handle-sharing order, no network/UNC/arbitrary mount qualification, and no formal protection from hostile concurrent mutation. Process-interruption tests run with the OS alive; power-loss durability is unsupported.

## Acceptance evidence boundary

GFS-10 hosted native evidence accepted Alternative A. C1 adds lifecycle admission and its Close barrier; it was merged after hosted checks passed. C2 implements separate active/store ownership, active identity publication and mismatch failure, store identity snapshots, phase-tracked live reservations, and reservation-aware scans while retaining full filesystem-operation serialization. C2's local Linux race/fault results and six canonical gate outcomes are tracked in [STATUS.md](STATUS.md); hosted native checks and owner review remain outstanding. C3 retention-policy changes, C4 streaming concurrency, C5 expanded native/resource acceptance, and C6 comparative characterization are not implemented. C5, C6 and final owner review are required before Alternative C is production-accepted.
