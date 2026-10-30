-- The libp2p swarm plane (v2-retirement ticket 03). Ported from
-- pkg/store/sql/queries/core.sql so the swarm module reads its own
-- tables through repository.Store like every other plane. Verbatim
-- except where the census found the legacy query dead by construction:
-- GetUnpinnedP2PBlocks/DeleteP2PPeer/DeleteSeeder/SetYggPrivateKey had
-- no caller anywhere; the p2p_upload queries' writers and readers all
-- died with the legacy engine; Upsert/GetP2PLedger were never wired
-- into the Bitswap exchange (the ledger is read-only zeros); and
-- ListP2PBlocks only ever fed COUNT(*) call sites, so CountP2PBlocks
-- replaces it. The two legacy queries that JOINed the dead social
-- tables (GetFriendAddrs, GetCommonFollowsWithAddrs) are not here -
-- they move to Go joins against follow_edges via ListPeerAddrsLive
-- below; ListCachedMedia/GetPendingP2PMedia JOINed post/post_media,
-- whose writers are dead past the cutover, so their ops are
-- reimplemented in Go or deleted by the call-site port. Comments stay
-- ASCII-only: sqlc's lexer silently truncates generated SQL on the
-- first non-ASCII byte in a query file.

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

-- name: CountP2PBlocks :one
SELECT COUNT(*) FROM p2p_block;

-- name: ListP2PBlocksPage :many
SELECT * FROM p2p_block ORDER BY cid LIMIT ? OFFSET ?;

-- name: ListCachedBlocks :many
-- p2p_block rows with a file-level sha (non-empty), newest first. Successor
-- to the retired ListCachedMedia: its post_media join is gone with that
-- table, so the caller Go-joins these rows against the media catalog for
-- the file-level half the join used to provide.
SELECT * FROM p2p_block WHERE sha256_hash != '' ORDER BY created_at DESC LIMIT ?;

-- name: DeleteP2PBlock :exec
DELETE FROM p2p_block WHERE cid = ?;

-- P2P identity queries. ygg_private_key is a vestigial column kept for
-- migration fidelity (legacy rows may carry a value even though no
-- writer ever set one through a live path); the live Yggdrasil seed
-- sits in settings under ygg.ed25519_seed.

-- name: GetP2PIdentity :one
SELECT * FROM p2p_identity WHERE id = 1;

-- name: UpsertP2PIdentity :exec
INSERT INTO p2p_identity (id, peer_id, private_key, ygg_private_key)
VALUES (1, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    peer_id = excluded.peer_id,
    private_key = excluded.private_key,
    ygg_private_key = COALESCE(excluded.ygg_private_key, p2p_identity.ygg_private_key);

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

-- P2P ledger queries (read-only zombie: no writer is wired anywhere,
-- so these rows can only be legacy data carried forward).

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
-- clobber a newer one, the same bug class the edition-guarded replace-all repos
-- (follows, node relay lists) are built against.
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

-- name: ListPeerAddrsLive :many
-- Every non-expired address row. Replaces the legacy GetFriendAddrs
-- and GetCommonFollowsWithAddrs, which JOINed this table against
-- friend_request/relationship: those tables no longer exist, so the
-- trust-edge half (accepted friends, mutual follows) is applied in Go
-- over the v3 follow_edges by the swarm module's callers.
SELECT * FROM p2p_peer_addr
WHERE expires_at > unixepoch();

-- name: DeleteExpiredPeerAddrs :exec
DELETE FROM p2p_peer_addr WHERE expires_at > 0 AND expires_at < unixepoch();
