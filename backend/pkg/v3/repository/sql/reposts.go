package sql

import (
	"context"
	"database/sql"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlRepostRepo struct {
	raw aliasQueryDB
	q   *db.Queries
	// pools is the optional materialized feed-pool projection; a repost
	// save flips its dirty flag so the next read stamps the target's row
	// with the new count (the W2 spread signal's write side).
	pools *sqlFeedPoolRepo
}

func (r *sqlRepostRepo) Save(ctx context.Context, rp repository.Repost) error {
	err := r.q.SaveRepost(ctx, db.SaveRepostParams{
		PostID:         rp.PostID,
		ReposterPubkey: rp.ReposterPubkey,
		RepostEventID:  rp.RepostEventID,
		CreatedAt:      rp.CreatedAt,
	})
	if err == nil && r.pools != nil {
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

func (r *sqlRepostRepo) Get(ctx context.Context, postID, reposter string) (repository.Repost, error) {
	row, err := r.q.GetRepost(ctx, db.GetRepostParams{PostID: postID, ReposterPubkey: reposter})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.Repost{}, repository.ErrNotFound
		}
		return repository.Repost{}, err
	}
	return repository.Repost{
		PostID:         row.PostID,
		ReposterPubkey: row.ReposterPubkey,
		RepostEventID:  row.RepostEventID,
		CreatedAt:      row.CreatedAt,
	}, nil
}

// ListByReposter returns one reposter's boost rows, newest first,
// bounded by limit — the boosts surface's base page. Post ids no longer
// held by the notes store are the caller's dead references to skip, not
// errors here: the row is the act's record.
func (r *sqlRepostRepo) ListByReposter(ctx context.Context, reposter string, limit int) ([]repository.Repost, error) {
	rows, err := r.q.ListRepostsByReposter(ctx, db.ListRepostsByReposterParams{
		ReposterPubkey: reposter,
		Limit:          int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.Repost, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.Repost{
			PostID:         row.PostID,
			ReposterPubkey: row.ReposterPubkey,
			RepostEventID:  row.RepostEventID,
			CreatedAt:      row.CreatedAt,
		})
	}
	return out, nil
}

// ListByReposterBefore is the older-page half: rows strictly past the
// (createdAt, postId) cursor tuple.
func (r *sqlRepostRepo) ListByReposterBefore(ctx context.Context, reposter string, limit int, beforeCreated int64, beforePostID string) ([]repository.Repost, error) {
	rows, err := r.q.ListRepostsByReposterBefore(ctx, db.ListRepostsByReposterBeforeParams{
		ReposterPubkey: reposter,
		Limit:          int64(limit),
		CreatedAt:      beforeCreated,
		CreatedAt_2:    beforeCreated,
		PostID:         beforePostID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.Repost, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.Repost{
			PostID:         row.PostID,
			ReposterPubkey: row.ReposterPubkey,
			RepostEventID:  row.RepostEventID,
			CreatedAt:      row.CreatedAt,
		})
	}
	return out, nil
}

// CountForPosts loops CountRepostsForPost per id rather than taking a
// slice-shaped query: sqlc's sqlite engine has no IN-list codegen, and at
// the scale of a single local user's feed a per-id COUNT against the
// (post_id, reposter_pubkey) primary key is cheaper than building and
// preparing a dynamic IN query per call.
func (r *sqlRepostRepo) CountForPosts(ctx context.Context, postIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(postIDs))
	for _, id := range postIDs {
		n, err := r.q.CountRepostsForPost(ctx, id)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			out[id] = int(n)
		}
	}
	return out, nil
}

// RepostedBy loops the same primary-key point lookup CountForPosts uses —
// presence instead of a COUNT — so a whole feed's "did I repost this"
// stays batched in one Go-side pass, matching the house batching idiom.
func (r *sqlRepostRepo) RepostedBy(ctx context.Context, postIDs []string, reposter string) (map[string]bool, error) {
	out := make(map[string]bool, len(postIDs))
	for _, id := range postIDs {
		_, err := r.q.GetRepost(ctx, db.GetRepostParams{PostID: id, ReposterPubkey: reposter})
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, err
		}
		out[id] = true
	}
	return out, nil
}

// HotReposted is the reposts axis of ADR 0032's hot list: posts with at
// least minCount reposts since the window opened, hottest first.
func (r *sqlRepostRepo) HotReposted(ctx context.Context, since int64, minCount, limit int) ([]repository.EngagementCount, error) {
	rows, err := r.q.HotRepostedPosts(ctx, db.HotRepostedPostsParams{
		CreatedAt: since,
		Column2:   int64(minCount),
		Limit:     int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.EngagementCount, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.EngagementCount{PostID: row.PostID, Count: int(row.N)})
	}
	return out, nil
}
