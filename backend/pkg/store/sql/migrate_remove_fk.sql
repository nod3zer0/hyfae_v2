-- Migration to remove FK constraints from engagement tables
-- This allows tracking reactions/reposts to posts that haven't arrived yet
-- Run with: sqlite3 frontend/local.db < backend/pkg/store/sql/migrate_remove_fk.sql

BEGIN TRANSACTION;

-- Backup data
CREATE TEMP TABLE post_repost_backup AS SELECT * FROM post_repost;
CREATE TEMP TABLE post_like_backup AS SELECT * FROM post_like;

-- Drop old tables
DROP TABLE post_repost;
DROP TABLE post_like;

-- Recreate without FK constraints on event IDs
CREATE TABLE post_repost (
    id                TEXT PRIMARY KEY,
    repost_event_id   TEXT NOT NULL UNIQUE,
    original_event_id TEXT NOT NULL,  -- No FK - target might not be in DB yet
    reposter_pub      TEXT NOT NULL REFERENCES node(nostr_pub),
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE post_like (
    id                TEXT PRIMARY KEY,
    reaction_event_id TEXT NOT NULL UNIQUE,  -- No FK - reactions not stored as posts
    target_event_id   TEXT NOT NULL,  -- No FK - target might not be in DB yet
    liker_pub         TEXT NOT NULL REFERENCES node(nostr_pub),
    content           TEXT NOT NULL,  -- "+" | "-" | emoji
    created_at        INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Restore data (only rows where FKs would still be valid)
INSERT OR IGNORE INTO post_repost SELECT * FROM post_repost_backup;
INSERT OR IGNORE INTO post_like SELECT * FROM post_like_backup;

-- Cleanup
DROP TABLE post_repost_backup;
DROP TABLE post_like_backup;

COMMIT;

-- Verify
SELECT COUNT(*) as reposts FROM post_repost;
SELECT COUNT(*) as reactions FROM post_like;
