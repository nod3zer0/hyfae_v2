# 06 — web seed seam: the demo row on the browser tier

Type: task
Status: resolved
Blocked by: 04

## Body

Ticket 04 hid the demo row on web in one move
(`account_store_web.dart`: `demoAccountAvailable() => false`) because the
seed seam shipped native-only (`hy_demo_seed` is `//go:build !js`).
Owner asked for the web seam too — partly as a probe: a seeded store
booting in the browser may surface bugs the native click-through cannot.

**What the browser tier's plumbing allows (all verified in code):**

- `hy_demo_seed` must become two JS globals on the same wasm build,
  staged exactly like `hy_prepare_account`/`hy_init`: the OPFS sync
  access handles must be pre-opened main-thread-free between two Go
  calls, and `_opfs_init` closes a channel exactly once per runtime
  (danmestas api.go:73 `close(initReady)`).
- The seed therefore runs in a **dedicated one-shot worker** the bridge
  spawns, uses, and terminates; the engine worker and its single
  `_opfs_init` stay untouched. Worker death releases the OPFS handles,
  so the boot that follows opens them fresh.
- Browser wasm has NO filesystem (`wasm_exec.js` ships an all-ENOSYS
  `fs` shim). `pkg/v3/demoseed` needs two seams: the store DSN (demo
  persona: `file:hyfae_v3-<pubkey8>.db?vfs=opfs`; the seven scripted
  personas: private in-memory DSNs — seed-scratch either way, only the
  demo store survives) and the dir-create (no-op under js). Verified:
  the package compiles under `GOOS=js GOARCH=wasm -tags nop2p`.

**Moves:**

1. `pkg/v3/demoseed/world.go`: route the store open through a
   package-level `storeDSNFor` var and mkdir through `mkdirDataDir`,
   and write `swarm.enabled=false` onto the persona's OWN open store
   instead of hyfsim's separate pre-seed open (a fresh in-memory DB
   dies with its pool, so the two-open shape cannot work under js;
   natively the effect is identical). Swarm-flag rationale comment
   moves with it.
2. `cmd/hyfae_ffi/demo_seed_shared.go` (untagged): `demoPassphrase`,
   `demoDisplayName`, `demoSeedResponse`, `findSlot`, and
   `markBornPurged(dsn)` extracted from `demo_seed.go` unchanged except
   the marker now takes the DSN/string the caller already computes.
3. `cmd/hyfae_ffi/demo_seed_js.go` (`//go:build js`): `hy_demo_seed_prepare`
   (slots + force in; findSlot refusal policy identical to native, so a
   demo-keyed slot held by a real account is still untouchable; idempotent
   `reseeded:false` answer; seals the pinned mnemonic under the public
   passphrase and returns the envelope packet) and `hy_demo_seed_run`
   (js store seams assigned, `demoseed.Seed`, born-purged marker,
   counters out). Same error-in-JSON contract as ticket 03's export.
4. `frontend/web/hyfae_worker.js`: `{t:"demoSeed", force, slots, base}`
   — bootWasm, prepared = prepare(…), on reseeded delete the old OPFS
   files (`removeEntry`, no handles open yet in this fresh worker),
   open handles, `_opfs_init` (before run — the VFS blocks its Open on
   initReady and JS is single-threaded, so run-then-init would
   deadlock), run, reply `{t:"demoSeeded", …}`.
5. `frontend/web/hyfae_bridge.js`: `demoSeedAvailable` getter (constant
   true — the bridge and wasm are one build; a mismatched stale pair
   answers `{unavailable:true}` instead of hanging) and `demoSeed(force)`:
   one-shot worker, slots read from IndexedDB for the refusal policy,
   on success merge the slot record (`mode:"demo"`, name, envelope) so
   the picker lists it, on failure delete any half-written record, then
   terminate the seed worker.
6. `frontend/lib`: `hyfae_worker_bridge.dart` gains the two externals;
   `account_store_web.dart` implements both seam bodies
   (`seedDemoAccount` parses the same outcome shape as the native
   tier). `account_store_seam.dart` doc lines that said "no seam on
   web" get corrected. The gate itself needs nothing: it already flows
   through the seam variables.

**Verification:**

- `go build ./...` and `GOOS=js GOARCH=wasm go build -tags nop2p ./cmd/hyfae_ffi`
  (the js compile is the portability gate; demoseed was compile-probed
  2026-11-03, green).
- `go test ./pkg/v3/demoseed/ ./cmd/hyfae_ffi/` output to a file,
  native, green after the world.go refactor (determinism/clock/counter
  pins must not move).
- `make wasm`, then the manual browser run: `flutter run` web tier →
  picker shows "Try the demo" → seed → boot → click through the spec
  surfaces (feed ordering, check card, community notes, labels, reposts,
  fan-in, Corrections, wiki revisions, notifications, DM, network map,
  diagnostics honest-empty) → long-press reset → reload lists the demo
  slot. THIS run is the hidden-error probe the owner asked for.
- Known non-goal: widget tests cannot exercise the web seam (the bridge
  is absent under `flutter test`; the gate's tests stage the seam
  variables). Recorded here so a reviewer does not ask for one.

## Comments

- 2026-11-03: opened on owner's "do the web seam also, it may as
  benefit show us also some errors hidden there".

## Answer

Implemented 2026-11-03 along the planned moves, with two shapes that
came out of the plumbing rather than the plan.

**The js seam is two globals, not one rewrite.** `hy_demo_seed_prepare`
(demo_seed_js.go) does the account half entirely in memory: pinned
mnemonic, findSlot's refusal policy against the IndexedDB slot list the
bridge passes in, seal under the public passphrase, return the envelope
packet. `hy_demo_seed_run` does the store half and must run between the
OPFS pre-open and nothing else — the danmestas VFS blocks its Open on
initReady, so run-then-`_opfs_init` would park Go while JS waits for
the same call to return: an order documented in the worker code rather
than just known. `demo_seed_shared.go` (untagged) holds what both
tiers compute; `demo_seed.go` shed those halves without changing a
behaviour (native tests green before and after, counters pinned).

**demoseed's os coupling is two package vars now** (world.go):
`storeDSNFor`/`mkdirDataDir`, with `StoreSeams`/`RestoreStoreSeams` as
the exported dance the js binary performs around Seed. The scripted
personas seed into private in-memory databases — each pool holds one
connection, so each persona gets its own store from the identical
`file::memory:` URI — and only the demo persona's DSN names the OPFS
file the boot will open. This moved the swarm-flag write onto the
persona's own open store: hyfsim's separate pre-seed open cannot work
against a database that dies with its pool.

**The discovery that shaped the design:** the danmestas `_opfs_init`
closes a channel once per runtime (api.go:73), which is
why the seed runs in a dedicated one-shot worker the bridge spawns and
terminates — a resident engine worker that already registered handles
for one account can never host a seed for the demo's file, and must
not. The flip side is a known edge, recorded rather than chased: the
bridge's shutdown path orphans (never terminates) the booted worker,
so an in-page logout-then-reset of the demo could hit OPFS sync-access
handle exclusivity, answered as an ordinary seed failure; a reload
clears it. The same shape already exists for an in-page re-boot after
logout, so this ticket adds no new exposure.

Verification: `go build ./...` + `GOOS=js GOARCH=wasm go build -tags
nop2p ./cmd/hyfae_ffi` green (both tiers compile with demoseed
imported); `go test ./pkg/v3/demoseed/ ./cmd/hyfae_ffi/` green
(4.4s/16.9s); go vet + gofmt clean on touched files (pre-existing
unformatted cmd/hyfae_ffi files left alone per repo doctrine);
`node --check` on both web assets; `make wasm` rebuilt the engine;
the two picker widget suites (12 tests) green; `dart analyze` zero
errors. The browser click-through that proves the seeded store boots
on the web tier — the hidden-error hunt this ticket exists for — was owed
at implementation time. The completed walk and reset are recorded below.

### Browser acceptance, 2026-11-07

The actual `flutter run -d web-server` app was driven in Chrome against
an isolated persistent profile and only its disposable seeded identity.
The boot log confirms `disableBootstrapRelays: true` and the OPFS
demo-store DSN. These were read-only content checks: no rating, vote,
flag, attachment, post, or message was submitted. PNGs were inspected,
not just captured. The job-local evidence directory is
`/home/nod3zer0/.claude/jobs/f088dc94/tmp/`; these artifacts are not
committed assets.

Verified surfaces:

- Feed and both article tabs: `demo-feed.png`,
  `demo-wiki-discover.png`, and `demo-wiki-mine.png`. Discover has four
  titled articles with bodies; My Articles contains exactly the demo's
  authored article and its body.
- Ratings and checked content: `demo-post-rating.png`,
  `demo-showcase-check.png`, `demo-showcase-context.png`,
  `demo-foraging-check.png`, and `demo-foraging-context.png`. The
  showcase Improve sheet contains the demo's Substrate pasteurization
  attachment under Yours. The foraging Improve sheet contains another
  person's Identifying chicken of the woods attachment. The earlier
  `demo-community-notes.png` is an honest empty sheet for a different
  post and is not counted as seeded-note acceptance.
- Moderation/reposts and fan-in: `demo-feed-deep.png` shows the Gus
  spam prompt with two flags and a nonzero repost count; the showcase
  check card carries two reposts. Opening the post-mention notification
  reached a populated Faye thread with a reply and the related-post
  fan-in cards (`demo-fan-in-thread.png`).
- Corrections and wiki revisions: `demo-profile-corrections.png` shows
  the disagreement on the bleach post; `demo-wiki-revisions.png` shows
  two Substrate pasteurization revisions.
- Seven notification events and the complete two-sided DM:
  `demo-notifications.png` and `demo-dm-conversation.png`. The DM has
  both the incoming question and the demo reply.
- Network map and matrix: `demo-network-map.png` renders four friends,
  You, and the five configured relays. `demo-network-expertise.png`
  uses the actual radio control and renders varied expertise cells.
- Diagnostics: `demo-diagnostics.png` and
  `demo-diagnostics-scrolled.png` report the configured relays as
  disabled, zero connected relays, and no pending wants. Its entries
  include the initial two-account selection refusal and five identity
  boot acknowledgements; it is not an empty diagnostics history. These
  are not the four-second context-query failures from ticket 07.

The completed surface/content/context logs contain no
`TimeoutException`, `queue full`, or `dropping` messages. The original
startup ambiguity is explicitly visible rather than mistaken for a
healthy relay connection: the picker then boots the demo with live
relays disabled.

**Reset/reload verified.** Four executions of `reset_demo_only.js` were
stopped before launch by the command-permission classifier; a later
execution actually ran. It held only the disposable Demo Explorer row,
captured the demo-only reset confirmation (`demo-reset-confirmation.png`),
confirmed Reset, and rendered a fresh seeded feed
(`demo-reset-fresh-feed.png`). It then reloaded the app and displayed the
picker (`demo-reset-reloaded-picker.png`). The other isolated account was
retained.

The first driver's `getByText('Demo Explorer')` locator returned zero even
though the row was visible and its geometry and semantics ancestry had
passed the click-target check. Consequently `demo-reset-result.json`
reports the driver's assertion failure, not an OPFS failure. A separate
follow-up did not reset again: it inspected the app's public
account-prepare configurations, clicked the persisted demo row, and
matched the opened account's public key to that stored slot.
`demo-resume-reload-result.json` records `demoSlotsAfterReload: 1`,
`reopenedStoredDemo: true`, `demoSlotsAfterOpen: 1`,
`disableBootstrapRelays: true`, `reloadedDemoBooted: true`, and
`stalls: []`. The resulting populated feed is visible in
`demo-reset-reloaded-feed.png`; its older post ages distinguish this
reopening of the persisted store from another reseed. Neither reset log
contains a tracked context-query timeout or queue-drop signature.
