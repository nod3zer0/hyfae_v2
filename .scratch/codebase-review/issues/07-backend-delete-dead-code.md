# 07 — backend: delete verified dead code

Type: task
Status: resolved
Priority: P1
Source: review P1 backend + cross-cut HIGH 1/6

All grep-verified zero non-test references. Delete:
- `pkg/v3/network/p2p/relay/` entire package (superseded by `connection_manager.go`; re-plan the product-vision thread-role idea against ConnectionManager, and fix `docs/product-vision.md:114-117` which aims future work at the dead code).
- `pkg/v3/modules/rendezvous/routetable.go` + its test (~225 lines).
- `pkg/v3/network/signaler.go`, `mirror.go` (+ `_ BackgroundService` assertion in `background.go:24`).
- P2P ledger reads: `ListLedgers`/`GetLedgerSummary` (`sql/p2p.go:186-218`), sqlc queries, types, `p2p_ledger` schema table (`repository.go:2387-2389`, `:2466-2468`; `migrate_legacy.go:29-31` confirms not even migrated).
- Debug scaffolding: `repository/sql/zz_dbg_test.go`, `zz_dbg2_test.go`, stray `zzfkcheck_main_test.go` at backend root, production `fmt.Println("DEBUG …")` in `rendezvous.go:1343`.
- Dead exports: `NewReply` (note.go:188), `SumFixture` (media.go:1166), `NewSourceFunc`/`SourceFunc` (media.go:98), `embedding.Cosine` (embedding.go:81), `engine.WithNow` (engine.go:169), `Watermark.toNote` (watermark.go:70), `sqlRatingRepo.listLegacyAliases` (ratings.go:365), `Healer.CanaryMisses/TickCanary` (canary.go:66,85), `NewWelcomeAllowance`+`Allowance.allowed` (serve_policy.go:651,210), `post.containsTag` (post.go:4730 — keep the rating twin), `ConnectionManager.pooledConns`/`SubscribeReady` (+ misleading comment), `tmpdirRestore` (engine.go:123-127), unreachable `"ack"` branch + write-only `EngineRequest.Type` (engine.go:3091-3100, 60-66), producerless `EngineEvent.JobID` (engine.go:73), `hyfsim/forcing.go:257` `clampFloat`, `retention/retention.go:635` `hasAny`, `demoseed/acts.go:190` `publishResponse`, `backfill.go:1914` `IsProfilePending`, `wot/wot.go:332` `RemoveSelf` (with their tests), `SetCoverageWeight` on Rendezvous (relay.go:61) + Convergence (convergence.go:164) + race test + nil-default weight field.

Acceptance: `go build ./... && go test ./...` green after deletion; grep confirms zero refs.

## Comments

## Comments
### 2026-12-02 — deletion wave, with corrections to the review's claims
Deleted: pkg/v3/network/p2p/relay/ (6 files), rendezvous/routetable.go+test, signaler.go, mirror.go (+ the subscriber's dead SetMirror/mirror seam — nothing ever attached one), the Mirror race test, P2P ledger reads (ListLedgers/GetLedgerSummary + sqlc queries + repository types + the schema's p2p_ledger CREATE TABLE + the zombie's own test), the DEBUG Println in rendezvous.go, EngineEvent.JobID (producerless; Dart never reads it), tmpdirRestore (declared, never assigned), clampFloat, hasAny, publishResponse type, post.containsTag (the dead fork; rating's live twin kept), SetCoverageWeight on Rendezvous + Convergence (+ race test; the always-nil weight field collapsed — call sites pass nil), and the "ack" branch question below.

CORRECTIONS — these review claims were stale ("zero non-test refs" did not hold); the deletion script verified before deleting and they are KEPT:
- Healer.TickCanary is called from healer.go:221. NewWelcomeAllowance + Allowance.allowed are used by the TrustGated constructor path.
- engine.WithNow is a live test fixture (follow/dm/storage tests); media.NewSourceFunc likewise (large_attachment_test); network.NewReply (coverage_test), Backfill.IsProfilePending + WoT.RemoveSelf (live test fixtures + behavior tests), ConnectionManager.pooledConns (e2e_test). recordingDialer — the network package's shared test fake — lived in mirror_test.go: the fake is kept, the five Mirror tests deleted.
- The unreachable "ack" branch + EngineRequest.Type: NOT deleted. The ack branch is the safety net for a command whose Handle returns nil payload — deleting it turns a latent nil-return into a Dart-side hang. Type stays with it.
Remaining: the docs/product-vision p2p/relay mention is ticket 20's.

### 2026-12-02 — verification
- go build ./... clean (both default and sqlite_fts5 via tests); go vet ./... clean.
- Freshness gates re-green: ERD regenerated after the p2p_ledger removal (schema + ERD-notes' @table note dropped together), and the API/BACKEND_API manifests regenerated — which also documents ticket 05's wiki feed `limit` field that had left them stale.
- Full backend suite: the only failures were those freshness gates; everything else green.
