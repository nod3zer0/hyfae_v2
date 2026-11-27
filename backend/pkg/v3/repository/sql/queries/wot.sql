-- name: LoadSelfVector :many
SELECT tag, target_id, r, w FROM wot_self;

-- name: LoadSelfVectorStamped :many
-- The cold path (wot.Rehydrate) replays cells with their write stamps
-- intact so forgetting keeps counting across restarts (ticket 08).
SELECT tag, target_id, r, w, materialized_at FROM wot_self;

-- name: SaveSelfRating :exec
-- The caller stamps explicitly (module clock), never SQL-server time:
-- fake-clock tests and the hyfsim's accelerated clock must keep the
-- stamp in the same timeline as the events being aggregated.
INSERT INTO wot_self (tag, target_id, r, w, materialized_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(tag, target_id) DO UPDATE SET
    r = excluded.r, w = excluded.w, materialized_at = excluded.materialized_at;

-- name: DeleteSelfRating :exec
DELETE FROM wot_self WHERE tag = ? AND target_id = ?;

-- name: LoadPeerCells :many
-- The cold path (wot.Rehydrate) replays gossip cells with both freshness
-- clocks intact (trust-share-slices): stamp ages the evidence lazily,
-- last_seen drives the GC backstop across restarts.
SELECT tag, sender_id, target_id, r, w, stamp, last_seen FROM wot_peers;

-- name: SavePeerCell :exec
-- The arbitration rule lives HERE, not only in Go: last_seen is adopted
-- unconditionally (the sender re-asserted the cell, which is what the GC
-- backstop measures), while r/w/stamp move only on a strictly newer
-- stamp or an equal stamp with more mass. Mirrors wot.MergePeerCells'
-- in-memory rule exactly; the two must never diverge.
-- (Plain ASCII only in these comments: this sqlc build slices query
-- source by bytes over runes, so a multibyte comment character eats
-- exactly that many trailing bytes off the generated constant.)
INSERT INTO wot_peers (tag, sender_id, target_id, r, w, stamp, last_seen)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(tag, sender_id, target_id) DO UPDATE SET
    last_seen = excluded.last_seen,
    r = iif(excluded.stamp > wot_peers.stamp OR (excluded.stamp = wot_peers.stamp AND excluded.r + excluded.w > wot_peers.r + wot_peers.w), excluded.r, wot_peers.r),
    w = iif(excluded.stamp > wot_peers.stamp OR (excluded.stamp = wot_peers.stamp AND excluded.r + excluded.w > wot_peers.r + wot_peers.w), excluded.w, wot_peers.w),
    stamp = iif(excluded.stamp > wot_peers.stamp OR (excluded.stamp = wot_peers.stamp AND excluded.r + excluded.w > wot_peers.r + wot_peers.w), excluded.stamp, wot_peers.stamp);

-- name: LoadPeerRoster :many
-- The stale sweep's roster (trust-share-slices ticket 06): one row per
-- sender with the newest stamp it ever reported, so a sweep reads
-- roster-sized rows, never the whole cell matrix.
SELECT sender_id, CAST(MAX(stamp) AS INTEGER) AS newest_stamp FROM wot_peers GROUP BY sender_id;

-- name: DeletePeerRating :exec
DELETE FROM wot_peers WHERE tag = ? AND sender_id = ? AND target_id = ?;
