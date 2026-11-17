-- Flagger exclusions (moderation-ux ticket 05). Keep every comment
-- ASCII only - sqlc's SQLite lexer mis-parses non-ASCII and emits a
-- truncated query.

-- name: UpsertFlaggerExclusion :exec
INSERT INTO flagger_exclusions (labeler_pubkey, tag, excluded_at)
VALUES (?, ?, unixepoch())
ON CONFLICT(labeler_pubkey, tag) DO NOTHING;

-- name: DeleteFlaggerExclusion :exec
DELETE FROM flagger_exclusions WHERE labeler_pubkey = ? AND tag = ?;

-- name: ListFlaggerExclusions :many
SELECT labeler_pubkey, tag, excluded_at
FROM flagger_exclusions
ORDER BY labeler_pubkey ASC, tag ASC;

-- name: ListFlaggerExclusionsForLabeler :many
SELECT labeler_pubkey, tag, excluded_at
FROM flagger_exclusions
WHERE labeler_pubkey = ?
ORDER BY tag ASC;
