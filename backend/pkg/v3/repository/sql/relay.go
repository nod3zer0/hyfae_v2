package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlRelayRepo struct {
	q *db.Queries
}

// Upsert records a pinned relay (or updates its type — relay.set_type is
// the same upsert with a new relay_type).
func (r *sqlRelayRepo) Upsert(ctx context.Context, relay repository.RelayConfig) error {
	return r.q.UpsertRelay(ctx, db.UpsertRelayParams{
		Url:       relay.URL,
		RelayType: int64(relay.RelayType),
	})
}

// Delete removes a pin. An absent row is a successful removal, mirroring
// the module-level semantics (removing a relay the engine never pinned is
// not an error).
func (r *sqlRelayRepo) Delete(ctx context.Context, url string) error {
	return r.q.DeleteRelay(ctx, url)
}

// List returns every pinned relay, URL-ordered for determinism.
func (r *sqlRelayRepo) List(ctx context.Context) ([]repository.RelayConfig, error) {
	rows, err := r.q.ListRelays(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.RelayConfig, len(rows))
	for i, row := range rows {
		out[i] = repository.RelayConfig{
			URL:       row.Url,
			RelayType: network.RelayType(row.RelayType),
		}
	}
	return out, nil
}
