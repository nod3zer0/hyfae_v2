-- name: RecordTagActivity :exec
-- Upsert one observation: existing rows increment and refresh
-- last_seen, new rows insert. The delta arrives from the view's
-- write-behind flush, never one row per ingested note.
INSERT INTO tag_activity (tag, subject, kind, observations, last_seen)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (tag, subject, kind) DO UPDATE SET
    observations = observations + excluded.observations,
    last_seen = excluded.last_seen;

-- name: ListTagActivity :many
-- Every row of one kind, most observed first within a tag; the boot
-- seed reads it whole, and the reader re-sorts only what it needs.
SELECT tag, subject, kind, observations, last_seen FROM tag_activity
WHERE kind = ?
ORDER BY tag, observations DESC, subject;

-- name: PruneTagActivity :exec
-- The retention bound: entries older than the horizon are stale
-- evidence by definition (a relay that has not served a tag in a month
-- is no longer where it lives), so dropping them is a size bound, not
-- a scoring change.
DELETE FROM tag_activity WHERE last_seen < ?;
