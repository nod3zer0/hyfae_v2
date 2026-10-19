-- name: ReplaceFollowList :exec
-- One kind-3 edition is the follower's complete list, so an edition
-- lands as a wholesale replacement, guarded by updated_at so a stale
-- replay cannot resurrect an edge a newer edition removed (the
-- wiki_endorsements guard shape). The delete is <=, not <: an edition
-- of the same second is not older and may still be the newer commit
-- (the Go-level version check ordered it), so the replace must apply.
-- NOTE: keep this comment ASCII only - sqlc's SQLite lexer mis-parses
-- non-ASCII and emits a truncated query.
DELETE FROM follow_edges
WHERE follower = ? AND updated_at <= ?;

-- name: AddFollowEdge :exec
INSERT INTO follow_edges (follower, followed, updated_at)
VALUES (?, ?, ?)
ON CONFLICT(follower, followed) DO UPDATE SET
    updated_at = excluded.updated_at
WHERE excluded.updated_at >= follow_edges.updated_at;

-- name: BumpFollowListVersion :exec
-- The list's version anchor: the highest edition ever stored, in its
-- own row so it survives the edge deletion of an emptied list (a MAX
-- over the edges would fall back to 0 the moment the list empties and
-- let a stale replay resurrect what the emptying edition removed).
INSERT INTO follow_lists (follower, updated_at)
VALUES (?, ?)
ON CONFLICT(follower) DO UPDATE SET
    updated_at = excluded.updated_at
WHERE excluded.updated_at >= follow_lists.updated_at;

-- name: ListFollowing :many
SELECT followed FROM follow_edges WHERE follower = ? ORDER BY followed ASC;

-- name: GetFollowListVersion :one
SELECT COALESCE(
    (SELECT fl.updated_at FROM follow_lists fl WHERE fl.follower = ?),
    COALESCE((SELECT MAX(fe.updated_at) FROM follow_edges fe WHERE fe.follower = ?), 0)
) AS version;

-- name: ListKnownFollowers :many
SELECT DISTINCT follower FROM follow_edges ORDER BY follower ASC;

-- name: ListFollowers :many
-- Reverse lookup over follow_edges: who follows the given pubkey,
-- backed by idx_follow_edges_followed. The trust-share audience
-- (ADR 0028): followers are the consented recipients of a node's
-- WoT gossip, mirroring how they already opted into its posts.
SELECT follower FROM follow_edges WHERE followed = ? ORDER BY follower ASC;
