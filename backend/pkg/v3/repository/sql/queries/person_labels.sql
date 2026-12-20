-- Profile labels (block-and-report ticket 02), the person-targeted
-- sibling of post_labels' queries: same upsert shape, same
-- created_at stale-replay guard.

-- name: UpsertPersonLabel :exec
INSERT INTO person_labels (subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(subject_pubkey, labeler_pubkey, namespace, value) DO UPDATE SET
    reason = excluded.reason,
    created_at = excluded.created_at,
    event_id = excluded.event_id
WHERE excluded.created_at > person_labels.created_at;

-- Every labeler's current label on one person, oldest first - the raw
-- material personFlags weights by its own trust in each labeler.
-- name: ListPersonLabels :many
SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM person_labels
WHERE subject_pubkey = ?
ORDER BY created_at ASC;

-- Every person label carrying exactly this value, across all subjects,
-- oldest first. The read that goes the other way round: a migration claim
-- targets the NEW key, so "who claims to be me now?" is a question about a
-- value and not about a subject this node already holds (ADR 0041). Exact
-- match, never a prefix - the compound values are built so that one whole
-- statement is one exact string. idx_person_labels_value is what serves it;
-- the primary key leads with subject_pubkey and cannot.
-- name: ListPersonLabelsWithValue :many
SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM person_labels
WHERE value = ?
ORDER BY created_at ASC;

-- The flag inbox: every held person label, newest first, bounded by the
-- caller. This is the cross-subject read that personFlags (one subject)
-- deliberately is not.
-- name: ListAllPersonLabels :many
SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM person_labels
ORDER BY created_at DESC
LIMIT ?;

-- One flagger's held person labels, newest first (moderation-ux
-- ticket 06, the flagger detail view's person half). Backed by
-- idx_person_labels_labeler.
-- name: ListPersonLabelsByLabeler :many
SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM person_labels
WHERE labeler_pubkey = ?
ORDER BY created_at DESC;

-- One report by its signed event id (ADR 0060 report detail).
-- name: GetPersonLabelByEvent :one
SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM person_labels WHERE event_id = ?;

-- Person labels' retraction half (moderation-ux ticket 13): the shared
-- registry keys the kind:5 deletion by the label's event id.
-- name: DeletePersonLabelByEvent :execrows
DELETE FROM person_labels
WHERE event_id = ? AND labeler_pubkey = ?;
