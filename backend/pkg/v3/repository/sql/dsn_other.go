//go:build !js

package sql

import "strings"

// sqliteDSN adds go-sqlite3's _foreign_keys DSN parameter, which
// the driver applies to every connection it opens for this DSN — not just
// whichever single connection NewStore's own pool.Exec(schema) happens to
// run PRAGMA foreign_keys=ON on. foreign_keys is a per-connection-session
// SQLite setting: a manually-executed PRAGMA only affects that one
// physical connection, so without this, a later statement served by a
// different pooled connection could see note_tags' ON DELETE CASCADE
// silently not fire.
func sqliteDSN(dsn string) string {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	// _busy_timeout: the multi-connection pool's writers serialize on
	// SQLite's own write lock; this bounds that wait (10 s, the same
	// backstop the js DSN carries) instead of failing a writer
	// instantly with SQLITE_BUSY when another conn's write txn is mid-
	// commit. Reads never block on writers under WAL.
	// The 16:3x Linux live run: "database is locked" from the
	// subscription handlers, the discovery ring's ingests, AND the
	// widen queue's own save bursts — every one an instant SQLITE_BUSY
	// that a busy-timeout wait would have absorbed. go-sqlite3's
	// _busy_timeout DSN parameter applies per connection the pool
	// opens, like _foreign_keys above.
	return dsn + sep + "_foreign_keys=on&_busy_timeout=10000"
}
