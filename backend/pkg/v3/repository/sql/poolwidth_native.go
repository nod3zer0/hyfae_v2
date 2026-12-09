//go:build !js

package sql

import "strings"

// maxOpenConnections is the native tier's pool width: a handful of
// connections under WAL (schema.sql sets journal_mode=WAL, which
// survives connections as a database-level property). WAL gives
// snapshot-isolated concurrent reads while a write holds the write
// lock — the narrow pipe this replaces: a backfill's write storm or
// a long projection rebuild no longer starves foreground reads past
// their deadlines (the boot-window TimeoutException storm).
// Writers still serialize — SQLite's one-writer rule is fundamental —
// but they wait on the database's own busy_timeout instead of the
// pool's single-connection queue, and the reader side stops paying
// for writer traffic entirely.
//
// The width is small on purpose: each connection is a file handle and
// a page cache; four serves every reader pool the engine runs (the
// request pump's handlers, the backfill deliverer, the fulfiller's
// search hooks) without keeping the whole set warm.
const maxOpenConnections = 1 // TEMP-PROBE

// sharedMemoryDSN rewrites a bare ":memory:" DSN into the named
// shared-cache form. A bare :memory: gives every physical connection
// its own private, empty database — the hazard the single-connection
// rule existed for — while "file::memory:?cache=shared" keeps one
// in-memory database visible to the whole pool. Only non-js builds
// call this: the js tier's DSN is always the OPFS VFS URI, and its
// pool is one connection regardless. The keep-alive risk of
// shared-cache memory databases (the db evaporates when its last
// connection closes) does not apply: the pool holds at least one
// connection from NewStore's schema exec until Close.
func sharedMemoryDSN(dsn string) string {
	if dsn == ":memory:" {
		return "file::memory:?cache=shared"
	}
	return dsn
}

// multiConnDsn reports whether this DSN supports more than one pooled
// connection. Two shapes cannot share the schema across connections:
// a bare ":memory:" (each connection gets a private, empty database —
// the reason the old single-connection rule existed) and any
// "file::memory:" WITHOUT the shared-cache parameter (same privacy).
// Everything else — real files, named shared-cache memory databases —
// is multi-connection safe under WAL.
func multiConnDsn(dsn string) bool {
	if !strings.Contains(dsn, ":memory:") {
		return true // a real file: shared by every connection
	}
	// A memory database: only the shared-cache URI form is visible to
	// a second connection.
	return strings.Contains(dsn, "cache=shared")
}
