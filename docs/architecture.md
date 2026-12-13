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

## Qualification scope

Alternative C is accepted for standalone use within the evidence in
[qualification](qualification.md). Cross-process coordination, hostile
directory mutation, arbitrary network filesystems, unbounded latency,
continuous quotas, and power-loss durability are outside that qualification.
The separate [go-logx integration draft](integration/go-logx.md) remains at
owner review; it does not change this API or acceptance scope.
