-- name: RecordContribution :exec
-- One row per observed serving. Appended, never updated: the decay
-- lives in the read (a weighted sum with exponential aging), not in
-- a rewrite.
INSERT INTO contribution_ledger (peer, note_ids, weight, served_at, kind, requester)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListContributions :many
-- Every row for every peer, oldest first -- the raw material the
-- module-side decay folds. Bounded by pruning (PruneContributions),
-- not by the query.
SELECT peer, note_ids, weight, served_at, kind, requester FROM contribution_ledger
ORDER BY served_at ASC;

-- name: PruneContributions :exec
-- The ledger's retention bound: entries older than the horizon
-- contribute nothing after exponential decay (they read as ~0), so
-- dropping them is a size bound, not a scoring change.
DELETE FROM contribution_ledger WHERE served_at < ?;
