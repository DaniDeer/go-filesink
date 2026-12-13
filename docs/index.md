# go-filesink

An explicitly managed rotating file writer for Go. `go-filesink` owns one
regular active file and makes append acceptance, rotation, maintenance,
synchronization, and cleanup visible to its caller.

Start with [usage and configuration](usage.md), then see
[operations](operations.md) for what each method reports. The
[architecture](architecture.md) and [storage and recovery](storage-recovery.md)
pages explain ownership and filesystem assumptions.

This site documents the accepted standalone Alternative C design. The
go-logx integration proposal remains a separate owner-review draft.
