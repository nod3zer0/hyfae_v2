# Hyfae v2 codebase review — 2026-12-01

Scope: `backend/` (Go, ~115k LOC + 86k test) and `frontend/` (Dart, ~73k LOC excl. generated l10n). Method: 3 review agents + knowledge-graph guidance (god nodes, weakly-connected nodes, contract triangles); `go vet` clean; `dart analyze` clean in `frontend/lib`. Spot-verified items marked ✓ by the reviewer or the host session.

## P0 — correctness bugs (fix first)

### Backend
1. **Shutdown deadlock** ✓ — `cmd/hyfae_ffi/engine.go:2902-3005`: `shutdownLocked` waits for all in-flight handlers and the healer loop while holding `lifecycleMu`; custody handlers (`custody.go:49,59,73` → `engine.go:902-905`) and the healer's `RebalanceReads` closure (`engine.go:2804-2812`) re-take it → shutdown can hang forever. Fix: `atomic.Pointer` for `currentAccount`/`netSub`, or take the lock out of the op path.
2. **WebRTC blob-plane gate/ledgers never wired** ✓ — recorder block `engine.go:2612-2645` runs at boot (`engine.go:371`) before `startWebrtcTier` (`engine.go:649`) assigns `netWebrtcLeg` (`wire_webrtc.go:108`) → both nil-guards false every boot: `allowChunk` ungated for all peers (`pkg/rtc/manager.go:167-172`), blob serving invisible to contribution/participation ledgers (hyfsim wires it correctly; the app doesn't). Fix: attach gate/welcome + recorders inside `startWebrtcTier` after `relayleg.Stand`.
3. **Publish-before-apply vote** ✓ — `moderation.go:1759-1770`: kind:8825 hits the wire, then `applyVote` failure leaves the vote never materializing locally (own events skipped, `:2525-2528`). Fix: apply first; return `Published:false` on publish failure (siblings `handleFlag`:703, `handleEndorse`:1303 already do).
4. **Flagger-exclusion gate missing in 2 of 3 branches** ✓ — `moderation.go:1948-1964` vs implicit branch `:2001-2005`; excluded labelers keep accruing flagging-trust. Fix: gate each `applyVoterAlignment`.
5. **`newTxStore` never wires `tagActivity`** ✓ — `repository/sql/store.go:520-558`; any `WithTx` scope touching `TagActivity()` nil-derefs. Fix: add the assignment.
6. **Unlocked shared-map reads** ✓ — `netview.go:626-648` `PeerListRelays` (RUnlock at :635, then reads `relayLists` + `withKnownAddresses` unlocked; sibling does it right) and `nip11.go:213-216` `RelayFact`. Fix: collect under lock / add RLock.
7. **Stale-leg defer leak** ✓ — `subscription_liveness.go:149` `defer current.release()` pins the receiver at defer time; re-stood legs leak REQs on pooled sockets (adjacent comment asserts the opposite). Fix: `defer func() { current.release() }()`.
8. **Author-feed sort lacks tiebreak** ✓ — `post.go:2637` sorts by timestamp only with unstable `sort.Slice`; the cursor contract (`post.go:627-631`) and tag-feed sort (`:3540-3545`) require (timestamp, event-ID). Same-second cohorts can skip/duplicate across pages.
9. **blockTag/unblockTag not inverses** ✓ — `post.go:1981-1998` blocks the whole alias group; `:2001-2008` unblocks only the literal tag.
10. **Import form keyboard submit fires create-account** ✓ (host-verified) — `account_gate.dart:996-1001` hardcodes `onSubmitted: _submitCreate`; enter/done in backup mode ignores the pasted `ncryptsec` and creates a fresh empty account.
11. **Cross-feed response contamination** — each feed controller mints requestIds from its own counter (`twitter_feed_provider.dart:157`, tag `:225`, multi `:218`, object `:144`) but all filter one broadcast stream; two `post.feed` requests with equal ids in flight are consumed by both — deterministic on feed-screen entry (`twitter_feed_screen.dart:268`). Fix: one app-wide requestId source.
12. **Home feed pagination broken twice** — `twitter_home_feed_provider.dart:131-138` loadMore replaces the held page (page 1 vanishes, scroll jumps); `refresh()` never resets the four cursors → refresh pages older instead of re-fetching new.
13. **Feed controllers leave `loading: true` forever on send failure** — log-only catches (`twitter_tag_feed_provider.dart:156`, multi `:165`, object `:92`); `_appending` never cleared in catch → infinite spinner + poisoned next refresh.
14. **Discovery controller failure handling** — append failure wipes the feed (`twitter_discovery_feed_provider.dart:102-109`, contradicts base contract `:173-175`); no out-of-order guard; offset advances by deduped count.
15. **Config-overwrite data loss** — `media_transport_screen.dart:57` swallows failed `transport.get`, then `_save` overwrites stored blossom/turn config with empty strings.
16. **Composer publishes broken editions** — abandoned empty translation tab passes the media filter → empty post duplicating all media (`twitter_compose_screen.dart:532-538,:575-576`); `recordUsed` inside publish `try` without catch → "post failed" after all tabs published, inviting double-post.
17. **Profile Posts-tab quick-search narrows nothing** — `profile_screen.dart:1713-1717` computes `searched`, `_AuthorPostsList` re-watches providers and renders unfiltered (:1797-1802, :1891).
18. **Friends tab cannot paginate** — `twitter_friends_feed_provider.dart:289-386` single head read, no cursor/loadMore, missing `'rank'` composition params.
19. **Delete/rate from any slice acts on All provider only** — `twitter_post_card.dart:1697-1699` hardcoded; slice refreshes only All (`twitter_feed_screen.dart:990-996`).
20. **`identity.changePassword` field drift — settings form can never succeed** — backend wants `{current, next}` (`modules/identity/identity.go:193-196`), `keys_security_screen.dart:150-152` sends `{old, new}` → every user-reachable attempt fails envelope verification (`identity.go:370-378`). Correct spelling exists at `account_screen.dart:609-613`. Fix: delete the screen's duplicated change/reveal/export flows and route to the account-screen flows (it also bypasses `BackendEndpoints` with 4 literals).
21. **Wiki/community cutover incomplete: contract declares modules the engine refuses at runtime** — `engine.go:444-449` deletes `wiki` (26 ops) + `community` after the registry walk; all sends answer "unknown module", yet the registry → generated docs → Dart `moduleOps` still declare them, with send sites across `wiki_providers.dart` (13 sites), `wiki_article_screen.dart:767-832`, `wiki_collaboration_provider.dart:210-368`, `wiki_edit_screen.dart:223-224`, `improve_sheet.dart:115-192`, `attachment_vote_row.dart:73-74`. The UI survives only via the runtime `net.modules` gate; the static contract layer lies. Delete modules + regenerate manifest + drop the 27 Dart entries + delete gated screens/providers, or make the manifest composition-root-aware.
22. **The Dart contract gate's promised literal-scan test does not exist** — `backend_endpoints.dart:5-9` claims a conformance test fails on any literal `module:`/`operation:` outside the file; none exists. Consequences: 8 wired pairs missing from `moduleOps` (`post.detachContext`, `rendezvous.graph`, `rendezvous.participation` — `participationGet` misfiled among module IDs at `:24`, `moderation.postLabelsBatch`, `moderation.unflag`, `moderation.setLabelSuppression`, `moderation.effectPrefs.get/set`) + freehand literal sites (`trust_screens.dart:37-38,67-68`, `media_transport_screen.dart:49-50,89-90`, `keys_security_screen.dart`). `unused_ops_test.go` emits false "UI never wired" warnings for exactly those 8. Implement the literal-scan test (pattern exists: `design_doctrine_guard_test.dart:186-193`), add constants + `moduleOps` entries.

### Backend (cont.) — see full agent report: `agent://BackendReview`
- Failed-init paths leak everything started before failure (`engine.go:607-623`) — call nil-safe `shutdownLocked()` before `initFailed`.
- `applyMigrationLocked` clobbers registry with bare claim (`netview.go:1466-1481`) — fold through `foldedLocked`.
- Backfill pending-bookkeeping defects: tick-path sweep bypasses `inFlight` guard; `checkRepliesReady` stale-snapshot unconditional delete; random eviction contradicting "oldest evicted"; tickers never `Stop()`ed.
- Unbounded state growth: `wantTargetPending` never cleaned; `subscriber.seen` grows forever; `servequeue` verdicts never removed; `wiki.handleFeed` unbounded revision fan-out.
- Dispute path bypasses clock seam + never normalizes tags (`rating.go:1595,1584,1577,2195`).
- Carrier-fusion: code computes product, doc says "smallest" (`moderation.go:1107-1109` vs `1160-1166`) — decide and align.
- Prefs-family providers fail open on load, next persist overwrites store with defaults (16 sites).
- Account-gate restore/extension gaps; `_resolveDemoOffered` races listing; keepAlive request storm on visited tag slices.

## P1 — dead weight (delete; no-backward-compat directive applies)

### Backend (grep-verified zero non-test references)
- **`pkg/v3/network/p2p/relay/` entire package** — superseded by `connection_manager.go`.
- **`pkg/v3/modules/rendezvous/routetable.go`** (~225 lines) + its test.
- **`pkg/v3/network/signaler.go`, `mirror.go`** (+ the `_ BackgroundService` assertion in `background.go:24`).
- **P2P ledger reads** — always-empty table, self-documented zombie (`repository.go:2387-2389`, `:2466-2468`, `sql/p2p.go:186-218`, `p2p_ledger` schema).
- **Debug scaffolding** — `zz_dbg_test.go`, `zz_dbg2_test.go` (write /tmp files, run on every `go test`), stray `zzfkcheck_main_test.go`, production `fmt.Println("DEBUG …")` in `rendezvous.go:1343`.
- **~15 dead exports**: `NewReply`, `SumFixture`, `NewSourceFunc`, `embedding.Cosine`, `engine.WithNow`, `Watermark.toNote`, `listLegacyAliases`, `Healer.CanaryMisses/TickCanary`, `NewWelcomeAllowance`, `post.containsTag` (confusable twin `rating.containsTag` — exact vs `EqualFold`, and the dead copy's comment claims a parity the survivor lacks), `pooledConns`, `SubscribeReady` (comment claims pump callers "poll it briefly" — none do), `tmpdirRestore`, unreachable `"ack"` branch + write-only `EngineRequest.Type`, producerless `EngineEvent.JobID`.
- **Cross-cut additions (grep-verified)**: `hyfsim/forcing.go:257` `clampFloat`; `retention/retention.go:635` `hasAny`; `demoseed/acts.go:190` `publishResponse` (sibling `createResponse` live); `backfill.go:1914` `IsProfilePending` and `wot/wot.go:332` `RemoveSelf` (test-only); `SetCoverageWeight` on both `Rendezvous` (`relay.go:61`) and `Convergence` (`convergence.go:164`) — the trust-weighted coverage seam was never wired by the composition root; delete both + race test.
- **Unreachable ops — wire or delete (owner decision)**: `rating.resolveDispute` (`rating.go:997`) — disputes can be created and listed but never resolved; the ADR-0039 disputer-penalty mechanic can never fire. `wiki.unmute` (`wiki.go:797-808`) — zero frontend callers, and the mute sheet's all-false `wiki.mute` upsert (`wiki_providers.dart:1562-1568`, no filter in `wiki.sql:276-278`) accumulates a dead row per touched article forever. `topic.autoSignals` (`topic.go:213`) — opt-in with no toggle; `relay.set_profile`/`set_serve_capacity` (`relay.go:403-404`) — write path for wired failover/serve services, no settings UI.
- **Untracked multi-GB artifacts jj snapshots on every command**: `dist/testbuild-*` (3 × ~250 MB), `backend/hyfsim` (60.5 MB), `backend/runs/*/events.jsonl` (8–35 MB each), `frontend/assets/models/static-embedding.hyfm` + `frontend/web/static-embedding.hyfm` (generated by `backend/Makefile:139-142`). Add to `.gitignore`; delete stale `dist/testbuild-*`.
- **Tracked junk**: `models/__pycache__/*.pyc`, `models/__marimo__/*`, `b3.log` (stray nohup error), `hyfae/` (tracked empty nested vault), `page1/` (12 unreferenced design PNGs), root `.obsidian/workspace.json`. `backend/Makefile:6` declares nonexistent `testbench` in `.PHONY`; live `erd` missing.

### Frontend (verified zero readers)
- **`wiki_home_screen.dart`** (393 lines) — orphan, tab removed; then re-check `wiki_providers.dart` members that lost their last consumer.
- **`RelayMapScreen`** dead scaffold (only `RelayMapView` is live); repoint two test files.
- **Compat code for senders that don't exist**: `hidden_feed_summary.dart:9-21` lenient decode (Go v3 always emits the field); `aliasesForProvider`/`AliasEntry`/`ratingAliasesFor` "retained existing consumers" — there are none.
- **Dead surface batch**: `storageProtectedProvider`, `RelayMapModel.selfPubkey/publishTargets/pins`, `ParticipationPeer.relayHelpBonus` + sides fields, `TwitterFeedState.networkPending`, `_TagRail` unused params; empty `modules/friendship/` dir; dead `WidgetRef ref` fields; unreachable branches in `account_gate.dart:244-252`, `twitter_compose_screen.dart:336,581`.

### Backend compat shims (delete per owner directive)
- `engineConfigSpec.Mnemonic` "for older web assets" (`engine.go:2070-2081`); cgo `hy_poll_event_json` always-nil ABI stub (`main.go:70-74`); `FriendPubkey`/`Friend`/`friendTrustOf` legacy names (`rating.go:918,1391,1420`); dual legacy trust gate vs `ServePolicy` (`fulfiller.go:56-60,933-968`); `SetTrustedFriends` historical name (`netview.go:583`); moderation `Kind*`/`Namespace*` alias layer (`moderation.go:96-117`).
- Frontend legacy-plaintext migration path (`account_gate.dart:226-230,377-382,685-700`, `AccountGateMode.legacy`, `readLegacyMnemonic`) — **confirm first**: owner-device exception may still be needed.

## P2 — refactors (biggest wins first)

1. **Extract `FeedControllerBase` + app-wide requestId source** — 7 feed controllers copy-paste subscription lifecycle, counters, guards, append-merge with drift; collapses findings 11-14,18 into single-site fixes. Port multi-tag onto the `feedPageCache` seam it alone skips.
2. **Engine seam boilerplate** — 204 call sites re-pass `engine: ref.read(engineProvider)`; ref-taking wrappers delete ~400 lines. Plus 13 hand-rolled `.events.listen` fan-ins → one subscription helper/typed router.
3. **Rename `modules/twitter` → `modules/feed`**, purge `Twitter*` identifiers (backend already cut the vocabulary; `twitter.*` → `post.*`; zero user-facing "Twitter" copy). Mechanical: 38 lib files + 11 tests.
4. **Backend duplication clusters**: feed-path before-cursor cut ×3 + page epilogue ×4 in `handleFeed`; `detachOffTopic` vs `detachOffTopicSet`; `adjustFlagTrust`/`adjustEditingTrust` (extract to `wot`); emission gate spelled 3 ways; resurrect-guard ×4; delete-walk ×3 with disagreeing edition-edge cleanup.
5. **Oversized functions**: `InitEngine` (~590), `Wiki.Validate` (~512), `handleFeed` (~478), `buildFeed` (~425), `startBackfill` (~340), `broadcastTrustShare` (~326), `handleTagNewest` (~316), `OnDiscovery` (~300)… plus god widgets: build methods 839/729/687/490/441 lines; merge near-identical widget pairs (`_VerdictPlaceholderCard`/`_HiddenEntryRow` ~190 lines, etc.).
6. **Global mutable `feedPageCache`** — process-lifetime stringly-typed map; fold into provider state.
7. **Shared load-with-error-state base** for the 16 prefs-family providers that fail open.

## P3 — polish (selection)
- Unawaited `Clipboard.setData` reporting "copied" on failure (+8 sites); `ref.listenManual` never closed; leaked `TextEditingController` per removed compose tab.
- Hot-path: `handleCoverage` O(relays²·authors); uncapped per-Have goroutines; 100ms poller scanning all pending asks.
- Stale package doc (`moderation.go:10-39`); misplaced doc comments (`repository.go:897-932`); `MockHyfaeEngine` doc says "tests only" but ships in degraded-mode fallback (`hyfae_engine.dart:10-12` vs `bootstrap.dart:72-96`) — fix doc.
- `ModuleInfo` `Provision` reset gaps; per-boot `delete(modules, …)` instead of manifest removal (`engine.go:448-449`).

## Explicitly cleared (do not churn)
- No SQL injection in `repository/sql` (all parameterized); no races in wiki/moderation/rating module state; `go vet` clean; NIP-11 backoff ladder, failover rings, `SetTemporary` eviction correct.
- Frontend: mock engine + `*_none` seams are designed arms, not compat shims; catches follow the documented "named, never silent" convention; no dead feature flags/commented-out blocks.

## Cross-cutting findings (from CrossCutReview)

- **`NetworkView` god object is real coupling, not graph noise** — `netview.go`: 1,634 LOC, 69 methods, six state machines behind one mutex. The graph's 215 INFERRED edges were mostly test-construction noise (62 call sites, only 4 production constructors), but sampled methods are all live. Extract relay-health and tag-atlas components. Frontend mirror: `engineProvider` referenced from 98 lib files.
- **Doc/comment drift** — `netstate_host.go:31` "fixed seven symbols (main.go:24-83)": range holds 6, surface has 9. `docs/archive/features/99-Architecture-Overview.md:71-76`: 6 symbols + old router shape. `cmd/apidocgen/main.go:8-15`: stale "Flutter app still talks to the OLD engine" justification. Generated docs exclude the three live host modules (`relayhost`/`suggesthost`/`net`) without saying so. Stale pre-v3 path comments reading as live references: `chunkstore/blockstore.go:227`, `modules/media/media.go:17,1087,1120`, `repository/sql/store.go:179,416`. Synthetic transport events under retired namespaces `core`/`swarm` (`hyfae_event_bridge.dart:88`, `wasm_hyfae_engine.dart:153`, `mock_hyfae_engine.dart:48`): rename to `transport`/`ffi`.
- **`MockHyfaeEngine` doc trap** — `hyfae_engine.dart:10-12` says "tests only", but `bootstrap.dart:72-96` ships it as the degraded-mode fallback (loud banner). Fix the doc before someone "cleans up" the import and white-screens the load-failure path. The mock itself is a designed arm — keep.
- **Native legacy-file refusal stays; web-tier legacy refusal goes** — `fileKeyStore.Legacy` chain protects the owner's installed devices (live-accounts exception). `engineConfigSpec.Mnemonic` (`engine.go:2070-2081`) + `legacyIdentityLocation` (`identity_js.go:36`) exist solely to give an *older web asset* a named refusal — delete per directive.

## Negative results (verified clean — do not churn)
- **Zero op-name drift** between both API docs and the Go handler surface (19 modules, ~200 ops, checked op-by-op); docs byte-identical and freshness-gated. All real drift lives downstream of the registry (see P0 items 20-22).
- **C-ABI clean**: 9 exports ↔ 9 lookups, no exported-but-unbound, no bound-but-missing; loader covers all 5 native platforms.
- **ADR-0045 claim matches reality** in `backend/pkg/`; no pre-v3 package remnants.
- **All 9 cmd mains live**; no dead CLI helpers.
- **Frontend `lib/` yielded zero verified dead code** beyond the items listed; `dart analyze` shows no `unused_element` in lib. The knowledge graph's weak-connectivity signal was ~90% false positives (missed cross-file/interface/intra-file edges) — every dead-code claim above was confirmed by word-boundary grep, not graph topology.
- `go vet ./...` clean; `dart analyze` clean in `frontend/lib` (2 unused locals in tests).

## Verification debt (suggested targeted tests)
- Feed cursor pagination with same-second cohorts; block/unblock alias symmetry; dispute tag casing; `WithTx` scope touching `TagActivity()`.
- `go build -race` on an engine exercising the subscription re-stand loop.
- Widget tests: import-form submit in backup mode; config screen save-on-failed-load; composer empty-tab publishing.
