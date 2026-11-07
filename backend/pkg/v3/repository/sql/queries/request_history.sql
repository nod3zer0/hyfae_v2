-- Keep every comment in this file ASCII only: sqlc's SQLite lexer can
-- silently truncate generated queries at non-ASCII punctuation.

-- name: RecordRequestSatisfaction :exec
INSERT INTO request_history (target_id, kind, requested_at, satisfied_at)
VALUES (?, ?, ?, ?);

-- name: TrimRequestHistory :exec
-- Retain the newest completion rows. rowid breaks equal-second ties in the
-- same insertion order used elsewhere in this store.
DELETE FROM request_history
WHERE rowid NOT IN (
    SELECT rowid FROM request_history
    ORDER BY satisfied_at DESC, rowid DESC
    LIMIT ?
);

-- name: ListRequestHistory :many
SELECT target_id, kind, requested_at, satisfied_at FROM request_history
ORDER BY satisfied_at DESC, rowid DESC
LIMIT ?;
