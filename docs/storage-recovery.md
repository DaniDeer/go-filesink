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

![Storage layout: active file beside a hidden sibling archive directory containing the format marker and timestamped sequence segments; each segment may contain raw, raw.gz.tmp, or published raw.gz files.](assets/diagrams/archive-layout.svg)

*The gzip stage is exclusive. Publication creates a no-replace hard-link alias; after identity checks, the stage alias is removed before the raw archive.*

## `Maintain` and recovery

Each pass captures a finite set of verified identities and expected recovery
states. Recovery may hand the same captured segment to normal compression;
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

- `Write` reports bytes accepted by the file API.
- `Sync` requests synchronization of the active file.
- Rotation syncs its old active handle; compression syncs staged output.
- `Close` releases the handle once and reports cleanup. It does not imply
  `Sync` or `Maintain`.
- Process-interruption tests run with the operating system still running.

File sync does not establish directory metadata persistence, storage-device
behavior, end-to-end durability, or survival of power loss. See
[operation guarantees](operations.md) and
[qualification evidence](qualification.md).
