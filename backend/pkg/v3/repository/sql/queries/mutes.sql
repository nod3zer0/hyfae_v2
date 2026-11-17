-- Blocked people / personal mutes (block-and-report ticket 01). Keep
-- every comment ASCII only - sqlc's SQLite lexer mis-parses non-ASCII
-- and emits a truncated query.

-- name: BlockPerson :exec
INSERT INTO blocked_people (pubkey, blocked_at)
VALUES (?, unixepoch())
ON CONFLICT(pubkey) DO NOTHING;

-- name: UnblockPerson :exec
DELETE FROM blocked_people WHERE pubkey = ?;

-- name: ListBlockedPeople :many
SELECT pubkey FROM blocked_people ORDER BY blocked_at DESC, pubkey ASC;

-- name: ListBlockedPeopleDetailed :many
SELECT pubkey, blocked_at FROM blocked_people
ORDER BY blocked_at DESC, pubkey ASC;

-- name: IsPersonBlocked :one
SELECT COUNT(*) AS n FROM blocked_people WHERE pubkey = ?;
