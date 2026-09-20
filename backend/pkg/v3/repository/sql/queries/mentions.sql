-- Mention edges (shelf-mentions): a post-to-post plain reference.
-- NOTE: keep every comment in this file ASCII only - sqlc's SQLite lexer
-- mis-parses non-ASCII and silently truncates the generated query.

-- name: SavePostMention :exec
-- Insert-or-ignore: re-ingesting the same mention (relay replay, a
-- re-fetched network copy) collapses to one row, matching Save's
-- idempotence discipline.
INSERT INTO post_mentions (mentioning_id, mentioned_id) VALUES (?, ?)
ON CONFLICT(mentioning_id, mentioned_id) DO NOTHING;

-- name: ListPostMentions :many
-- Backlinks for one post: every mention of it, most recent first, with
-- the mentioning post's own note row joined. LEFT JOIN on purpose -
-- mentioning_id is deliberately NOT a foreign key (see schema.sql): a
-- mention can arrive over relay backfill before the mentioning post
-- itself, and such a row must not be SQL-invisible. The caller drops
-- rows whose joined note is missing, or renders the bare reference.
SELECT m.mentioning_id,
       n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event
FROM post_mentions m
LEFT JOIN notes n ON n.id = m.mentioning_id
WHERE m.mentioned_id = ?
ORDER BY n.timestamp DESC;

-- name: CountPostMentions :one
-- The "N posts mention this" panel's number, computed over locally held
-- mentioning posts only (rows whose note we never ingested do not count
-- toward a panel that lists notes).
SELECT COUNT(*) FROM post_mentions m
JOIN notes n ON n.id = m.mentioning_id
WHERE m.mentioned_id = ?;
