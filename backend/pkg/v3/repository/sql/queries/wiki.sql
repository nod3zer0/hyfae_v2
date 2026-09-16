-- name: SaveWikiRevision :exec
INSERT INTO wiki_revisions (id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO NOTHING;

-- name: GetWikiRevision :one
SELECT id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event
FROM wiki_revisions WHERE id = ?;

-- name: ListWikiRevisionsByArticle :many
SELECT id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event
FROM wiki_revisions WHERE author_pubkey = ? AND d_tag = ?
ORDER BY created_at ASC;

-- name: ListWikiRevisionsByTag :many
SELECT r.id, r.d_tag, r.title, r.content, r.author_pubkey, r.created_at, r.fork_of, r.raw_event
FROM wiki_revisions r
JOIN wiki_revision_tags t ON t.revision_id = r.id
WHERE t.tag = ?
ORDER BY r.created_at DESC;

-- name: AddWikiRevisionTag :exec
INSERT INTO wiki_revision_tags (revision_id, tag) VALUES (?, ?)
ON CONFLICT(revision_id, tag) DO NOTHING;

-- name: DeleteWikiRevisionTags :exec
DELETE FROM wiki_revision_tags WHERE revision_id = ?;

-- name: ListTagsForWikiRevision :many
SELECT tag FROM wiki_revision_tags WHERE revision_id = ? ORDER BY tag ASC;

-- name: SaveWikiMergeRequest :exec
INSERT INTO wiki_merge_requests (id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO NOTHING;

-- name: ListWikiMergeRequestsByTarget :many
SELECT id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at
FROM wiki_merge_requests WHERE target_author_pubkey = ? AND target_d_tag = ?
ORDER BY created_at DESC;
