-- By-flagger post-label reads (moderation-ux ticket 06). Keep every
-- comment ASCII only - sqlc's SQLite lexer mis-parses non-ASCII and
-- emits a truncated query. Lives in its own file: notes.sql ends with
-- an all-comment query (DeleteFirehosePostsByOthers, raw-exec'd), and
-- sqlc absorbs the next block up to the first real semicolon into it -
-- the first query appended after that comment block silently vanishes.

-- The flagger roster's whole-corpus read: every held post label,
-- newest first, grouped by labeler in Go (WoT is a local read-side
-- computation, not a database aggregate).
-- name: ListAllPostLabels :many
SELECT post_id, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM post_labels
ORDER BY created_at DESC;

-- One flagger's held post labels, newest first - the flagger detail
-- view's post half. Backed by idx_post_labels_labeler.
-- name: ListPostLabelsByLabeler :many
SELECT post_id, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM post_labels
WHERE labeler_pubkey = ?
ORDER BY created_at DESC;

-- This viewer's current verdicts on every held post flag by one
-- labeler - the detail view's own-vote column, one query instead of
-- one per flag.
-- name: ListOwnFlagVotesByLabeler :many
SELECT post_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at
FROM flag_votes
WHERE voter_pubkey = ? AND labeler_pubkey = ?
ORDER BY created_at ASC;

-- The community-tag feed's by-value read (feature-gap ticket 04): every
-- standing annotation:tag/<name> label naming one of the requested
-- values. Per-value queries, the no-IN-list idiom; backed by
-- idx_post_labels_value.
-- name: ListPostLabelsByNamespaceValue :many
SELECT post_id, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM post_labels
WHERE namespace = ? AND value = ?
ORDER BY created_at DESC;

-- The tag census's label-side half (feature-gap ticket 04): one row per
-- annotation:tag/<name> value with the count of DISTINCT held posts
-- carrying it, so an applied tag is findable in the browser the way a
-- literal tag is.
-- name: CountAnnotationTagPosts :many
SELECT substr(value, 5) AS tag, COUNT(DISTINCT post_id) AS post_count
FROM post_labels
WHERE namespace = 'annotation' AND value LIKE 'tag/%'
GROUP BY value;
