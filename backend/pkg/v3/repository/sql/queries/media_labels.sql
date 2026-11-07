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
