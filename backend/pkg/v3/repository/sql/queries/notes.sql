-- name: GetNote :one
SELECT id, content, timestamp, author_pubkey, kind
FROM notes WHERE id = ?;

-- name: ListNotes :many
SELECT id, content, timestamp, author_pubkey, kind
FROM notes ORDER BY timestamp DESC;

-- name: ListNotesByAuthor :many
SELECT id, content, timestamp, author_pubkey, kind
FROM notes WHERE author_pubkey = ? ORDER BY timestamp DESC;

-- name: ListNotesByKind :many
SELECT id, content, timestamp, author_pubkey, kind
FROM notes WHERE kind = ? ORDER BY timestamp DESC;

-- name: SaveNote :exec
INSERT INTO notes (id, content, timestamp, author_pubkey, kind)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    content       = excluded.content,
    timestamp     = excluded.timestamp,
    author_pubkey = excluded.author_pubkey,
    kind          = excluded.kind;

-- name: DeleteNote :exec
DELETE FROM notes WHERE id = ?;
