-- name: UpsertParticipationBucket :exec
-- Add one observed event into its UTC day bucket. The counters are
-- summed, not overwritten: a bucket is the day's running aggregate, and
-- the upsert is the whole write path (the ledger never rewrites
-- history, it only adds to it).
INSERT INTO participation_daily (peer, direction, plane, day, items, bytes, requests, answered, declined, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, unixepoch())
ON CONFLICT(peer, direction, plane, day) DO UPDATE SET
    items = items + excluded.items,
    bytes = bytes + excluded.bytes,
    requests = requests + excluded.requests,
    answered = answered + excluded.answered,
    declined = declined + excluded.declined,
    updated_at = excluded.updated_at;

-- name: ListParticipationSince :many
-- Every bucket from the given UTC day onward, ordered for deterministic
-- aggregation: peer first (the per-peer fold), then direction/plane/day.
-- Bounded by the write path's retention, not by the query.
SELECT peer, direction, plane, day, items, bytes, requests, answered, declined
FROM participation_daily
WHERE day >= ?
ORDER BY peer ASC, direction ASC, plane ASC, day ASC;

-- name: PruneParticipationRetention :exec
-- The retention bound: buckets older than the widest window cannot
-- change any ratio the spec reads, so dropping them is a size bound,
-- not a display change.
DELETE FROM participation_daily WHERE day < ?;

-- name: ListParticipationPeerRecency :many
-- Distinct peers by their most recent write, oldest-active first: the
-- peer cap's eviction scan, run on every record (one GROUP BY over a
-- bounded table), with only the rows past the cap evicted. The peer
-- name breaks same-second ties deterministically, so a burst of
-- first-contact peers evicts in a reproducible order. This query also
-- IS the peer count (its length), which keeps the cap check to one
-- query instead of two.
SELECT peer, MAX(updated_at) AS last_at
FROM participation_daily
GROUP BY peer
ORDER BY last_at ASC, peer ASC;

-- name: PruneParticipationPeer :exec
-- Drop one evicted peer's whole bucket set: its rows are the least
-- recently active beyond the cap, and keeping a partial set would read
-- as activity that never happened.
DELETE FROM participation_daily WHERE peer = ?;
