-- Signed moderation artifacts (ADR 0060). Keep comments ASCII for sqlc.

-- name: SaveModerationArtifact :exec
INSERT INTO moderation_artifacts (
    event_id, kind, author, target_author, coordinate, subject_pubkey,
    reference_id, body, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(event_id) DO NOTHING;

-- name: GetModerationArtifact :one
SELECT event_id, kind, author, target_author, coordinate, subject_pubkey,
       reference_id, body, created_at
FROM moderation_artifacts WHERE event_id = ?;

-- name: LatestModerationArtifact :one
SELECT event_id, kind, author, target_author, coordinate, subject_pubkey,
       reference_id, body, created_at
FROM moderation_artifacts
WHERE kind = ? AND author = ? AND coordinate = ?
ORDER BY created_at DESC, event_id DESC LIMIT 1;

-- name: ModerationArtifactHistory :many
SELECT event_id, kind, author, target_author, coordinate, subject_pubkey,
       reference_id, body, created_at
FROM moderation_artifacts
WHERE kind = ? AND author = ? AND coordinate = ?
ORDER BY created_at ASC, event_id ASC;

-- name: ModerationArtifactsByReference :many
SELECT event_id, kind, author, target_author, coordinate, subject_pubkey,
       reference_id, body, created_at
FROM moderation_artifacts
WHERE kind = ? AND reference_id = ?
ORDER BY created_at ASC, event_id ASC;

-- name: ModerationArtifactsByKind :many
SELECT event_id, kind, author, target_author, coordinate, subject_pubkey,
       reference_id, body, created_at
FROM moderation_artifacts
WHERE kind = ?
ORDER BY created_at ASC, event_id ASC;

-- name: GetCurrentModerationList :one
SELECT a.event_id, a.kind, a.author, a.target_author, a.coordinate,
       a.subject_pubkey, a.reference_id, a.body, a.created_at
FROM moderation_list_current c
JOIN moderation_artifacts a ON a.event_id = c.revision_event_id
WHERE c.author = ? AND c.list_id = ?;

-- name: ListCurrentModerationLists :many
SELECT a.event_id, a.kind, a.author, a.target_author, a.coordinate,
       a.subject_pubkey, a.reference_id, a.body, a.created_at
FROM moderation_list_current c
JOIN moderation_artifacts a ON a.event_id = c.revision_event_id
ORDER BY a.created_at DESC, a.event_id DESC;

-- name: GetModerationListVersion :one
SELECT revision_event_id, updated_at FROM moderation_list_current
WHERE author = ? AND list_id = ?;

-- name: UpsertModerationListCurrent :exec
INSERT INTO moderation_list_current (author, list_id, revision_event_id, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(author, list_id) DO UPDATE SET
    revision_event_id = excluded.revision_event_id,
    updated_at = excluded.updated_at;

-- name: ReplaceModerationListEntries :exec
DELETE FROM moderation_list_entries WHERE author = ? AND list_id = ?;

-- name: AddModerationListEntry :exec
INSERT INTO moderation_list_entries (
    author, list_id, report_event_id, subject_pubkey, value,
    proposal_event_id, note, added_at, review_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListCurrentModerationListEntries :many
SELECT author, list_id, report_event_id, subject_pubkey, value,
       proposal_event_id, note, added_at, review_at
FROM moderation_list_entries
WHERE author = ? AND list_id = ?
ORDER BY added_at ASC, report_event_id ASC;

-- name: ListModerationListEntriesForSubject :many
SELECT author, list_id, report_event_id, subject_pubkey, value,
       proposal_event_id, note, added_at, review_at
FROM moderation_list_entries
WHERE subject_pubkey = ?
ORDER BY added_at ASC, report_event_id ASC;
