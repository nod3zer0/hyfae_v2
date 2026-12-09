//go:build !js

package sql

import "strings"

// maxOpenConnections is the native tier's pool width: a handful of
// connections under WAL (schema.sql sets journal_mode=WAL, which
// survives connections as a database-level property). WAL gives
// snapshot-isolated concurrent reads while a write holds the write
// lock — the narrow pipe this replaces: a backfill's write storm or
// a long projection rebuild no longer starves foreground reads past
// their deadlines (the boot-window TimeoutException storm). Writers
// still serialize — SQLite's one-writer rule is fundamental — but
// they wait on the database's own busy_timeout instead of the pool's
// single-connection queue, and the reader side stops paying for
// writer traffic entirely.
//
// The width is small on purpose: each connection is a file handle and
// a page cache; four serves every reader pool the engine runs (the
// request pump's handlers, the backfill deliverer, the fulfiller's
// search hooks) without keeping the whole set warm. Memory-derived
// DSNs (the tests' :memory:) stay at 1 — see multiConnDsn.
const maxOpenConnections = 4

// sharedMemoryDSN keeps ":memory:" as-is. The shared-cache rewrite
// this function once attempted ("file:memdbN?cache=shared") is a dead
// end on the native driver: go-sqlite3 does not enable SQLite's URI
// parsing, so the whole string became a literal file path (directories
// named "file:memdbN" across the tree, cache=shared silently dropped,
// and the files persisted across test runs poisoning the data). A
// bare :memory: stays per-connection private, which is why a
// memory-derived store stays single-connection — see multiConnDsn.
// Only non-js builds call this: the js tier's DSN is always the OPFS
// VFS URI and its pool is one connection regardless.
func sharedMemoryDSN(dsn string) string {
	return dsn
}

// multiConnDsn reports whether the DSN supports more than one pooled
// connection. Two shapes cannot, and must not, share a wide pool:
// a bare ":memory:" (each connection gets a private, empty database —
// the reason the old single-connection rule existed) stays at one,
// and WAL silently does not apply to an in-memory database anyway
// (the driver answers journal_mode=delete), which makes extra
// connections strictly worse under delete-mode locking. Real files
// under WAL are the multi-connection case this file exists for.
func multiConnDsn(dsn string) bool {
	return !strings.Contains(dsn, ":memory:")
}

// jsTierSingleConn marks the build tier for poolwidth_test.go's
// expectation table: native runs real files wide, js never does.
const jsTierSingleConn = false
