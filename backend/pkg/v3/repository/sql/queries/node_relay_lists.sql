-- name: DeleteRelayListRows :exec
-- One NIP-65 edition is the author's complete relay list, so an
-- edition lands as a wholesale replacement. The delete is <=, not <:
-- an edition of the same second is not older and may still be the
-- newer commit, so the replace must apply (the follow list rule).
-- NOTE: keep this comment ASCII only - sqlc's SQLite lexer mis-parses
-- non-ASCII and emits a truncated query.
DELETE FROM node_relay_lists
WHERE pubkey = ? AND updated_at <= ?;

-- name: AddRelayListRow :exec
INSERT INTO node_relay_lists (pubkey, relay_id, role, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(pubkey, relay_id) DO UPDATE SET
    role = excluded.role,
    updated_at = excluded.updated_at
WHERE excluded.updated_at >= node_relay_lists.updated_at;

-- name: BumpRelayListVersion :exec
-- The list's version anchor: the highest edition ever stored for the
-- pubkey, in its own row so it survives the row deletion of an emptied
-- list (the follow_lists anchor reasoning).
INSERT INTO node_relay_list_versions (pubkey, updated_at)
VALUES (?, ?)
ON CONFLICT(pubkey) DO UPDATE SET updated_at = excluded.updated_at
WHERE excluded.updated_at >= node_relay_list_versions.updated_at;

-- name: GetRelayListVersion :one
SELECT COALESCE(
    (SELECT updated_at FROM node_relay_list_versions WHERE pubkey = ?),
    0
) AS version;

-- name: ListRelayListFor :many
SELECT relay_id, role FROM node_relay_lists
WHERE pubkey = ? ORDER BY relay_id ASC;

-- name: ListAllRelayLists :many
SELECT pubkey, relay_id, role FROM node_relay_lists
ORDER BY pubkey ASC, relay_id ASC;

-- name: RelayListHolders :many
-- Every pubkey advertising this relay, with the role each one gave it
-- (the network map's relay-node membership read).
SELECT pubkey, role FROM node_relay_lists
WHERE relay_id = ? ORDER BY pubkey ASC;
