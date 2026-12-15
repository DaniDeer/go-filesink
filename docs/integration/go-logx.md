# Draft: go-logx integration

**Status: design at owner review. Integration decisions remain outstanding.**
This document is a planning input to a separate integration milestone. It does
not change the standalone API and does not authorize edits to go-logx.

The verified consumer baseline is go-logx main commit
`3036ba971ee451dda34093f9a50685118740b299`, tree
`10243d142a82d1b7fa423e9febab8ca75c98bf44`. The authoritative LF01–LF10
definitions and reassessment live in the pinned go-logx
[QUALITY.md](https://github.com/DaniDeer/go-logx/blob/3036ba971ee451dda34093f9a50685118740b299/QUALITY.md).
Map those findings without copying their full requirements here.

## Migration inputs

The legacy adapter uses an 8 KiB buffer, 100 MiB rotation, five backups, a
30-day age policy, and gzip. Verify its effective configuration before
migration. These are consumer inputs, not go-filesink defaults.

| Consumer setting | Published go-filesink mapping | Open integration decision |
| --- | --- | --- |
| Active file | `Config.Filename` | Preserve path and hand off only after the old writer stops. |
| 100 MiB threshold | `Config.MaxBytes = 100 * 1024 * 1024` | Confirm effective value and oversized-record expectations. |
| Five backups | `Retention.MaxBackups = 5` | Decide whether logical byte limits are also needed. |
| 30-day age | `Retention.MaxAge = 30 * 24 * time.Hour` | Preserve the rotation timestamp policy. |
| Gzip | `Config.Gzip` | Preserve compression policy and select `OpenManaged` or caller-owned explicit maintenance. |
| 8 KiB buffering | Caller-owned `bufio.Writer` with published v0.2.0; the accepted E07 implementation on `main` for the unpublished v0.3.0 candidate adds `Config.Buffer`. | Choose one buffer owner, record boundaries, acknowledgment contract, diagnostic handling, and flush-before-sync behavior after a release exposing the API is available. |

Legacy timestamped archives remain outside go-filesink's private archive
namespace and retention inventory. Do not copy, adopt, or delete them without
an approved migration plan preserving bytes, age, ownership and rollback.

## Decisions required before implementation

- Backend defaults, units, and how file sink configuration maps from the
  logger factory.
- Whether to use `OpenManaged`, its cadence, single-flight behavior across
  multiple independent sinks, retries, and reporting of maintenance failures.
- Buffering and record boundaries; distinct Write, Flush, Sync, Maintain and
  Close guarantees.
- Adapter and lifecycle lock ownership. No consumer lock should be held over
  unbounded sink work without workload qualification.
- Diagnostics for errors discarded by `slog.Logger` convenience methods and
  the deferred observation API decision in the approved design record.
- Whether direct record delivery's identity verification cost is appropriate
  for the consumer workload, or bounded native buffering with record mode is
  preferable. Illustrative configurations such as an 8 KiB buffer and a
  250 ms maximum delay are starting points for measurement, not approved
  defaults or universal recommendations.
- How the adapter reports delivery and maintenance snapshots without
  duplicating backend-owned error history. A single failure can be observed
  both by the `slog.Handler` caller and `DeliveryDiagnostics`; these counts
  describe observation boundaries and must not be summed as lost records.
- Shutdown order: stop producers and scheduling, join outstanding work, flush
  caller-owned buffers, apply the selected sync/maintenance policy, then
  close and report cleanup errors.
- Legacy archive compatibility, handoff, retention, rollback and restart
  recovery. Validate effective filenames, permissions and cleanup behavior.
- Consumer acceptance matrix and the ordered GFS-11/GLX-06 implementation
  steps.

Standalone C6 results do not define a hyperv-connect latency requirement.
Measure the actual consumer workload before setting one. The high-backlog
inventory cost and temporary raw-plus-stage storage requirement must be part
of that assessment.

E07 record-integrity and segment-aware buffer APIs are accepted and merged to
`main` for the unpublished v0.3.0 candidate. They do not change the published
v0.2.0 consumer surface or settle go-logx's buffering policy.
