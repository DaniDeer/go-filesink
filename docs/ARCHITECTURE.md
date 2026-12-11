# Architecture — proposal for GFS-01

## Decision

Build an independent standard-library-based library rather than adopt the evaluated versions of existing rotation libraries unchanged. Preserve small native Go interfaces. Data integrity, lifecycle and error reporting take precedence over feature count. The decision does not imply that all alternatives in the ecosystem were evaluated.

## Proposed public surface

```go
package filesink

type Config struct {
    Filename string
    MaxBytes int64
    Retention RetentionPolicy
    Compression CompressionPolicy
}

type RetentionPolicy struct {
    MaxBackups int
    MaxAge time.Duration
    MaxTotalBytes int64
}

func Open(config Config) (*Sink, error)
func (s *Sink) Write(p []byte) (int, error)
func (s *Sink) Rotate() error
func (s *Sink) Sync() error
func (s *Sink) Close() error
```

This is illustrative, not compilable or frozen API; CompressionPolicy, Sink, permission settings, optional Clean and error types remain to be designed. Native io.WriteCloser interoperability allows `slog.NewJSONHandler(sink, nil)` without dependency on slog. Avoid a new logging abstraction.

## Internal responsibilities

- Configuration validation and immutable snapshot; acquire only validated regular files; avoid blocking on special files; decide symlink and directory trust assumptions.
- File owner: explicit open, append, size tracking, partial-write accounting, sync and close. No automatic reopen after terminal close.
- Rotation: choose collision-free archive names under a bounded policy; preserve prior file contents; exclusive creation of replacement where possible; no destructive rollback over an unexpected file. Define recoverable versus terminal failure state.
- Archive management: strict namespace and identity rules, active-file exclusion before any destructive operation, deterministic ordering across compressed and uncompressed files. Prefer a dedicated owned archive namespace; define restart discovery and foreign-file behavior.
- Compression: stream gzip into exclusive temporary file in destination directory, finish encoder and file, publish without overwriting existing archives, only then remove source according to durability policy. On uncertain recovery preserve both files and report an error.
- Lifecycle: Open -> Active -> Closing -> Closed, optionally Failed with explicit cleanup. Concurrent Close callers wait for completion and observe same result. All acquired resources must be attempted even if sync or another close fails. Use errors.Join where appropriate.
- Maintenance: prefer synchronous operations initially to reduce failure and worker complexity; owner must approve latency/error semantics. Any later asynchronous design must bound work, report failures and join all workers. No background scheduling in initial scope.

## Open decisions (GFS-01)

1. Public Config zero-value/defaults, permission and parent-directory policy, path and symlink rules, exclusive ownership assumptions.
2. Archive namespace and filename format; collision protection across restart and unexpected external changes; platform-specific atomicity guarantees.
3. Size limit semantics including oversized writes and pre-existing oversized files, integer overflow and partial writes.
4. Rotation failure state and distinction between accepted bytes and maintenance errors; callers must not retry already accepted data.
5. Retention ordering, age clock, count/byte semantics, temporary overshoot and compression space budget.
6. Synchronous maintenance trigger, optional Clean API, whether close invokes maintenance, error reporting to slog consumers (slog discards handler errors).
7. Crash recovery and durability scope: Sync, directory metadata persistence, platform limitations; no unconditional power-loss guarantee.
8. CompressionPolicy and optional statistics; no exporters or external dependencies.
9. License and release policy, coverage targets, exact repository layout. Do not choose these without owner review.

## Testing architecture

Use narrow internal fault-injection seams where justified; avoid exported test-only APIs and mutable package-global hooks. Use temporary directories, synthetic fixtures, deterministic clocks, content checks and bounded test timeouts. Test corruption recovery, archive collision, unrelated-file preservation, partial writes, close failures and concurrent operations. Native Windows sharing and permissions need dedicated validation. Do not promise support for adversarial concurrent modification of arbitrary shared directories without a separately designed threat model.
