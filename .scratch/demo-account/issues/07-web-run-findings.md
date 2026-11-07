Status: resolved

## Original implementation answer

All three findings were fixed in code; their browser verification is recorded below.

**Finding A (4s timeouts) — fixed client-side, two moves:**
- `EngineHelper.sendQuery` gained a `retries` parameter
  (engine_helper.dart): retries only on a bare `TimeoutException`
  (the dropped-event/congestion-burst case), never on error events or
  refused sends; read queries only (idempotent). Wired
  `retries: 2` into the five failing call sites
  (post_labels_provider, community_note_provider,
  post_wiki_context_provider, network_graph_provider, the three reads
  in twitter_post_screen's `_fetchPostAndReplies`) — three x 4s
  windows each, all store-local on the engine, so asking again can
  only help, never hang.
- `disableBootstrapRelays: true` is wired end-to-end (BootRequest →
  toJson → wasm init chain through hyfae_bridge.js/hyfae_worker.js →
  the Go config field) and set on BOTH demo boot paths in
  account_gate.dart. This is the zero-moving-parts form of the
  owner's dummy-relay proposal: instead of standing up a fake relay
  for the engine to talk to, the boot tells it upfront that the
  seeded world has no relays (engine.go pre-seeds off-verdicts for
  the bootstrap seeds, cutting the futile 3-10s dead dials the boot
  fetch legs and feed widens would otherwise pay). Bridge drop-path
  logging needed no change — the pre-sink buffer already logs
  (hyfae_bridge.js:469-476).

**Finding B (empty wiki) — seeded, per the recorded delta:** three new
`wiki.publish` acts appended at the end of day -14 (scenario.go): demo
authors "Oysters on spent coffee grounds" (fills My Articles — the
library's authored section), fay authors "Brining king oysters"
(fermentation), dee authors "Identifying chicken of the woods"
(foraging). New `TestSeededWikiFillsHomeSurfaces` pins: library
authored = exactly the demo's article with a body, trending = the four
articles each with title+content (order deliberately NOT asserted:
same-second wall stamps tie; that's the secondary item worth a
separate look — trending can make the never-rated-authored row read
as red 0.0/5, and latest-revision picks can disagree). Constants
coffeeDTag/brineDTag/chickenDTag live next to pasteDTag.

**Finding C (flat radars) — seeded, with one deviation from the
recorded proposal:** the day-0 block now rates dee's foraging at 0.55
vs fermentation at 0.9, fay's posts at 0.95 vs 0.3, and art's new
substrate-only post at 0.45 (its cultivation cell keeps only the day
-10 0.9), plus a fresh demo foraging post rated by dee for the second
own-profile axis. Deviation: the proposal said rate dee's EXISTING
foraging post (`@by:dee#0`) — the first test run showed that stated
row shadows the repost-derived history row the chicken find carries
(one history row per post, stated beats derived; 8 rows collapsed to
7). dee instead posts a SECOND foraging post (day -2, "Back to the
old oak") that takes the 0.55; the chicken find stays unrated so the
repost-provenance pin survives. All new refs are indexed
(`@by:dee#1`, `#2`, `@by:fay#0`, `#1`, `@by:art#1`, `@by:demo#1`)
because bare refs retarget to the author's newest; every new create
is appended after the last bare ref of that author. The day-10
setTrusts stay: dee/cultivation 0.9 still gates dee's fan-in leg,
and the fn:fact-checking pair keeps the community-note votes
counting (the fay/cultivation 0.6 is knowingly clobbered by the
day-0 0.3 rating — the friend-vs-followee split only sharpens;
dee 0.9 vs fay ~0.3, both still above the negligible gate).

Pins updated for the four new posts (feedRows 7 -> 11, notifications
7 -> 8) and the new rows: seed_counters_test (both, plus the FFI
seam's three feedRows assertions in cmd/hyfae_ffi/demo_seed_test.go),
seed_history_test (3 -> 8), seed_helpers gains postByTag and
postByExcerpt (feedPost now carries the note's prose) because the
trust-ordered feed keys multi-post authors ambiguously — dee's
chicken find is excerpt-keyed since dee now has two foraging posts.
seed_clock_test's self-cast fresh row moved off fay's brine post
(which the scenario now rates) to gus's never-rated spam post, else
the blended mass would break the exact-lean decay comparison.
`go vet` clean; demoseed suite + both FFI seed tests green; wasm
rebuilt.

Still open (recorded, not this ticket): trending/order tie-stamps and
the red-0.0/5-for-unrated rendering; the UI-axes-only-from-rated-tags
product question. At that point, verification was still owed: one browser
click-through showing timeouts gone, wiki tabs populated, and friends-tab
radars split. The completed verification is in the answer below.

## Body

The manual browser click-through owed by ticket 06 happened 2026-11-03.
The seed itself proved out end-to-end on the web tier: "Try the demo"
seeded in the one-shot worker, the bridge wrote the `mode:"demo"` slot,
the boot spoke `file:hyfae_v3-<pubkey8>.db?vfs=opfs`, and the feed
rendered. The run surfaced three real findings plus noise:

**Finding A — every context-style engine query dies at exactly 4 s.**
`TimeoutException after 0:00:04.000000: Future not completed` out of
`EngineHelper.sendRequest` for `postLabelsProvider`,
`CommunityNotesController.refresh`, `postWikiContextProvider`,
`_TwitterPostScreenState._fetchPostAndReplies`, and
`NetworkGraphController._refresh` — while the feed list itself loads
(those providers mount from rendered `TwitterPostCard`s). The console
shows one `WebSocket connection to 'wss://offchain.pub/' failed` from
inside the wasm worker. Hypothesis (both mine and the owner's): these
handlers attempt a live fetch (want-list / relay hydration) against
relays that do not exist for the seeded world, and the stall absorbs
the 4 s budget instead of answering from the local store.

ROOT CAUSE (empirical): the fetch-stall hypothesis is DISPROVEN. A
Node probe ran the freshly built wasm against the real seeded OPFS
demo store: all five failing handlers are verified store-only (each
read line-by-line; only Reydrate/Store queries inside) and answer in
27-231 ms with bootstrap relays enabled AND disabled; an empty-store
baseline is <90 ms. The only hard 4-second agent is the one-shot
timer in EngineHelper.sendRequest (engine_helper.dart:42/:91, no
retry, listener detaches on timeout, Riverpod caches the
TimeoutException permanently per provider instance). So failures =
result events reaching Dart late (boot-window congestion: 3
fire-and-forget boot fetch legs holding 3-10 s relay budgets +
warm-ups on the single wasm thread and the single SQLite conn) or
dropped (Go event queue cap 1024, logs "Event queue full, dropping
event"; bridge buffer cap 500, drops SILENTLY — hyfae_bridge.js:469).
The run's shape — early feed query succeeded, everything later failed
permanently, across screens — fits a drop better than a 4-5 s answer.
Fix vector: retry-once (covers congestion AND one dropped event) at
the five read call sites (sendQuery already takes a timeout param);
disableBootstrapRelays:true on the demo boot to cut the useless boot
dials; bridge drop logging made visible. The owner's dummy-relay
option is REJECTED for this failure: no failing handler ever asks a
relay, so no relay could change the answer.

**Finding B — wiki articles mostly empty.** RESOLVED to seed sparsity,
not a pipeline bug: the scenario publishes exactly ONE article (bee,
two revisions, one attach, one library row). My Articles is empty by
construction (demo authors zero), Discover/Saved show that single card,
tag feeds only have cultivation/substrate rows. Wiki bodies are kind
8818 inline in `evt.Content` — no lazy body fetch exists, and the
seed test asserts both revisions with content through the same
`wiki.listRevisions` dispatch the app uses. Fix is scenario-side: ~3
more `wiki.publish` acts (one authored by demo — fills My Articles;
one fay/fermentation; one dee/foraging — so the post-tag feeds aren't
empty). Secondary items found in passing: revision "latest" picks are
wall-clock tie-dependent (both publishes stamp `nostr.Now()` in the
same second; trending cards and the detail view can disagree), and
Discover renders a red 0.0/5 for the never-rated author instead of
"unrated" (COALESCE to 0 in ListWikiArticleTrending), which makes the
single row read broken.

**Finding C — friends-tab per-tag trust cells are flat.** RESOLVED to
seed under-diversification, computation correct: a `rating.rate` writes
the same evidence under EVERY tag of the rated post (rating.go
900-931), so art's single 2-tag (cultivation+substrate) post injects
byte-identical cells under both tags at every fusion layer; the W=2
prior then compresses thin evidence into a ~0.5-0.65 band where the
only gate difference (substrate admits no setTrust peer) is invisible
at UI precision. dee's 0.9/0.6 cultivation setTrust rows are invisible
entirely because UI axes derive ONLY from tags of posts the demo rated
— no dee post carries cultivation; dee's radar has the single foraging
axis. fay has zero axes (demo never rated a fay post). Fix is
scenario-side, new-acts-appended-only (bare @by: refs retarget to the
newest post, and rating.rate absolute-sets the author cell so
setTrust/rated tags must stay disjoint): rate dee's foraging post at
0.55 plus a NEW dee fermentation post at 0.9 (two visibly split axes);
rate fay's two existing posts at opposite leans 0.95 vs 0.3 (empty →
lopsided radar); a substrate setTrust on fay (or a new single-tag art
post rated low by a gated-in fay) so art's twin tags finally diverge;
dee rates a new demo foraging post for a second own-profile axis. No
frontend change, though the axes never include setTrust-only tags at
all — a separate product question, flagged not fixed.

**Noise, ruled out:** `persistent storage DENIED` (browser policy);
`Nostr Devtools active!` / `Scraping links… Found 0 feeds` /
extension-sounding `init working` / `parseQR not found` lines (browser
extensions — grepped: no `parseQR` or "init working" string exists in
frontend/lib or frontend/web); the `legacy p2p migration failed (…)` line
(the fix landed in `zttmrnnt` but the wasm still predates it at run
time; `make wasm` rerun underway); the post-boot
`engine init failed: the key is sealed; a passphrase is needed` line
(the designed credential-less held-logout boot before the slot list
answered, not a demo-path error).

## Comments

- 2026-11-03: opened from the owner's first manual web run of ticket 06
  ("Articles in wiki are mostly empty … trust values are same in those
  tags … run some dummy relay"). Three read-only explorations launched
  in parallel (fetch-stall root cause, wiki surfaces, per-tag trust
  data flow); answers fold in here.

## Answer

### Browser verification, 2026-11-07

All three findings are therefore verified in the current app, in an
isolated Chrome profile using only the disposable seeded account. PNG
screenshots were inspected, and the console logs were checked for the
specific failure signatures rather than treating a successful DOM tap
as acceptance.

**Finding A:** the five relevant read paths were exercised through the
actual screens. Post labels appeared on the seeded spam row
(`demo-feed-deep.png`); wiki contexts appeared in both seeded Improve
sheets (`demo-showcase-context.png`, `demo-foraging-context.png`); the
network graph and its expertise matrix opened (`demo-network-map.png`,
`demo-network-expertise.png`); and the post-mention notification opened
a populated thread with a reply (`demo-fan-in-thread.png`). The initial
basic feed/wiki/friends walk also remained populated on navigation.
The completed `demo-friends-console.log`, `demo-surfaces-console.log`,
`demo-content-console.log`, and `demo-contexts-console.log` contain no
`TimeoutException`, `queue full`, or `dropping` messages. The demo boot
log confirms `disableBootstrapRelays: true`. The account-picker refusal
and identity boot acknowledgements shown by Diagnostics are recorded
separately; they are not being reported as context-query timeouts.

**Finding B:** Discover has four articles, every one with its title and
body (`demo-wiki-discover.png` and `demo-wiki-discover-repeat.png`). My
Articles has exactly the demo-authored Oysters on spent coffee grounds
article, with its body (`demo-wiki-mine.png`).

**Finding C:** Dana's three foraging/fermentation/preservation axes and
Faye's three cultivation/fermentation/substrate axes have distinct
network and own-rating polygons. Ari has only the substrate/cultivation
axes: the display is correctly a two-axis line, not a claimed third
polygonal radar. Artifacts: `demo-friend-dana-reputation.png`,
`demo-friend-faye-reputation.png`, and
`demo-friend-ari-reputation.png`. The current expertise matrix also
shows non-flat cells across the four people.

All artifacts above are in the job-local directory
`/home/nod3zer0/.claude/jobs/f088dc94/tmp/`; they are not committed
assets. The related post-card, community-note-in-Improve, label/repost,
fan-in, Corrections, revision, notification, DM, map, and Diagnostics
checks are recorded in ticket 06. Reset/reload belongs to ticket 06 and
is not part of this resolution. At that time it remained untested because
the local command-permission classifier timed out before every launch;
it has since passed and is recorded in ticket 06.

The separately recorded trending/timestamp ties, red 0.0/5 for a
never-rated article, and the question of setTrust-only expertise axes
remain open product questions. This run does not silently resolve any
of them.
