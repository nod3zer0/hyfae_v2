-- name: UpsertFriendship :exec
-- Last-write-wins by updated_at: a conflicting write older than the stored
-- row is silently ignored rather than regressing status/direction. Merging
-- simultaneous bilateral requests (both peers requesting each other at once)
-- is the friendship module's responsibility, not this storage layer's.
INSERT INTO friendships (peer_pubkey, direction, status, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(peer_pubkey) DO UPDATE SET
    direction = excluded.direction,
    status = excluded.status,
    updated_at = excluded.updated_at
WHERE excluded.updated_at >= friendships.updated_at;

-- name: GetFriendship :one
SELECT peer_pubkey, direction, status, updated_at FROM friendships WHERE peer_pubkey = ?;

-- name: ListFriendships :many
SELECT peer_pubkey, direction, status, updated_at FROM friendships ORDER BY updated_at DESC, peer_pubkey ASC;

-- name: ListFriendshipsByStatus :many
SELECT peer_pubkey, direction, status, updated_at FROM friendships WHERE status = ? ORDER BY updated_at DESC, peer_pubkey ASC;

-- name: DeleteFriendship :exec
DELETE FROM friendships WHERE peer_pubkey = ?;
