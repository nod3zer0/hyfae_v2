-- name: GetUser :one
SELECT * FROM user LIMIT 1;

-- name: UpsertUser :exec
INSERT INTO user (nostr_pub, encrypted_nostr_priv, nickname)
VALUES (?, ?, ?)
ON CONFLICT(nostr_pub) DO UPDATE SET
    encrypted_nostr_priv = excluded.encrypted_nostr_priv,
    nickname = excluded.nickname;
