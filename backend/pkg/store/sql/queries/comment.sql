-- name: InsertComment :exec
INSERT INTO comment (event_id, root_event_id, root_kind, root_author_pub,
    parent_event_id, parent_author_pub, author_pub, content, created_at, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(event_id) DO NOTHING;

-- name: ListCommentsByRoot :many
SELECT * FROM comment WHERE root_event_id = ? ORDER BY created_at ASC;
