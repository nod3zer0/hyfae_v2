-- Media labels (media-flags ticket 01), the attachment-targeted sibling
-- of post and person labels. The x target is a NIP-92 content hash.

-- name: UpsertMediaLabel :exec
INSERT INTO media_labels (sha256, labeler_pubkey, namespace, value, reason, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(sha256, labeler_pubkey, namespace, value) DO UPDATE SET
    reason = excluded.reason,
    created_at = excluded.created_at
WHERE excluded.created_at > media_labels.created_at;

-- Every labeler's current label on one attachment, oldest first.
-- name: ListMediaLabels :many
SELECT sha256, labeler_pubkey, namespace, value, reason, created_at
FROM media_labels
WHERE sha256 = ?
ORDER BY created_at ASC;

-- Feed-page batch (ticket 02). Executed raw in notes.go: sqlc cannot
-- resolve a bind parameter inside json_each(). The query is one round
-- trip for every distinct attachment hash on the page:
-- SELECT sha256, labeler_pubkey, namespace, value, reason, created_at
-- FROM media_labels
-- WHERE sha256 IN (SELECT value FROM json_each(?))
-- ORDER BY created_at ASC, sha256 ASC, labeler_pubkey ASC;

-- One flagger's held media labels, newest first (moderation-ux
-- ticket 06, the flagger detail view's media half).
-- name: ListMediaLabelsByLabeler :many
SELECT sha256, labeler_pubkey, namespace, value, reason, created_at
FROM media_labels
WHERE labeler_pubkey = ?
ORDER BY created_at DESC;

-- The flagger roster's whole-corpus read: every held media label,
-- newest first, grouped by labeler in Go (moderation-ux ticket 06).
-- name: ListAllMediaLabels :many
SELECT sha256, labeler_pubkey, namespace, value, reason, created_at
FROM media_labels
ORDER BY created_at DESC;
