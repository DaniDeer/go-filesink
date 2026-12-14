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
func (*Sink) Write([]byte) (int, error)
func (*Sink) Sync() error
func (*Sink) Rotate() error
func (*Sink) Maintain() error
func (*Sink) Close() error
```

The package also exports `ErrFailed` for terminal active-file failure and
`ErrRetentionUnsatisfied` for a nonterminal retention shortfall. See
[operations](operations.md) for behavioral contracts and the
[API reference](https://pkg.go.dev/github.com/DaniDeer/go-filesink) for Go
documentation.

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
  accDescr: The caller owns maintenance scheduling and error reporting. The sink owns active-file operations and its sibling archive store. It has no internal worker, timer, or queue.

  Caller["Application / caller<br/>Chooses timing<br/>Owns error reporting"]
  API["go-filesink Sink API<br/>Open · Write · Sync · Rotate · Maintain · Close<br/>Synchronous calls"]
  Active["Active-file ownership<br/>One handle · append · sync · rotate"]
  Store["Archive-store ownership<br/>Verified namespace · reservations · inventory"]
  Scheduler["Caller-owned schedule"]
  Maintain["Explicit Maintain call"]
  Work["Finite verified work set<br/>Recovery · compression · retention"]

  Caller --> API
  API --> Active
  API --> Store
  Scheduler -->|calls| Maintain
  Maintain --> Work
  Work --> Store
```

*The caller decides when to maintain and how to report errors. The sink owns file operations and archive transitions; it creates no worker, timer, or queue.*

```mermaid
flowchart TD
  accTitle: Sink lifecycle and error states
  accDescr: Open acquires a new Sink. Admitted operations run until Close stops admission and drains them. ErrRetentionUnsatisfied is nonterminal; ErrFailed is terminal for that instance and requires explicit reopening after Close.

  Open["Open(Config)<br/>Acquire a new Sink"] --> Ready["Open lifecycle<br/>Operations may be admitted"]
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
