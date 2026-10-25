-- name: LoadSelfVector :many
SELECT tag, target_id, r, w FROM wot_self;

-- name: SaveSelfRating :exec
INSERT INTO wot_self (tag, target_id, r, w)
VALUES (?, ?, ?, ?)
ON CONFLICT(tag, target_id) DO UPDATE SET r = excluded.r, w = excluded.w;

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
