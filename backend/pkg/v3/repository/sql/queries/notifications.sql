-- name: SaveNotification :exec
INSERT OR IGNORE INTO notifications (id, module, type, for_pubkey, payload, created_at, read_at)
VALUES (?, ?, ?, ?, ?, ?, NULL);

-- name: ListNotifications :many
SELECT id, module, type, for_pubkey, payload, created_at, read_at
FROM notifications
WHERE for_pubkey = ?
ORDER BY created_at DESC, id DESC
LIMIT ?;

-- name: ListUnreadNotifications :many
SELECT id, module, type, for_pubkey, payload, created_at, read_at
FROM notifications
WHERE for_pubkey = ? AND read_at IS NULL
ORDER BY created_at DESC, id DESC
LIMIT ?;

-- name: CountUnreadNotifications :one
SELECT COUNT(*) FROM notifications
WHERE for_pubkey = ? AND read_at IS NULL;

-- name: MarkNotificationRead :execresult
-- One id per call: the repository loops for a selected set. sqlc does
-- not bind parameters nested inside a subquery (json_each and friends),
-- so an IN-list query would silently drop a bind -- the loop is the
-- boring, correct shape instead.
UPDATE notifications SET read_at = ?
WHERE id = ? AND for_pubkey = ? AND read_at IS NULL;

-- name: MarkAllNotificationsRead :execresult
UPDATE notifications SET read_at = ?
WHERE for_pubkey = ? AND read_at IS NULL;
