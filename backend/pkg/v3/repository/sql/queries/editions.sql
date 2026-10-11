-- Edition edges (i18n ticket 04): an edition note names the note it
-- translates. Modeled on mentions.sql.
-- NOTE: keep every comment in this file ASCII only - sqlc's SQLite lexer
-- mis-parses non-ASCII and silently truncates the generated query.

-- name: SavePostEdition :exec
-- Insert-or-ignore: re-ingesting the same edition edge (relay replay,
-- a re-fetched network copy) collapses to one row, matching Save's
-- idempotence discipline.
INSERT INTO post_editions (edition_id, original_id) VALUES (?, ?)
ON CONFLICT(edition_id, original_id) DO NOTHING;

-- name: ListEditionsOf :many
-- The one-hop lookup under the transitive group read: every edition
-- of original_id, with each edition's own note row. INNER JOIN on
-- purpose - the group read (EditionGroup) is defined over held notes,
-- so a row whose edition we never ingested is invisible to it (same
-- rule as the mentions list, minus the LEFT JOIN because there is no
-- caller that wants the bare reference).
SELECT e.edition_id,
       n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event
FROM post_editions e
JOIN notes n ON n.id = e.edition_id
WHERE e.original_id = ?
ORDER BY n.timestamp ASC;

-- name: EditionPointsAt :one
-- The reverse hop: which original (if any) does edition_id translate.
-- One row per pair is enforced by the PK; an edition naming two
-- originals would be two rows, but the group read follows both, so
-- the shape stays a connected-component walk rather than a tree.
SELECT original_id FROM post_editions WHERE edition_id = ? LIMIT 1;

-- name: DeletePostEditionsFor :exec
-- Edges whose original is being deleted are cleared by the cascade;
-- this clears the reverse direction's rows when the EDITION is
-- deleted (edition_id has no FK, so SQL cannot do it for us).
DELETE FROM post_editions WHERE edition_id = ?;

-- ListNotesReferencing (i18n ticket 05): every held note with an edge -
-- edition OR mention - pointing at any of the given ids. Single hop on
-- purpose: this is the literal value match a relay's #e index performs,
-- NOT EditionGroup's transitive walk. INNER JOIN on notes so a row whose
-- source note was never ingested is invisible (the group read's own
-- rule). Newest first, the corpus convention.
-- Executed raw in notes.go, not through sqlc: the analyzer does not
-- resolve a bind parameter inside json_each() (the same shape
-- DeleteByKindOutsideAuthors works around), and the id list's arity
-- rules out a plain IN placeholder list anyway. The text lives here for
-- documentation:
--   SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
--          n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
--   FROM (
--       SELECT edition_id AS src FROM post_editions
--            WHERE original_id IN (SELECT value FROM json_each(?))
--       UNION
--       SELECT mentioning_id AS src FROM post_mentions
--            WHERE mentioned_id IN (SELECT value FROM json_each(?))
--   ) edges
--   JOIN notes n ON n.id = edges.src
--   ORDER BY n.timestamp DESC;
