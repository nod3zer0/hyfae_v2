-- One author's profile row. name/avatar_url are the NIP-01 kind-0
-- metadata this node has seen for them (kind-0-profiles ticket 03);
-- updated_at is the winning event's created_at, the guard a stale
-- replayed edition cannot roll back.
-- name: GetNode :one
SELECT pubkey, description, name, avatar_url, updated_at FROM nodes WHERE pubkey = ?;

-- name: ListNodes :many
SELECT pubkey, description, name, avatar_url, updated_at FROM nodes ORDER BY pubkey;

-- Timestamp-guarded upsert, the wiki_endorsements/follow shape: a
-- kind-0 replay older than what the table holds is dropped, so the
-- newest profile anyone signed always wins. The WHERE can only
-- fail on conflict (the insert path needs no guard - nothing
-- pre-exists to be stale against).
-- name: SaveNode :exec
INSERT INTO nodes (pubkey, description, name, avatar_url, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(pubkey) DO UPDATE SET
    description = excluded.description,
    name = excluded.name,
    avatar_url = excluded.avatar_url,
    updated_at = excluded.updated_at
WHERE excluded.updated_at > nodes.updated_at;

-- name: DeleteNode :exec
DELETE FROM nodes WHERE pubkey = ?;

-- Name substring + key prefix search over ingested kind-0 metadata
-- (user-search ticket 01, main-functions-readiness): case-insensitive
-- LIKE on name (the query is lowercased to match lower(name), so a
-- capitalized query still finds a capitalized stored name), or a
-- pubkey prefix match when the query looks like a key. Ordered
-- name-first (a named match beats a raw-key match), then by name
-- for a stable order. The nodes table is bounded by the ingested
-- ring (follows + discovery), so a full scan per keystroke is the
-- design, not a hazard.
-- name: SearchNodes :many
WITH matched AS (
  SELECT pubkey, description, name, avatar_url, updated_at,
         (name != '' AND lower(name) LIKE '%' || lower(?) || '%') AS name_match
  FROM nodes
  WHERE (name != '' AND lower(name) LIKE '%' || lower(?) || '%')
     OR (pubkey LIKE ? || '%')
)
SELECT pubkey, description, name, avatar_url, updated_at FROM matched
ORDER BY name_match DESC, name, pubkey
LIMIT ?;

-- The peer-answer half of a name-search want (user-search ticket
-- 01): the ids of the kind-0 events this node holds for the authors
-- a local name search matches. The answering peer runs the same
-- nodes-table matcher as SearchNodes, then resolves each matched
-- author to the newest kind-0 note row it persisted (the profile
-- module's ingest writes the event itself alongside the metadata
-- row), so those ids can ride a Have answer and the originator
-- fetches the events verbatim through the normal path. Left-joined
-- on notes: an author whose metadata row predates the event
-- persistence (a node upgraded mid-life) simply has no servable
-- event yet and is skipped, not an error. Kind 0 is pinned here
-- because the wantlist's name-search variant always targets kind-0s
-- (profile metadata is the only note family the want matches by
-- author-side data, not note-side fields).
-- name: SearchNodeEventIDs :many
SELECT notes.id
FROM nodes
JOIN notes ON notes.author_pubkey = nodes.pubkey
          AND notes.kind = 0
          AND notes.discovered = 0
JOIN (
    SELECT author_pubkey, MAX(timestamp) AS newest
    FROM notes WHERE kind = 0 AND discovered = 0
    GROUP BY author_pubkey
) newest_kind0 ON newest_kind0.author_pubkey = notes.author_pubkey
              AND newest_kind0.newest = notes.timestamp
WHERE (nodes.name != '' AND lower(nodes.name) LIKE '%' || lower(?) || '%')
   OR (nodes.pubkey LIKE lower(?) || '%')
LIMIT ?;
