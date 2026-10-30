# 02: Discovery ring ingest: begin tx: context deadline exceeded

Status: open
Blocked by: none

## Question

`discoverySink.ingest` (cmd/hyfae_ffi/engine.go) uses a 5 s ctx and dies at
`begin tx`, repeatedly, every ~5 s. The store pool blocks writers when
another handle holds the single connection beyond the budget. Who holds it
that long — an ingestion path with a long outer `WithTx`, a slow read, or
post-port write pressure from the p2p tables now sharing hyfae_v3.db?

## Closeout (2026-10-30 — resolved)

Status: **resolved** (mechanism identified and fixed; live confirmation owed
on the user's next run).

**Who holds the connection:** the pump's own ingest burst. The pool is one
connection by design (`SetMaxOpenConns(1)`, store.go), so `begin tx` failing
means a pool *checkout* wait, not an SQLite lock. The holder was
`TrimDiscoveryRing`, which rides EVERY ingest: with no index on
`notes(discovered)` the DELETE...NOT IN is a full scan plus a temp-B-tree
sort of the whole notes table (verified by EXPLAIN QUERY PLAN: `SCAN
notes`), and real rows carry multi-KB raw_event blobs. Measured on a scratch
200k-row database seeded with 4 KB raw_event payloads: **100-152 ms per
trim**, versus ~0 ms with the index. A relay's post-connect catchup burst
delivers events one after another; each event costs the trim plus the save
tx, tag writes and origin inserts, so ~50 events serialize into >5 s of
continuous single-connection time — and every queued ingest past its 5 s
context dies exactly at `begin tx: context deadline exceeded`, logging and
dropping the note. The burst arriving every few seconds during catchup is
the repeated, ~5 s-spaced error in the user's log. (Post-port this got
worse, not new: the ported p2p plane keeps hyfae_v3.db busier during the
same window.)

**Fix:** one composite index in `schema.sql`,
`idx_notes_discovered_ts ON notes(discovered, timestamp)` — takes the trim
to index range searches (plan verified: `SEARCH notes USING INDEX
idx_notes_discovered_ts`, temp B-tree gone) and also serves the feeds'
`WHERE discovered ORDER BY timestamp DESC` shapes, which had the same
unindexed full-scan shape. Existing databases get the index on next open
(schema applies `CREATE INDEX IF NOT EXISTS`); ERD freshness re-run
(indexes do not alter the diagram; regen produced no diff).

**Pin:** `pkg/v3/repository/sql/discovery_trim_index_test.go` asserts the
index exists and the trim's exact statement shape never plans a
`SCAN notes`. The timing evidence (scratch benchmark, both plans and all
four timings) was reproduced twice during the investigation and recorded
here rather than kept as a timing test — wall-clock assertions are flake
bait, the plan assertion is the durable guard.

**Gates:** `./pkg/v3/repository/...` + `./pkg/erddoc/` green; full
`go test ./...` green except `pkg/v3/modules/swarm`'s two gateway-port
tests, which bind the fixed 127.0.0.1:4002 and cannot pass while the user's
live desktop app (pid 1948723) holds that port — environment collision, not
regression (verified via `ss`; the app was left running).
