-- Profile labels (block-and-report ticket 02), the person-targeted
-- sibling of post_labels' queries: same upsert shape, same
-- created_at stale-replay guard.

-- name: UpsertPersonLabel :exec
INSERT INTO person_labels (subject_pubkey, labeler_pubkey, namespace, value, reason, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(subject_pubkey, labeler_pubkey, namespace, value) DO UPDATE SET
    reason = excluded.reason,
    created_at = excluded.created_at
WHERE excluded.created_at > person_labels.created_at;

-- Every labeler's current label on one person, oldest first - the raw
-- material personFlags weights by its own trust in each labeler.
-- name: ListPersonLabels :many
SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at
FROM person_labels
WHERE subject_pubkey = ?
ORDER BY created_at ASC;
