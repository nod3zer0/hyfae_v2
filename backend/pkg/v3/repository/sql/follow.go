package sql

import (
	"context"
	"database/sql"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlFollowRepo struct {
	pool  *sql.DB
	q     *db.Queries
	pools *sqlFeedPoolRepo
}

// ReplaceAll installs a whole kind-3 edition in one transaction: a stale
// edition is rejected up front (older than the stored one — it can
// neither resurrect dropped edges nor smuggle new ones in via the
// per-edge insert), then the delete drops every edge the edition no
// longer carries and each surviving edge upserts. Without the
// transaction a crash mid-replacement would leave the graph holding a
// splice of two editions, which no kind-3 ever expressed.
func (r *sqlFollowRepo) ReplaceAll(ctx context.Context, follower string, followed []string, updatedAt int64) error {
	stored, err := r.Version(ctx, follower)
	if err != nil {
		return err
	}
	if updatedAt < stored {
		return nil // a stale replay; the newer edition already won
	}
	err = withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		if err := q.ReplaceFollowList(ctx, db.ReplaceFollowListParams{
			Follower:  follower,
			UpdatedAt: updatedAt,
		}); err != nil {
			return err
		}
		for _, target := range followed {
			if err := q.AddFollowEdge(ctx, db.AddFollowEdgeParams{
				Follower:  follower,
				Followed:  target,
				UpdatedAt: updatedAt,
			}); err != nil {
				return err
			}
		}
		// The version anchor is bumped last, after the edges it vouches
		// for are in: an emptied list still leaves its high-water mark
		// behind (MAX over the edges alone would collapse to 0), so a
		// stale replay of a pre-emptying edition cannot resurrect what
		// the emptying removed.
		return q.BumpFollowListVersion(ctx, db.BumpFollowListVersionParams{
			Follower:  follower,
			UpdatedAt: updatedAt,
		})
	})
	if err == nil && r.pools != nil {
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

// List returns follower's followed set, sorted. An empty result is a
// valid, ordinary answer (day-zero, or a list deliberately emptied).
func (r *sqlFollowRepo) List(ctx context.Context, follower string) ([]string, error) {
	return r.q.ListFollowing(ctx, follower)
}

// Version is the list's latest-edition timestamp: the follow_lists
// anchor row when the list has ever been written, falling back to the
// edges' MAX for rows written before the anchor existed. sqlc types the
// COALESCE as interface{} on SQLite, same as any SUM().
func (r *sqlFollowRepo) Version(ctx context.Context, follower string) (int64, error) {
	v, err := r.q.GetFollowListVersion(ctx, db.GetFollowListVersionParams{
		Follower:   follower,
		Follower_2: follower,
	})
	if err != nil {
		return 0, err
	}
	return toInt64(v), nil
}

// KnownFollowers is the boot seed set: one row per follower with any
// stored edge, sorted for determinism.
func (r *sqlFollowRepo) KnownFollowers(ctx context.Context) ([]string, error) {
	return r.q.ListKnownFollowers(ctx)
}

// ListFollowers is the reverse lookup: who follows the given pubkey,
// sorted for determinism. The trust-share audience per ADR 0028 -
// followers opted into this node's judgment the same way they opted
// into its posts.
func (r *sqlFollowRepo) ListFollowers(ctx context.Context, followed string) ([]string, error) {
	return r.q.ListFollowers(ctx, followed)
}
