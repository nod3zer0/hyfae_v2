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

-- name: HotRepostedPosts :many
-- ADR 0032's hot list, reposts axis: posts that gathered at least
-- minCount reposts since the window opened, hottest first, bounded.
-- One grouped query per feed call, never a per-id loop.
SELECT post_id, COUNT(*) AS n
FROM post_reposts
WHERE created_at >= ?
GROUP BY post_id
HAVING COUNT(*) >= ?
ORDER BY n DESC
LIMIT ?;

-- name: ListRepostsByReposter :many
-- One reposter's boosts, newest first: the own-profile (or peer profile)
-- "Boosts" surface's read. Pagination rides the same (createdAt, postId)
-- cursor tuple the feeds use; the event id tie-break keeps a
-- same-second cohort stable across older pages. The repost row is the
-- act's record; the note join happens in Go (a boost of a note this node
-- no longer holds is a dead reference the op skips, not an error).
SELECT post_id, reposter_pubkey, repost_event_id, created_at
FROM post_reposts WHERE reposter_pubkey = ?
ORDER BY created_at DESC, post_id DESC LIMIT ?;

-- name: ListRepostsByReposterBefore :many
-- The older page half: rows strictly past the (createdAt, postId)
-- boundary.
SELECT post_id, reposter_pubkey, repost_event_id, created_at
FROM post_reposts
WHERE reposter_pubkey = ?
  AND (created_at < ? OR (created_at = ? AND post_id < ?))
ORDER BY created_at DESC, post_id DESC LIMIT ?;
