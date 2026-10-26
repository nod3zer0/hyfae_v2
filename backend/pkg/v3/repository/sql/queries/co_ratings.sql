-- Ticket 09's co-rating fact table (the legs table). Facts are rewritten
-- per (post, rater) on every rating save -- delete then insert over the
-- CURRENT ratings rows, so a re-rating flips the conflict flag without
-- counting the same co-rated post twice.

-- name: DeleteCoRatingsForPostRater :exec
DELETE FROM co_ratings
WHERE post_id = ?1 AND (rater_a = ?2 OR rater_b = ?2);

-- name: InsertCoRatingsForPostRater :exec
-- Pair the rater with every OTHER rater of the post, canonical pair
-- order (a < b), conflict from the two latest stances, fact timestamp
-- the newer half's commit time.
INSERT INTO co_ratings (rater_a, rater_b, post_id, conflict, created_at)
SELECT a.rater_pubkey, b.rater_pubkey, a.post_id,
       CASE WHEN (a.agreement < 0 AND b.agreement > 0)
              OR (a.agreement > 0 AND b.agreement < 0) THEN 1 ELSE 0 END,
       MAX(a.created_at, b.created_at)
FROM ratings a
JOIN ratings b
  ON b.post_id = a.post_id AND b.rater_pubkey > a.rater_pubkey
WHERE a.post_id = ?1 AND (a.rater_pubkey = ?2 OR b.rater_pubkey = ?2);

-- name: DeleteAllCoRatings :exec
DELETE FROM co_ratings;

-- name: InsertAllCoRatings :exec
-- The one-shot rebuild (backfill, drift repair): facts are derivations
-- of ratings by construction, so a rebuild is always safe.
INSERT INTO co_ratings (rater_a, rater_b, post_id, conflict, created_at)
SELECT a.rater_pubkey, b.rater_pubkey, a.post_id,
       CASE WHEN (a.agreement < 0 AND b.agreement > 0)
              OR (a.agreement > 0 AND b.agreement < 0) THEN 1 ELSE 0 END,
       MAX(a.created_at, b.created_at)
FROM ratings a
JOIN ratings b
  ON b.post_id = a.post_id AND b.rater_pubkey > a.rater_pubkey;

-- name: CoRatedStats :many
-- Per partner of rater: co-rated posts and sign conflicts. The pair
-- legs are symmetric -- whichever side rater sits on, report the other.
SELECT CASE WHEN rater_a = ?1 THEN rater_b ELSE rater_a END AS partner,
       COUNT(*) AS co_rated,
       COALESCE(SUM(conflict), 0) AS conflicts
FROM co_ratings
WHERE rater_a = ?1 OR rater_b = ?1
GROUP BY partner;
