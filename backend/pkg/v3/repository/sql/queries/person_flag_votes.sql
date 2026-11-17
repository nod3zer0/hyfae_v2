-- Person-flag votes (moderation-ux ticket 03). The anchor is the original
-- kind:1985 event id, never a post id. Upsert is latest-per-(flag, voter)
-- with a created_at stale-replay guard, the same rule every replaceable
-- verdict here carries.

-- name: UpsertPersonFlagVote :exec
INSERT INTO person_flag_votes (
    label_event_id, labeler_pubkey, namespace, value,
    voter_pubkey, agree, created_at
)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(label_event_id, labeler_pubkey, namespace, value, voter_pubkey) DO UPDATE SET
    agree = excluded.agree,
    created_at = excluded.created_at
WHERE excluded.created_at > person_flag_votes.created_at;

-- name: ListPersonFlagVotesForFlag :many
SELECT label_event_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at
FROM person_flag_votes
WHERE label_event_id = ? AND labeler_pubkey = ? AND namespace = ? AND value = ?
ORDER BY created_at ASC;

-- This viewer's current verdicts on every held person flag by one
-- labeler (moderation-ux ticket 06) - the person half of the detail
-- view's own-vote column.
-- name: ListOwnPersonFlagVotesByLabeler :many
SELECT label_event_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at
FROM person_flag_votes
WHERE voter_pubkey = ? AND labeler_pubkey = ?
ORDER BY created_at ASC;
