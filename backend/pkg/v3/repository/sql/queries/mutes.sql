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

-- The complete-set replace (own kind:10000 ingest): the wire edition
-- IS the whole set, so applying it is a swap, not a merge.
-- name: ClearBlockedPeople :exec
DELETE FROM blocked_people;

-- The version anchor (mute_list_versions, the follow_lists shape):
-- the high-water mark a stale edition must not fall below.
-- name: GetMuteListVersion :one
SELECT COALESCE(
    (SELECT updated_at FROM mute_list_versions WHERE owner = ?), 0
) AS version;

-- name: BumpMuteListVersion :exec
INSERT INTO mute_list_versions (owner, updated_at)
VALUES (?, ?)
ON CONFLICT(owner) DO UPDATE SET
    updated_at = excluded.updated_at
WHERE excluded.updated_at >= mute_list_versions.updated_at;
