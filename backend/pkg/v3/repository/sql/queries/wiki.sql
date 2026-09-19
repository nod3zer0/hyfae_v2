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

-- Keyword search over revision titles and bodies (ticket 19 group A). One
-- bound LIKE pattern, case-insensitive on SQLite's default collation;
-- the caller wraps the bare term in %-wildcards before passing it, so the
-- parameter is never interpolated into the statement. Dedupes to one row
-- per article - the newest revision matching, newest-first across
-- articles, the same 'latest revision is the one to render' rule trending
-- and the library use.
-- name: SearchWikiRevisions :many
SELECT r.id, r.d_tag, r.title, r.content, r.author_pubkey, r.created_at, r.fork_of, r.raw_event
FROM wiki_revisions r
WHERE r.title LIKE ? OR r.content LIKE ?
GROUP BY r.author_pubkey, r.d_tag
ORDER BY MAX(r.created_at) DESC
LIMIT ?;

-- Trending: one row per article ever revised locally, carrying the summed
-- quality every rating this node has seen on any note by that article's
-- author (ticket 19 group A: a WoT-aware activity signal, not just tag or
-- author; read-side raw ratings, never trust-propagated - the same
-- raw-table rule ticket 18's compass feed applies). Author ratings are
-- aggregated once per author in the subquery BEFORE the join (one row per
-- author), so a many-revision / many-rating author doesn't multiply rows
-- across the join and re-sum the same rating once per revision. An
-- article nobody has rated scores 0 (COALESCE) rather than dropping out,
-- so a quiet network still lists its articles, ordered most-recent
-- revision first within tied scores.
-- name: ListWikiArticleTrending :many
SELECT w.author_pubkey, w.d_tag,
       MAX(w.created_at) AS latest_at,
       COALESCE(a.q, 0) AS wot_score
FROM wiki_revisions w
LEFT JOIN (SELECT author_pubkey, SUM(quality) AS q FROM ratings GROUP BY author_pubkey) a
       ON a.author_pubkey = w.author_pubkey
GROUP BY w.author_pubkey, w.d_tag
ORDER BY wot_score DESC, latest_at DESC
LIMIT ?;

-- name: SaveWikiLibraryEntry :exec
INSERT INTO wiki_library (author_pubkey, d_tag, saved_at) VALUES (?, ?, ?)
ON CONFLICT(author_pubkey, d_tag) DO NOTHING;

-- name: DeleteWikiLibraryEntry :exec
DELETE FROM wiki_library WHERE author_pubkey = ? AND d_tag = ?;

-- Each saved article, carrying the revision to render (latest by
-- created_at - the caller-facing rule ticket 12's ListRevisions doc
-- leaves open, resolved here to a concrete most-recent for the library
-- row. A saved article this node has no revision for yet still appears,
-- with zero revision fields the caller treats as 'unknown locally'; a
-- LEFT JOIN keeps the row present rather than dropping it.
-- name: ListWikiLibrarySaved :many
SELECT l.author_pubkey, l.d_tag, l.saved_at,
       r.id, r.title, r.content, r.created_at, r.fork_of, r.raw_event
FROM wiki_library l
LEFT JOIN wiki_revisions r ON r.id = (
    SELECT id FROM wiki_revisions w
    WHERE w.author_pubkey = l.author_pubkey AND w.d_tag = l.d_tag
    ORDER BY w.created_at DESC
    LIMIT 1
)
ORDER BY l.saved_at DESC;

-- name: GetWikiLatestRevisionForArticle :one
SELECT id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event
FROM wiki_revisions WHERE author_pubkey = ? AND d_tag = ?
ORDER BY created_at DESC
LIMIT 1;

-- Articles the local user authored (at least one revision under their
-- pubkey) - the 'authored' half of the library, grouped to one row per
-- article. The revision rendered for each is resolved by the caller with
-- GetWikiLatestRevisionForArticle (no IN-list / no sqlc.slice: house
-- idiom of looping per article, documented in ListWikiLibrarySaved).
-- name: ListWikiArticlesAuthored :many
SELECT author_pubkey, d_tag,
       MAX(created_at) AS latest_at
FROM wiki_revisions
WHERE author_pubkey = ?
GROUP BY author_pubkey, d_tag
ORDER BY latest_at DESC;
