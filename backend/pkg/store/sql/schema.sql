CREATE TABLE IF NOT EXISTS config (
    key        TEXT PRIMARY KEY,
    value      TEXT    NOT NULL,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS user (
    nostr_pub            TEXT PRIMARY KEY,
    encrypted_nostr_priv TEXT NOT NULL DEFAULT '',
    nickname             TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS node (
    nostr_pub  TEXT    PRIMARY KEY,
    nickname   TEXT    NOT NULL DEFAULT '',
    avatar_url TEXT    NOT NULL DEFAULT '',
    last_seen  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS relationship (
    from_pub   TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    to_pub     TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK(kind IN ('follow', 'friend', 'blocked', 'know')),
    created_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (from_pub, to_pub)
);

CREATE TABLE IF NOT EXISTS relay (
    url        TEXT    PRIMARY KEY,
    is_custom  INTEGER NOT NULL DEFAULT 0,
    relay_type TEXT    NOT NULL DEFAULT 'general'
);

-- NIP-65 relay list metadata for all known pubkeys (local + remote)
CREATE TABLE IF NOT EXISTS user_relay (
    pubkey     TEXT    NOT NULL,
    relay_url  TEXT    NOT NULL,
    role       TEXT    NOT NULL CHECK(role IN ('inbox', 'outbox', 'both')),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (pubkey, relay_url)
);

CREATE INDEX IF NOT EXISTS idx_user_relay_pubkey ON user_relay(pubkey);
CREATE INDEX IF NOT EXISTS idx_user_relay_url ON user_relay(relay_url);

CREATE TABLE IF NOT EXISTS post (
    event_id   TEXT    PRIMARY KEY,
    author_pub TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    content    TEXT    NOT NULL DEFAULT '',
    signature  TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0,
    intent_x   REAL,
    intent_y   REAL,
    -- Full original signed event JSON (nostr.Event.String()), needed to republish a
    -- byte-identical, signature-valid event later (relay bridging / wantlist
    -- fulfillment, pkg/rendezvous). Tags aren't otherwise preserved verbatim (they're
    -- normalized into post_tag/post_media/etc.), so reconstructing an event from the
    -- other columns alone would fail signature verification. Existing rows created
    -- before this column existed have '' here; those specific posts just can't be
    -- bridged/fulfilled, which is a smaller loss than a full data wipe to migrate them.
    raw_event  TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_post_author ON post(author_pub);

CREATE TABLE IF NOT EXISTS post_media (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    post_event_id TEXT    NOT NULL REFERENCES post(event_id) ON DELETE CASCADE,
    url           TEXT    NOT NULL DEFAULT '',
    sha256_hash   TEXT    NOT NULL DEFAULT '',
    cid           TEXT    NOT NULL DEFAULT '',
    mime_type     TEXT    NOT NULL DEFAULT '',
    width         INTEGER,
    height        INTEGER,
    blurhash      TEXT    NOT NULL DEFAULT '',
    file_size     INTEGER NOT NULL DEFAULT 0,
    sort_order    INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_post_media_post ON post_media(post_event_id);

CREATE TABLE IF NOT EXISTS direct_message (
    id                TEXT    PRIMARY KEY,
    sender_pub        TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    receiver_pub      TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    encrypted_content TEXT    NOT NULL,
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Tag-specific trust evaluations
-- Trust is topic-dependent: you may trust someone on science but not politics
CREATE TABLE IF NOT EXISTS trust_evaluation (
    id          TEXT PRIMARY KEY,
    subject_pub TEXT NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    tag         TEXT NOT NULL,
    weight      REAL NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
    -- Agreement is deliberately separate from weight/quality: agreeing with a claim
    -- and trusting its author's quality are independent judgments (the LessWrong
    -- agree/quality split). Nullable since not every evaluation carries a stance
    -- (e.g. wiki accept-version trust bumps only ever mean quality).
    agreement   REAL CHECK(agreement >= -1.0 AND agreement <= 1.0),
    source      TEXT NOT NULL DEFAULT 'slider',
    note        TEXT,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE(subject_pub, tag)
);

CREATE INDEX IF NOT EXISTS idx_trust_eval_subject ON trust_evaluation(subject_pub);
CREATE INDEX IF NOT EXISTS idx_trust_eval_tag ON trust_evaluation(tag);

-- Local user's own two-axis (weight/agreement) rating of a specific post. One row
-- per post (re-rating overwrites, same last-write-wins convention as
-- trust_evaluation). This is the raw signal trust_evaluation is aggregated FROM
-- for real hashtag-scoped ratings (see pkg/wot.RecordPostRating) — trust_evaluation
-- becomes a recompute-and-cache of AVG(weight)/AVG(agreement) across an author's
-- rated posts per tag, rather than something a single UI action sets directly.
-- Deliberately separate from post.intent_x/intent_y: those are parsed from the
-- AUTHOR's own signed Nostr event tag (federated, published data, for any author
-- local or remote — see pkg/twitter/sync.go's storePost), while this is the local
-- READER's own private, unpublished opinion of someone else's post.
CREATE TABLE IF NOT EXISTS post_rating (
    post_event_id TEXT    PRIMARY KEY REFERENCES post(event_id) ON DELETE CASCADE,
    weight        REAL    NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
    agreement     REAL    CHECK(agreement >= -1.0 AND agreement <= 1.0),
    source        TEXT    NOT NULL DEFAULT 'compass',
    created_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at    INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Track which post is a reply to which parent (for Twitter-style threads)
-- Note: parent_event_id has no foreign key constraint to allow tracking replies
-- even when the parent post isn't in our local database
CREATE TABLE IF NOT EXISTS post_reply (
    id              TEXT PRIMARY KEY,
    reply_event_id  TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    parent_event_id TEXT NOT NULL,  -- No REFERENCES constraint
    -- The thread's true root, memoized once at insert time so reads never need to
    -- walk parent_event_id up recursively. Distinct from parent_event_id once a
    -- reply is itself replied to (immediate parent != thread root).
    root_event_id   TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_post_reply_parent ON post_reply(parent_event_id);

-- Engagement tables for post interactions
CREATE TABLE IF NOT EXISTS post_repost (
    id                TEXT PRIMARY KEY,
    repost_event_id   TEXT NOT NULL UNIQUE,
    original_event_id TEXT NOT NULL,  -- Target might not be in DB yet
    reposter_pub      TEXT NOT NULL REFERENCES node(nostr_pub),
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS post_like (
    id                TEXT PRIMARY KEY,
    reaction_event_id TEXT NOT NULL UNIQUE,  -- Reaction events not stored as posts
    target_event_id   TEXT NOT NULL,  -- Target might not be in DB yet
    liker_pub         TEXT NOT NULL REFERENCES node(nostr_pub),
    content           TEXT NOT NULL,  -- "+" | "-" | emoji
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS context_note (
    id          TEXT PRIMARY KEY,
    post_id     TEXT NOT NULL REFERENCES post(event_id),
    author_pub  TEXT NOT NULL REFERENCES node(nostr_pub),
    note        TEXT NOT NULL,
    x_coord     REAL NOT NULL,  -- Trust compass X coordinate
    y_coord     REAL NOT NULL,  -- Trust compass Y coordinate
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS friend_request (
    counterpart_pub TEXT PRIMARY KEY,
    direction       TEXT NOT NULL CHECK(direction IN ('sent', 'received')),
    status          TEXT NOT NULL CHECK(status IN ('pending', 'accepted')),
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS friend_trust (
    friend_pub  TEXT NOT NULL,
    subject_pub TEXT NOT NULL,
    tag         TEXT NOT NULL,
    weight      REAL NOT NULL CHECK(weight >= 0.0 AND weight <= 1.0),
    updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (friend_pub, subject_pub, tag)
);

-- Tag system
CREATE TABLE IF NOT EXISTS tag (
    name       TEXT PRIMARY KEY,
    parent     TEXT,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_tag_parent ON tag(parent);

CREATE TABLE IF NOT EXISTS post_tag (
    post_event_id TEXT NOT NULL REFERENCES post(event_id) ON DELETE CASCADE,
    tag_name      TEXT NOT NULL REFERENCES tag(name) ON DELETE CASCADE,
    source        TEXT NOT NULL DEFAULT 'author',
    created_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (post_event_id, tag_name)
);

CREATE INDEX IF NOT EXISTS idx_post_tag_tag ON post_tag(tag_name);
CREATE INDEX IF NOT EXISTS idx_post_tag_post ON post_tag(post_event_id);

CREATE TABLE IF NOT EXISTS tag_repair (
    id             TEXT PRIMARY KEY,
    post_event_id  TEXT NOT NULL,
    author_pub     TEXT NOT NULL REFERENCES node(nostr_pub),
    suggested_tags TEXT NOT NULL,
    reason         TEXT NOT NULL DEFAULT '',
    event_id       TEXT,
    created_at     INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_tag_repair_post ON tag_repair(post_event_id);

-- Seed canonical tags
INSERT OR IGNORE INTO tag (name, parent) VALUES
    ('tech', NULL),
    ('tech/programming', 'tech'),
    ('tech/programming/dart', 'tech/programming'),
    ('tech/programming/rust', 'tech/programming'),
    ('tech/programming/go', 'tech/programming'),
    ('tech/ai', 'tech'),
    ('tech/security', 'tech'),
    ('politics', NULL),
    ('politics/policy', 'politics'),
    ('politics/activism', 'politics'),
    ('art', NULL),
    ('art/music', 'art'),
    ('art/visual', 'art'),
    ('science', NULL),
    ('science/physics', 'science'),
    ('science/biology', 'science'),
    ('nostr', NULL),
    ('nostr/nips', 'nostr'),
    ('nostr/clients', 'nostr'),
    ('hyfae', NULL),
    ('general', NULL);

-- P2P block storage metadata (actual bytes on filesystem)
CREATE TABLE IF NOT EXISTS p2p_block (
    cid         TEXT PRIMARY KEY,
    sha256_hash TEXT NOT NULL,
    data_path   TEXT NOT NULL,
    size_bytes  INTEGER NOT NULL DEFAULT 0,
    pinned      INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_p2p_block_sha256 ON p2p_block(sha256_hash);

-- Persistent libp2p peer identity (singleton)
CREATE TABLE IF NOT EXISTS p2p_identity (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    peer_id         TEXT NOT NULL,
    private_key     BLOB NOT NULL,
    ygg_private_key BLOB,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Known peers in the Hyfae swarm (discovered via Nostr)
CREATE TABLE IF NOT EXISTS p2p_peer (
    peer_id      TEXT PRIMARY KEY,
    nostr_pub    TEXT NOT NULL,
    multiaddr    TEXT NOT NULL DEFAULT '',
    http_gateway TEXT NOT NULL DEFAULT '',
    role         TEXT NOT NULL DEFAULT 'desktop',
    last_seen    INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_p2p_peer_nostr ON p2p_peer(nostr_pub);

-- Which peers are seeding which CIDs (from ephemeral Nostr events)
CREATE TABLE IF NOT EXISTS p2p_seeder (
    cid          TEXT NOT NULL,
    peer_id      TEXT NOT NULL,
    http_gateway TEXT NOT NULL DEFAULT '',
    announced_at INTEGER NOT NULL DEFAULT 0,
    expires_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (cid, peer_id)
);

CREATE INDEX IF NOT EXISTS idx_p2p_seeder_cid ON p2p_seeder(cid);

-- Wantlist fulfillment dedup (pkg/rendezvous's Archive Mode): tracks which wants this
-- node has already answered recently, so the same want seen again (e.g. a redundant
-- rebroadcast, or another peer's identical follow-up) doesn't get fulfilled twice.
-- want_key is WantQuery.Key(), stable across rebroadcasts of a logically identical
-- request (unlike the want event's own id, which differs every time).
CREATE TABLE IF NOT EXISTS wantlist_cache (
    want_key     TEXT PRIMARY KEY,
    fulfilled_at INTEGER NOT NULL DEFAULT (unixepoch()),
    fulfilled_by TEXT NOT NULL DEFAULT ''
);

-- Local Bitswap ledger (bytes sent/received per peer)
CREATE TABLE IF NOT EXISTS p2p_ledger (
    peer_id         TEXT PRIMARY KEY,
    bytes_sent      INTEGER NOT NULL DEFAULT 0,
    bytes_received  INTEGER NOT NULL DEFAULT 0,
    blocks_sent     INTEGER NOT NULL DEFAULT 0,
    blocks_received INTEGER NOT NULL DEFAULT 0,
    last_exchange   INTEGER NOT NULL DEFAULT 0
);

-- Peer attestations: "I (attester) received X from pubkey Y (subject)"
CREATE TABLE IF NOT EXISTS p2p_reputation (
    subject_pub     TEXT NOT NULL,
    attester_pub    TEXT NOT NULL,
    bytes_received  INTEGER NOT NULL DEFAULT 0,
    blocks_received INTEGER NOT NULL DEFAULT 0,
    event_id        TEXT NOT NULL DEFAULT '',
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (subject_pub, attester_pub)
);

-- Cooperative upload tracking (mobile → volunteer PC)
CREATE TABLE IF NOT EXISTS p2p_upload (
    id              TEXT PRIMARY KEY,
    sha256_hash     TEXT NOT NULL,
    file_size       INTEGER NOT NULL DEFAULT 0,
    mime_type       TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK(status IN ('pending', 'requesting', 'accepted', 'uploading', 'complete', 'failed')),
    volunteer_pub   TEXT,
    volunteer_peer  TEXT,
    upload_url      TEXT NOT NULL DEFAULT '',
    upload_token    TEXT NOT NULL DEFAULT '',
    nip94_event_id  TEXT NOT NULL DEFAULT '',
    error_message   TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_p2p_upload_status ON p2p_upload(status);
CREATE INDEX IF NOT EXISTS idx_p2p_upload_sha256 ON p2p_upload(sha256_hash);

-- Content routing table: who has which blocks (learned from downloads, gossip, redirects)
CREATE TABLE IF NOT EXISTS p2p_route (
    sha256_hash  TEXT    NOT NULL,
    peer_pub     TEXT    NOT NULL,
    source       TEXT    NOT NULL DEFAULT 'download'
                 CHECK(source IN ('download', 'gossip', 'redirect')),
    confidence   REAL    NOT NULL DEFAULT 1.0,
    learned_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    expires_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (sha256_hash, peer_pub)
);

CREATE INDEX IF NOT EXISTS idx_p2p_route_sha256 ON p2p_route(sha256_hash);
CREATE INDEX IF NOT EXISTS idx_p2p_route_expires ON p2p_route(expires_at);

-- Friend network addresses (from Nostr Kind 10094 replaceable events)
CREATE TABLE IF NOT EXISTS p2p_peer_addr (
    nostr_pub    TEXT    PRIMARY KEY,
    peer_id      TEXT    NOT NULL DEFAULT '',
    multiaddrs   TEXT    NOT NULL DEFAULT '',
    http_gateway TEXT    NOT NULL DEFAULT '',
    ygg_addr     TEXT    NOT NULL DEFAULT '',
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    expires_at   INTEGER NOT NULL DEFAULT 0
);

-- Performance indices
CREATE INDEX IF NOT EXISTS idx_post_created_at ON post(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_relationship_from_to ON relationship(from_pub, to_pub);
CREATE INDEX IF NOT EXISTS idx_repost_original ON post_repost(original_event_id);
CREATE INDEX IF NOT EXISTS idx_like_target ON post_like(target_event_id);
CREATE INDEX IF NOT EXISTS idx_context_post ON context_note(post_id);

-- NIP-54 (kind 30818) wiki article revisions. Append-only: one row per event ever
-- received, keyed by the immutable event_id, so there's no overwrite/clobber risk here
-- (unlike wiki_article_head below). This is the source of the "multiverse" DAG -
-- includes every fork-of-fork an author has ever published, not just their latest.
CREATE TABLE IF NOT EXISTS wiki_article (
    event_id            TEXT    PRIMARY KEY,
    d_tag               TEXT    NOT NULL,
    author_pub          TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    title               TEXT    NOT NULL DEFAULT '',
    content             TEXT    NOT NULL DEFAULT '',
    fork_of_event_id    TEXT    NOT NULL DEFAULT '',
    fork_of_coordinate  TEXT    NOT NULL DEFAULT '',
    defer_of_event_id   TEXT    NOT NULL DEFAULT '',
    defer_of_coordinate TEXT    NOT NULL DEFAULT '',
    source_post_id      TEXT    NOT NULL DEFAULT '',
    created_at          INTEGER NOT NULL DEFAULT 0,
    -- Full signed event JSON, needed to republish for wantlist fulfillment - see
    -- post.raw_event's comment above for why this can't be reconstructed from the
    -- other columns alone.
    raw_event           TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_wiki_article_d_tag ON wiki_article(d_tag);
CREATE INDEX IF NOT EXISTS idx_wiki_article_author ON wiki_article(author_pub);
CREATE INDEX IF NOT EXISTS idx_wiki_article_fork_of ON wiki_article(fork_of_event_id);

-- Latest-per-author pointer for each d_tag ("what does this author currently say this
-- article is"). This is the table WoT synthesis and the reader screen query.
-- created_at-guarded on upsert.
CREATE TABLE IF NOT EXISTS wiki_article_head (
    d_tag      TEXT    NOT NULL,
    author_pub TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    event_id   TEXT    NOT NULL REFERENCES wiki_article(event_id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (d_tag, author_pub)
);

CREATE INDEX IF NOT EXISTS idx_wiki_article_head_d_tag ON wiki_article_head(d_tag);

-- NIP-32 (kind 1985) endorse/debunk labels on a specific wiki article revision.
-- Append-only like wiki_article (kind 1985 isn't itself replaceable), so a labeler can
-- publish more than one row over time about the same target.
CREATE TABLE IF NOT EXISTS wiki_endorsement (
    event_id          TEXT    PRIMARY KEY,
    target_event_id   TEXT    NOT NULL,
    target_coordinate TEXT    NOT NULL DEFAULT '',
    labeler_pub       TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    label_value       TEXT    NOT NULL CHECK(label_value IN ('endorse', 'debunk')),
    reason            TEXT    NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_wiki_endorsement_target ON wiki_endorsement(target_event_id);

-- Latest verdict per (target, labeler) - same created_at-guard pattern as
-- wiki_article_head, so a retracted/changed endorsement doesn't get double-counted and
-- a stale replay can't flip a current debunk back to endorse.
CREATE TABLE IF NOT EXISTS wiki_endorsement_head (
    target_event_id TEXT    NOT NULL,
    labeler_pub     TEXT    NOT NULL,
    label_value     TEXT    NOT NULL CHECK(label_value IN ('endorse', 'debunk')),
    created_at      INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (target_event_id, labeler_pub)
);

-- Local-only note that a post's context menu attached a wiki article as supporting
-- context. Not federated - DB-only, distinct from context_note (which is hard-FK'd to
-- post.event_id and has no wiki-article concept at all).
CREATE TABLE IF NOT EXISTS post_wiki_context (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    post_event_id TEXT    NOT NULL REFERENCES post(event_id) ON DELETE CASCADE,
    d_tag         TEXT    NOT NULL,
    wiki_event_id TEXT    NOT NULL DEFAULT '',
    attached_by   TEXT    NOT NULL,
    wot_rating    INTEGER,
    created_at    INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Attaching the same article to the same post twice must update the existing
-- attachment, not create a second one — get_post_wiki_context returns one item per
-- d_tag, and the frontend keys widgets by d_tag, so a duplicate row crashes the UI.
CREATE UNIQUE INDEX IF NOT EXISTS idx_post_wiki_context_unique ON post_wiki_context(post_event_id, d_tag);

-- NIP-54 (kind 818) merge requests: a proposal that target_author_pub adopt
-- proposed_event_id (one of the proposer's own published revisions) as an update to
-- their article, built on top of base_event_id (the revision the proposer forked from).
-- Append-only, mirrors wiki_article's shape - there's no "head" here, every proposal is
-- its own row and stays visible even after a response.
CREATE TABLE IF NOT EXISTS wiki_merge_request (
    event_id           TEXT    PRIMARY KEY,
    target_d_tag       TEXT    NOT NULL,
    target_author_pub  TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    base_event_id      TEXT    NOT NULL,
    proposed_event_id  TEXT    NOT NULL,
    proposer_pub       TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    message            TEXT    NOT NULL DEFAULT '',
    created_at         INTEGER NOT NULL DEFAULT 0,
    raw_event          TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_wiki_merge_request_target ON wiki_merge_request(target_d_tag, target_author_pub);
CREATE INDEX IF NOT EXISTS idx_wiki_merge_request_proposer ON wiki_merge_request(proposer_pub);

-- Latest accept/reject verdict per (merge request, responder) - a NIP-25 kind-7
-- reaction on the merge request event. created_at-guarded, same pattern as
-- wiki_endorsement_head, so a stale replay can't flip a current accept back to reject.
CREATE TABLE IF NOT EXISTS wiki_merge_request_response (
    mr_event_id   TEXT    NOT NULL REFERENCES wiki_merge_request(event_id) ON DELETE CASCADE,
    responder_pub TEXT    NOT NULL,
    verdict       TEXT    NOT NULL CHECK(verdict IN ('accept', 'reject')),
    event_id      TEXT    NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (mr_event_id, responder_pub)
);

-- Local-only "keep this in my library" bookmark - distinct from authoring (that's just
-- "d_tags where wiki_article_head.author_pub = me") and distinct from
-- post_wiki_context (which is post-scoped, not a standalone library concept). Not
-- federated - this is purely local reading-list state, like a browser bookmark.
CREATE TABLE IF NOT EXISTS wiki_saved_article (
    d_tag    TEXT    PRIMARY KEY,
    saved_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- NIP-22 (kind 1111) generic comments (pkg/comment) - a single reusable "discuss any
-- event" primitive, first used for merge-request discussion (root_kind=818) but not
-- specific to it. Append-only; there's no "head" concept for a comment thread, every
-- comment is its own permanent row.
CREATE TABLE IF NOT EXISTS comment (
    event_id          TEXT    PRIMARY KEY,
    root_event_id     TEXT    NOT NULL,
    root_kind         INTEGER NOT NULL,
    root_author_pub   TEXT    NOT NULL,
    parent_event_id   TEXT    NOT NULL DEFAULT '',
    parent_author_pub TEXT    NOT NULL DEFAULT '',
    author_pub        TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    content           TEXT    NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL DEFAULT 0,
    raw_event         TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_comment_root ON comment(root_event_id);
