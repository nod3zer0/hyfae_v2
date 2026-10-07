# 02 — Storage: ncruces + OPFS VFS seam in the v3 SQL store

Status: claimed

`pkg/v3/repository/sql` must open its SQLite through ncruces/go-sqlite3
on the js/wasm build (driver name "sqlite3" registered by ncruces's
`database/sql` driver, DSN `file:hyfae_v3.db?vfs=opfs`) while remaining
byte-for-byte mattn on linux/android.

Design constraints:
- Driver registration by build tag: a `driver_js.go` (`//go:build js`)
  blank-importing ncruces driver + danmestas opfsvfs, a `driver_other.go`
  (`//go:build !js`) blank-importing mattn. Both register the name
  "sqlite3", so `sql.Open("sqlite3", ...)` stays untouched.
- `withForeignKeysOn` appends mattn's `_foreign_keys=on` DSN param —
  ncruces doesn't know that param. Build-tagged DSN decoration or a
  post-open `PRAGMA foreign_keys=ON` exec (must run on the one pooled
  connection before schema apply; NewStore already runs
  `pool.Exec(schema)` — schema.sql itself has `PRAGMA foreign_keys=ON`
  at line 2, which may already cover it — verify).
- OPFS constraints from danmestas docs: `SetMaxOpenConns(1)` (already the
  store's behavior), WAL with `PRAGMA locking_mode=EXCLUSIVE`
  (schema.sql already sets `PRAGMA journal_mode=WAL`; add the locking
  mode pragma on the js build), Worker-only, `_opfs_init(handles)` must
  be called by the JS host before any query — that's ticket 05's
  worker.js job, but the Go side must not issue any query before
  `_opfs_init` lands. The OPFS VFS blocks until `initReady` (api.go
  closes it in `_opfs_init`), so NewStore opening the pool lazily is
  safe: database/sql defers connect until first use, and the VFS waits
  on initReady — verify by reading danmestas's opfs.go open path.
- schema.sql's `PRAGMA journal_mode=WAL` + ncruces: verify the pragma
  statements in schema.sql survive ncruces's Exec of the embedded
  schema (multiple statements in one Exec — ncruces driver may not
  support multi-statement Exec; check; if not, split or loop).

Tests: linux suite must stay green (mattn path unchanged). js/wasm build
compiles. Runtime OPFS behavior is validated in ticket 06's browser e2e
(author-trusted per user waiver).
