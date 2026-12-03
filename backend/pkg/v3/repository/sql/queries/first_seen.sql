-- First-seen record (moderation-standing ticket 01, ADR 0055 section 1).
-- (Plain ASCII only in these comments: this sqlc build slices query
-- source by bytes over runes, so a multibyte comment character eats
-- exactly that many trailing bytes off the generated constant.)

-- name: RecordFirstSeen :exec
-- Upsert one observation with monotonic arbitration, in SQL: first_seen
-- keeps the earliest of the two, last_seen the latest, and the kind set
-- unions via the iif-membership pattern (SavePeerCell's arbitration
-- shape is the precedent). kind arrives as the single newly observed
-- kind; the stored set is comma-joined and unique. Duplicate
-- observations and clock skew are safe: an older arrival can never
-- regress first_seen or rewrite the row.
INSERT INTO first_seen_nodes (pubkey, first_seen, last_seen, kinds)
VALUES (?, ?, ?, ?)
ON CONFLICT(pubkey) DO UPDATE SET
    first_seen = iif(excluded.first_seen < first_seen_nodes.first_seen, excluded.first_seen, first_seen_nodes.first_seen),
    last_seen  = iif(excluded.last_seen > first_seen_nodes.last_seen, excluded.last_seen, first_seen_nodes.last_seen),
    kinds = iif(instr(',' || first_seen_nodes.kinds || ',', ',' || excluded.kinds || ',') > 0, first_seen_nodes.kinds, first_seen_nodes.kinds || ',' || excluded.kinds);

-- name: GetFirstSeen :one
-- The structural facts one pubkey's structure axis derives from.
SELECT pubkey, first_seen, last_seen, kinds FROM first_seen_nodes WHERE pubkey = ?;
