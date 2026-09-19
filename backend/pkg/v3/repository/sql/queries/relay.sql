-- name: UpsertRelay :exec
INSERT INTO relays (url, relay_type) VALUES (?, ?)
ON CONFLICT(url) DO UPDATE SET relay_type = excluded.relay_type;

-- name: DeleteRelay :exec
DELETE FROM relays WHERE url = ?;

-- name: ListRelays :many
SELECT url, relay_type FROM relays ORDER BY url;
