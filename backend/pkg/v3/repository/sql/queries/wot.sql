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

-- name: LoadPeerMatrix :many
SELECT tag, sender_id, target_id, r, w FROM wot_peers;

-- name: SavePeerRating :exec
INSERT INTO wot_peers (tag, sender_id, target_id, r, w)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(tag, sender_id, target_id) DO UPDATE SET r = excluded.r, w = excluded.w;

-- name: DeletePeerRating :exec
DELETE FROM wot_peers WHERE tag = ? AND sender_id = ? AND target_id = ?;
