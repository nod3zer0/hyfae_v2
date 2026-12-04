-- Objects (the objects feature, .scratch/objects/spec.md): link and
-- media-hash object reads over held notes. Keep every comment ASCII
-- only - sqlc's SQLite lexer mis-parses non-ASCII and emits a truncated
-- query.

-- name: AddNoteURL :exec
INSERT INTO note_urls (note_id, url) VALUES (?, ?)
ON CONFLICT(note_id, url) DO NOTHING;

-- name: DeleteNoteURLs :exec
DELETE FROM note_urls WHERE note_id = ?;

-- The recency-windowed link census: which normalized URLs the held
-- kind-scoped posts carry inside the window, busiest first. Same
-- kind scoping and ring exclusion as CountPostsPerTagSince.
-- name: CountPostsPerURLSince :many
SELECT u.url AS url, COUNT(*) AS n
FROM note_urls u
JOIN notes n ON n.id = u.note_id
WHERE n.kind = ? AND n.discovered = 0 AND n.timestamp >= ?
GROUP BY u.url
ORDER BY n DESC, u.url ASC
LIMIT ?;

-- The recency-windowed media census over the media module's attachment
-- evidence (one row per held event attachment, indexed by sha256).
-- Orphan evidence - rows whose wrapping note is gone or unheld - drops
-- out on the join, the same natural cleanup the census join gives
-- note_urls.
-- name: CountPostsPerSHA256Since :many
SELECT a.sha256 AS sha256, COUNT(*) AS n
FROM media_attachments a
JOIN notes n ON n.id = a.reference_id
WHERE n.kind = ? AND n.discovered = 0 AND n.timestamp >= ? AND a.sha256 != ''
GROUP BY a.sha256
ORDER BY n DESC, a.sha256 ASC
LIMIT ?;

-- One object's kind-1 feed slice, newest first: posts carrying the URL
-- as an r tag. Discovery rows excluded (a stranger's ring sample is
-- not an object's held activity).
-- name: ListNotesByURL :many
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
FROM notes n
JOIN note_urls u ON u.note_id = n.id
WHERE u.url = ? AND n.kind = ? AND n.discovered = 0
ORDER BY n.timestamp DESC, n.id DESC;

-- Posts carrying one media hash as an attachment.
-- name: ListNotesBySHA256 :many
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
FROM notes n
JOIN media_attachments a ON a.reference_id = n.id
WHERE a.sha256 = ? AND n.kind = ? AND n.discovered = 0
ORDER BY n.timestamp DESC, n.id DESC;

-- Device-local blocked objects (grilling Q10): the strike read and the
-- verdict writes. No purge, no gate - the block's teeth are the census
-- strike and the empty object feed slice, applied Go-side.
-- name: BlockObject :exec
INSERT INTO blocked_objects (kind, value, blocked_at)
VALUES (?, ?, unixepoch())
ON CONFLICT(kind, value) DO NOTHING;

-- name: UnblockObject :exec
DELETE FROM blocked_objects WHERE kind = ? AND value = ?;

-- name: ListBlockedObjects :many
SELECT kind, value, blocked_at FROM blocked_objects
ORDER BY blocked_at DESC, kind ASC, value ASC;

-- The slice-side gate: one object verdict's live check. The read
-- refuses the blocked object entirely - the census flags the row, the
-- slice empties, one enforcement point for both.
-- name: IsObjectBlocked :one
SELECT COUNT(*) AS n FROM blocked_objects WHERE kind = ? AND value = ?;

-- URL labels (the objects feature): the same latest-per-labeler upsert
-- media_labels runs, keyed by the normalized link.
-- name: UpsertURLLabel :exec
INSERT INTO url_labels (url, labeler_pubkey, namespace, value, reason, created_at, event_id)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(url, labeler_pubkey, namespace, value) DO UPDATE SET
    reason = excluded.reason,
    created_at = excluded.created_at,
    event_id = excluded.event_id
WHERE excluded.created_at >= url_labels.created_at;

-- name: ListURLLabels :many
SELECT url, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM url_labels WHERE url = ?
ORDER BY created_at ASC, labeler_pubkey ASC;

-- Link previews: the cache read, the insert with its LRU cap, and the
-- stale-row sweep the fetch path runs. failed=1 rows are the negative
-- cache; they retry only after their own shorter TTL (Go-side decision,
-- the row carries fetched_at).
-- name: GetURLPreviews :many
SELECT url, title, description, image_url, failed, fetched_at
FROM url_previews WHERE url IN (SELECT value FROM json_each(?));

-- name: SaveURLPreview :exec
INSERT INTO url_previews (url, title, description, image_url, failed, fetched_at)
VALUES (?, ?, ?, ?, ?, unixepoch())
ON CONFLICT(url) DO UPDATE SET
    title = excluded.title,
    description = excluded.description,
    image_url = excluded.image_url,
    failed = excluded.failed,
    fetched_at = excluded.fetched_at;

-- name: TrimURLPreviews :exec
DELETE FROM url_previews WHERE url NOT IN (
    SELECT url FROM url_previews ORDER BY fetched_at DESC, url ASC LIMIT ?
);

-- URL search runs raw on the pool (the json_each precedent): sqlc's
-- SQLite analyzer cannot type a LIKE-bound fragment parameter.
