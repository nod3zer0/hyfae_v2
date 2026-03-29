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

-- name: GetConversations :many
SELECT
    CASE WHEN sender_pub = sqlc.arg(current_pub) THEN receiver_pub ELSE sender_pub END as peer_pub,
    MAX(created_at) as last_activity
FROM direct_message
WHERE sender_pub = sqlc.arg(current_pub) OR receiver_pub = sqlc.arg(current_pub)
GROUP BY peer_pub
ORDER BY last_activity DESC;

-- name: GetMessagesWithNode :many
SELECT * FROM direct_message 
WHERE (sender_pub = ?1 AND receiver_pub = ?2) 
   OR (sender_pub = ?2 AND receiver_pub = ?1)
ORDER BY created_at ASC;

-- name: InsertDirectMessage :exec
INSERT INTO direct_message (id, sender_pub, receiver_pub, encrypted_content, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: GetRelays :many
SELECT * FROM relay ORDER BY url ASC;

-- name: InsertRelay :exec
INSERT INTO relay (url, is_custom) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteRelay :exec
DELETE FROM relay WHERE url = ?;

-- name: DeleteRelationship :exec
DELETE FROM relationship WHERE from_pub = ? AND to_pub = ? AND kind = ?;

-- name: InsertPost :exec
INSERT INTO post (event_id, author_pub, content, signature, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: GetFeedPosts :many
SELECT * FROM post ORDER BY created_at DESC LIMIT ?;

-- name: GetPostsByAuthor :many
SELECT * FROM post WHERE author_pub = ? ORDER BY created_at DESC LIMIT ?;

