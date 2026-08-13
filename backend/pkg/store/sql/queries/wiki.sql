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
VALUES (?, ?, ?, ?, ?);
