package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type sqlNodeRepo struct {
	q *db.Queries
}

// Save is the timestamp-guarded upsert the kind-0 ingest path rides
// (kind-0-profiles ticket 03): a Node whose UpdatedAt is older than
// the stored one is silently dropped by the SQL guard, so a replayed
// or late-arriving profile event can never roll a newer one back.
// The caller cannot observe which side won -- a stale write reports
// success either way, exactly what the ingest path wants.
func (r *sqlNodeRepo) Save(ctx context.Context, node social.Node) error {
	return r.q.SaveNode(ctx, db.SaveNodeParams{
		Pubkey:       node.Pubkey,
		Description:  node.Description,
		Name:         node.Name,
		AvatarUrl:    node.AvatarURL,
		AvatarCid:    node.AvatarCID,
		AvatarSha256: node.AvatarSHA256,
		Website:      node.Website,
		UpdatedAt:    node.UpdatedAt,
	})
}

func (r *sqlNodeRepo) Get(ctx context.Context, pubkey string) (social.Node, error) {
	row, err := r.q.GetNode(ctx, pubkey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return social.Node{}, repository.ErrNotFound
		}
		return social.Node{}, err
	}
	return social.Node{
		Pubkey:       row.Pubkey,
		Description:  row.Description,
		Name:         row.Name,
		AvatarURL:    row.AvatarUrl,
		AvatarCID:    row.AvatarCid,
		AvatarSHA256: row.AvatarSha256,
		Website:      row.Website,
		UpdatedAt:    row.UpdatedAt,
	}, nil
}

func (r *sqlNodeRepo) Delete(ctx context.Context, pubkey string) error {
	return r.q.DeleteNode(ctx, pubkey)
}

func (r *sqlNodeRepo) List(ctx context.Context) ([]social.Node, error) {
	rows, err := r.q.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	nodes := make([]social.Node, len(rows))
	for i, row := range rows {
		nodes[i] = social.Node{
			Pubkey:       row.Pubkey,
			Description:  row.Description,
			Name:         row.Name,
			AvatarURL:    row.AvatarUrl,
			AvatarCID:    row.AvatarCid,
			AvatarSHA256: row.AvatarSha256,
			Website:      row.Website,
			UpdatedAt:    row.UpdatedAt,
		}
	}
	return nodes, nil
}

// Search is the people scope of the unified search (user-search
// ticket 01): name-substring and pubkey-prefix matching over the
// ingested kind-0 ring, name matches first. The query is matched
// verbatim -- lowercasing happens in SQL (lower() on both sides), so
// the caller passes exactly what the user typed.
func (r *sqlNodeRepo) Search(ctx context.Context, query string, limit int) ([]social.Node, error) {
	rows, err := r.q.SearchNodes(ctx, db.SearchNodesParams{
		LOWER:   query,
		LOWER_2: query,
		Column3: sql.NullString{String: query, Valid: true},
		Limit:   int64(limit),
	})
	if err != nil {
		return nil, err
	}
	nodes := make([]social.Node, len(rows))
	for i, row := range rows {
		nodes[i] = social.Node{
			Pubkey:       row.Pubkey,
			Description:  row.Description,
			Name:         row.Name,
			AvatarURL:    row.AvatarUrl,
			AvatarCID:    row.AvatarCid,
			AvatarSHA256: row.AvatarSha256,
			Website:      row.Website,
			UpdatedAt:    row.UpdatedAt,
		}
	}
	return nodes, nil
}

func (r *sqlNodeRepo) SearchArrivedSince(ctx context.Context, query string, since time.Time, limit int) ([]social.Node, error) {
	rows, err := r.q.SearchNodesArrivedSince(ctx, db.SearchNodesArrivedSinceParams{
		FirstSeen: since.UTC().Unix(),
		LOWER:     query,
		LOWER_2:   query,
		Limit:     int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("search nodes arrived since: %w", err)
	}
	out := make([]social.Node, 0, len(rows))
	for _, row := range rows {
		out = append(out, social.Node{Pubkey: row.Pubkey, Name: row.Name})
	}
	return out, nil
}

func (r *sqlNodeRepo) SearchEventIDs(ctx context.Context, query string, limit int) ([]string, error) {
	return r.q.SearchNodeEventIDs(ctx, db.SearchNodeEventIDsParams{
		LOWER:   query,
		LOWER_2: query,
		Limit:   int64(limit),
	})
}
