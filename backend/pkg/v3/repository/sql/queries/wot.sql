-- name: LoadSelfVector :many
SELECT tag, target_id, score FROM wot_self;

-- name: SaveSelfRating :exec
INSERT INTO wot_self (tag, target_id, score)
VALUES (?, ?, ?)
ON CONFLICT(tag, target_id) DO UPDATE SET score = excluded.score;

-- name: DeleteSelfRating :exec
DELETE FROM wot_self WHERE tag = ? AND target_id = ?;

-- name: LoadPeerMatrix :many
SELECT tag, sender_id, target_id, score FROM wot_peers;

-- name: SavePeerRating :exec
INSERT INTO wot_peers (tag, sender_id, target_id, score)
VALUES (?, ?, ?, ?)
ON CONFLICT(tag, sender_id, target_id) DO UPDATE SET score = excluded.score;

-- name: DeletePeerRating :exec
DELETE FROM wot_peers WHERE tag = ? AND sender_id = ? AND target_id = ?;
