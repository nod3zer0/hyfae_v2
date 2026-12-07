# wasm-e2e — the browser tier proves itself end to end

**Status:** claimed (2026-12-07)

The browser tier is the platform that breaks the most and is tested the
least: `make wasmtest` runs Go packages under Node (no OPFS, no real
worker, no browser networking), ticket 06's Chrome smoke was a one-off
manual probe, and every live finding since — avatars gone after reload,
P2P burning cooldowns, CORS-blocked images, slow posts — was found by a
human staring at a console. The tier needs a repeatable e2e harness
that runs the REAL built site in a REAL Chromium and asserts the flows
a user actually drives.

## The shape

A driver script (`tool/wasm_e2e.dart` — Dart, so it lives with the
frontend tooling and uses the same package versions) that:

1. builds `frontend/build/web-e2e` (`flutter build web --wasm`), with
   the engine wasm from `make wasm`;
2. serves it over plain `http://localhost:PORT` (a static server —
   same contract as Pages, no COOP/COEP);
3. starts a `localrelay` hub on `ws://127.0.0.1:PORT2` (the same
   in-process relay the hyfsim fabric uses) — the deterministic
   network; no live internet relay in the loop;
4. drives headless Chromium through Puppeteer (or omp's browser tool
   when run interactively) with the seeded flows below;
5. asserts observable outcomes in the page — the app's UI, the worker
   console, and the engine's own ops through `window.hyfaeWorkerBridge`
   (the driver page contract ticket 06 already proved).

## Seeding the network (the determinism problem)

The engine dials `DefaultBootstrapRelays` at boot; the e2e must not
depend on the internet. Two levers, both already in the tree:

- `DisableBootstrapRelays` (engineConfigSpec, engine.go:2532) turns the
  seeds into off-verdicts — a hermetic engine dials nothing.
- The app's relay-add surface (`node_status_screen` →
  `relayListProvider.addRelay` → `relay.add`) commits a relay at
  runtime; the browser tier CAN dial `ws://127.0.0.1:PORT` from an
  `http://localhost` page (mixed-content rules allow localhost).

So the harness config boots with `disableBootstrapRelays: true`, then
the flow itself (or a driver op) adds the local hub as a relay and
waits for the `signaling leg standing relays=[ws://127.0.0.1:…]` log —
that line is the e2e's "network is up" gate.

One gap this exposes and ticket 02 must resolve: the lock screen's
boot path (`WasmHyfaeEngine` → worker init message) has no
`disableBootstrapRelays` plumbing — the worker builds the config
itself. Either the bridge gains a boot flag, or the harness adds the
hub relay and tolerates (asserts, actually) that the bootstrap fleet
fails to dial in a sandboxed run. Decide in 02.

## The flows (what "everything works" means, concretely)

Each is one ticket; each asserts through the page, never through a
script that pokes app state (the browser-tool rule).

1. **Boot + unlock persists across reload** — create account, unlock,
   reload mid-session, unlock again, same pubkey. OPFS + IndexedDB,
   the two persistence planes the whole tier leans on. (Ticket 06's
   smoke did this once by hand; it has never run twice in a row.)
2. **Compose with an image, post lands** — pick a file, submit, the
   post appears in the feed with the image rendered. Covers the
   media.put → post.create → feed round trip AND the
   compose-blocking-time finding: the harness times the submit→visible
   span and asserts a ceiling, so "really long to post" becomes a
   failing test, not a user report.
3. **Avatar survives reload** — upload an avatar, reload, the avatar
   renders after re-unlock. This is the regression test for the
   pinned-row fix (2026-12-06): pre-fix, this flow died on every
   reload; the wasmtest pins the Go half, this pins the whole loop.
4. **Transport settings show resolved defaults** — the media transport
   screen displays cdn.hzrd149.com and the metered TURN list with an
   empty settings table; "off" round-trips. Pins today's
   transport-defaults change end to end (UI → op → OPFS).
5. **CORS-less image renders** — a local static origin serves an image
   with NO Access-Control-Allow-Origin; the feed post referencing it
   renders pixels (the img-element fallback), not a broken-image mark.
6. **P2P media against the local hub** — two browser tabs (or tab +
   driver-side Go peer over the same hub), the holder seeds, the
   fetcher resolves through WebRTC. The wasm P2P tier has NEVER had an
   automated two-party test; the fabric proves the Go half under Node.
   Stretch — the harness must hold two pages against one hub and
   correlate the who-has logs; if the plumbing fights back, the
   fallback is one tab + the driver acting as holder through a second
   engine instance.

## CI

`wasmtest` stays the fast gate (Go semantics, no browser). The e2e
harness is a job in `wasm-pages.yml` run on tags (and manually), after
the web build job reuses its artifact — no rebuild. Chromium headless
is preinstalled on ubuntu runners; `localrelay` binds loopback only.
Failure of the e2e job fails the release: a tier this flaky ships only
when it proves itself.

## Non-goals

- No live-internet relay in any assertion (determinism first).
- No cross-browser matrix: Chromium-only. The tier's own claim is
  Chromium-shaped (OPFS sync handles, WASM SIMD).
- No performance budget beyond ticket 02's timing ceiling; load
  testing is the sim's job.

## Post-spec addition: the outbox (2026-12-07, ticket 02's answer)

The latency finding's fix grew a surface beyond the reorder itself: the
put's mirror fan-out is a background job, and a background job needs a
window. `media_outbox` + `outbox.list/get/retry/cancel` + the settings
screen's Uploads page (pending badge, retry on failed, cancel on
pending) — the reader watches what is in flight and decides its fate,
the same honesty the transport settings brought to the mirror/TURN
defaults. The outbox UI deliberately has no "remove uploaded" button:
uploaded rows are history, and deleting the local blob is the cached
media screen's decision, not the upload tracker's.
