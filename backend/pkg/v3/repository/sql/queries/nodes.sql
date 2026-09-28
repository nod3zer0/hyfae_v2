-- One author's profile row. name/avatar_url are the NIP-01 kind-0
-- metadata this node has seen for them (kind-0-profiles ticket 03);
-- updated_at is the winning event's created_at, the guard a stale
-- replayed edition cannot roll back.
-- name: GetNode :one
SELECT pubkey, description, name, avatar_url FROM nodes WHERE pubkey = ?;

-- name: ListNodes :many
SELECT pubkey, description, name, avatar_url FROM nodes ORDER BY pubkey;

-- Timestamp-guarded upsert, the wiki_endorsements/follow shape: a
-- kind-0 replay older than what the table holds is dropped, so the
-- newest profile anyone signed always wins. The WHERE can only
-- fail on conflict (the insert path needs no guard - nothing
-- pre-exists to be stale against).
-- name: SaveNode :exec
INSERT INTO nodes (pubkey, description, name, avatar_url, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(pubkey) DO UPDATE SET
    description = excluded.description,
    name = excluded.name,
    avatar_url = excluded.avatar_url,
    updated_at = excluded.updated_at
WHERE excluded.updated_at > nodes.updated_at;

-- name: DeleteNode :exec
DELETE FROM nodes WHERE pubkey = ?;
