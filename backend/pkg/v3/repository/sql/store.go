// Package sql provides a SQLite-backed implementation of repository.Store
// using sqlc-generated type-safe query methods.
package sql

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/mattn/go-sqlite3"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// schema is applied once on NewStore via PRAGMA + CREATE TABLE IF NOT EXISTS.
const schema = `
PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;

CREATE TABLE IF NOT EXISTS nodes (
    pubkey      TEXT PRIMARY KEY,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS notes (
    id            TEXT    PRIMARY KEY,
    content       TEXT    NOT NULL,
    timestamp     INTEGER NOT NULL,
    author_pubkey TEXT    NOT NULL,
    kind          INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS wot_self (
    tag       TEXT NOT NULL,
    target_id TEXT NOT NULL,
    score     REAL NOT NULL,
    PRIMARY KEY (tag, target_id)
);

CREATE TABLE IF NOT EXISTS wot_peers (
    tag       TEXT NOT NULL,
    sender_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    score     REAL NOT NULL,
    PRIMARY KEY (tag, sender_id, target_id)
);
`

// SQLStore is the SQLite implementation of repository.Store.
type SQLStore struct {
	pool  *sql.DB
	q     *db.Queries
	nodes *sqlNodeRepo
	notes *sqlNoteRepo
	wot   *sqlWoTRepo
}

// NewStore opens (or creates) the SQLite database at dsn and applies the schema.
// dsn follows go-sqlite3 format, e.g. "file:app.db?_busy_timeout=5000"
func NewStore(dsn string) (*SQLStore, error) {
	pool, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}
	if _, err = pool.Exec(schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return newStore(pool, db.New(pool)), nil
}

func newStore(pool *sql.DB, q *db.Queries) *SQLStore {
	s := &SQLStore{pool: pool, q: q}
	s.nodes = &sqlNodeRepo{q: q}
	s.notes = &sqlNoteRepo{q: q}
	s.wot = &sqlWoTRepo{pool: pool, q: q}
	return s
}

// newTxStore creates a store scoped to an existing transaction.
// wot.pool is nil so BatchSavePeerRatings reuses the tx's Queries directly.
func newTxStore(pool *sql.DB, q *db.Queries) *SQLStore {
	s := &SQLStore{pool: pool, q: q}
	s.nodes = &sqlNodeRepo{q: q}
	s.notes = &sqlNoteRepo{q: q}
	s.wot = &sqlWoTRepo{pool: nil, q: q}
	return s
}

func (s *SQLStore) Nodes() repository.NodeRepository { return s.nodes }
func (s *SQLStore) Notes() repository.NoteRepository { return s.notes }
func (s *SQLStore) WoT() repository.WoTRepository    { return s.wot }

// WithTx runs fn inside a single SQLite transaction.
// All repository calls inside fn share the same *sql.Tx via a new db.Queries
// instance — no context embedding needed.
func (s *SQLStore) WithTx(ctx context.Context, fn func(repository.Store) error) error {
	tx, err := s.pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	txStore := newTxStore(s.pool, db.New(tx))
	if err := fn(txStore); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *SQLStore) Close() error { return s.pool.Close() }
