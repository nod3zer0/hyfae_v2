-- Tag alias declarations (shelf-mentions): soft, trust-weighted-at-read
-- claims that tag pairs name the same community. No adjudication flow -
-- unlike tag_disputes a row never carries a status.
-- NOTE: keep every comment in this file ASCII only - sqlc's SQLite lexer
-- mis-parses non-ASCII and silently truncates the generated query.

-- name: SaveTagAlias :exec
-- Upsert per (tag_a, tag_b, declarer): re-declaring refreshes the
-- timestamp, the pair may live in either direction in the caller's
-- vocabulary - the caller stores it in canonical (sorted) order before
-- this query runs.
INSERT INTO tag_aliases (tag_a, tag_b, declarer_pubkey, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(tag_a, tag_b, declarer_pubkey) DO UPDATE SET
    created_at = excluded.created_at;

-- name: ListTagAliasesFor :many
-- Every declared alias of one tag, with each declaration's declarer -
-- the caller (post.related/shelf) weights or discards by its own trust
-- in the declarer; the result is deliberately NOT trust-pre-filtered,
-- the same discipline friendAgreements keeps.
SELECT tag_a, tag_b, declarer_pubkey, created_at
FROM tag_aliases
WHERE tag_a = ? OR tag_b = ?
ORDER BY created_at DESC;
