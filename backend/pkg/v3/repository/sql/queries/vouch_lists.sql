-- Vouch lists (moderation-standing tickets 04/05). Keep every comment
-- ASCII only - sqlc's SQLite lexer mis-parses non-ASCII and emits a
-- truncated query.

-- name: UpsertVouchList :exec
-- Replaceable semantics: the new edition replaces the stored one
-- wholesale (the wire kind's own replaceable rule mirrored locally).
INSERT INTO vouch_lists (author, pubkeys, updated_at)
VALUES (?, ?, ?)
ON CONFLICT(author) DO UPDATE SET
    pubkeys = excluded.pubkeys,
    updated_at = excluded.updated_at;

-- name: GetVouchList :one
SELECT author, pubkeys, updated_at FROM vouch_lists WHERE author = ?;

-- name: ListVouchLists :many
SELECT author, pubkeys, updated_at FROM vouch_lists ORDER BY author ASC;
