-- Post read state (ADR 0031): the per-viewer attention record the feed
-- filters on. Written only by post.markRead, read by the feed's
-- pre-cap pass. NOTE: keep every comment in this file ASCII only -
-- sqlc's SQLite lexer mis-parses non-ASCII and silently truncates the
-- generated query.

-- name: SavePostRead :execrows
-- Insert-or-ignore, the SaveNoteOrigins discipline: first impression
-- wins, a re-report of an already-read note is an idempotent no-op.
-- execrows so the adapter can count newly recorded reads without a
-- second query.
INSERT INTO post_reads (note_id) VALUES (?)
ON CONFLICT(note_id) DO NOTHING;

-- name: TouchPostRead :exec
-- The ADR 0032 half of a re-report: when SavePostRead's insert
-- returns 0 (already read), the adapter touches read_at so it records
-- LAST attention, not first. Marked's count still comes from the
-- insert, so the two disciplines never tangle.
UPDATE post_reads SET read_at = unixepoch() WHERE note_id = ?;

-- name: NewCommentsSinceRead :many
-- The resurfacing signal (ADR 0032): for every read post, how many
-- comments arrived after the viewer last attended it, and when the
-- newest of those landed. post_reads is per-viewer-local (one user
-- per store), so joining it to comments here is legitimate; there
-- are no bind parameters, so sqlc resolves the join cleanly. Returns
-- only read posts that have newer comments - the shortlist input.
SELECT r.note_id    AS post_id,
       COUNT(*)     AS new_comments,
       MAX(c.timestamp) AS last_comment_at
FROM post_reads r
JOIN notes c ON c.root_id = r.note_id
WHERE c.kind = 1111 AND c.timestamp > r.read_at
GROUP BY r.note_id;
