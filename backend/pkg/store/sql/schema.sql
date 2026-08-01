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
    intent_y   REAL
);

CREATE INDEX IF NOT EXISTS idx_post_author ON post(author_pub);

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
    source      TEXT NOT NULL DEFAULT 'slider',
    note        TEXT,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    UNIQUE(subject_pub, tag)
);

CREATE INDEX IF NOT EXISTS idx_trust_eval_subject ON trust_evaluation(subject_pub);
CREATE INDEX IF NOT EXISTS idx_trust_eval_tag ON trust_evaluation(tag);

-- Track which post is a reply to which parent (for Twitter-style threads)
-- Note: parent_event_id has no foreign key constraint to allow tracking replies
-- even when the parent post isn't in our local database
CREATE TABLE IF NOT EXISTS post_reply (
    id              TEXT PRIMARY KEY,
    reply_event_id  TEXT NOT NULL UNIQUE REFERENCES post(event_id),
    parent_event_id TEXT NOT NULL,  -- No REFERENCES constraint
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

-- Performance indices
CREATE INDEX IF NOT EXISTS idx_post_created_at ON post(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_relationship_from_to ON relationship(from_pub, to_pub);
CREATE INDEX IF NOT EXISTS idx_repost_original ON post_repost(original_event_id);
CREATE INDEX IF NOT EXISTS idx_like_target ON post_like(target_event_id);
CREATE INDEX IF NOT EXISTS idx_context_post ON context_note(post_id);
