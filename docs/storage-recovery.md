# Storage and recovery

## Supported operating conditions

Use an existing, trusted local parent directory and one process owner for the
active path across aliases. The parent must not be concurrently manipulated
by a hostile or unrelated writer. The filesystem must provide stable file
identities and same-filesystem hard links. Unsupported hard-link publication
fails safely; there is no destructive rename or copy-and-truncate fallback.
Network shares, UNC paths, arbitrary mount layouts, and cross-process
coordination are outside the qualified conditions.

On Unix-like systems new active files and archive directories request
restrictive modes, subject to umask. On Windows, paths use a drive-letter
volume. New active files and archive directories inherit ACLs from their
trusted parent; an existing active file retains its existing ACL when opened
for append. The caller must provision appropriate directory permissions and
secure existing active files independently. Native Windows sharing and
read-only behavior were exercised in hosted CI.

## Archive namespace

Archives live in a sibling `.<basename>.filesink` directory with a versioned
format marker. Each segment has a sequence and UTC rotation timestamp. Raw
archives, completed gzip archives, and temporary gzip stages have distinct
names and verified identities. Unknown or ambiguous entries are preserved;
the entry cap is a safeguard, not a byte quota.

Rotation syncs and closes the old active handle, then publishes the raw name
without replacing an existing entry and acquires a replacement. Gzip writes
to an exclusively created stage. A completed gzip is published by a
no-replace hard link. The verified stage alias is removed before the raw
name. Failures preserve the original raw archive where ownership can be
proved, and ambiguous evidence is left for inspection.

```mermaid
flowchart TD
  accTitle: Active file and archive namespace
  accDescr: The active file is outside a sibling hidden archive directory. The directory has a version marker and timestamped sequence segment directories. A segment may contain raw, an exclusive raw.gz.tmp stage, or a published raw.gz archive.

  Active["service.log<br/>Active file"]
  Root[".service.log.filesink/<br/>Sibling archive root"]
  Marker["format<br/>go-filesink/v1 + active basename"]
  Segment["%020d-YYYYMMDDTHHMMSS.nnnnnnnnnZ/<br/>Sequence + UTC rotation timestamp"]
  Raw["raw<br/>Original segment bytes"]
  Stage["raw.gz.tmp<br/>Exclusive streaming stage"]
  Gzip["raw.gz<br/>Published gzip archive"]

  Active --- Root
  Root --> Marker
  Root --> Segment
  Segment --> Raw
  Segment --> Stage
  Stage -->|no-replace hard-link publication| Gzip
  Gzip -. "then remove verified stage alias before raw" .-> Raw
```

*Publication and cleanup revalidate identities. Ambiguous evidence is preserved.*

## Write-unit integrity and memory buffering

The E07 implementation on `main` (unreleased v0.3.0 candidate) treats one call
to `Write` as one format-neutral write unit. The default `WriteModeStream`
returns the file API's accepted prefix.
`WriteModeRecord` verifies the active file identity and size before and after a
partial append, truncates only the newly appended prefix, and verifies the
original size before returning `(0, err)`. If any ownership or size check
fails, or rollback cannot be verified, `ErrFailed` stops later operations;
the returned count then identifies only the prefix initially accepted by the
file API. This is safe only under the trusted single-owner directory
assumption.

Optional `Buffer.MaxBytes` is a bounded in-memory append buffer, not an archive
stage or persistent journal. A successful buffered `Write` means the input
was copied into sink-owned memory. `Flush`, `Sync`, `Rotate`, or `Close`
delivers pending units using the active segment rules; `Maintain` does not.
Units remain whole across successful segment rotation. An oversized unit
bypasses the buffer rather than allocating unbounded storage. Failed flushes
retain only bytes whose delivery remains pending and are observable through
`DeliveryDiagnostics`.

Abrupt process termination can lose acknowledged but undelivered memory-buffer
bytes. It can also occur after a partial append and before in-process record
rollback. The sink has no record framing, persistent delivery journal, or
startup rule for repairing arbitrary partial records. Reopening does not
restore buffered data or establish record-level crash atomicity. `Sync` only
applies after bytes have reached the file API and does not change these
process-interruption boundaries.

## `Maintain` and recovery

`Open` leaves maintenance scheduling to the caller. `OpenManaged` runs the
same pass at a fixed delay. Each pass captures a finite set of verified
identities and expected recovery states. Recovery may hand the same captured
segment to normal compression;
later rotations are not adopted into the transform set. The final retention
inventory is separate and counts all completed archives, including later raw
archives. Compression requires temporary space for the raw archive and the
complete staged output at once. A full volume can stop compression before
retention can prune old archives.

Interrupted published-gzip recovery compares decompressed bytes with the
surviving raw file, verifies checksum/EOF and rejects extra members or
trailing bytes. It removes names only after comparison and identity
revalidation succeed. Reopening and recovering twice converges for the tested
process-interruption boundaries. This does not claim power-loss durability.

## Durability boundaries

- In direct mode, `Write` reports bytes accepted by the file API. Buffered
  `Write` reports bytes copied into sink-owned memory until delivery completes.
- `Sync` requests synchronization of the active file.
- Rotation syncs its old active handle; compression syncs staged output.
- `Close` releases the handle once and reports cleanup. It does not imply
  `Sync` or `Maintain`.
- Process-interruption tests run with the operating system still running.

File sync does not establish directory metadata persistence, storage-device
behavior, end-to-end durability, or survival of power loss. See
[operation guarantees](operations.md) and
[qualification evidence](qualification.md).
