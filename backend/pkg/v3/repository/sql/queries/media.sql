-- One row per media blob this node holds or has held. An upsert, not an
-- insert: a re-put of an already-known cid (e.g. a fetch racing a
-- background precache of the same attachment) refreshes the row rather
-- than failing the second writer. The pin flag is deliberately NOT
-- overwritten by the upsert - pin state belongs to the user's explicit
-- media.pin/media.unpin calls and to the precache lifecycle, never to
-- whichever put happened to land last.
-- name: PutMediaBlob :exec
INSERT INTO media_blobs (cid, sha256, data_path, size_bytes, pinned, last_access)
VALUES (?, ?, ?, ?, ?, unixepoch())
ON CONFLICT(cid) DO UPDATE SET
    sha256 = excluded.sha256,
    data_path = excluded.data_path,
    size_bytes = excluded.size_bytes;

-- name: GetMediaBlob :one
SELECT cid, sha256, data_path, size_bytes, pinned, last_access
FROM media_blobs WHERE cid = ?;

-- The imeta "x" tag carries a sha256, never a cid, so fetch-on-read
-- paths that hold the attachment (not the blob) look the blob up by
-- hash.
-- name: GetMediaBlobBySHA256 :one
SELECT cid, sha256, data_path, size_bytes, pinned, last_access
FROM media_blobs WHERE sha256 = ?;

-- Pinned blobs, least recently accessed first: the deterministic order
-- the eviction rule does not apply to but stats surfaces do.
-- name: ListPinnedMediaBlobs :many
SELECT cid, sha256, data_path, size_bytes, pinned, last_access
FROM media_blobs WHERE pinned != 0
ORDER BY last_access ASC, cid ASC;

-- Eviction candidates: cache (unpinned) blobs, least recently accessed
-- first - the LRU-ish rule from the ticket, expressed as an ordering the
-- caller walks until its budget is met.
-- name: ListEvictableMediaBlobs :many
SELECT cid, sha256, data_path, size_bytes, pinned, last_access
FROM media_blobs WHERE pinned = 0
ORDER BY last_access ASC, cid ASC;

-- name: SetMediaBlobPinned :exec
UPDATE media_blobs SET pinned = ? WHERE cid = ?;

-- Touch records an access for LRU purposes. last_access is caller-
-- supplied rather than unixepoch() so tests (and the clock-injected
-- module above them) can order accesses deterministically.
-- name: TouchMediaBlob :exec
UPDATE media_blobs SET last_access = ? WHERE cid = ?;

-- name: DeleteMediaBlob :exec
DELETE FROM media_blobs WHERE cid = ?;

-- name: MediaSizeStats :one
SELECT
    COALESCE(SUM(size_bytes), 0) AS total_bytes,
    COALESCE(SUM(CASE WHEN pinned != 0 THEN size_bytes ELSE 0 END), 0) AS pinned_bytes
FROM media_blobs;

-- The upload outbox (wasm-e2e ticket 02's store->respond reorder). One
-- row per put whose mirror fan-out runs in the background; the outbox
-- UI lists, retries, cancels.
-- name: PutMediaOutbox :exec
INSERT INTO media_outbox (cid, sha256, state, url, attempts, last_error, created_at, updated_at)
VALUES (?, ?, 'pending', '', 0, '', ?, ?)
ON CONFLICT(cid) DO UPDATE SET
    state = 'pending',
    last_error = '',
    updated_at = excluded.updated_at
WHERE media_outbox.state != 'canceled';

-- name: SetMediaOutboxUploaded :exec
UPDATE media_outbox SET state = 'uploaded', url = ?, attempts = attempts + 1, updated_at = ?
WHERE cid = ? AND state = 'pending';

-- name: SetMediaOutboxFailed :exec
UPDATE media_outbox SET state = 'failed', attempts = attempts + 1, last_error = ?, updated_at = ?
WHERE cid = ? AND state = 'pending';

-- name: SetMediaOutboxCanceled :exec
UPDATE media_outbox SET state = 'canceled', updated_at = ?
WHERE cid = ? AND state = 'pending';

-- name: GetMediaOutbox :one
SELECT cid, sha256, state, url, attempts, last_error, created_at, updated_at
FROM media_outbox WHERE cid = ?;

-- Newest first, every state: the outbox UI's listing (pending/failed are
-- the actionable rows; uploaded is history).
-- name: ListMediaOutbox :many
SELECT cid, sha256, state, url, attempts, last_error, created_at, updated_at
FROM media_outbox
ORDER BY created_at DESC, cid ASC
LIMIT ?;

-- name: CountPendingMediaOutbox :one
SELECT COUNT(*) FROM media_outbox WHERE state = 'pending';
