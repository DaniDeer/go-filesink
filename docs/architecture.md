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
}

type RetentionPolicy struct {
	MaxBackups    int
	MaxAge        time.Duration
	MaxTotalBytes int64
}

func Open(Config) (*Sink, error)
func OpenManaged(Config, time.Duration) (*Sink, error)
func (*Sink) Write([]byte) (int, error)
func (*Sink) Sync() error
func (*Sink) Rotate() error
func (*Sink) Maintain() error
func (*Sink) MaintenanceDiagnostics() MaintenanceDiagnostics
func (*Sink) Close() error

type MaintenanceDiagnostics struct {
    Count uint64
    First error
    Last  error
}
```

The package also exports `ErrFailed` for terminal active-file failure and
`ErrRetentionUnsatisfied` for a nonterminal retention shortfall. See
[operations](operations.md) for behavioral contracts. The
[published v0.2.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.2.0)
documents the current API, including managed maintenance. The earlier
[v0.1.0 API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink@v0.1.0)
documents the manual-only maintenance release.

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

```mermaid
flowchart TD
  accTitle: Caller and sink responsibilities
  accDescr: Open leaves maintenance scheduling with the caller. OpenManaged opts one worker into the same Sink lifecycle. Both use the same archive maintenance implementation; the library has no global scheduler, rotation queue, or callback.

  Caller["Application / caller<br/>Chooses timing<br/>Owns error reporting"]
  API["go-filesink Sink API<br/>Open · Write · Sync · Rotate · Maintain · Close<br/>Synchronous calls"]
  Active["Active-file ownership<br/>One handle · append · sync · rotate"]
  Store["Archive-store ownership<br/>Verified namespace · reservations · inventory"]
  Scheduler["Caller schedule<br/>Open only"]
  Managed["One instance-local timer<br/>OpenManaged only"]
  Maintain["Explicit Maintain call"]
  Transform["Finite verified transformation work set<br/>Recovery · compression"]
  Retention["Separate final retention transaction<br/>Current completed archive inventory<br/>Includes later rotations"]

  Caller --> API
  API --> Active
  API --> Store
  Scheduler -->|calls| Maintain
  Managed -->|admits same operation| Maintain
  Maintain --> Transform
  Transform --> Store
  Maintain --> Retention
  Retention --> Store
```

*The finite transformation set covers recovery and compression. After it completes, retention uses a separately validated current inventory, including completed archives created since the set was captured. `Open` is caller-scheduled; `OpenManaged` opts into one instance-local fixed-delay worker. There is no rotation trigger, global scheduler, or implicit initial or final pass.*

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

*Close releases resources. It does not implicitly synchronize or maintain.*

Policy and I/O causes remain distinguishable from terminal `ErrFailed` health.
Maintenance preserves ambiguous archive evidence, and logical retention limits
are not a physical disk quota.

## Qualification scope

Alternative C is accepted for standalone use within the evidence in
[qualification](qualification.md). Cross-process coordination, hostile
directory mutation, arbitrary network filesystems, unbounded latency,
continuous quotas, and power-loss durability are outside that qualification.
The separate [go-logx integration draft](integration/go-logx.md) remains at
owner review; it does not change this API or acceptance scope.
