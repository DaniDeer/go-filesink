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

![System overview: the caller owns scheduling and error reporting; the Sink owns one active file and its sibling archive store; maintenance synchronously compresses, recovers, and retains archives without an internal worker.](assets/diagrams/system-ownership.svg)

*The caller decides when to maintain and how to report errors. The sink owns file operations and archive transitions; it creates no worker, timer, or queue.*

![Lifecycle flow from Open through Write, Sync, Rotate, Maintain, and Close. ErrRetentionUnsatisfied is nonterminal; ErrFailed requires closing and explicitly opening a new Sink.](assets/diagrams/lifecycle.svg)

*Operations are explicit. Close drains and releases resources; it does not implicitly synchronize or maintain.*

![Nonterminal errors can leave a sink usable; terminal ErrFailed stops destructive work, requires Close, and can be followed by explicit Open. Ambiguous archive evidence is preserved.](assets/diagrams/failure-recovery.svg)

*Policy and I/O results remain distinct from terminal loss of active-file health. Recovery preserves ambiguous archive evidence, and logical retention is not a physical disk quota.*

## Qualification scope

Alternative C is accepted for standalone use within the evidence in
[qualification](qualification.md). Cross-process coordination, hostile
directory mutation, arbitrary network filesystems, unbounded latency,
continuous quotas, and power-loss durability are outside that qualification.
The separate [go-logx integration draft](integration/go-logx.md) remains at
owner review; it does not change this API or acceptance scope.
