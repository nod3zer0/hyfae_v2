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
    nostr_pub TEXT    PRIMARY KEY,
    nickname  TEXT    NOT NULL DEFAULT '',
    last_seen INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS relationship (
    from_pub   TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    to_pub     TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK(kind IN ('friend', 'extended', 'relay')),
    created_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (from_pub, to_pub)
);

CREATE TABLE IF NOT EXISTS relay (
    url       TEXT    PRIMARY KEY,
    is_custom INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS post (
    event_id   TEXT    PRIMARY KEY,
    author_pub TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    content    TEXT    NOT NULL DEFAULT '',
    signature  TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_post_author ON post(author_pub);

CREATE TABLE IF NOT EXISTS direct_message (
    id                TEXT    PRIMARY KEY,
    sender_pub        TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    receiver_pub      TEXT    NOT NULL REFERENCES node(nostr_pub) ON DELETE CASCADE,
    encrypted_content TEXT    NOT NULL,
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);
