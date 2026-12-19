-- name: PutDocument :exec
INSERT INTO documents (namespace, id, body, revision) VALUES (?, ?, ?, ?)
    ON CONFLICT(namespace, id) DO UPDATE SET body = excluded.body, revision = excluded.revision;

-- name: GetDocument :one
SELECT namespace, id, body, revision FROM documents WHERE namespace = ? AND id = ?;

-- name: ListDocuments :many
SELECT namespace, id, body, revision FROM documents WHERE namespace = ? ORDER BY id;

-- name: DeleteDocument :exec
DELETE FROM documents WHERE namespace = ? AND id = ?;
