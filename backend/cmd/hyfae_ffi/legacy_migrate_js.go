//go:build js

package main

import sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"

// The web tier never migrates a legacy hyfae.db: such a file could only
// live in OPFS, and the browser wasm build has no filesystem os.Stat can
// see (wasm_exec.js's fs shim answers ENOSYS) — so this call would log a
// spurious "migration failed" on every single boot while changing
// nothing. A real web migration, if one is ever needed, crosses the
// bridge like every other durable byte on this tier.
func migrateLegacyP2P(_ *sqlstore.SQLStore, _ string) {}
