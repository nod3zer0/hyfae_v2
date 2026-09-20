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
	out := make([]repository.RelayConfig, 0, len(rows))
	for _, row := range rows {
		// A disabled row is a verdict, not a pin — Provision restores
		// only pins, the module reads the verdicts separately.
		if row.UserDisabled != 0 {
			continue
		}
		out = append(out, repository.RelayConfig{
			URL:       row.Url,
			RelayType: network.RelayType(row.RelayType),
		})
	}
	return out, nil
}

// ListAll returns every stored row — pins and disabled verdicts both — so
// callers that need the provenance of each (the relay module's
// three-source list) can see the whole table.
func (r *sqlRelayRepo) ListAll(ctx context.Context) ([]repository.RelayConfig, error) {
	rows, err := r.q.ListRelays(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.RelayConfig, len(rows))
	for i, row := range rows {
		out[i] = repository.RelayConfig{
			URL:          row.Url,
			RelayType:    network.RelayType(row.RelayType),
			UserDisabled: row.UserDisabled != 0,
		}
	}
	return out, nil
}

// SetDisabled persists the user's verdict. INSERT ... ON CONFLICT keeps
// any existing pin (its relay_type and its pinned-ness) and flips only
// the flag.
func (r *sqlRelayRepo) SetDisabled(ctx context.Context, url string, disabled bool) error {
	d := int64(0)
	if disabled {
		d = 1
	}
	return r.q.SetRelayDisabled(ctx, db.SetRelayDisabledParams{Url: url, UserDisabled: d})
}
