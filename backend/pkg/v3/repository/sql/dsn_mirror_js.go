//go:build js

package sql

// mirrorDSN rewrites the tier's OPFS DSN into the in-memory DSN the
// live pool opens: the worker still passes "file:hyfae_v3-<p8>.db?vfs=opfs"
// and everything downstream keeps that string, but the pool NewStore
// builds opens "file::memory:?_pragma=..." — instant ops, zero OPFS
// contention. The OPFS file remains reachable by name for the snapshot
// copies (mirrorPlane's Backup/Restore target the same "opfs" VFS), so
// the worker's _opfs_init handles stay exactly as they are.
//
// The pragma set carries over minus locking_mode: EXCLUSIVE is the OPFS
// file's constraint, not memory's, and carrying it would be noise. busy
// timeout and foreign_keys keep their meaning unchanged.
func mirrorDSN(dsn string) string {
	pragmas := []string{
		"busy_timeout(10000)",
		"foreign_keys(1)",
		// temp_store(2) = MEMORY, the live DSN's same rule: the wasm
		// process has no filesystem (syscall/js answers ENOSYS), and a
		// sorter spill or a transient table inside a query that rides
		// this connection otherwise resolves a /tmp/<n>.db temp file
		// through the OPFS VFS, which holds no such handle — the query
		// dies mid-flight with "disk I/O error ... not implemented on
		// js". The projection pass is exactly such a query.
		"temp_store(2)",
	}
	d := "file::memory:"
	for i, p := range pragmas {
		if i == 0 {
			d += "?"
		} else {
			d += "&"
		}
		d += "_pragma=" + pragmaEscape(p)
	}
	return d
}

// pragmaEscape percent-encodes a pragma the way dsn_js.go's builder
// does (parentheses must survive URI re-parsing); a small local twin
// so the two files do not reach into each other's string plumbing.
func pragmaEscape(p string) string {
	out := make([]byte, 0, len(p))
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			out = append(out, c)
		case c == '(':
			out = append(out, '%', '2', '8')
		case c == ')':
			out = append(out, '%', '2', '9')
		case c == '=':
			out = append(out, '%', '3', 'D')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
