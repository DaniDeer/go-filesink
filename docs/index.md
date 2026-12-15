# go-filesink

An explicitly managed rotating file writer for Go. `go-filesink` owns one
regular active file and makes append acceptance, rotation, maintenance,
synchronization, and cleanup visible to its caller.

Start with [usage and configuration](usage.md), then see
[operations](operations.md) for what each method reports. The
[architecture](architecture.md) and [storage and recovery](storage-recovery.md)
pages explain ownership and filesystem assumptions.

The standalone v0.3.0 release is accepted for use and ready for go-logx
integration. Consumer integration decisions remain in a separate owner-review
draft; go-logx GLX-06 is separate work.
