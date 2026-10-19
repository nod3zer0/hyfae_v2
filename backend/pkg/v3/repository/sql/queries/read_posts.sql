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
