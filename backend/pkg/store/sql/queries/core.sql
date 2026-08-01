-- name: GetUser :one
SELECT * FROM user LIMIT 1;

-- name: UpsertUser :exec
INSERT INTO user (nostr_pub, encrypted_nostr_priv, nickname)
VALUES (?, ?, ?)
ON CONFLICT(nostr_pub) DO UPDATE SET
    encrypted_nostr_priv = excluded.encrypted_nostr_priv,
    nickname = excluded.nickname;

-- name: InsertNode :exec
INSERT INTO node (nostr_pub) VALUES (?) ON CONFLICT DO NOTHING;

-- name: InsertRelationship :exec
INSERT INTO relationship (from_pub, to_pub, kind, created_at, updated_at)
VALUES (?, ?, ?, strftime('%s', 'now'), strftime('%s', 'now'))
ON CONFLICT(from_pub, to_pub) DO UPDATE SET
    kind = excluded.kind,
    updated_at = strftime('%s', 'now');

-- name: GetFollows :many
SELECT to_pub FROM relationship WHERE from_pub = ? AND kind = 'follow';

-- name: GetGraphNodes :many
SELECT * FROM node;

-- name: GetNodeByPub :one
SELECT * FROM node WHERE nostr_pub = ?;

-- name: GetGraphEdges :many
SELECT * FROM relationship;

-- name: GetConversations :many
SELECT
    CASE WHEN sender_pub = sqlc.arg(current_pub) THEN receiver_pub ELSE sender_pub END as peer_pub,
    MAX(created_at) as last_activity
FROM direct_message
WHERE sender_pub = sqlc.arg(current_pub) OR receiver_pub = sqlc.arg(current_pub)
GROUP BY peer_pub
ORDER BY last_activity DESC;

-- name: GetMessagesWithNode :many
SELECT * FROM direct_message 
WHERE (sender_pub = ?1 AND receiver_pub = ?2) 
   OR (sender_pub = ?2 AND receiver_pub = ?1)
ORDER BY created_at ASC;

-- name: InsertDirectMessage :exec
INSERT INTO direct_message (id, sender_pub, receiver_pub, encrypted_content, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: GetRelays :many
SELECT * FROM relay ORDER BY url ASC;

-- name: InsertRelay :exec
INSERT INTO relay (url, is_custom) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteRelay :exec
DELETE FROM relay WHERE url = ?;

-- name: UpdateRelayType :exec
UPDATE relay SET relay_type = ? WHERE url = ?;

-- name: GetRelaysByType :many
SELECT url, is_custom, relay_type FROM relay WHERE relay_type = ? ORDER BY url;

-- name: GetRelaysWithType :many
SELECT url, is_custom, relay_type FROM relay ORDER BY url ASC;

-- NIP-65 user relay list queries

-- name: UpsertUserRelay :exec
INSERT INTO user_relay (pubkey, relay_url, role, updated_at)
VALUES (?, ?, ?, unixepoch())
ON CONFLICT(pubkey, relay_url) DO UPDATE SET
    role = excluded.role,
    updated_at = unixepoch();

-- name: DeleteUserRelaysByPubkey :exec
DELETE FROM user_relay WHERE pubkey = ?;

-- name: GetUserRelays :many
SELECT relay_url, role FROM user_relay WHERE pubkey = ? ORDER BY relay_url;

-- name: GetUserOutboxRelays :many
SELECT relay_url FROM user_relay WHERE pubkey = ? AND role IN ('outbox', 'both');

-- name: GetUserInboxRelays :many
SELECT relay_url FROM user_relay WHERE pubkey = ? AND role IN ('inbox', 'both');

-- name: GetRelayUsers :many
SELECT pubkey, role FROM user_relay WHERE relay_url = ?;

-- name: DeleteRelationship :exec
DELETE FROM relationship WHERE from_pub = ? AND to_pub = ? AND kind = ?;

-- name: InsertPost :exec
INSERT INTO post (event_id, author_pub, content, signature, created_at, intent_x, intent_y)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: GetFeedPosts :many
SELECT * FROM post
WHERE event_id NOT IN (SELECT reply_event_id FROM post_reply)
  AND event_id NOT IN (SELECT repost_event_id FROM post_repost)
ORDER BY created_at DESC LIMIT ?;

-- name: GetFollowsPosts :many
SELECT DISTINCT p.* FROM post p
WHERE p.event_id IN (
  SELECT p2.event_id FROM post p2
  INNER JOIN relationship r ON p2.author_pub = r.to_pub
  WHERE r.from_pub = ? AND r.kind = 'follow'
  UNION
  SELECT pr.original_event_id FROM post_repost pr
  INNER JOIN relationship r ON pr.reposter_pub = r.to_pub
  WHERE r.from_pub = ? AND r.kind = 'follow'
)
AND p.event_id NOT IN (SELECT reply_event_id FROM post_reply)
AND p.event_id NOT IN (SELECT repost_event_id FROM post_repost)
ORDER BY p.created_at DESC LIMIT ?;

-- name: GetPostsByAuthor :many
SELECT * FROM post WHERE author_pub = ? ORDER BY created_at DESC LIMIT ?;

-- Trust Evaluation Queries

-- name: UpsertTrustEvaluation :exec
INSERT INTO trust_evaluation (id, subject_pub, tag, weight, source, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, strftime('%s', 'now'), strftime('%s', 'now'))
ON CONFLICT(subject_pub, tag) DO UPDATE SET
    weight = excluded.weight,
    source = excluded.source,
    note = excluded.note,
    updated_at = strftime('%s', 'now');

-- name: GetTrustEvaluation :one
SELECT * FROM trust_evaluation WHERE subject_pub = ? AND tag = ?;

-- name: GetTrustEvaluationsBySubject :many
SELECT * FROM trust_evaluation WHERE subject_pub = ? ORDER BY tag ASC;

-- name: GetTrustEvaluationsByTag :many
SELECT * FROM trust_evaluation WHERE tag = ? ORDER BY subject_pub ASC;

-- name: DeleteTrustEvaluation :exec
DELETE FROM trust_evaluation WHERE subject_pub = ? AND tag = ?;

-- name: BulkGetTrustEvaluations :many
SELECT * FROM trust_evaluation
WHERE (subject_pub, tag) IN (
    SELECT value->>'$[0]', value->>'$[1]'
    FROM json_each(?)
);

-- Post replies queries

-- name: GetPostReplies :many
SELECT p.* FROM post p
JOIN post_reply pr ON p.event_id = pr.reply_event_id
WHERE pr.parent_event_id = ?
ORDER BY p.created_at ASC;

-- name: InsertPostReply :exec
INSERT INTO post_reply (id, reply_event_id, parent_event_id, created_at)
VALUES (?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(reply_event_id) DO NOTHING;

-- name: GetPostById :one
SELECT * FROM post WHERE event_id = ?;

-- name: GetMyTrustEvaluations :many
SELECT
    te.*,
    p.content as post_content,
    p.author_pub as post_author_pub,
    p.created_at as post_created_at
FROM trust_evaluation te
LEFT JOIN post p ON te.subject_pub = p.author_pub
ORDER BY te.updated_at DESC;

-- name: GetPostEngagementCounts :one
SELECT
    (SELECT COUNT(*) FROM post_reply WHERE parent_event_id = ?) as reply_count,
    (SELECT COUNT(*) FROM post_repost WHERE original_event_id = ?) as repost_count,
    (SELECT COUNT(*) FROM post_like WHERE target_event_id = ? AND content = '+') as like_count;

-- name: InsertPostRepost :exec
INSERT INTO post_repost (id, repost_event_id, original_event_id, reposter_pub, created_at)
VALUES (?, ?, ?, ?, ?);

-- name: InsertPostLike :exec
INSERT INTO post_like (id, reaction_event_id, target_event_id, liker_pub, content, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: InsertContextNote :exec
INSERT INTO context_note (id, post_id, author_pub, note, x_coord, y_coord, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: GetContextNotes :many
SELECT author_pub, note, x_coord, y_coord, created_at
FROM context_note
WHERE post_id = ?
ORDER BY created_at DESC;

-- name: SetConfig :exec
INSERT INTO config (key, value, updated_at)
VALUES (?, ?, strftime('%s', 'now'))
ON CONFLICT(key) DO UPDATE SET
    value = excluded.value,
    updated_at = strftime('%s', 'now');

-- name: GetConfig :one
SELECT value FROM config WHERE key = ?;

-- name: DeleteConfig :exec
DELETE FROM config WHERE key = ?;

-- name: GetConfigsByPrefix :many
SELECT key, value FROM config WHERE key LIKE ? || '%' ORDER BY key;

-- Friend request queries

-- name: InsertFriendRequest :exec
INSERT INTO friend_request (counterpart_pub, direction, status, created_at)
VALUES (?, ?, ?, unixepoch())
ON CONFLICT(counterpart_pub) DO UPDATE SET
    direction = excluded.direction,
    status = excluded.status;

-- name: GetFriendRequest :one
SELECT * FROM friend_request WHERE counterpart_pub = ?;

-- name: GetPendingFriendRequests :many
SELECT * FROM friend_request WHERE status = 'pending' ORDER BY created_at DESC;

-- name: GetAllFriendRequests :many
SELECT * FROM friend_request ORDER BY created_at DESC;

-- name: GetAcceptedFriends :many
SELECT counterpart_pub FROM friend_request WHERE status = 'accepted';

-- name: UpdateFriendRequestStatus :exec
UPDATE friend_request SET status = ? WHERE counterpart_pub = ?;

-- name: DeleteFriendRequest :exec
DELETE FROM friend_request WHERE counterpart_pub = ?;

-- Friend trust queries

-- name: UpsertFriendTrust :exec
INSERT INTO friend_trust (friend_pub, subject_pub, tag, weight, updated_at)
VALUES (?, ?, ?, ?, unixepoch())
ON CONFLICT(friend_pub, subject_pub, tag) DO UPDATE SET
    weight = excluded.weight,
    updated_at = unixepoch();

-- name: GetFriendTrustByFriend :many
SELECT * FROM friend_trust WHERE friend_pub = ? ORDER BY subject_pub, tag;

-- name: GetFriendTrustForSubject :many
SELECT * FROM friend_trust WHERE subject_pub = ? AND tag = ? ORDER BY friend_pub;

-- name: DeleteFriendTrust :exec
DELETE FROM friend_trust WHERE friend_pub = ?;

-- Tag queries

-- name: GetAllTags :many
SELECT name, parent, created_at FROM tag ORDER BY name;

-- name: GetRootTags :many
SELECT name, parent, created_at FROM tag WHERE parent IS NULL ORDER BY name;

-- name: GetTagsByParent :many
SELECT name, parent, created_at FROM tag WHERE parent = ? ORDER BY name;

-- name: InsertTag :exec
INSERT INTO tag (name, parent) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteTag :exec
DELETE FROM tag WHERE name = ?;

-- name: GetTagByName :one
SELECT name, parent, created_at FROM tag WHERE name = ?;

-- name: SearchTags :many
SELECT name, parent, created_at FROM tag WHERE name LIKE '%' || ? || '%' ORDER BY name LIMIT ?;

-- Post-tag junction queries

-- name: InsertPostTag :exec
INSERT INTO post_tag (post_event_id, tag_name, source)
VALUES (?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: GetPostTags :many
SELECT tag_name, source, created_at FROM post_tag WHERE post_event_id = ? ORDER BY tag_name;

-- name: GetPostsByTag :many
SELECT p.event_id, p.author_pub, p.content, p.signature, p.created_at, p.intent_x, p.intent_y FROM post p
JOIN post_tag pt ON p.event_id = pt.post_event_id
WHERE pt.tag_name = ?
  AND p.event_id NOT IN (SELECT reply_event_id FROM post_reply)
  AND p.event_id NOT IN (SELECT repost_event_id FROM post_repost)
ORDER BY p.created_at DESC
LIMIT ?;

-- name: GetPostsByTagWithDescendants :many
SELECT p.event_id, p.author_pub, p.content, p.signature, p.created_at, p.intent_x, p.intent_y FROM post p
JOIN post_tag pt ON p.event_id = pt.post_event_id
WHERE (pt.tag_name = ?1 OR pt.tag_name LIKE ?1 || '/%')
  AND p.event_id NOT IN (SELECT reply_event_id FROM post_reply)
  AND p.event_id NOT IN (SELECT repost_event_id FROM post_repost)
ORDER BY p.created_at DESC
LIMIT ?2;

-- name: DeletePostTag :exec
DELETE FROM post_tag WHERE post_event_id = ? AND tag_name = ?;

-- name: GetTagPostCount :one
SELECT COUNT(*) as count FROM post_tag WHERE tag_name = ?;

-- Tag repair queries

-- name: InsertTagRepair :exec
INSERT INTO tag_repair (id, post_event_id, author_pub, suggested_tags, reason, event_id, created_at)
VALUES (?, ?, ?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT DO NOTHING;

-- name: GetTagRepairsForPost :many
SELECT id, post_event_id, author_pub, suggested_tags, reason, event_id, created_at
FROM tag_repair WHERE post_event_id = ? ORDER BY created_at DESC;

-- name: GetTagRepairsByAuthor :many
SELECT id, post_event_id, author_pub, suggested_tags, reason, event_id, created_at
FROM tag_repair WHERE author_pub = ? ORDER BY created_at DESC;

