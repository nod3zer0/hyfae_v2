-- Note origins (i18n ticket 08): relay provenance for notes, the
-- storage that lets post.editions' sibling fetch prefer the relays
-- where the original was actually observed (ticket 05 scope 3).
-- NOTE: keep every comment in this file ASCII only - sqlc's SQLite lexer
-- mis-parses non-ASCII and silently truncates the generated query.

-- name: SaveNoteOrigins :exec
-- Insert-or-ignore, one statement per (note, relay) pair: re-observing
-- a note on a relay it was already seen on collapses to one row, the
-- SavePostEdition discipline (seen is seen).
INSERT INTO note_origins (note_id, relay_id) VALUES (?, ?)
ON CONFLICT(note_id, relay_id) DO NOTHING;

-- name: ListNoteOrigins :many
-- The relays a note was observed on, most recent first. The reader is
-- fetchEditionSiblings' RelayHints seed.
SELECT relay_id FROM note_origins WHERE note_id = ?
ORDER BY seen_at DESC;
