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

// The replace-all machinery and its version anchor went with the
// kind:10000 wire mirror (moderation-ux ticket 08): the local table
// is the whole truth, the ops write it row-by-row, and there is no
// edition to replay or restore.

var _ repository.MuteRepository = (*sqlMuteRepo)(nil)
