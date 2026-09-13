PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;

CREATE TABLE IF NOT EXISTS nodes (
    pubkey      TEXT PRIMARY KEY,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS notes (
    id            TEXT    PRIMARY KEY,
    content       TEXT    NOT NULL,
    timestamp     INTEGER NOT NULL,
    author_pubkey TEXT    NOT NULL,
    kind          INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS wot_self (
    tag       TEXT NOT NULL,
    target_id TEXT NOT NULL,
    score     REAL NOT NULL,
    PRIMARY KEY (tag, target_id)
);

CREATE TABLE IF NOT EXISTS wot_peers (
    tag       TEXT NOT NULL,
    sender_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    score     REAL NOT NULL,
    PRIMARY KEY (tag, sender_id, target_id)
);

CREATE TABLE IF NOT EXISTS friendships (
    peer_pubkey TEXT PRIMARY KEY,
    direction   TEXT NOT NULL CHECK (direction IN ('outgoing', 'incoming')),
    status      TEXT NOT NULL CHECK (status IN ('pending', 'accepted', 'rejected')),
    updated_at  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_friendships_status ON friendships(status);
