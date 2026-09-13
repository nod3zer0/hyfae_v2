package sql

import (
	"context"
	"database/sql"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// withTx runs fn against a transaction-scoped Queries. If pool is nil, the
// caller is already inside a transaction (a WithTx-scoped repo) and fn runs
// directly against q, so transactions never nest. Otherwise a fresh
// transaction is started against pool and committed/rolled back around fn.
//
// Used both to keep a multi-statement write atomic (e.g. a note and its
// tag set) and to give a multi-statement read a single consistent
// snapshot, so a concurrent write can never be interleaved between two of
// its queries and produce a torn result.
func withTx(ctx context.Context, pool *sql.DB, q *db.Queries, fn func(*db.Queries) error) error {
	if pool == nil {
		return fn(q)
	}
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	if err := fn(db.New(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
