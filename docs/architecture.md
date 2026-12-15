# Architecture

`go-filesink` is one cohesive root Go package. It acquires one active regular
file per sink and coordinates append, rotation, explicit maintenance and
cleanup. The production module uses only Go's standard library.

## Public surface

The API is deliberately small:

```go
type Config struct {
	Filename  string
	MaxBytes  int64
	Retention RetentionPolicy
	Gzip      bool
	WriteMode WriteMode
	Buffer    BufferPolicy
}

type WriteMode uint8
const (
	WriteModeStream WriteMode = iota
	WriteModeRecord
)

type BufferPolicy struct {
	MaxBytes int
	MaxDelay time.Duration
}

type RetentionPolicy struct {
	MaxBackups    int
	MaxAge        time.Duration
	MaxTotalBytes int64
}

func Open(Config) (*Sink, error)
func OpenManaged(Config, time.Duration) (*Sink, error)
func (*Sink) Write([]byte) (int, error)
func (*Sink) Flush() error
func (*Sink) Sync() error
func (*Sink) Rotate() error
func (*Sink) Maintain() error
func (*Sink) MaintenanceDiagnostics() MaintenanceDiagnostics
func (*Sink) DeliveryDiagnostics() DeliveryDiagnostics
func (*Sink) Close() error

type MaintenanceDiagnostics struct {
    Count uint64
    First error
    Last  error
}

type DeliveryDiagnostics struct {
    Count uint64
    First error
    Last  error
}
```

The package also exports `ErrFailed` for terminal active-file failure and
`ErrRetentionUnsatisfied` for a nonterminal retention shortfall. See
[operations](operations.md) for behavioral contracts. The
[published v0.3.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.3.0)
documents the current API, including record delivery and buffering. The
[v0.2.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0)
documents the prior API, including managed maintenance. The earlier
[v0.1.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
documents the manual-only maintenance release.

`WriteModeStream` and zero buffer capacity preserve the v0.2.0 direct stream
behavior. `WriteModeRecord` adds verified in-process rollback for a partial
`Write` unit. A positive `Buffer.MaxBytes` enables bounded native
segment-aware delivery; `Buffer.MaxDelay` optionally adds one instance-local
delivery timer, independent of managed maintenance. `Flush` delivers pending
memory to the file API without a separate synchronization request; if delivery
triggers automatic rotation, the outgoing segment is synchronized as part of
that rotation. `Sync` flushes first,
`Rotate` flushes before changing segments, `Maintain` does not flush, and
buffered `Close` attempts final delivery before releasing the handle. These
additive APIs are included in published v0.3.0. Their release does not
constitute go-logx integration approval; consumer decisions remain separate.

## Ownership overview

The sink has three instance-local synchronization domains: lifecycle admission,
active-file operations, and archive-store ownership. When operation locks are
nested, the only permitted order is `activeMu` followed by `storeMu`.
Maintenance uses `storeMu` for namespace phases and releases both operation
locks for long compression and recovery-comparison streams. It does not
acquire the active lock while holding the store lock.

The [advanced concurrency and locking page](architecture/concurrency.md) records
the current lock ownership, reservation phases, and remaining contention. The
[storage page](storage-recovery.md) records archive naming and recovery.

With buffering enabled, `activeMu` also owns the bounded byte buffer and its
write-unit boundaries. Writes copy input while holding the existing active
operation serialization; delivery uses the ordinary append and rotation path.
Direct stream writes hold `storeMu` across the health check, any automatic
rotation, and the active append so a concurrent store-only terminal verdict
cannot race a successful byte count. A stalled file append can delay
store-only maintenance until it returns. Record writes retain identity and
size verification and rollback under the same `activeMu` then `storeMu` order.
Neither mode holds operation locks during long archive compression or recovery
streams. No second storage engine or outer operation lock is introduced.
Optional timed delivery adds one joined timer goroutine per sink only when
`MaxDelay` is positive. Direct mode adds no delivery scheduling resource.

## Record integrity decision

| Record-mode option | Disposition | Reason |
| --- | --- | --- |
| Accepted-prefix stream semantics | Retained as the zero-value mode. | Preserves `io.Writer` compatibility and existing v0.2.0 behavior. |
| Bounded completion retries | Rejected. | A retry can fail again, may block, and must account for already accepted bytes; a partial record is not automatically replayed. |
| Controlled rollback | Selected for opt-in record mode. | The sink can verify the active identity and exact pre-write size, then truncate only its newly appended prefix and verify restoration. |
| Fail-stop | Selected when proof fails. | If identity, resulting size, or rollback cannot be established, the sink uses `ErrFailed` and rejects later operations. |
| Retain the unwritten suffix | Used only while buffered data remains owned. | The buffer keeps the unresolved suffix for ordered explicit/timed retry; it is discarded with an observable error if final Close delivery fails. |
| Hybrid | Selected overall. | Direct mode remains stream-compatible; optional record mode rolls back when provable and otherwise fails closed; buffering retains only pending bytes and never replays accepted file bytes. |

Stream accepted-prefix behavior remains the zero-value default for
compatibility. Blind suffix retries and bounded completion retries were not
selected: they cannot guarantee the original record reaches the same safe
file state, may block or fail again, and must not replay bytes the file API
already accepted. Optional record mode instead verifies active identity and
size, attempts rollback of only the partial append, and returns zero accepted
bytes only after the original size is re-established. If verification or
truncation is uncertain, it reuses terminal `ErrFailed` and rejects later
operations. It does not add a new error taxonomy.

For buffered stream delivery, the sink retains only the unwritten suffix for
explicit retry and prevents later units from overtaking it. Buffered record
delivery preserves complete accepted units, rolls back only an incomplete
unit, and stops if that rollback is uncertain. This is an in-process policy:
without persistent framing or a journal, arbitrary record boundaries cannot
be recovered safely after process interruption. No startup truncation or
automatic replay is performed.

```mermaid
flowchart TD
  accTitle: Caller and sink responsibilities
  accDescr: Open leaves maintenance scheduling with the caller. OpenManaged opts one maintenance worker into the same Sink lifecycle. Optional Buffer.MaxDelay adds a separate delivery timer; zero buffer capacity adds none. Maintenance and delivery share the Sink owner but have separate timing and error snapshots.

  Caller["Application / caller<br/>Chooses timing<br/>Owns error reporting"]
  API["go-filesink Sink API<br/>Open · Write · Flush · Sync · Rotate · Maintain · Close<br/>Synchronous operations"]
  Active["Active-file ownership<br/>One handle · append · sync · rotate"]
  Buffer["Optional bounded delivery buffer<br/>Write-unit boundaries · activeMu"]
  Store["Archive-store ownership<br/>Verified namespace · reservations · inventory"]
  Scheduler["Caller schedule<br/>Open only"]
  Managed["Maintenance timer<br/>OpenManaged only"]
  DeliveryTimer["Delivery timer<br/>Buffer.MaxDelay > 0 only"]
  Maintain["Explicit Maintain call"]
  Transform["Finite verified transformation work set<br/>Recovery · compression"]
  Retention["Separate final retention transaction<br/>Current completed archive inventory<br/>Includes later rotations"]

  Caller --> API
  API --> Active
  API --> Buffer
  Buffer -->|Flush · Sync · Rotate · capacity| Active
  DeliveryTimer -->|admitted flush| Buffer
  API --> Store
  Scheduler -->|calls| Maintain
  Managed -->|admits same operation| Maintain
  Maintain --> Transform
  Transform --> Store
  Maintain --> Retention
  Retention --> Store
```

*The finite transformation set covers recovery and compression. After it completes, retention uses a separately validated current inventory, including completed archives created since the set was captured. Maintenance scheduling and optional delivery timing are separate responsibilities. Direct mode creates no delivery worker; `OpenManaged` owns its maintenance timer, while positive `Buffer.MaxDelay` owns a distinct delivery timer. There is no rotation trigger, global scheduler, or implicit initial or final maintenance pass.*

```mermaid
flowchart TD
  accTitle: Sink lifecycle and error states
  accDescr: Open acquires a new Sink. Admitted operations run until Close stops admission and drains them. ErrRetentionUnsatisfied is nonterminal; ErrFailed is terminal for that instance and requires explicit reopening after Close.

  Open["Open(Config)<br/>Acquire manual Sink"] --> Ready["Open lifecycle<br/>Operations may be admitted"]
  OpenManaged["OpenManaged(Config, interval)<br/>Acquire Sink, then start timer"] --> Ready
  Ready --> Operation["Write · Sync · Rotate · Maintain"]
  Operation -->|success| Ready
  Operation -->|ErrRetentionUnsatisfied| Ready
  Operation -->|ErrFailed| Failed["Terminal active health"]
  Ready --> Close["Close<br/>Stop admission · drain admitted work"]
  Failed --> Close
  Close --> Closed["Closed<br/>Release handle · cache cleanup result"]
  Closed -. "explicit new acquisition" .-> Open
```

*Close releases resources. It does not separately synchronize the active file
or implicitly maintain; a rotation triggered by final buffered delivery
synchronizes the outgoing segment as part of that rotation.*

Policy and I/O causes remain distinguishable from terminal `ErrFailed` health.
Maintenance preserves ambiguous archive evidence, and logical retention limits
are not a physical disk quota.

## Qualification scope

The Alternative C synchronization architecture and E07 record-integrity and
buffered-delivery implementation are accepted for standalone use within the
revision-specific evidence in [qualification](qualification.md). The accepted
v0.3.0 publication is recorded in [release.md](release.md).
Cross-process coordination, hostile
directory mutation, arbitrary network filesystems, unbounded latency,
continuous quotas, and power-loss durability are outside that qualification.
The separate [go-logx integration draft](integration/go-logx.md) remains at
owner review; it does not change this API or acceptance scope.
