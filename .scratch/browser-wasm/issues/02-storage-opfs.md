# 02 — Storage: ncruces + OPFS VFS seam in the v3 SQL store

Status: resolved

## Answer

The v3 SQL store now opens through the right driver per build, with
the DSN decoration each driver needs:

- `driver_js.go` / `driver_other.go` build-tag pair: js blank-imports
  ncruces driver + danmestas opfsvfs (both register driver name
  "sqlite3" — same name mattn uses natively, so `sql.Open` calls stay
  build-agnostic; two files because importing both in one build panics
  with duplicate registration). The mattn-on-js trap (static_mock.go
  registers fine, every Open errors) is documented in driver_js.go.
- `dsn_js.go` / `dsn_other.go` pair: mattn's `_foreign_keys=on` param
  natively; ncruces's repeated-key `_pragma=` form under js carrying
  busy_timeout(10000), locking_mode(EXCLUSIVE) (danmestas's
  OPFS/no-shared-memory requirement), foreign_keys(1). journal_mode
  stays in schema.sql (database-level property, set by the schema Exec
  itself). Non-file DSNs are normalized to `file:` URIs first —
  ncruces only parses query params on file: URIs, and a bare
  ":memory:" with ?_pragma appended was a literal filename (disk I/O
  error; caught by the probe, fixed).
- go.mod: ncruces v0.18.3→v0.33.0 (was already indirect), danmestas
  v0.2.0 added; go directive 1.25.7→1.26.0 (danmestas requires 1.26).
- Verified by probe, not just compile: a js/wasm binary calling
  NewStore(":memory:") + a repository query ran green under Node
  (wasm_exec_node.js) — ncruces's wasm SQLite executed the full schema
  apply (30 tables + every ensure* pass) and a round-trip query.
- Full linux default + nop2p builds green, full default test suite
  green. Pre-existing full-tree js failures (bubbletea/clipboard in
  the legacy testbench TUI) are untouched and off the wasm path —
  cmd/hyfae_wasm won't import them.

Open for ticket 06: OPFS-path (vfs=opfs) runtime behavior is exercised
in the browser e2e; Node has no OPFS. The `_opfs_init` handshake is
ticket 05's worker bootstrap.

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
