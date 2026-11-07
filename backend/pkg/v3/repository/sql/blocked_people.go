package sql

import (
	"context"
	"database/sql"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlMuteRepo is the blocked-people (personal mute) repository,
// block-and-report ticket 01. The set is local-authoritative: the
// kind:10000 wire edition is a backup/portability mirror the
// moderation module publishes after every local write, never the
// source of truth for this device's own verdicts. Mirrors
// blocked_tags' repo deliberately — the two gates run side by side
// in the notes Save path.
type sqlMuteRepo struct {
	q    *db.Queries
	pool *sql.DB // kept for withTx; nil inside one
}

// Mute records the verdict. Idempotent (ON CONFLICT DO NOTHING).
func (r *sqlMuteRepo) Mute(ctx context.Context, pubkey string) error {
	if pubkey == "" {
		return fmt.Errorf("mute: empty pubkey")
	}
	return r.q.BlockPerson(ctx, pubkey)
}

// Unmute removes the verdict.
func (r *sqlMuteRepo) Unmute(ctx context.Context, pubkey string) error {
	if pubkey == "" {
		return fmt.Errorf("unmute: empty pubkey")
	}
	return r.q.UnblockPerson(ctx, pubkey)
}

// ListMuted returns every muted pubkey, most recently muted first.
func (r *sqlMuteRepo) ListMuted(ctx context.Context) ([]string, error) {
	return r.q.ListBlockedPeople(ctx)
}

// ListMutedDetails returns the same ordered set with the local verdict's
// timestamp for the hidden-content log.
func (r *sqlMuteRepo) ListMutedDetails(ctx context.Context) ([]repository.MutedAuthor, error) {
	rows, err := r.q.ListBlockedPeopleDetailed(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.MutedAuthor, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.MutedAuthor{Pubkey: row.Pubkey, MutedAt: row.BlockedAt})
	}
	return out, nil
}

// IsMuted reports whether pubkey is muted.
func (r *sqlMuteRepo) IsMuted(ctx context.Context, pubkey string) (bool, error) {
	if pubkey == "" {
		return false, nil
	}
	n, err := r.q.IsPersonBlocked(ctx, pubkey)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// mutedAuthor is the notes-gate read half for personal mutes: true
// when author is muted. The local user's own key is never muted
// (unreachable in practice: the mute op refuses self-mute, and a
// relay-supplied kind:10000 edition naming self is un-applied by the
// ingest's own self-strip), but the check is kept anyway: a mute
// verdict arriving by any other path must never silence this
// device's own posts. An error reads as not-muted (fail-open), the
// same direction the tags gate's count-based lookups fail.
func (r *sqlNoteRepo) mutedAuthor(ctx context.Context, author string) bool {
	if author == "" || r.localPubkey == "" || author == r.localPubkey {
		return false
	}
	n, err := r.q.IsPersonBlocked(ctx, author)
	return err == nil && n > 0
}

// ReplaceAll swaps the entire mute set (both write paths — the op's
// read-merge-commit and the own kind:10000 ingest: the wire edition
// IS the complete set, so applying it is a replace, not a merge),
// guarded by version the follow_lists way: an edition older than the
// stored one is a stale replay and is dropped whole (the local
// commit that superseded it already stands). One transaction, the
// version anchor bumped last — an emptied set still leaves its
// high-water mark, so a stale replay of the pre-emptying edition
// cannot resurrect what the emptying removed.
func (r *sqlMuteRepo) ReplaceAll(ctx context.Context, owner string, pubkeys []string, version int64) error {
	for _, pk := range pubkeys {
		if pk == "" {
			return fmt.Errorf("mute replace-all: empty pubkey in set")
		}
	}
	stored, err := r.Version(ctx, owner)
	if err != nil {
		return err
	}
	if version < stored {
		return nil // a stale replay; the newer edition already won
	}
	if r.pool == nil { // already inside a transaction
		return r.replaceAll(ctx, r.q, pubkeys, owner, version)
	}
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		return r.replaceAll(ctx, q, pubkeys, owner, version)
	})
}

// replaceAll is ReplaceAll's body on a single query handle.
func (r *sqlMuteRepo) replaceAll(ctx context.Context, q *db.Queries, pubkeys []string, owner string, version int64) error {
	if err := q.ClearBlockedPeople(ctx); err != nil {
		return err
	}
	for _, pk := range pubkeys {
		if err := q.BlockPerson(ctx, pk); err != nil {
			return err
		}
	}
	return q.BumpMuteListVersion(ctx, db.BumpMuteListVersionParams{
		Owner:     owner,
		UpdatedAt: version,
	})
}

// Version is the mute list's latest-applied edition timestamp
// (mute_list_versions, the follow_lists anchor shape).
func (r *sqlMuteRepo) Version(ctx context.Context, owner string) (int64, error) {
	v, err := r.q.GetMuteListVersion(ctx, owner)
	if err != nil {
		return 0, err
	}
	return toInt64(v), nil
}

var _ repository.MuteRepository = (*sqlMuteRepo)(nil)
