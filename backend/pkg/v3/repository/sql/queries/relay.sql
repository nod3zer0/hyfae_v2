-- name: UpsertRelay :exec
-- Upsert only rewrites relay_type: a disable flag set on an existing
-- row must survive a re-add of the same relay (UpsertRelay's ON CONFLICT
-- clause never touches user_disabled).
INSERT INTO relays (url, relay_type) VALUES (?, ?)
ON CONFLICT(url) DO UPDATE SET relay_type = excluded.relay_type;

-- name: SetRelayDisabled :exec
INSERT INTO relays (url, relay_type, user_disabled) VALUES (?, 0, ?)
ON CONFLICT(url) DO UPDATE SET user_disabled = excluded.user_disabled;

-- name: DeleteRelay :exec
DELETE FROM relays WHERE url = ?;

-- name: ListRelays :many
SELECT url, relay_type, user_disabled FROM relays ORDER BY url;
