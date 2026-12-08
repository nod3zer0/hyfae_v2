-- Implicit endorsement (spec Q1-Q9): repost/reaction-derived rating rows
-- and their retraction path. Kept in a file of their own because the
-- mechanism-A recompute join spans notes + note_tags + ratings in a way
-- the plain rating queries never do. ASCII only (sqlc lexer discipline).

-- name: GetRatingBySourceEvent :one
-- The NIP-09 retraction lookup: which derived row (if any) came from
-- this wire event. Compass rows never match (source_event_id is NULL).
SELECT post_id, rater_pubkey, author_pubkey, agreement, quality, created_at, source, source_event_id
FROM ratings WHERE source_event_id = ?;

-- name: DeleteRatingBySourceEvent :execrows
-- Retract the derived row whose wire event was NIP-09 deleted.
DELETE FROM ratings WHERE source_event_id = ?;

-- name: EndorserAlignmentForTag :many
-- Mechanism A's material: every post carrying tag that BOTH the
-- endorser and self have judged, with the endorser's lean (agreement
-- axis, signed), self's own quality judgement, and the endorser row's
-- source (ticket 06: a stated compass judgement is a full-mass
-- prediction pair; a derived repost/reaction pair is scrap mass). The
-- join to note_tags resolves which posts carry the tag; the two ratings
-- self-joins pick out the doubly-judged ones. No author filter: the
-- endorser's alignment in a tag is over everything either of us judged
-- under it, not one author's posts.
-- Ticket 08: both rows' created_at come along so the recompute decays
-- each (prediction, truth) pair from when the newer of the two halves
-- was committed - a pair ages as one unit of testimony.
SELECT
    e.agreement  AS endorser_agreement,
    s.quality    AS self_quality,
    e.source     AS endorser_source,
    e.created_at AS endorser_created_at,
    s.created_at AS self_created_at
FROM notes n
JOIN note_tags nt ON nt.note_id = n.id
JOIN ratings e ON e.post_id = n.id AND e.rater_pubkey = ?
JOIN ratings s ON s.post_id = n.id AND s.rater_pubkey = ?
WHERE nt.tag = ?;

-- name: ListRatersOfPost :many
-- Who has rated this post (mechanism A maintenance: self's own rating of
-- a post changes every co-rater's alignment on it, so their derived
-- trust must be recomputed). exclude drops self, whose trust recompute
-- handleRate already did. ALL sources: since ticket 06's slope-damped,
-- fused recompute replaced the capped formula, a compass co-rater's
-- stated judgement is exactly the alignment material mechanism A wants
-- (a full-mass prediction pair) -- the old derived-only filter existed
-- to keep the cap from clobbering compass-built trust, a clobber the
-- fused write no longer performs.
SELECT rater_pubkey FROM ratings
WHERE post_id = ? AND rater_pubkey != ?;


-- name: ReaderAlignmentZones :many
-- The 6c bridge-agreement visibility term's per-reader material: every
-- endorser the reader has co-judged posts with under a tag, with the
-- raw (prediction, truth) pairs the alignment evidence decays. The
-- caller computes the decayed matched-fraction per endorser and derives
-- the disagreement zone (endorsers below neutral with two-plus pairs).
SELECT
    e.rater_pubkey AS endorser_pubkey,
    e.agreement    AS endorser_agreement,
    s.quality      AS self_quality,
    e.source       AS endorser_source,
    e.created_at   AS endorser_created_at,
    s.created_at   AS self_created_at
FROM notes n
JOIN note_tags nt ON nt.note_id = n.id
JOIN ratings e ON e.post_id = n.id AND e.rater_pubkey != ?
JOIN ratings s ON s.post_id = n.id AND s.rater_pubkey = ?
WHERE nt.tag = ?
ORDER BY e.rater_pubkey;
