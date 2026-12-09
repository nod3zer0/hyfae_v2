//go:build js

package sql

// maxOpenConnections is the js tier's pool width: exactly one. The OPFS
// VFS requires locking_mode(EXCLUSIVE) (danmestas's sync access handles
// provide no shared memory for WAL's -shm file), so the database never
// has two connections by construction — a second one could not even
// open while the first holds the file.
const maxOpenConnections = 1

// multiConnDsn reports whether the DSN supports more than one pooled
// connection. On js it never does: the OPFS VFS is single-connection
// regardless of the DSN's shape.
func multiConnDsn(dsn string) bool {
	return false
}

// sharedMemoryDSN is the js twin: the OPFS DSN is the only shape this
// tier opens (the worker passes "file:hyfae_v3.db?vfs=opfs"), and a
// bare ":memory:" never crosses this tier's build. The rewrite the
// native twin performs would be a no-op here; the function exists so
// NewStore's call site is build-agnostic.
func sharedMemoryDSN(dsn string) string {
	return dsn
}
