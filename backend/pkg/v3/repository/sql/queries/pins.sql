-- Pins and saves (pins-and-saves ticket 01): the pinned-notes
-- custodianship store. Two scopes share one table - "save" is the
-- user's bookmark, "evidence" is a person-flag fan-out item. Status
-- tracks the deletion-ask lifecycle: active, kept, deleted.

-- name: UpsertPinnedNote :exec
-- Re-pinning refreshes pinned_at but never overwrites status: a kept
-- pin stays kept.
INSERT INTO pinned_notes (note_id, pinned_at, scope, owner, value, status)
VALUES (?, ?, ?, ?, ?, 'active')
ON CONFLICT (note_id, scope) DO UPDATE
SET pinned_at = excluded.pinned_at,
    owner = excluded.owner,
    value = excluded.value;

-- name: DeletePinnedNote :exec
DELETE FROM pinned_notes
WHERE note_id = ? AND scope = ? AND owner = ?;

-- name: DeleteEvidencePins :exec
-- The person-flag retraction's unpin-all leg: every evidence pin one
-- flag owns leaves with the flag.
DELETE FROM pinned_notes
WHERE scope = 'evidence' AND owner = ? AND value = ?;

-- name: ListPinnedNotesByScope :many
SELECT note_id, pinned_at, scope, owner, value, status, deleted_at
FROM pinned_notes
WHERE scope = ?
ORDER BY pinned_at DESC, note_id ASC;

-- name: InsertPinnedDeletionAsk :exec
-- Idempotent per (note, deletion event): a re-delivered kind:5 never
-- re-asks.
INSERT INTO pinned_deletion_asks (note_id, deletion_event_id, author, asked_at, answer)
VALUES (?, ?, ?, ?, 'pending')
ON CONFLICT (note_id, deletion_event_id) DO NOTHING;

-- name: CountBlockingDeletionAsks :one
-- A new deletion event must not re-ask what the user already decided:
-- a pending ask (still unanswered) or a keep answer blocks the ask.
SELECT COUNT(*) AS n
FROM pinned_deletion_asks
WHERE note_id = ? AND answer IN ('pending', 'keep');

-- name: ListPendingDeletionAsks :many
SELECT note_id, deletion_event_id, author, asked_at, answer
FROM pinned_deletion_asks
WHERE answer = 'pending'
ORDER BY asked_at ASC, note_id ASC;

-- name: AnswerPinnedDeletionAsk :exec
UPDATE pinned_deletion_asks
SET answer = ?
WHERE note_id = ?;

-- name: MarkPinsKept :exec
UPDATE pinned_notes
SET status = 'kept'
WHERE note_id = ? AND status = 'active';

-- name: MarkPinsDeleted :exec
UPDATE pinned_notes
SET status = 'deleted', deleted_at = ?
WHERE note_id = ? AND status = 'active';
