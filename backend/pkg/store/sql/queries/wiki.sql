-- name: InsertWikiArticle :exec
INSERT INTO wiki_article (event_id, d_tag, author_pub, title, content,
    fork_of_event_id, fork_of_coordinate, defer_of_event_id, defer_of_coordinate,
    source_post_id, created_at, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(event_id) DO NOTHING;

-- name: UpsertWikiArticleHead :exec
INSERT INTO wiki_article_head (d_tag, author_pub, event_id, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(d_tag, author_pub) DO UPDATE SET
    event_id = excluded.event_id,
    created_at = excluded.created_at
WHERE excluded.created_at > wiki_article_head.created_at;

-- name: ListWikiHeadsByDTag :many
SELECT wa.*
FROM wiki_article_head h
JOIN wiki_article wa ON wa.event_id = h.event_id
WHERE h.d_tag = ?
ORDER BY h.created_at DESC;

-- name: ListWikiRevisionsByDTag :many
SELECT *
FROM wiki_article
WHERE d_tag = ?
ORDER BY created_at ASC;

-- name: GetWikiArticleByEventID :one
SELECT * FROM wiki_article WHERE event_id = ?;

-- name: GetWikiArticleHead :one
SELECT wa.*
FROM wiki_article_head h
JOIN wiki_article wa ON wa.event_id = h.event_id
WHERE h.d_tag = ? AND h.author_pub = ?;

-- name: ListTrendingWikiDTags :many
SELECT d_tag, MAX(created_at) AS latest_created_at
FROM wiki_article_head
GROUP BY d_tag
ORDER BY latest_created_at DESC
LIMIT ?;

-- name: SearchWikiArticles :many
SELECT wa.d_tag, MAX(wa.created_at) AS latest_created_at
FROM wiki_article wa
WHERE wa.title LIKE '%' || ? || '%' OR wa.content LIKE '%' || ? || '%'
GROUP BY wa.d_tag
ORDER BY latest_created_at DESC
LIMIT ?;

-- name: InsertWikiEndorsement :exec
INSERT INTO wiki_endorsement (event_id, target_event_id, target_coordinate, labeler_pub, label_value, reason, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(event_id) DO NOTHING;

-- name: UpsertWikiEndorsementHead :exec
INSERT INTO wiki_endorsement_head (target_event_id, labeler_pub, label_value, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(target_event_id, labeler_pub) DO UPDATE SET
    label_value = excluded.label_value,
    created_at = excluded.created_at
WHERE excluded.created_at > wiki_endorsement_head.created_at;

-- name: CountWikiEndorsements :one
SELECT
    COALESCE(SUM(CASE WHEN label_value = 'endorse' THEN 1 ELSE 0 END), 0) AS endorse_count,
    COALESCE(SUM(CASE WHEN label_value = 'debunk' THEN 1 ELSE 0 END), 0) AS debunk_count
FROM wiki_endorsement_head
WHERE target_event_id = ?;

-- name: InsertPostWikiContext :exec
INSERT INTO post_wiki_context (post_event_id, d_tag, wiki_event_id, attached_by, wot_rating)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(post_event_id, d_tag) DO UPDATE SET
    wiki_event_id = excluded.wiki_event_id,
    attached_by = excluded.attached_by,
    wot_rating = excluded.wot_rating;

-- name: ListPostWikiContext :many
SELECT d_tag, wiki_event_id, attached_by, wot_rating, created_at
FROM post_wiki_context
WHERE post_event_id = ?
ORDER BY created_at DESC;

-- name: DedupePostWikiContext :execrows
-- One-time cleanup for rows inserted before idx_post_wiki_context_unique existed.
-- Attaching the same article to the same post twice (e.g. re-tapping "Attach", or
-- create_wiki_from_post's auto-attach racing a manual "Link Article" attach) used to
-- create a second row instead of updating the first, since InsertPostWikiContext had
-- no ON CONFLICT clause to catch it.
DELETE FROM post_wiki_context
WHERE id NOT IN (
    SELECT MIN(id) FROM post_wiki_context GROUP BY post_event_id, d_tag
);

-- name: InsertWikiMergeRequest :exec
INSERT INTO wiki_merge_request (event_id, target_d_tag, target_author_pub, base_event_id,
    proposed_event_id, proposer_pub, message, created_at, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(event_id) DO NOTHING;

-- name: GetWikiMergeRequest :one
SELECT * FROM wiki_merge_request WHERE event_id = ?;

-- name: ListIncomingMergeRequests :many
SELECT * FROM wiki_merge_request
WHERE target_author_pub = ?
ORDER BY created_at DESC;

-- name: ListOutgoingMergeRequests :many
SELECT * FROM wiki_merge_request
WHERE proposer_pub = ?
ORDER BY created_at DESC;

-- name: UpsertWikiMergeRequestResponse :exec
INSERT INTO wiki_merge_request_response (mr_event_id, responder_pub, verdict, event_id, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(mr_event_id, responder_pub) DO UPDATE SET
    verdict = excluded.verdict,
    event_id = excluded.event_id,
    created_at = excluded.created_at
WHERE excluded.created_at > wiki_merge_request_response.created_at;

-- name: ListMergeRequestResponses :many
SELECT * FROM wiki_merge_request_response WHERE mr_event_id = ?;

-- name: SaveWikiArticle :exec
INSERT INTO wiki_saved_article (d_tag) VALUES (?)
ON CONFLICT(d_tag) DO NOTHING;

-- name: UnsaveWikiArticle :exec
DELETE FROM wiki_saved_article WHERE d_tag = ?;

-- name: ListSavedWikiDTags :many
SELECT d_tag, saved_at FROM wiki_saved_article ORDER BY saved_at DESC;

-- name: ListAuthoredWikiDTags :many
SELECT d_tag, created_at FROM wiki_article_head WHERE author_pub = ? ORDER BY created_at DESC;

-- name: ListForkBacklinks :many
-- Other authors' revisions that fork from or defer to exactly this (author, d_tag)
-- coordinate - "who built on my specific version," surfaced inline on the article
-- rather than only visible by opening the full revision DAG (ui-ux-principles.md #6).
SELECT DISTINCT wa.d_tag, wa.author_pub, wa.title
FROM wiki_article_head h
JOIN wiki_article wa ON wa.event_id = h.event_id
WHERE wa.fork_of_coordinate = ? OR wa.defer_of_coordinate = ?;

-- name: ListWikilinkBacklinks :many
-- Other articles (different d_tags) whose current head content contains an
-- Obsidian-style [[wikilink]] naming this article by d_tag or by title.
SELECT DISTINCT wa.d_tag, wa.author_pub, wa.title
FROM wiki_article_head h
JOIN wiki_article wa ON wa.event_id = h.event_id
WHERE wa.d_tag != ?
  AND (wa.content LIKE '%[[' || ? || ']]%' OR wa.content LIKE '%[[' || ? || ']]%');

