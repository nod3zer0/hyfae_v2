//go:build js

// driver_js selects the SQLite driver for the browser tier
// (GOOS=js GOARCH=wasm): ncruces/go-sqlite3 (SQLite compiled to wasm,
// driven through wazero) with the OPFS VFS from
// danmestas/go-sqlite3-opfs, registered under "sqlite3" — the same
// name mattn uses on native, so every sql.Open call in this package is
// build-agnostic. Two files because both drivers register "sqlite3" via
// their package init: blank-importing both in one build would panic
// with a duplicate registration.
//
// The opfsvfs import is load-bearing even though nothing here calls it:
// its init registers the "opfs" VFS with ncruces and installs the
// _opfs_init/_opfs_stats JS callbacks the Worker host must call before
// the first query (see the wasm tier's worker bootstrap). The VFS waits
// on its own initReady channel until _opfs_init lands, so opening the
// pool before that is safe — it blocks, never fails.
//
// mattn compiles under js too (static_mock.go) and would silently
// register "sqlite3" with every Open erroring — that trap is exactly
// why the driver choice is a build-tag pair rather than a runtime one.
package sql

import (
	_ "github.com/danmestas/go-sqlite3-opfs"
	_ "github.com/ncruces/go-sqlite3/driver"
)
