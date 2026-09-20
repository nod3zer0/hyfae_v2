-- name: UpsertRating :exec
INSERT INTO ratings (post_id, rater_pubkey, author_pubkey, agreement, quality, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(post_id, rater_pubkey) DO UPDATE SET
    agreement  = excluded.agreement,
    quality    = excluded.quality,
    created_at = excluded.created_at;

-- name: GetRating :one
SELECT post_id, rater_pubkey, author_pubkey, agreement, quality, created_at
FROM ratings WHERE post_id = ? AND rater_pubkey = ?;

-- name: AverageQualityForAuthorTag :one
-- Filters on ratings' own rater_pubkey/author_pubkey (denormalized onto the
-- row already) rather than joining notes for author; notes is only
-- needed to resolve which posts carry tag.
SELECT AVG(r.quality) AS avg_quality, COUNT(*) AS n
FROM ratings r
JOIN note_tags nt ON nt.note_id = r.post_id
WHERE r.rater_pubkey = ? AND r.author_pubkey = ? AND nt.tag = ?;

-- name: RatingSummaryForPost :one
-- Per-post compass aggregates: the count is how many raters interacted
-- with the compass, the averages are this node's locally-known overall
-- sense of the post. Batched across posts in Go (one query per id inside
-- a single read transaction): sqlc's sqlite engine has no slice/IN-list
-- support, and feed sizes in this store are modest enough that N+1 stays
-- cheaper than a dynamically-built query string.
SELECT COUNT(*)       AS num_raters,
       AVG(quality)   AS avg_quality,
       AVG(agreement) AS avg_agreement
FROM ratings
WHERE post_id = sqlc.arg('post_id');

-- name: ListRatingsByRater :many
-- This node's own rating history (lvp-finishing ticket 03): every rating
-- self has given, newest first, optionally filtered to one ratee. The
-- per-person filter is a top-level bind (sqlc drops binds nested inside
-- subqueries), so an empty person means "no filter" in the repo, not a
-- magic value here. The excerpt and tag joins exist because the
-- reputation tab and the history screen both render what was rated (a
-- content preview and a #tag chip), and fetching them per-row from Dart
-- would turn one list read into N+1 module round-trips.
SELECT
    r.post_id,
    r.rater_pubkey,
    r.author_pubkey,
    r.agreement,
    r.quality,
    r.created_at,
    substr(n.content, 1, 140) AS excerpt,
    (SELECT group_concat(nt.tag, ' ') FROM note_tags nt WHERE nt.note_id = r.post_id) AS tags
FROM ratings r
JOIN notes n ON n.id = r.post_id
WHERE r.rater_pubkey = ? AND (? = '' OR r.author_pubkey = ?)
ORDER BY r.created_at DESC, r.post_id DESC
LIMIT ?;
