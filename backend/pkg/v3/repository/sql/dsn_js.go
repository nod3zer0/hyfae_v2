//go:build js

package sql

import (
	"net/url"
	"strings"
)

// sqliteDSN decorates the DSN for the ncruces driver (driver_js.go):
// foreign_keys and the OPFS-specific pragmas ride the driver's _pragma
// DSN parameter, which it applies to every connection it opens — the
// same per-connection-session reasoning as the mattn twin's
// _foreign_keys param in dsn_other.go.
//
// Pragmas, in the order the ncruces docs require (busy timeout and
// locking mode first):
//
//   - busy_timeout(10000): this store's pool is one connection so
//     contention is not expected; the timeout is a backstop only.
//   - locking_mode(EXCLUSIVE): danmestas's VFS requirement — OPFS sync
//     access handles provide no shared memory for WAL's -shm file, so
//     the single connection holds the database exclusively. Combined
//     with the pool's own SetMaxOpenConns(1), the database never has
//     two writers by construction.
//   - foreign_keys(1): the cascade contracts schema.sql declares
//     (note_tags' ON DELETE CASCADE et al.).
//
// journal_mode(WAL) is NOT set here: schema.sql's own second line
// sets it (PRAGMA journal_mode=WAL executes inside NewStore's schema
// Exec, against the one connection the pool owns, and journal_mode is
// a database-level persistent property — it survives connections).
//
// The pragmas ride the repeated-key form ncruces parses (its open path
// reads query["_pragma"] as a slice and executes each as `PRAGMA x;`).
// Each value is QueryEscape'd so the parentheses survive any
// intermediate re-parsing; the decoded value ncruces executes is the
// plain "busy_timeout(10000)" form.
//
// ncruces only parses DSN query parameters on "file:"-prefixed URIs —
// anything else is a bare filename, where a "?..." suffix becomes part
// of the name (the disk I/O error a bare ":memory:" DSN produced
// before this normalization). ":memory:" therefore becomes its URI
// form "file::memory:" first; every other non-file DSN gets the file:
// prefix added the same way, which SQLite documents as equivalent for
// plain paths.
func sqliteDSN(dsn string) string {
	var pragmas = []string{
		"busy_timeout(10000)",
		"locking_mode(EXCLUSIVE)",
		"foreign_keys(1)",
		// temp_store(2) = MEMORY: the OPFS VFS cannot open a named temp
		// database file (SQLite resolves one to /tmp/<n>.db through
		// FullPathname; the VFS only holds pre-registered handles, so
		// the open fails CANTOPEN and surfaces as "disk I/O error: not
		// implemented on js"). Sorter spills and transient tables
		// (json_each's materialization among them) otherwise hit that
		// path the moment a query exceeds the sorter's memory budget —
		// a large projection pass is exactly such a query. In-memory
		// temp storage removes the file from the equation entirely; the
		// tier's live database is already in memory, so the temp copy
		// costs no new footprint class.
		"temp_store(2)",
	}
	if !strings.HasPrefix(dsn, "file:") {
		if dsn == ":memory:" {
			dsn = "file::memory:"
		} else {
			dsn = "file:" + dsn
		}
	}
	var b strings.Builder
	for i, p := range pragmas {
		if i == 0 && !strings.Contains(dsn, "?") {
			b.WriteString("?")
		} else {
			b.WriteString("&")
		}
		b.WriteString("_pragma=")
		b.WriteString(url.QueryEscape(p))
	}
	return dsn + b.String()
}
