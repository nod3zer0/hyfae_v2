package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlFriendshipRepo struct {
	q *db.Queries
}

func (r *sqlFriendshipRepo) Upsert(ctx context.Context, f repository.Friendship) error {
	switch f.Direction {
	case repository.FriendshipOutgoing, repository.FriendshipIncoming:
	default:
		return fmt.Errorf("repository: invalid friendship direction %q", f.Direction)
	}
	switch f.Status {
	case repository.FriendshipPending, repository.FriendshipAccepted, repository.FriendshipRejected:
	default:
		return fmt.Errorf("repository: invalid friendship status %q", f.Status)
	}
	return r.q.UpsertFriendship(ctx, db.UpsertFriendshipParams{
		PeerPubkey: f.PeerPubkey,
		Direction:  string(f.Direction),
		Status:     string(f.Status),
		UpdatedAt:  f.UpdatedAt,
	})
}

func (r *sqlFriendshipRepo) Delete(ctx context.Context, peerPubkey string) error {
	return r.q.DeleteFriendship(ctx, peerPubkey)
}

func (r *sqlFriendshipRepo) Get(ctx context.Context, peerPubkey string) (repository.Friendship, error) {
	row, err := r.q.GetFriendship(ctx, peerPubkey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.Friendship{}, repository.ErrNotFound
		}
		return repository.Friendship{}, err
	}
	return friendshipFromRow(row), nil
}

func (r *sqlFriendshipRepo) List(ctx context.Context) ([]repository.Friendship, error) {
	rows, err := r.q.ListFriendships(ctx)
	if err != nil {
		return nil, err
	}
	return friendshipsFromRows(rows), nil
}

func (r *sqlFriendshipRepo) ListByStatus(ctx context.Context, status repository.FriendshipStatus) ([]repository.Friendship, error) {
	rows, err := r.q.ListFriendshipsByStatus(ctx, string(status))
	if err != nil {
		return nil, err
	}
	return friendshipsFromRows(rows), nil
}

func friendshipFromRow(row db.Friendship) repository.Friendship {
	return repository.Friendship{
		PeerPubkey: row.PeerPubkey,
		Direction:  repository.FriendshipDirection(row.Direction),
		Status:     repository.FriendshipStatus(row.Status),
		UpdatedAt:  row.UpdatedAt,
	}
}

func friendshipsFromRows(rows []db.Friendship) []repository.Friendship {
	out := make([]repository.Friendship, len(rows))
	for i, row := range rows {
		out[i] = friendshipFromRow(row)
	}
	return out
}
