# Map: ui-crash-fixes

## Notes

Three runtime issues reported by the user while testing the app live
on 2026-09-28, against the trust-surfacing and implicit-endorsement
stack: an unhandled async crash from disposed Riverpod refs, follow
operations timing out, and discovery strangers showing empty
profiles.

## Tickets

- [01-disposed-ref-follow-timeout-discovery-profile](issues/01-disposed-ref-follow-timeout-discovery-profile.md)
  — done 2026-09-28: ref.mounted + generation guards on every feed
  controller, follow publish moved off the request path (with the
  created_at and self-echo ingest fixes it forced), and the
  author-scoped reads including discovery rows so a Discovery
  author's profile shows their sampled posts.

- [02-flutter-3443-overlayportal-layout-crash](issues/02-flutter-3443-overlayportal-layout-crash.md)
  — done 2026-12-09: "screen failed to draw" root-caused to upstream
  flutter/flutter#188500 (OverlayPortal reactivation during
  LayoutBuilder layout); fix ships first in 3.46.0-0.1.pre, no 3.44.x
  has it. Local SDK 3.44.3 → 3.47.9 and the four wasm-pages.yml
  flutter-version pins bumped to match.

- [03-mirror-checkpoint-foreground-standdown](issues/03-mirror-checkpoint-foreground-standdown.md)
  — done 2026-12-10: the name-save freeze ("waits before assigning
  nickname") pinned on the mirror's OPFS checkpoint — the third
  holder of the single store connection the foreground-yield couldn't
  see; it now stands down for foreground ops before acquiring.
  Retry adoption finished across the remaining ~25 idempotent read
  call sites; profile.fetch re-issues; new js contract tests pin the
  gate's release and deadline halves.

- [04-checkpoint-copy-blocks-wasm-worker](issues/04-checkpoint-copy-blocks-wasm-worker.md)
  — done 2026-12-10: the 16:29 storm survived gate+retries because the
  checkpoint's whole-file Step(-1) is one synchronous wasm call that
  blocks the worker's event loop — the one holder with no yield window
  (requests cannot even enter to raise the counter; timers expire
  regardless of retry ladders). Copy now steps in 128-page batches
  with a 15ms event-loop breath between; sendRequest gained the retry
  ladder; profile.get reads re-issue; STORE_MIRROR_RUN's dead
  tail-anchor fixed (its contract tests had never actually run).
  Includes the other-database verdict: the same constraints hold for
  every wasm engine; notes-split breaks five FK sites and six joins
  for no starvation win.

- [05-widen-unbounded-in-handler-notification-storm](issues/05-widen-unbounded-in-handler-notification-storm.md)
  — done 2026-12-10 evening: the second storm survived the stepped copy
  because the feed's cold-start widen ran unbounded inside the
  post.feed handler (silent relays at full 10s dialer ceiling x5 tags
  serially, then 100 unsaved-yielded saves), the notification list had
  no index for its sort, and both list screens refreshed per
  notification event. AnswerBudget on the filter, ForegroundYield in
  the widen loops, idx_notifications_list, 500ms refresh debounces.
  Store bench: 100 concurrent reads in 100ms wall — the storm was
  never generic queueing.

- [06-ring-promotion-widen-routing-silent-pin](issues/06-ring-promotion-widen-routing-silent-pin.md)
  — done 2026-12-10 evening: ring rows stay invisible forever because
  SaveNote's upsert never cleared discovered; the widen's relay plan
  fell back to real bootstrap relays because pump legs bypass
  Subscriber.ingest (the only tag-activity recorder); the silent pin
  failures were the ratings-table's missing post_id index making
  interest.set a seconds-long op. SaveNote promotes now; pumpNote
  records the atlas; idx_ratings_post added; pin failures surface a
  snackbar. The widen_saves e2e flow (relayhub -seed fixture) proves
  widen-with-results works AND catches the ticket-04 deadlock on the
  bad variant. Standing-query card duplication: open, next ticket.

- Follow-up (2026-12-10 late): "tags cleared after ~20 seconds" — the
  pin-bench flow (E2E_HUB_SEED=300) measured the pins themselves fast
  (70-140ms even during the ingest burst; TestLoadNotesProbesAreIndexed
  pins all 8 loadNotes subqueries as index seeks). What cleared them:
  the timeout rollbacks reverting to the pre-call snapshot when the
  ladder burned — pins the backend had accepted got silently undone.
  pinTag/pinAll/unpinTag now resync from the backend. Second finding,
  open: the tags REQ's since-cutoff never backfills pre-existing tag
  content (122s replay delivered 0; the ring trickled 37 at ~3.3s/note)
  — the widen fetch with its promotion fix is the backfill path; a
  subscription-time history pull is a separate product decision.

- Bench round 2 (2026-12-10 late): the 300-note replay re-measured
  IDENTICALLY after the pool parse fix — 37/300 in 122s, exactly the
  pump chain's documented 0.3-0.7 notes/sec drain rate (v.mu contention,
  notice_coverage.go's own trace note). Admission snapshot: 8.9ms at
  N=1000 (TestAdmissionCostAtScale); Save 4.9ms/row native. The funnel
  pace is the open ticket, not the pool (its 5x per-row reparsing was
  real dead weight and is fixed — NoteFromRaw, one parse per row in
  both rebuild passes). User-facing note: pins work and persist now;
  tag content arrives via the ring sample + the widen's fetch-on-open,
  NOT via a fast backfill — a subscribe-time history pull remains a
  product decision.

- Bench round 3 (2026-12-10 night): the extended poll (600s) exposed
  the "crawl" as a STALL — held count froze at the ring cap (37) one
  instant in, then nothing. Mechanism: the discovery leg replays the
  hub whole at stand (unbounded REQ, ring writes its 37/author share),
  while the capped legs stand with the pump's since-cutoff
  (now-1min on a fresh watermark) — pre-existing tag content never
  arrives through any standing subscription; the widen fetch on
  feed-open is the only backfill. Fix shipped this round: the coverage
  gate's trust reads ran a FULL wot.Rehydrate per claimant per ingest
  under v.mu (hundreds of synchronous reads; 205us native, bench in
  rehydrate_cost_test.go) — wotTrustEngineCache now shares one engine
  (1s TTL) across the oracle, the notice reader and the ack gate.
  Also: NoteFromRaw single-parse in the pool rebuild (was 5/row).
  Open decision for the owner: subscribe-time tag-history backfill vs
  widen-on-open only.

- 07 (2026-12-10 late): the tag-history backfill's first live run
  (21:31 log) WAS the freeze the user reported — five pins fired five
  concurrent fetch+save bursts on the single connection; every screen
  timed out 4s behind them. Fixed: backfillSem serializes per-tag
  backfills; the save loop yields while foreground ops run + breathes
  10ms between saves (safe on the background path where the foreground
  variant deadlocked); the unwired ticket-04 deadlock seam — which had
  survived a rollback inside committed post.go — removed. Also noted:
  backfills consult real bootstrap relays on a fresh account (empty
  tag-activity map) — bounded but should prefer pins; follow-up.

- 08 (2026-12-10 22:01): the gate minted a fresh account on a full
  device — the picker ended in the create form and an Enter in its
  autofocused passphrase field submitted it. Explicit create/restore
  on a device listing accounts now confirms first; the add flows'
  passphrase field no longer autofocuses. Owner recovery notes in the
  ticket (all twelve accounts intact; the stray 13th removable).

- [09-rollback-stale-snapshot-desync](issues/09-rollback-stale-snapshot-desync.md)
  — done 2026-12-10 ~23:00: the vanish regression's real root — the
  resync doctrine covered only the inventory write. setPlan/remove
  still reverted their ledger to stale snapshots (and reported
  failure for writes the backend took), the inventory-burn paths
  skipped the plan/release leg for landed writes (the orphaned-plan
  resurrect), and rollback writes themselves burned unguarded. All
  now resync + report the backend's truth; MockHyfaeEngine.landThenFail
  replays the timeout-kill shape in tests.

- [10-connection-monopolists](issues/10-connection-monopolists-pool-replan-mirror-journal.md)
  — done 2026-12-11 ~00:30, verified LIVE in a driven Chrome: the
  pool projection demoted off foreground paths (preemptible drain,
  quiet-window stand-down, Provisional freshness bridge);
  interest.set/subscription ops' replans off the op path (the silent
  non-persisting joins' root); temp_store(2) for the js tier (wasm
  has no filesystem); mirror recovery gate (hot-journal rollback +
  quick_check, torn snapshot boots empty). Second round (01:1x) added
  the mirror stand-down bound (the checkpoint was starving behind the
  feed loop — session writes lost on reload), the 8s ingest re-read
  backoff, and the retention backgroundGate. Third round (vromwxnl,
  02:00) bounded the widen inline (1.5s budget, semaphore, 2 tags per
  read, one-shot rehydrate). Residual: home feed still burns its
  ladder with relays down.

- [11-widen-off-op-path-sweep-queue](issues/11-widen-off-op-path-sweep-queue.md)
  — DONE 2026-12-11 ~11:40, verified live in driven Chrome: reads
  never network (tag + author paths); one sweep worker widens queued
  stale sets off the op path and fires post.ingested so the feed
  fills while reading; the enqueuing read's planner plan rides the
  job and is reported to the next read. Debugging finds fixed en
  route: HyfaeModule now returns the receiver (the engine was
  discarding pre-built instances — pre-wired state silently nil),
  json_each removed from the pool queries (its wasm temp-b-tree
  failure left every read provisional forever), the drain got the
  8s debounce + post-op quiet window + SQLITE_BUSY yield-retry.
  post.feed timeouts: zero in the live settled windows. Residual:
  profile/labels/notification burns — separate op family.

- [12-wasm-session-budget](issues/12-wasm-session-budget.md)
  — DONE 2026-12-11 ~12:30: the owner's ingest-budget direction —
  ingestSessionBudget 30 on the wasm tier (native keeps 100), applied
  to the widen queue and the tag-history backfill; newest-first, the
  scroll's wantlist backfill fills older history. Also: the two
  people reads' per-call wot.Rehydrate cached per module instance
  (the recommend provider mounts on every feed build), and ticket
  10's "restore anyway" reverted — a malformed snapshot (killed
  mid-page-write) boots EMPTY; restoring one hangs every note query
  while smaller tables survive (the haunted-account live run). Live
  caveat: the headless test browser has no DNS — its burn counts
  measure the environment, not the app.

- [13-trust-epoch-cache-fetch-batch](issues/13-trust-epoch-cache-fetch-batch.md)
  — DONE 2026-12-11 ~13:40: the 12:59 log's three storms — post.feed
  5.7s (per-read wot.Rehydrate), getContext 500ms x20 per scroll,
  profile.fetch 7-10s x12 in flight. One rehydrated WoT engine per
  trust-write epoch (TrustEpoch scalar probe) shared by every read;
  a scroll burst's per-card profile.fetch coalesced (120ms) into ONE
  command. 18 tests pinned the batch timer's teardown shape; fixed
  at the root (dispose cancels + completes, _notify guards close),
  no assertions changed. Full suite +896 green.

- [14-explicit-widen-rides-queue](issues/14-explicit-widen-rides-queue.md)
  — DONE 2026-12-11 ~14:10: "Home works but the gaming tag view
  loads nothing though Home shows gaming posts." The tag slice's
  build-time open sends widen:true and the backend ran that explicit
  widen INLINE in the read (relay dials + ingest inside the read's
  ladder) — the last reads-never-network violation; the held posts
  timed out behind their own fetch. Both feed paths merge the flag
  into the queue escape; the read answers local-only, the flush
  lands the batch, the quiet re-read fills the screen. Tests updated
  to the flush/merge shape; post suite green x2, full suite +896.

- [15-split-tier-js-mirror](issues/15-split-tier-js-mirror.md)
  — SPEC (awaiting owner greenlight): the only design that removes
  the one-thread ceiling itself. Engine stays authority; a JS-native
  IndexedDB mirror holds the hot read set (profiles, labels,
  engagement, then composed feed rows), read on browser threads —
  genuinely parallel with the worker — patched by the existing event
  stream. Phased P1 (profile/labels/engagement storms) / P2 (feed
  rows) / P3 (delete the obsoleted engine projections). Costs: two
  stores, event-driven consistency, precomposed join payloads.
  SHELF NOTE (ticket 16): the WoT epoch cache removed the read-storm
  families at the root; 15 stays shelved pending the owner's next
  live run.

- [16-wot-epoch-cache-oracle](issues/16-wot-epoch-cache-oracle.md)
  — DONE 2026-12-11 ~16:00: the grill's implementation, proof-first.
  T1/T2 semantic anchors (hand-computed fixtures + six seeded
  invariants); A point reads (GetOpinion/GetScore O(1), ~100x less
  waste); C cold-path halved; the write-COUNTER epoch (wot_epoch)
  fixing ticket 13's delete gap; the shared wot.CachedEngine
  ((epoch, UTC day)) converted every production rehydrate site;
  T3 the differential oracle (cached == fresh Rehydrate after every
  mutation, 12 seeds x 40); T4 invalidation coverage including the
  delete/retract shapes; T5 -race. 12 backend packages green,
  analyze 0, full flutter suite +896, wasm rebuilt. Spec 15 shelved.

- [17-home-wot-ordered-composed-backfill](issues/17-home-wot-ordered-composed-backfill.md)
  — DONE 2026-12-11 ~16:45: "Home fast now, but the gaming tag is
  empty though Home shows gaming posts." Two roots, both owner-named
  regressions: Home's tags branch omitted the rank block (recency
  Home tag posts vs composed slices — the toRankParams doc's own
  regression, second occurrence; pinned by a payload recorder test),
  and the composed page never backfilled outside the pool projection
  (the owner's pool-supplement contract holds within the table, not
  at its boundary; the read's unserved candidates now backfill the
  page in recency order — ADR 0032's full-feed doctrine; pinned by
  stubPoolStore unit test).

- [18-scroll-history-fill](issues/18-scroll-history-fill.md)
  — DONE 2026-12-11 ~17:10: "each tag I open has 0 or 1 post and
  wont load more." The log pair settled the ambiguity: the slice's
  local= 6 is honest (Home's 624 is the seven-tag union + authors
  branch); the 99+ chips are the stale census of the pre-erase store;
  the round-trip probe proves normalization sound. The stop: the
  widen cooldown is the staleness cadence and had no re-queue for the
  older page the scroll asked for — the session budget's "scroll
  fills older history" had no wire to load-more. A load-more read
  now re-enqueues its fetch past its own cursor, cooldown per
  (tag, cursor); plus the duplicated AfterFunc from ticket 14
  removed.

- [19-widen-answer-budget-starved-dial](issues/19-widen-answer-budget-starved-dial.md)
  — DONE 2026-12-11 ~17:30: "news tag still does not load anything."
  The decisive line: `tag history backfill: tag news fetched
  (consulted [])` — the widen ran against a degraded relay set
  (damus 503, nos.lol/nostr.net dial timeouts) and abandoned every
  round before the first event: its filter carried the foreground
  1.5s AnswerBudget while a cold tag's round trip pays a 3s
  handshake + stored page + EOSE. The network layer's own default for
  seeds is 5s and the filter overrode it. Both widen filters now
  carry the 5s budget (worker-side, off the read path), job bound
  10s -> 30s to cover one budgeted round per member plus the burst.
  Foreground budgets untouched.

- [20-backfill-hook-enqueues](issues/20-backfill-hook-enqueues.md)
  — DONE 2026-12-11 ~17:50: "Linux also has empty news, but
  logout/login fixes it." The log: SEVEN backfills "fetched
  (consulted [])" in one second — the subscription hook fired raw
  goroutines at backfillSem (capacity one), six took the abandon and
  were never retried (the hook only fires on new tags); logout/login
  re-fired them with the semaphore free. BackfillTagHistory now
  enqueues into the widen queue (queueWidenForce — the subscription
  is the gate, the cooldown must not swallow the first ask); the
  Pending map is the retry structure. Also aligned the ffi routing
  pins (backend + frontend) to the reads-never-network contract; the
  database-is-locked storm thins with the serialized worker.

- [21-busy-timeout-and-failed-widen-retry](issues/21-busy-timeout-and-failed-widen-retry.md)
  — DONE 2026-12-11 ~18:00: two fixes from the 16:3x Linux log.
  (1) The native DSN never carried _busy_timeout (the doc comment
  claimed it; the parameter was absent) — every writer collision
  surfaced as instant "database is locked" (subscription handlers,
  discovery ring, widen save bursts). Now 10s per connection, the js
  DSN's own backstop. (2) A FAILED widen still stamped LastDone, so
  news's lock-died widen blocked its tag for the 5-minute cooldown —
  the empty-news-after-relogin shape. The worker now marks the job
  failed and skips the stamp; the next enqueue runs immediately.

- [22-admission-gate](issues/22-admission-gate.md)
  — DONE 2026-12-11 ~18:20: the owner's "kill blocking requests,
  prioritize the newest ask." Admission cap 8 on concurrent
  foreground ops (CAS loop; the -race gate test caught the first
  version's Load-then-Add race admitting 14); a waiter held past the
  3s reap age answers "engine busy: queue full" itself (kill the
  WAITER, never the executor); foregroundOps is now the EXECUTING
  count, so queued waiters no longer pause the ingest yield loops
  (the 16:31 fg=47 shape, inverted); QueueFullException on the Dart
  side passes both retry ladders untouched. Gate tests -race clean,
  triple-run stable; full flutter suite +897 all passed; wasm
  rebuilt.

- [23-fresh-boot-schema-census-idle-storm](issues/23-fresh-boot-schema-census-idle-storm.md)
  — DONE 2026-12-11 ~19:00: the perf-measurement run's three finds.
  (a) fresh-boot search "no such table: nodes" — core-tables
  verification in finishStore after schema+FTS, re-run both on miss,
  fatal on second failure (the snapshot itself verified clean; the
  gap was the live boot's in-memory state, and the verifier caught
  that notes_fts lives OUTSIDE schema.sql). (b) tag census showed
  zeros mid-session — it now watches the ingest signal and re-runs
  per tick. (c) the idle retry storm (~100% core at idle, 26
  timeouts/30s): postLabels per-card full read switched to the
  batched cache; notification.list leading+trailing debounce with a
  2s floor; trending census a 30s cache aged by the ingest signal.
  (d) ARCHIVED OPEN: the unlock bounce-back (account gate returns to
  the devices screen ~25s after unlock, no engine error, reproducible)
  — next session's first item. Resource numbers in the ticket.

- **24-empty-store-canary** (`issues/24-empty-store-canary.md`): the
  "saved posts / network map / evaluations load forever" report's root —
  the OPFS handle race booting a schemaless store that then errored
  once a second forever. Fixed three ways: the worker retries handle
  acquisition; the mirror beat canaries the live schema and recovers
  by re-running the boot sequence + restoring the snapshot; the three
  broken screens adopted the shared AsyncScreenView contract (loading,
  error+Retry, empty) so no read-backed screen can ship the
  spinner-forever shape by omission. Canary tests 4/4 under Node;
  wasmtest all PASS; full suite +898 all passed; wasm rebuilt,
  e2e pair identical.
