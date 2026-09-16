-- name: GetNote :one
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event
FROM notes WHERE id = ?;

-- name: ListNotes :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event
FROM notes ORDER BY timestamp DESC;

-- name: ListNotesByAuthor :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event
FROM notes WHERE author_pubkey = ? ORDER BY timestamp DESC;

-- name: ListNotesByKind :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event
FROM notes WHERE kind = ? ORDER BY timestamp DESC;

-- name: ListNotesByRoot :many
-- Every note in a thread (a comment, at any nesting depth, whose root_id
-- is this thread's root), oldest first: the natural reading order for a
-- discussion, unlike every other List* here which orders newest first.
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event
FROM notes WHERE root_id = ? ORDER BY timestamp ASC;

-- name: SaveNote :exec
INSERT INTO notes (id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    content       = excluded.content,
    timestamp     = excluded.timestamp,
    author_pubkey = excluded.author_pubkey,
    kind          = excluded.kind,
    root_id       = excluded.root_id,
    parent_id     = excluded.parent_id,
    parent_author = excluded.parent_author,
    raw_event     = excluded.raw_event;

-- name: DeleteNote :exec
DELETE FROM notes WHERE id = ?;

-- name: AddNoteTag :exec
INSERT INTO note_tags (note_id, tag) VALUES (?, ?)
ON CONFLICT(note_id, tag) DO NOTHING;

-- name: DeleteNoteTags :exec
DELETE FROM note_tags WHERE note_id = ?;

-- name: ListTagsForNote :many
SELECT tag FROM note_tags WHERE note_id = ? ORDER BY tag ASC;

-- name: ListNotesByTag :many
-- Filtered to a single kind, not just a tag: a comment (ticket 11) copies
-- its root's tags for rating credit, so a plain tag-only query would mix
-- comments in with whatever kind the caller actually wants back.
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event
FROM notes n
JOIN note_tags t ON t.note_id = n.id
WHERE t.tag = ? AND n.kind = ?
ORDER BY n.timestamp DESC;
