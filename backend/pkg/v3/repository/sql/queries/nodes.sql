-- name: GetNode :one
SELECT pubkey, description FROM nodes WHERE pubkey = ?;

-- name: ListNodes :many
SELECT pubkey, description FROM nodes ORDER BY pubkey;

-- name: SaveNode :exec
INSERT INTO nodes (pubkey, description)
VALUES (?, ?)
ON CONFLICT(pubkey) DO UPDATE SET description = excluded.description;

-- name: DeleteNode :exec
DELETE FROM nodes WHERE pubkey = ?;
