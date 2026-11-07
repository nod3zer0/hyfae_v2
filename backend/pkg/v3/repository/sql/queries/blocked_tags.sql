-- Blocked tags and tombstones (wayfinder ticket 03). Keep every
-- comment ASCII only - sqlc's SQLite lexer mis-parses non-ASCII and
-- emits a truncated query.

-- name: BlockTag :exec
INSERT INTO blocked_tags (tag, blocked_at)
VALUES (?, unixepoch())
ON CONFLICT(tag) DO NOTHING;

-- name: UnblockTag :exec
DELETE FROM blocked_tags WHERE tag = ?;

-- name: ListBlockedTags :many
SELECT tag FROM blocked_tags ORDER BY blocked_at DESC, tag ASC;

-- name: ListBlockedTagVerdicts :many
SELECT b.tag, b.blocked_at, COUNT(t.note_id) AS tombstones
FROM blocked_tags AS b
LEFT JOIN note_tombstones AS t ON t.blocked_tag = b.tag
GROUP BY b.tag, b.blocked_at
ORDER BY b.blocked_at DESC, b.tag ASC;

-- name: IsTagBlocked :one
SELECT COUNT(*) AS n FROM blocked_tags WHERE tag = ?;

-- Notes carrying the tag, author and discovery flag included so the
-- purge can keep the local user's own content (the ticket's one
-- exception: one's own posts are not collateral of one's own verdict)
-- and so tombstone rows can name the right tag.
-- name: ListNotesForTag :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id,
       parent_author, raw_event, discovered
FROM notes
WHERE id IN (SELECT note_id FROM note_tags WHERE tag = ?);

-- Every note in the comment tree rooted at note_id - the root plus
-- all descendants, however deep. Recursive because comments point at
-- their parent, not their root, in the notes table's linkage columns.
-- name: ListNoteTree :many
-- The CTE's column is aliased to id and every reference qualified:
-- sqlc's analyzer widens a recursive CTE's column set to the base
-- table's full set, so a bare column reference (x, or an unqualified
-- id in the outer select) resolves ambiguously against it.
WITH RECURSIVE tree(id) AS (
    SELECT notes.id FROM notes WHERE notes.id = ?
    UNION ALL
    SELECT n.id FROM notes n JOIN tree ON n.parent_id = tree.id
)
SELECT tree.id FROM tree;

-- A note's author, for the purge's own-content exception when the
-- note surfaces only through a comment tree walk.
-- name: GetNoteAuthor :one
SELECT author_pubkey FROM notes WHERE id = ?;

-- name: SaveTombstone :exec
INSERT INTO note_tombstones (note_id, blocked_tag, created_at)
VALUES (?, ?, unixepoch())
ON CONFLICT(note_id) DO NOTHING;

-- name: GetTombstone :one
SELECT note_id, blocked_tag, created_at FROM note_tombstones WHERE note_id = ?;

-- name: ListTombstones :many
SELECT note_id, blocked_tag, created_at FROM note_tombstones;

-- name: DeleteTombstone :exec
DELETE FROM note_tombstones WHERE note_id = ?;

-- name: DeleteTombstonesForTag :exec
DELETE FROM note_tombstones WHERE blocked_tag = ?;
