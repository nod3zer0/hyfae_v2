-- name: GetUser :one
SELECT * FROM user LIMIT 1;

-- name: UpsertUser :exec
INSERT INTO user (nostr_pub, encrypted_nostr_priv, nickname)
VALUES (?, ?, ?)
ON CONFLICT(nostr_pub) DO UPDATE SET
    encrypted_nostr_priv = excluded.encrypted_nostr_priv,
    nickname = excluded.nickname;

-- name: InsertNode :exec
INSERT INTO node (nostr_pub) VALUES (?) ON CONFLICT DO NOTHING;

-- name: InsertRelationship :exec
INSERT INTO relationship (from_pub, to_pub, kind, created_at)
VALUES (?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(from_pub, to_pub) DO UPDATE SET
    kind = excluded.kind;

-- name: GetFriends :many
SELECT to_pub FROM relationship WHERE from_pub = ? AND kind = 'friend';

-- name: GetGraphNodes :many
SELECT * FROM node;

-- name: GetGraphEdges :many
SELECT * FROM relationship;
