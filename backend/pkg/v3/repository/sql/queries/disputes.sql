-- name: UpsertDispute :exec
INSERT INTO tag_disputes (post_id, tag, disputer_pubkey, status, created_at)
VALUES (?, ?, ?, 'pending', ?)
ON CONFLICT(post_id, tag, disputer_pubkey) DO UPDATE SET
    created_at = excluded.created_at;

-- name: GetDispute :one
SELECT post_id, tag, disputer_pubkey, status, created_at
FROM tag_disputes WHERE post_id = ? AND tag = ? AND disputer_pubkey = ?;

-- name: ResolveDispute :execresult
-- Only a pending dispute can be resolved: a resolution is a one-way,
-- terminal transition, so resolving twice (compounding a trust penalty)
-- or flipping an already-resolved verdict (without reversing its effect)
-- must both be impossible, enforced here by RowsAffected, not just by
-- callers remembering to check first.
UPDATE tag_disputes SET status = ?
WHERE post_id = ? AND tag = ? AND disputer_pubkey = ? AND status = 'pending';

-- name: ListDisputes :many
SELECT post_id, tag, disputer_pubkey, status, created_at
FROM tag_disputes ORDER BY created_at DESC;

-- name: ListDisputesForPost :many
SELECT post_id, tag, disputer_pubkey, status, created_at
FROM tag_disputes WHERE post_id = ? ORDER BY created_at DESC;
