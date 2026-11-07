-- name: SaveNotification :execresult
-- INSERT OR IGNORE reports rows-affected 0 when the id already exists,
-- which the caller reads as "already filed": the content-derived id makes
-- the second insert a duplicate, and only a fresh row should be
-- re-forwarded to the live app.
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

-- name: GetImpactDigestSnapshot :many
SELECT contribution_key, last_notified_count
FROM impact_digest_snapshots
WHERE for_pubkey = ?
ORDER BY contribution_key;

-- name: SaveImpactDigestSnapshot :exec
INSERT INTO impact_digest_snapshots (for_pubkey, contribution_key, last_notified_count)
VALUES (?, ?, ?)
ON CONFLICT(for_pubkey, contribution_key) DO UPDATE SET
    last_notified_count = excluded.last_notified_count;
