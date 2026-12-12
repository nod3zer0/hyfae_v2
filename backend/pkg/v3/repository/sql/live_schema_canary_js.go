//go:build js

package sql

import (
	"context"
	"fmt"
	"log"
)

// The live-schema canary (the empty-store fix, 2026-12-11): the
// mirrored arm's single in-memory connection is the whole session's
// database, and database/sql replaces a dead connection with a FRESH
// one — on this arm, a fresh empty :memory:. Every query then fails
// "no such table: notes" forever while the engine keeps running and
// every read-backed screen answers empty (the saved-posts / network-
// map / evaluations "load forever" report, the ingest handlers'
// once-a-second error burst). The boot-time verifier cannot see it:
// the schema was correct when the store was handed over.
//
// The canary is a periodic core-table check the mirror beat already
// ticks for; recovery re-runs the boot sequence's own steps — schema
// exec, FTS init, verify, restore from the OPFS snapshot (whose data
// is intact — the live database is the only thing that died), material
// pool rebuild — so the store heals to the last checkpoint instead of
// serving emptiness.

// LiveSchemaHealthy reports whether the live in-memory database still
// carries the schema every read path assumes. Cheap (one sqlite_master
// row per core table); the beat calls it every tick.
func (s *SQLStore) LiveSchemaHealthy() bool {
	if s == nil || s.pool == nil {
		return true
	}
	return verifyCoreTables(s.pool) == nil
}

// RecoverLiveSchema heals a live database that lost its schema (the
// replaced-connection shape above): re-run the boot sequence — schema
// exec, FTS init, verify — restore the last snapshot over it, and
// rebuild the materialized pools the snapshot's data feeds. Idempotent
// and safe on a healthy store (the first verify passes and nothing
// else runs). A failure at any step is returned: the beat logs it and
// retries next tick, it does not close the store — an empty-but-present
// store with a loud log beats a wedged one with silence.
func (s *SQLStore) RecoverLiveSchema(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return nil
	}
	if err := verifyCoreTables(s.pool); err == nil {
		return nil // healthy: nothing died
	}
	log.Printf("mirror: live database lost its schema — recovering from the snapshot")
	// Restore before applying the schema, matching newMirroredStore. Hold the
	// pool's one connection across the whole sequence: releasing it between the
	// whole-file restore and schema apply lets a queued reader observe the older
	// snapshot's missing tables.
	conn, err := s.pool.Conn(ctx)
	if err != nil {
		return fmt.Errorf("recover: acquire connection: %w", err)
	}
	released := false
	defer func() {
		if !released {
			conn.Close()
		}
	}()
	if err := s.mirror.restoreConn(ctx, conn); err != nil {
		return fmt.Errorf("recover: restore snapshot: %w", err)
	}
	if _, err := conn.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("recover: apply schema: %w", err)
	}
	if err := ensureTagAliasHistory(conn); err != nil {
		return fmt.Errorf("recover: migrate tag alias history: %w", err)
	}
	if err := ensureFullTextSearch(conn); err != nil {
		return fmt.Errorf("recover: initialize full-text search: %w", err)
	}
	if err := verifyCoreTables(conn); err != nil {
		return fmt.Errorf("recover: schema verification after restore: %w", err)
	}
	if err := conn.Close(); err != nil {
		return fmt.Errorf("recover: release connection: %w", err)
	}
	released = true
	if s.pools != nil {
		if err := s.pools.Rebuild(ctx); err != nil {
			return fmt.Errorf("recover: rebuild feed pools: %w", err)
		}
	}
	log.Printf("mirror: live database recovered from the snapshot")
	return nil
}
