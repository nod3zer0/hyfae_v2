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

-- name: InsertPost :execrows
INSERT INTO post (event_id, author_pub, content, signature, created_at, intent_x, intent_y, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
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

-- name: GetPostsByAuthorInRange :many
-- since/until of 0 means unbounded on that side, used by pkg/rendezvous's wantlist
-- fulfillment (author-range wants). raw_event must be non-empty to be republishable.
SELECT * FROM post
WHERE author_pub = ?1
  AND (?2 = 0 OR created_at >= ?2)
  AND (?3 = 0 OR created_at <= ?3)
  AND raw_event != ''
ORDER BY created_at DESC
LIMIT ?4;

-- name: GetWantlistCacheEntry :one
SELECT * FROM wantlist_cache WHERE want_key = ?;

-- name: UpsertWantlistCacheEntry :exec
INSERT INTO wantlist_cache (want_key, fulfilled_at, fulfilled_by)
VALUES (?, unixepoch(), ?)
ON CONFLICT(want_key) DO UPDATE SET
    fulfilled_at = excluded.fulfilled_at,
    fulfilled_by = excluded.fulfilled_by;

-- name: PruneWantlistCache :exec
DELETE FROM wantlist_cache WHERE fulfilled_at < unixepoch() - 3600;

-- name: GetPostsByTagInRange :many
-- Same shape as GetPostsByAuthorInRange but for #t tag search (pkg/rendezvous's
-- tag-range wants, always fulfilled in refs mode).
SELECT p.event_id, p.created_at FROM post p
JOIN post_tag pt ON p.event_id = pt.post_event_id
WHERE pt.tag_name = ?1
  AND (?2 = 0 OR p.created_at >= ?2)
  AND (?3 = 0 OR p.created_at <= ?3)
ORDER BY p.created_at DESC
LIMIT ?4;

-- Trust Evaluation Queries

-- name: UpsertTrustEvaluation :exec
INSERT INTO trust_evaluation (id, subject_pub, tag, weight, agreement, source, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, strftime('%s', 'now'), strftime('%s', 'now'))
ON CONFLICT(subject_pub, tag) DO UPDATE SET
    weight = excluded.weight,
    agreement = excluded.agreement,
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
--
-- The full reply tree is fetched via a raw WITH RECURSIVE query in
-- postGetReplies (pkg/twitter/twitter.go) instead of through sqlc: sqlc's SQLite
-- parser can't handle a recursive CTE here (fails with an "ambiguous column"
-- error even though the query runs fine directly against SQLite), matching the
-- established raw-query fallback already used by postGetReposts/postGetReactions.

-- name: GetPostReplyRoot :one
SELECT root_event_id FROM post_reply WHERE reply_event_id = ?;

-- name: InsertPostReply :exec
INSERT INTO post_reply (id, reply_event_id, parent_event_id, root_event_id, created_at)
VALUES (?, ?, ?, ?, strftime('%s', 'now'))
ON CONFLICT(reply_event_id) DO NOTHING;

-- name: GetPostById :one
SELECT * FROM post WHERE event_id = ?;

-- name: UpsertPostRating :exec
INSERT INTO post_rating (post_event_id, weight, agreement, source, updated_at)
VALUES (?, ?, ?, ?, unixepoch())
ON CONFLICT(post_event_id) DO UPDATE SET
    weight     = excluded.weight,
    agreement  = excluded.agreement,
    source     = excluded.source,
    updated_at = excluded.updated_at;

-- name: GetAuthorTagRatingAverage :one
-- Drives pkg/wot.RecordPostRating's recompute-and-cache of trust_evaluation:
-- averages every post_rating the local user has given to author_pub's posts
-- tagged tag_name.
SELECT AVG(pr.weight) AS avg_weight, AVG(pr.agreement) AS avg_agreement, COUNT(*) AS n
FROM post_rating pr
JOIN post p ON p.event_id = pr.post_event_id
JOIN post_tag pt ON pt.post_event_id = p.event_id
WHERE p.author_pub = ? AND pt.tag_name = ?;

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

-- name: GetReplyParent :one
SELECT parent_event_id FROM post_reply WHERE reply_event_id = ?;

-- name: GetQuotedEvent :one
SELECT original_event_id FROM post_repost WHERE repost_event_id = ? AND id LIKE 'quote_%';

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
SELECT p.* FROM post p
JOIN post_tag pt ON p.event_id = pt.post_event_id
WHERE pt.tag_name = ?
  AND p.event_id NOT IN (SELECT reply_event_id FROM post_reply)
  AND p.event_id NOT IN (SELECT repost_event_id FROM post_repost)
ORDER BY p.created_at DESC
LIMIT ?;

-- name: GetPostsByTagWithDescendants :many
SELECT p.* FROM post p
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

-- P2P block queries

-- name: UpsertP2PBlock :exec
INSERT INTO p2p_block (cid, sha256_hash, data_path, size_bytes, pinned)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(cid) DO UPDATE SET
    sha256_hash = excluded.sha256_hash,
    data_path = excluded.data_path,
    size_bytes = excluded.size_bytes,
    pinned = excluded.pinned;

-- name: GetP2PBlock :one
SELECT * FROM p2p_block WHERE cid = ?;

-- name: GetP2PBlockBySHA256 :one
SELECT * FROM p2p_block WHERE sha256_hash = ?;

-- name: ListP2PBlocks :many
SELECT * FROM p2p_block ORDER BY created_at DESC LIMIT ?;

-- name: ListP2PBlocksPage :many
SELECT * FROM p2p_block ORDER BY cid LIMIT ? OFFSET ?;

-- name: ListCachedMedia :many
-- File-level blocks (matched to a known post_media row, so this excludes
-- the individual chunk/leaf blocks of a multi-block file - see
-- pkg/swarm/blockstore.go's PutFileChunked) that this node currently has
-- stored, whether pinned (this device's own upload) or fetched from a peer.
SELECT
    b.cid, b.sha256_hash, b.size_bytes, b.pinned, b.created_at,
    pm.mime_type, pm.url, p.author_pub
FROM p2p_block b
INNER JOIN post_media pm ON pm.sha256_hash = b.sha256_hash
INNER JOIN post p ON p.event_id = pm.post_event_id
GROUP BY b.cid
ORDER BY b.created_at DESC
LIMIT ?;

-- name: DeleteP2PBlock :exec
DELETE FROM p2p_block WHERE cid = ?;

-- name: GetUnpinnedP2PBlocks :many
SELECT * FROM p2p_block WHERE pinned = 0 ORDER BY created_at ASC LIMIT ?;

-- P2P identity queries

-- name: GetP2PIdentity :one
SELECT * FROM p2p_identity WHERE id = 1;

-- name: UpsertP2PIdentity :exec
INSERT INTO p2p_identity (id, peer_id, private_key, ygg_private_key)
VALUES (1, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    peer_id = excluded.peer_id,
    private_key = excluded.private_key,
    ygg_private_key = COALESCE(excluded.ygg_private_key, p2p_identity.ygg_private_key);

-- name: SetYggPrivateKey :exec
UPDATE p2p_identity SET ygg_private_key = ? WHERE id = 1;

-- P2P peer queries

-- name: UpsertP2PPeer :exec
INSERT INTO p2p_peer (peer_id, nostr_pub, multiaddr, http_gateway, role, last_seen)
VALUES (?, ?, ?, ?, ?, unixepoch())
ON CONFLICT(peer_id) DO UPDATE SET
    nostr_pub = excluded.nostr_pub,
    multiaddr = excluded.multiaddr,
    http_gateway = excluded.http_gateway,
    role = excluded.role,
    last_seen = unixepoch();

-- name: GetP2PPeer :one
SELECT * FROM p2p_peer WHERE peer_id = ?;

-- name: ListP2PPeers :many
SELECT * FROM p2p_peer ORDER BY last_seen DESC LIMIT ?;

-- name: DeleteP2PPeer :exec
DELETE FROM p2p_peer WHERE peer_id = ?;

-- P2P seeder queries

-- name: UpsertP2PSeeder :exec
INSERT INTO p2p_seeder (cid, peer_id, http_gateway, announced_at, expires_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(cid, peer_id) DO UPDATE SET
    http_gateway = excluded.http_gateway,
    announced_at = excluded.announced_at,
    expires_at = excluded.expires_at;

-- name: GetSeedersForCID :many
SELECT * FROM p2p_seeder WHERE cid = ? AND expires_at > unixepoch() ORDER BY announced_at DESC;

-- name: DeleteExpiredSeeders :exec
DELETE FROM p2p_seeder WHERE expires_at > 0 AND expires_at < unixepoch();

-- name: DeleteSeeder :exec
DELETE FROM p2p_seeder WHERE cid = ? AND peer_id = ?;

-- P2P ledger queries

-- name: UpsertP2PLedger :exec
INSERT INTO p2p_ledger (peer_id, bytes_sent, bytes_received, blocks_sent, blocks_received, last_exchange)
VALUES (?, ?, ?, ?, ?, unixepoch())
ON CONFLICT(peer_id) DO UPDATE SET
    bytes_sent = p2p_ledger.bytes_sent + excluded.bytes_sent,
    bytes_received = p2p_ledger.bytes_received + excluded.bytes_received,
    blocks_sent = p2p_ledger.blocks_sent + excluded.blocks_sent,
    blocks_received = p2p_ledger.blocks_received + excluded.blocks_received,
    last_exchange = unixepoch();

-- name: GetP2PLedger :one
SELECT * FROM p2p_ledger WHERE peer_id = ?;

-- name: ListP2PLedgers :many
SELECT * FROM p2p_ledger ORDER BY bytes_received DESC LIMIT ?;

-- name: GetP2PLedgerSummary :one
SELECT
    COALESCE(SUM(bytes_sent), 0) as total_bytes_sent,
    COALESCE(SUM(bytes_received), 0) as total_bytes_received,
    COALESCE(SUM(blocks_sent), 0) as total_blocks_sent,
    COALESCE(SUM(blocks_received), 0) as total_blocks_received,
    COUNT(*) as peer_count
FROM p2p_ledger;

-- P2P reputation queries (peer-attested)

-- name: UpsertP2PReputation :exec
-- updated_at holds the attestation event's own created_at (not unixepoch() at write
-- time) specifically so this guard works: a stale/replayed older attestation can't
-- clobber a newer one, the same bug class fixed via created_at-guarded upserts
-- elsewhere (see wiki_article_head in schema.sql).
INSERT INTO p2p_reputation (subject_pub, attester_pub, bytes_received, blocks_received, event_id, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(subject_pub, attester_pub) DO UPDATE SET
    bytes_received = excluded.bytes_received,
    blocks_received = excluded.blocks_received,
    event_id = excluded.event_id,
    updated_at = excluded.updated_at
WHERE excluded.updated_at > p2p_reputation.updated_at;

-- name: ListP2PReputation :many
SELECT
    subject_pub AS nostr_pub,
    COALESCE(SUM(bytes_received), 0) AS bytes_served,
    COALESCE(SUM(blocks_received), 0) AS blocks_served,
    COUNT(DISTINCT attester_pub) AS attesters
FROM p2p_reputation
GROUP BY subject_pub
ORDER BY bytes_served DESC
LIMIT ?;

-- P2P upload queries

-- name: InsertP2PUpload :exec
INSERT INTO p2p_upload (id, sha256_hash, file_size, mime_type, status)
VALUES (?, ?, ?, ?, 'pending');

-- name: GetP2PUpload :one
SELECT * FROM p2p_upload WHERE id = ?;

-- name: GetP2PUploadBySHA256 :one
SELECT * FROM p2p_upload WHERE sha256_hash = ? ORDER BY created_at DESC LIMIT 1;

-- name: ListP2PUploads :many
SELECT * FROM p2p_upload ORDER BY created_at DESC LIMIT ?;

-- name: ListP2PUploadsByStatus :many
SELECT * FROM p2p_upload WHERE status = ? ORDER BY created_at DESC LIMIT ?;

-- name: UpdateP2PUploadStatus :exec
UPDATE p2p_upload SET status = ?, error_message = '', updated_at = unixepoch() WHERE id = ?;

-- name: UpdateP2PUploadVolunteer :exec
UPDATE p2p_upload SET
    status = 'accepted',
    volunteer_pub = ?,
    volunteer_peer = ?,
    upload_url = ?,
    upload_token = ?,
    updated_at = unixepoch()
WHERE id = ?;

-- name: UpdateP2PUploadComplete :exec
UPDATE p2p_upload SET
    status = 'complete',
    nip94_event_id = ?,
    updated_at = unixepoch()
WHERE id = ?;

-- name: UpdateP2PUploadFailed :exec
UPDATE p2p_upload SET
    status = 'failed',
    error_message = ?,
    updated_at = unixepoch()
WHERE id = ?;

-- name: DeleteP2PUpload :exec
DELETE FROM p2p_upload WHERE id = ?;

-- name: DeleteOldP2PUploads :exec
DELETE FROM p2p_upload WHERE status IN ('complete', 'failed') AND created_at < unixepoch() - ?;

-- Post media queries

-- name: InsertPostMedia :exec
INSERT INTO post_media (post_event_id, url, sha256_hash, cid, mime_type, width, height, blurhash, file_size, sort_order)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING;

-- name: GetPostMedia :many
SELECT * FROM post_media WHERE post_event_id = ? ORDER BY sort_order;

-- name: DedupePostMedia :execrows
-- One-time cleanup for rows stacked up by a since-fixed bug: storePost
-- (pkg/twitter/sync.go) used to re-insert every attachment on every
-- redelivery of an already-stored event (most commonly the historical
-- backfill re-fetching the last 24h on every app startup), and
-- InsertPostMedia's ON CONFLICT DO NOTHING never caught it because the
-- table has no unique constraint beyond its own autoincrement id.
-- Redelivered duplicates are indistinguishable from the original except by
-- id, since a given (post_event_id, sort_order) is only ever assigned once
-- per real attachment when an event's tags are parsed just once.
DELETE FROM post_media
WHERE id NOT IN (
    SELECT MIN(id) FROM post_media GROUP BY post_event_id, sort_order
);

-- name: GetPostsMedia :many
SELECT * FROM post_media WHERE post_event_id IN (
    SELECT value FROM json_each(?)
) ORDER BY post_event_id, sort_order;

-- Content routing queries

-- name: UpsertP2PRoute :exec
INSERT INTO p2p_route (sha256_hash, peer_pub, source, confidence, learned_at, expires_at)
VALUES (?, ?, ?, ?, unixepoch(), ?)
ON CONFLICT(sha256_hash, peer_pub) DO UPDATE SET
    source = CASE WHEN excluded.confidence > p2p_route.confidence THEN excluded.source ELSE p2p_route.source END,
    confidence = MAX(p2p_route.confidence, excluded.confidence),
    learned_at = unixepoch(),
    expires_at = MAX(p2p_route.expires_at, excluded.expires_at);

-- name: GetRoutesForBlock :many
SELECT r.sha256_hash, r.peer_pub, r.source, r.confidence,
       COALESCE(a.peer_id, '') as addr_peer_id,
       COALESCE(a.multiaddrs, '') as addr_multiaddrs,
       COALESCE(a.http_gateway, '') as addr_http_gateway,
       COALESCE(a.ygg_addr, '') as addr_ygg_addr
FROM p2p_route r
LEFT JOIN p2p_peer_addr a ON r.peer_pub = a.nostr_pub
WHERE r.sha256_hash = ? AND r.expires_at > unixepoch()
ORDER BY r.confidence DESC;

-- name: DeleteExpiredRoutes :exec
DELETE FROM p2p_route WHERE expires_at > 0 AND expires_at < unixepoch();

-- name: CountRoutes :one
SELECT COUNT(*) FROM p2p_route WHERE expires_at > unixepoch();

-- name: ListLocalRoutes :many
SELECT DISTINCT sha256_hash FROM p2p_route
WHERE peer_pub = ? AND source = 'download' AND expires_at > unixepoch()
ORDER BY learned_at DESC LIMIT ?;

-- Peer address queries

-- name: UpsertPeerAddr :exec
INSERT INTO p2p_peer_addr (nostr_pub, peer_id, multiaddrs, http_gateway, ygg_addr, updated_at, expires_at)
VALUES (?, ?, ?, ?, ?, unixepoch(), ?)
ON CONFLICT(nostr_pub) DO UPDATE SET
    peer_id = excluded.peer_id,
    multiaddrs = excluded.multiaddrs,
    http_gateway = excluded.http_gateway,
    ygg_addr = excluded.ygg_addr,
    updated_at = unixepoch(),
    expires_at = excluded.expires_at;

-- name: GetPeerAddr :one
SELECT * FROM p2p_peer_addr WHERE nostr_pub = ?;

-- name: GetPeerAddrIfOnline :one
SELECT * FROM p2p_peer_addr
WHERE nostr_pub = ?
  AND (http_gateway != '' OR ygg_addr != '' OR peer_id != '')
  AND expires_at > unixepoch();

-- name: GetFriendAddrs :many
SELECT a.* FROM p2p_peer_addr a
INNER JOIN friend_request f ON a.nostr_pub = f.counterpart_pub
WHERE f.status = 'accepted' AND a.expires_at > unixepoch();

-- name: DeleteExpiredPeerAddrs :exec
DELETE FROM p2p_peer_addr WHERE expires_at > 0 AND expires_at < unixepoch();

-- name: GetCommonFollowsWithAddrs :many
SELECT pa.* FROM p2p_peer_addr pa
INNER JOIN relationship r1 ON r1.to_pub = pa.nostr_pub
INNER JOIN relationship r2 ON r2.to_pub = pa.nostr_pub
WHERE r1.from_pub = ? AND r2.from_pub = ?
  AND r1.kind IN ('follow', 'know')
  AND r2.kind IN ('follow', 'know')
  AND (pa.http_gateway != '' OR pa.ygg_addr != '' OR pa.peer_id != '')
  AND pa.expires_at > unixepoch();

-- name: GetPendingP2PMedia :many
SELECT pm.cid, pm.sha256_hash, pm.url, p.author_pub
FROM post_media pm
JOIN post p ON p.event_id = pm.post_event_id
LEFT JOIN p2p_block pb ON pb.sha256_hash = pm.sha256_hash
WHERE pm.cid != '' AND pb.cid IS NULL
ORDER BY p.created_at DESC
LIMIT ?;

