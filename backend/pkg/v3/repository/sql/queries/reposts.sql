-- name: SaveRepost :exec
-- Upsert-by-primary-key as insert-or-ignore: a reposter's second repost of
-- the same post is a no-op, not a new row, so (post, reposter) stays the
-- pair's identity and count-per-post doesn't inflate.
INSERT INTO post_reposts (post_id, reposter_pubkey, repost_event_id, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(post_id, reposter_pubkey) DO NOTHING;

-- name: CountRepostsForPost :one
SELECT COUNT(*) AS n FROM post_reposts WHERE post_id = ?;

-- name: GetRepost :one
SELECT post_id, reposter_pubkey, repost_event_id, created_at
FROM post_reposts WHERE post_id = ? AND reposter_pubkey = ?;
