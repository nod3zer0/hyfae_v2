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
    kind          INTEGER NOT NULL DEFAULT 0,
    -- Thread linkage (NIP-22 comments, ticket 11): root_id is the thing
    -- ultimately being discussed (a post, a wiki article, another
    -- comment); parent_id is the immediate reply target, equal to
    -- root_id for a top-level comment. NULL for a note that isn't a
    -- reply to anything.
    root_id       TEXT,
    parent_id     TEXT,
    parent_author TEXT
);

CREATE INDEX IF NOT EXISTS idx_notes_root ON notes(root_id);

-- Flat tags (ADR 0010): a note carries any number of tags, each an
-- independent membership — no parent/child relationship between tags, and
-- no separate tag table to own an identity beyond the string itself.
CREATE TABLE IF NOT EXISTS note_tags (
    note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (note_id, tag)
);

CREATE INDEX IF NOT EXISTS idx_note_tags_tag ON note_tags(tag);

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

-- One rater's two-axis judgement of one post (ADR 0008). A rater has at
-- most one rating per post; quality is what person-trust aggregates from,
-- agreement never is (ADR 0009).
CREATE TABLE IF NOT EXISTS ratings (
    post_id       TEXT    NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    rater_pubkey  TEXT    NOT NULL,
    author_pubkey TEXT    NOT NULL,
    agreement     REAL    NOT NULL,
    quality       REAL    NOT NULL,
    created_at    INTEGER NOT NULL,
    PRIMARY KEY (post_id, rater_pubkey)
);

-- Matches AverageQualityForAuthorTag's actual filter (rater_pubkey +
-- author_pubkey); the primary key (post_id, rater_pubkey) can't serve a
-- rater_pubkey-only or rater+author predicate.
CREATE INDEX IF NOT EXISTS idx_ratings_rater_author ON ratings(rater_pubkey, author_pubkey);

-- Tag-repair: a claim that tag is irrelevant to post_id (ADR 0008).
CREATE TABLE IF NOT EXISTS tag_disputes (
    post_id         TEXT    NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    tag             TEXT    NOT NULL,
    disputer_pubkey TEXT    NOT NULL,
    status          TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'valid', 'invalid')),
    created_at      INTEGER NOT NULL,
    PRIMARY KEY (post_id, tag, disputer_pubkey)
);
