-- Per-note static embeddings (tag-suggestion ticket 01). Derived
-- data: written by the local embedder, dead with the note (FK
-- cascade). One row per note - a re-embed replaces, it never
-- accumulates.
-- name: SaveNoteEmbedding :exec
INSERT INTO note_embeddings (note_id, vector) VALUES (?, ?)
ON CONFLICT(note_id) DO UPDATE SET
    vector = excluded.vector;

-- The KNN corpus read (tag-suggestion ticket 01): every held note of
-- the corpus kind that has been embedded, with its tags - one row per
-- (note, tag), the raw material the suggest op similarity-weights.
-- Same scope rules as every other corpus read: kind-filtered (comments
-- copy their root's tags, so an unscoped read would pollute the tag
-- evidence), and discovery rows excluded (strangers' sampled posts are
-- not first-class corpus). Limit is a bound for the read, newest first -
-- the caller's K is its own business, this only caps the scan.
-- NOTE the note_id/tag tiebreakers: the caller folds these rows back
-- per note and the fold requires each note's rows to be contiguous.
-- Timestamp alone does not guarantee that (two same-second notes could
-- interleave under a different query plan), note_id does. Keep this
-- comment ASCII only - sqlc's SQLite lexer mis-parses non-ASCII and
-- emits a truncated query.
-- name: ListNoteEmbeddings :many
SELECT e.note_id, e.vector, t.tag
FROM note_embeddings e
JOIN notes n ON n.id = e.note_id
LEFT JOIN note_tags t ON t.note_id = e.note_id
WHERE n.kind = ? AND n.discovered = 0
ORDER BY n.timestamp DESC, e.note_id, t.tag
LIMIT ?;

-- The backfill read (tag-suggestion ticket 01): held notes of the
-- corpus kind that have no embedding row yet, newest first, content
-- included so the backfiller computes without a second read per row.
-- Pre-existing corpora - posts stored before the model artifact
-- arrived - would otherwise never join the KNN corpus at all, which
-- is exactly the users with the most content. Same corpus scope as
-- the read above: kind-filtered, discovery excluded.
-- name: ListNotesNeedingEmbedding :many
SELECT n.id, n.content
FROM notes n
LEFT JOIN note_embeddings e ON e.note_id = n.id
WHERE n.kind = ? AND n.discovered = 0 AND e.note_id IS NULL
ORDER BY n.timestamp DESC
LIMIT ?;
