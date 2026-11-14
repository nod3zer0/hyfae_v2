-- name: UpsertRating :exec
-- source is the signal's provenance (implicit-endorsement spec Q7):
-- 'compass' for first-person ratings, 'repost'/'reaction' for rows
-- derived from kind:6/7 events. Upsert is unconditional on source --
-- the caller decides overwrite precedence (explicit compass overwrites
-- a derived row; a derived signal never overwrites an explicit compass
-- rating), so mixed-source collapse lives in the module layer, not SQL.
INSERT INTO ratings (post_id, rater_pubkey, author_pubkey, agreement, quality, created_at, source, source_event_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(post_id, rater_pubkey) DO UPDATE SET
    agreement        = excluded.agreement,
    quality          = excluded.quality,
    created_at       = excluded.created_at,
    source           = excluded.source,
    source_event_id  = excluded.source_event_id;

-- name: GetRating :one
SELECT post_id, rater_pubkey, author_pubkey, agreement, quality, created_at, source, source_event_id
FROM ratings WHERE post_id = ? AND rater_pubkey = ?;

-- name: HotRatedPosts :many
-- ADR 0032's hot list, ratings axis: posts that gathered at least
-- minCount ratings since the window opened, hottest first, bounded.
-- Derived rows (source repost/reaction) count too - an endorsement is
-- engagement whether stated or implied. One grouped query per feed
-- call, never a per-id loop.
SELECT post_id, COUNT(*) AS n
FROM ratings
WHERE created_at >= ?
GROUP BY post_id
HAVING COUNT(*) >= ?
ORDER BY n DESC
LIMIT ?;

-- name: QualityHistoryForAuthorTag :many
-- Ticket 08 replaces the AVG/COUNT summary: forgetting decays each
-- rating's mass from its own created_at, so the recompute needs the
-- rows, not the pooled aggregates (the whole history is r = decayed q
-- sum, w = decayed (1-q) sum - with equal timestamps this collapses
-- back to avg*n exactly). Filters on ratings' own rater/author pubkey
-- (denormalized onto the row already) rather than joining notes for
-- author; notes is only needed to resolve which posts carry tag.
SELECT r.quality AS quality, r.created_at AS created_at
FROM ratings r
JOIN note_tags nt ON nt.note_id = r.post_id
WHERE r.rater_pubkey = ? AND r.author_pubkey = ? AND nt.tag = ?
ORDER BY r.created_at ASC;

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
    r.source,
    r.source_event_id,
    substr(n.content, 1, 140) AS excerpt,
    -- COALESCE+CAST: a tagless rated post group_concats to NULL; CAST
    -- keeps sqlc's inferred Go type a plain string (bare COALESCE is ANY).
    CAST(COALESCE((SELECT group_concat(nt.tag, ' ') FROM note_tags nt WHERE nt.note_id = r.post_id), '') AS TEXT) AS tags
FROM ratings r
JOIN notes n ON n.id = r.post_id
WHERE r.rater_pubkey = ? AND (? = '' OR r.author_pubkey = ?)
ORDER BY r.created_at DESC, r.post_id DESC
LIMIT ?;

-- name: AvgAgreementByAuthor :many
-- Self's own average agreement per rated author (network-map-v2
-- ticket 01): the person's agreement axis on the network map. ADR
-- 0009's rule holds -- this is a display aggregate of ratings this
-- node itself stated, never peers' values, never an input to trust.
-- Explicit ratings only ('compass' source): a derived repost/
-- reaction row carries the wire's implicit agreement, not self's
-- own stated one, and averaging the two would blur what the axis
-- claims to show.
SELECT author_pubkey, AVG(agreement) AS avg_agreement
FROM ratings
WHERE rater_pubkey = ? AND source = 'compass'
GROUP BY author_pubkey
ORDER BY author_pubkey ASC;

-- name: AvgAgreementByTagAuthor :many
-- The feed builder's stance model, per-tag tier (ADR 0033): self's
-- own average stated agreement with each rated author PER TAG. One
-- grouped read per composed feed call, never a per-post loop. ADR
-- 0009's amendment holds in full -- the average aggregates only
-- ratings this node itself stated and stays a viewer-local sort key:
-- never rendered, never propagated, never an input to trust.
-- Explicit ratings only ('compass' source), same reason as
-- AvgAgreementByAuthor: a derived repost/reaction row is the wire's
-- implicit lean, not a stated one.
SELECT nt.tag AS tag, r.author_pubkey AS author_pubkey, AVG(r.agreement) AS avg_agreement
FROM ratings r
JOIN note_tags nt ON nt.note_id = r.post_id
WHERE r.rater_pubkey = ? AND r.source = 'compass'
GROUP BY nt.tag, r.author_pubkey
ORDER BY nt.tag ASC, r.author_pubkey ASC;

-- name: ListRatingsByPost :many
-- Per-rater quality rows for one post (subjective-logic ticket 15):
-- the raw inputs the viewer-specific confidence-weighted projection
-- folds in Go, because the projection needs the viewer's WoT
-- confidence per rater, a quantity SQL cannot see. The crowd
-- aggregates in RatingSummaryForPost stay untouched: crowd mean and
-- weighted projection are two named answers to two different
-- questions.
SELECT rater_pubkey, author_pubkey, quality
FROM ratings
WHERE post_id = sqlc.arg('post_id');
