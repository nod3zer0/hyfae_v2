//go:build !js

package main

import (
	"context"
	"log"
	"path/filepath"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// migrateLegacyP2P carries the pre-v3 libp2p plane (identity, peers,
// routes, settings) forward from the legacy hyfae.db on first boot
// (v2-retirement ticket 03). Best-effort: a migration failure degrades
// the node to a fresh swarm identity rather than a dead engine, so it
// only logs. The js twin no-ops — see legacy_migrate_js.go.
func migrateLegacyP2P(store *sqlstore.SQLStore, dataDir string) {
	if err := sqlstore.MigrateLegacyP2P(context.Background(), store, filepath.Join(dataDir, "hyfae.db")); err != nil {
		log.Printf("[engine] legacy p2p migration failed (continuing): %v", err)
	}
}
