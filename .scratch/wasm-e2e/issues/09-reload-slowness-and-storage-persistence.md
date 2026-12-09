# 09 — Reload slowness + storage persistence on the browser tier

Type: task
Status: claimed (2026-12-09)

## The report (owner, 2026-12-09)

After reload + login "lot of things are loading too long and it works
weird". Console: `persistent storage DENIED` on every boot, one
`engine init failed: the key is sealed` before the retry, a relay
redial storm (damus/nos.lol/offchain/kyrn/bitcoinhold), `network
backfill: delivered 1005 knowledge events`, and a stream of
`TimeoutException after 0:00:04` + `MissingPluginException`
(battery/connectivity).

## Findings (2026-12-09 live probe, headless Chromium on localhost:8080)

1. **`persistent storage DENIED` is a Chrome heuristic verdict, not a
   quota failure.** Probe: quota 10 GiB, usage 2 KiB, secure context,
   OPFS + IndexedDB both writable — and `navigator.storage.persist()`
   still answers false. Chrome grants persistence on engagement signals
   (installed PWA, notification permission, bookmarks/file access,
   frequent visits); a plain localhost dev page answers DENIED, and
   headless auto-denies notifications, which pins it harder. OPFS and
   IndexedDB keep working (write probes pass, the demo's envelope and
   OPFS db survive); the DENIED line means *evictable under disk
   pressure*, not *broken*. The bridge's log now names the escape
   hatches (PWA install / notification permission) instead of just
   alarming. Keep the recovery phrase regardless — the design already
   says so.
2. **The sealed-key first boot is by design, and the retry that follows
   is the ADR 0044 resume doing its job.** Credential-less probe →
   `locked` → saved sign-in unwrap → boot with the passphrase. The log
   lines read alarming but cost only the unwrap (~ms). The REAL
   slowness is the restore window after boot: `network backfill:
   delivered 1005 knowledge events` — the restore replay holds the
   single SQLite connection (OPFS locking_mode EXCLUSIVE, one conn) for
   seconds, and every 4s-timeout read issued in that window dies.
3. **The 4s TimeoutException spam is EngineHelper.sendRequest callers
   with `retries: 0` whose Riverpod FutureProviders CACHE the
   TimeoutException** (demo-account ticket 07 documented the mechanism;
   only 5 of 34 provider files used retries). Fixed this session:
   `storage_provider` (all storage.* + media.stats), `net_state_provider`
   (the 45s poll), `standing_requests_provider` (15s poll) — retries: 2
   on the idempotent reads.
4. **MissingPluginException storm fixed at the root:** battery_plus /
   connectivity_plus ship no web implementation the app can use;
   `deviceConditionBridgeProvider` now returns early on kIsWeb.
   (data-saver keeps its fail-open zero condition, which is what the
   bridge pushed anyway.)
5. **The relay redial storm (damus, nos.lol, offchain, kyrn,
   bitcoinhold) is the convergence tick's coverage planner working as
   designed** against unreachable hosts — dial failures are liveness's
   domain (RecordDial), the subscription ladder backs off 1s→1m, and
   the AIMD gate punishes NOTICE pressure. No code change; the noise is
   the network being down, not a loop.

## Remaining work

- [ ] The 29 remaining no-retry provider files — triage which are
      screen-mounted reads (same fix) vs fire-and-forget writes (no
      retry wanted).
- [ ] A repeatable e2e pin for the resume flow (this ticket's flow 1
      already covers create+reload twice; add a re-assertion that the
      feed renders within a ceiling after reload — ticket 02's timer).

## Comments

## Update (2026-12-09, second session round)

**White screen after a few relogins — root-caused and fixed.**
`hyfae_bridge.js shutdown()` awaited a `shutdownDone` handshake with no
bound AND never terminated the worker. `hy_shutdown`'s Go teardown
waits on the network pump, whose relay closes stall on dead sockets
(offchain.pub "use of closed network connection" / dial timeouts in
this very log) — so `await _engine.shutdown()` in `_logOut` hung
before `_boot` could swap the engine: white screen. Each logout also
leaked a full wasm runtime + OPFS sync handles; enough of those and
`_opfs_init` starves on the next boot. Fix: 5s bound + `terminate()`
either way (the failed-boot path's own rule).

**Own-profile slow — same window, plus the autoDispose trap.**
`profile.get` fired with `retries: 0` inside the restore-replay
window, and `profileProvider` is `autoDispose`, so Riverpod cached the
TimeoutException per mount: the header stayed on the npub fallback
until a manual reopen. `retries: 2` now; same for `post.boosts`
("Could not load boosts" in the screenshot).

**Name search "handled but nothing arrives" — verified correct.**
The log's `coord: name search handled query="wasmtest1" hits=0` is the
RESPONDER (3e267b8a) reporting its nodes table has no author matching
`wasmtest*`. Its own accounts are named `rrrttt`/`rrrrrr`, and the
asker's search term was `wasmtest*` — a genuine miss, honestly
answered. On a hit the flow is: Have{IDs, Authors, Query} → asker's
RecordHave → fetch handshake → originals ingest → asker re-queries its
own nodes table. To see results: search for a name a reachable peer
actually published (e.g. "rrrttt" from the other account).

**Remaining noise, no action:** the dial storm against
damus/nos.lol/offchain/kyrn/bitcoinhold is the convergence planner
probing unreachable hosts; the ladder's 1s→1m backoff bounds it.

## Update (2026-12-09, third session round)

**Seeded/own media tiles stuck at "unavailable" — third distinct
root cause under this ticket's umbrella: the pinned-row survival
predicate never matched production paths.** `blobfile.IsVolatilePath`
(2026-12-06, the reload fix) recognized only `/hyfae-mem/…` keys — the
js twin's TEMP root — while `storeBlob` keys store rows under
`dataDir/media/<cid>` (`/opfs/media/…` on this tier). After a reload
EVERY real pinned row therefore failed the predicate and was deleted
as corrupt; the row that did show in `storage.media` (the shelf, 736
bytes, "media file is missing or unsupported on this platform") was
the survivor of an adoption race, and the kingfisher/workshop rows
were already gone. Live proof: `media.get` on dee's attachment answers
"no source could supply" with no URL to re-fetch and no holder
outside the seed fabric.

Fix: on the js tier IsVolatilePath now answers true for EVERY path —
the twin answers open/stat/read for any path from the one
process-lifetime map, so nothing blobfile serves outlives the tab
regardless of key shape. New wasmtest pairs pin the store-path shape
(`TestBrowserReload_PinnedRowSurvivesStorePathShape`,
`TestBrowserReload_CacheRowDroppedStorePathShape`); the media +
blobfile wasmtest suites are green.

Residual honesty: a pinned row whose bytes died with the tab and that
has no URL and no reachable holder still renders "unavailable" — the
row survives for a session that CAN re-land bytes (P2P holder or
mirror), which is the design. Bytes-backed blob files (OPFS) remain
the recorded follow-up.

**Search screen: "Search failed: TimeoutException after 0:00:04" —
the 29-provider triage catches this one.** A local full-text walk over
the OPFS store takes real seconds (the direct engine query answers in
~5-15s here); the search screen ran the default 4s with retries: 0,
and the Riverpod state cached the timeout as the screen's answer.
`search_screen.dart` run() now sends `timeout: 20s, retries: 2` — the
idempotent local read; the explicit "Ask the network" button has its
own bounded flow and is NOT covered by this retry (a re-issue would
re-publish the want; the initial run() path carries askNetwork only
when that button drove it). Verified live: "probe" now lists the
content hit + #probe tag in seconds.

**Operator error to note for the harness record:** reassigning
`window.hyfaeWorkerBridge.onEvent` from a probe replaces the app's
event sink (setter-only property) and wedges every subscription until
reload — probes must wrap-and-restore around the CURRENT sink value
in one synchronous window, never restore to a captured-then-stale
reference. Two rounds of this poisoned the session before the clean
reload separated app bugs from instrumentation damage.

## Update (2026-12-09, fourth round — the account-creation window)

**"Sometimes when setting name when creating new account it times
out" — same congestion family, one more uncovered call shape.** The
owner's 17:33 log pins it: account created 17:33:53, a live relay
(primal) delivered the firehose replay — `network backfill: delivered
1042 knowledge events` at 17:34:06 — and the 4s TimeoutException lands
inside that window. The name step's `profile.set` rides
`EngineHelper.sendCommand`, which never got the retries mechanism
`sendQuery` received in the earlier rounds; `command`'s default is
4s/0-retries.

Fixes:

- `EngineHelper.sendCommand` grows `retries`, with the same bare-
  timeout-only contract as sendQuery — and an explicit warning that
  the DEFAULT stays 0 because most commands are not idempotent
  (re-issued post.create posts twice). Only ops whose effect survives
  a second application may opt in.
- `ProfileService.set` opts in (retries: 2): the op is effect-
  idempotent — an upsert of self's nodes row, and the kind-0 it
  publishes carries created_at so a re-push can never outrank a newer
  set (the module's own doc words it "the next SetProfile call is
  this edition's retry"). Covers the name step AND the profile
  editor, its only two callers.
- The recovery-phrase screen's three reads in the same window
  (`identity.reveal`, `identity.whoami`, `identity.exportEncrypted`)
  get retries: 2 — all three are pure reads/derivations (reveal reads
  sealed custody; export is a deterministic function of phrase +
  password). NOT retried: `moderation.declareCompromised` (the
  module's own doc: irreversible by design, no all-clear exists).

`engine_helper_test.dart` green (5/5); analyzer clean on all touched
files.

## Update (2026-12-09, fifth round — the firehose priority, root cause)

**The owner's priority ask: "couldn't we do some kind of priority queue
so the direct asks from user have priority and won't timeout because
backfill?" — implemented, as an ingest-side yield rather than a queue.**

Why not a priority queue: the op queue already admits instantly
(hy_send_json is non-blocking enqueue); the serialization point is the
STORE, not the queue — the js tier's pool is exactly one connection
(OPFS EXCLUSIVE locking), so reordering ops cannot help while an
already-running ingest op holds the connection. What is missing is a
moment for the waiting foreground op to WIN the pool when the current
holder releases. A yield between notes creates exactly that moment at
every note boundary, and the backpressure it adds to ingest is bounded
by the foreground op's own duration.

Mechanism (`cmd/hyfae_ffi/foreground.go`): `foregroundOps` counts
engine Handle calls in flight on the request path — one wrap site in
`handleRequest`, the only producer of UI→engine traffic on every tier.
The two ingest-side delivery loops (the pump's per-note body, the boot
network backfill's deliver loop) call `maybeYieldForForeground()`
between notes: sleep 10 ms while the counter is up, re-check each
pause. Steady-state cost when idle: one atomic load per note.

Tests (`foreground_test.go`, 6/6 green): counter balance under
concurrency, prompt unblock when the op clears, zero cost when idle,
op-raised-mid-sleep visibility, and the no-spin assertion (a paused
loop sleeps, never burns CPU on the worker thread).

**Standing search wants now ring the bell (the search-answer
notification).** The owner's second ask: "add notification to
notification center when we get answer". Backend:
`Backfill.SetSearchWantAnsweredNotifier` fires on the FIRST Have per
(handle, responder) pair — the row's crossing from nobody to somebody;
re-Haves from the same peer and counts from further peers stay
hook-silent. The composition root emits `network.search.wantAnswered`
through the same sinkNotifier path content.requestReady rides
(persisted, deduped, live-forwarded; payload: handle, query, peer).
Frontend: a `_specFor` case renders "Someone is answering: {query}"
with the responder's short npub as preview; a tag-shaped want (no
query) falls back to the generic title. New l10n keys
(notificationsSearchAnswered/Generic), regen run, new
search_answered_notification_test.dart (2/2) plus the existing
notification suites green.

**The standing menu widened to every live want (the owner's first
ask).** The search screen's section previously filtered to the typed
text — which hid exactly the forgotten ask this section exists to
surface. It now lists EVERY live want: the current query's rows first,
the rest under "Other searches still standing", each row keeping the
full shared shape (responders as short npubs, gathered count,
expandable samples — now WITH each sample's author short-npub, the
"answered by whom with what" join). search_screen_test's standing
section test rewritten to pin the new shape (6/6 green);
standing_requests_provider_test unchanged and green (8/8).

Known pre-existing failures NOT from this change (verified by stash):
`TestFulfiller_ServesAWikiRevisionByIDFromARepositoryBackedSource`,
`TestResponseRestorationReattachesMatchingHave`,
`TestBootNetworkBackfill_GrowsTheMapBeyondTheSeeds` (rendezvous host
wiring in the test harness).
