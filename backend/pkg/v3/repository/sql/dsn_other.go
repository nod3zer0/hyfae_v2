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
	return dsn + sep + "_foreign_keys=on"
}
