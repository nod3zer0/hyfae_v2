-- name: SaveDM :exec
-- Append-only insert. A primary-key collision is deliberately not an
-- error path callers must handle: the rumor id is content-derived, so
-- a collision means this exact message is already stored and INSERT
-- OR IGNORE is the idempotence rule itself (ADR 0025).
INSERT OR IGNORE INTO dm_messages (id, author, peer, content, refs, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListDMsByPeer :many
SELECT id, author, peer, content, refs, created_at FROM dm_messages
WHERE peer = ? ORDER BY created_at ASC, id ASC;

-- name: ListDMConversations :many
-- One row per peer: their most recent message. Peer-keyed both ways
-- (see the schema comment) so this projection is the whole
-- conversation derivation. The latest row is picked by (created_at,
-- id) ordered, not MAX(created_at) alone: two messages can share a
-- second, and an unordered pick would return one row per tie instead
-- of one per peer.
SELECT m.id, m.author, m.peer, m.content, m.refs, m.created_at
FROM dm_messages m
WHERE m.id = (
    SELECT inner_m.id FROM dm_messages inner_m
    WHERE inner_m.peer = m.peer
    ORDER BY inner_m.created_at DESC, inner_m.id DESC
    LIMIT 1
)
ORDER BY m.created_at DESC, m.id DESC;

-- name: CountDMs :one
SELECT COUNT(*) FROM dm_messages;
