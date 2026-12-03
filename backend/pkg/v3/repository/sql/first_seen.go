package sql

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// sqlFirstSeenRepo is the durable first-seen record
// (moderation-standing ticket 01, ADR 0055 section 1): one row per
// observed pubkey, written only from ingest paths with monotonic merge
// semantics. Opinion paths never write here and note deletions never
// touch it.
type sqlFirstSeenRepo struct {
	q *db.Queries
}

var _ repository.FirstSeenRepository = (*sqlFirstSeenRepo)(nil)

// RecordObservation records one observation of pubkey at kind. The SQL
// upsert arbitrates monotonically (earliest first_seen wins, last_seen
// advances, the kind set unions), so duplicate or out-of-order
// observations are safe and never regress the row.
func (r *sqlFirstSeenRepo) RecordObservation(ctx context.Context, pubkey string, kind int64, at time.Time) error {
	return r.q.RecordFirstSeen(ctx, db.RecordFirstSeenParams{
		Pubkey:    pubkey,
		FirstSeen: at.UTC().Unix(),
		LastSeen:  at.UTC().Unix(),
		Kinds:     strconv.FormatInt(kind, 10),
	})
}

// StructuralFacts returns the structural facts the engine's structure
// axis derives from: earliest observation, latest observation, and how
// many distinct kinds were observed. ErrNotFound when the pubkey was
// never observed.
func (r *sqlFirstSeenRepo) StructuralFacts(ctx context.Context, pubkey string) (time.Time, time.Time, int, error) {
	row, err := r.q.GetFirstSeen(ctx, pubkey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, time.Time{}, 0, repository.ErrNotFound
		}
		return time.Time{}, time.Time{}, 0, err
	}
	return time.Unix(row.FirstSeen, 0).UTC(), time.Unix(row.LastSeen, 0).UTC(), kindCount(row.Kinds), nil
}

// kindCount counts the distinct kinds in a stored comma-joined set.
// The set is written unique by the upsert, so counting the segments is
// exact; defensive dedup costs one map over a tiny row.
func kindCount(kinds string) int {
	seen := make(map[string]struct{})
	for _, k := range strings.Split(kinds, ",") {
		if k != "" {
			seen[k] = struct{}{}
		}
	}
	return len(seen)
}

// observedKinds re-parses the stored kind set into a Go set, the shape
// tests and future readers want.
func observedKinds(kinds string) []int64 {
	parts := strings.Split(kinds, ",")
	sort.Slice(parts, func(i, j int) bool { return parts[i] < parts[j] })
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}
