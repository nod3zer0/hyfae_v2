-- Author blocks, tag mutes, and per-author tag verdicts
-- (block-and-report ticket 03). Keep every comment ASCII only - sqlc's
-- SQLite lexer mis-parses non-ASCII and emits a truncated query.
--
-- Tier semantics mirror blocked_tags.sql: a block verdict gates ingest
-- and purges held content; a mute verdict is a forward-looking reading
-- choice the read paths enforce and nothing at the gate does.

-- name: BlockAuthor :exec
INSERT INTO blocked_people (pubkey, blocked_at)
VALUES (?, unixepoch())
ON CONFLICT(pubkey) DO NOTHING;

-- name: UnblockAuthor :exec
DELETE FROM blocked_people WHERE pubkey = ?;

-- name: ListBlockedAuthors :many
SELECT pubkey FROM blocked_people ORDER BY blocked_at DESC, pubkey ASC;

-- name: ListBlockedAuthorVerdicts :many
SELECT a.pubkey, a.blocked_at, COUNT(t.note_id) AS tombstones
FROM blocked_people AS a
LEFT JOIN note_verdict_tombstones AS t
       ON t.author = a.pubkey AND t.verdict = 'author'
GROUP BY a.pubkey, a.blocked_at
ORDER BY a.blocked_at DESC, a.pubkey ASC;

-- name: IsAuthorBlocked :one
SELECT COUNT(*) AS n FROM blocked_people WHERE pubkey = ?;

-- name: MuteTag :exec
INSERT INTO muted_tags (tag, muted_at)
VALUES (?, unixepoch())
ON CONFLICT(tag) DO NOTHING;

-- name: UnmuteTag :exec
DELETE FROM muted_tags WHERE tag = ?;

-- name: ListMutedTags :many
SELECT tag FROM muted_tags ORDER BY muted_at DESC, tag ASC;

-- name: ListMutedTagVerdicts :many
SELECT tag, muted_at FROM muted_tags
ORDER BY muted_at DESC, tag ASC;

-- name: IsTagMuted :one
SELECT COUNT(*) AS n FROM muted_tags WHERE tag = ?;

-- name: SaveAuthorTagVerdict :exec
INSERT INTO author_tag_verdicts (author_pubkey, tag, verdict, created_at)
VALUES (?, ?, ?, unixepoch())
ON CONFLICT(author_pubkey, tag, verdict) DO NOTHING;

-- name: DeleteAuthorTagVerdict :exec
DELETE FROM author_tag_verdicts
WHERE author_pubkey = ? AND tag = ? AND verdict = ?;

-- name: ListAuthorTagVerdicts :many
SELECT author_pubkey, tag, verdict, created_at
FROM author_tag_verdicts
ORDER BY created_at DESC, author_pubkey ASC, tag ASC;

-- name: CountAuthorTagVerdict :one
SELECT COUNT(*) AS n FROM author_tag_verdicts
WHERE author_pubkey = ? AND tag = ? AND verdict = ?;

-- Purge scans: ListNotesByAuthor (notes.sql) already selects the same
-- columns for the author purge walk.

-- name: ListAuthorNotesForTag :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id,
       parent_author, raw_event, discovered, ingested_at
FROM notes
WHERE author_pubkey = ?
  AND id IN (SELECT note_id FROM note_tags WHERE tag = ?);

-- Verdict tombstones: one per note across the two tables, the same
-- single-tombstone-per-note invariant note_tombstones keeps.

-- name: SaveVerdictTombstone :exec
INSERT INTO note_verdict_tombstones (note_id, verdict, author, tag, created_at)
VALUES (?, ?, ?, ?, unixepoch())
ON CONFLICT(note_id) DO NOTHING;

-- name: GetVerdictTombstone :one
SELECT note_id, verdict, author, tag, created_at
FROM note_verdict_tombstones
WHERE note_id = ?;

-- name: DeleteVerdictTombstonesForAuthor :exec
DELETE FROM note_verdict_tombstones
WHERE verdict = 'author' AND author = ?;

-- name: DeleteVerdictTombstonesForAuthorTag :exec
DELETE FROM note_verdict_tombstones
WHERE verdict = 'author_tag' AND author = ? AND tag = ?;

-- Mute read-pass helpers: the exclusion joins behind
-- excludeMutedObserved. Per-tag counts, the same one-query idiom the
-- gate reads use (a note's tag set is small; no IN list).

-- name: IsTagMutedForNote :many
SELECT t.tag
FROM muted_tags AS t
JOIN note_tags AS nt ON nt.tag = t.tag
WHERE nt.note_id = ?;

-- The per-author cross of the same read pass: the tags of this one note
-- this author carries a mute verdict for. One query per note, the same
-- cost class the muted-author pass runs.
-- name: IsAuthorTagMutedForNote :many
SELECT v.tag
FROM author_tag_verdicts AS v
JOIN note_tags AS nt ON nt.tag = v.tag
WHERE v.author_pubkey = ? AND v.verdict = 'mute'
  AND nt.note_id = ?;
