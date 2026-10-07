//go:build !js

// driver_other selects the SQLite driver for native builds (linux,
// android): mattn/go-sqlite3, registered under "sqlite3". The js build
// twin (driver_js.go) picks ncruces + the OPFS VFS instead — both
// register the same driver name, so every sql.Open call in this
// package is build-agnostic. Two files because both drivers register
// "sqlite3" via their package init: blank-importing both in one build
// would panic with a duplicate registration.
package sql

import _ "github.com/mattn/go-sqlite3"
