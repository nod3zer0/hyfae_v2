package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlSettingsRepo is the kv store behind one-time flags and small
// host-side values. Kept deliberately minimal — a marker key like the
// firehose purge flag is a row, not a schema change.
type sqlSettingsRepo struct {
	q *db.Queries
}

// Get returns the value stored at key. ErrNotFound when absent.
func (r *sqlSettingsRepo) Get(ctx context.Context, key string) (string, error) {
	v, err := r.q.GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("setting %q: %w", key, repository.ErrNotFound)
	}
	return v, err
}

// SaveSetting upserts key = value.
func (r *sqlSettingsRepo) Save(ctx context.Context, key, value string) error {
	return r.q.SaveSetting(ctx, db.SaveSettingParams{Key: key, Value: value})
}
