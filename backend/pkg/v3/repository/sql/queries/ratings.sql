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
