# Spec: fix the live-app regressions and staleness found post-retirement

Status: done
Started: 2026-10-30
Closed: 2026-10-30

## Goal

The first full run of the app after the v2 retirement surfaced a cluster of
live problems. Fix the root causes, not the symptoms; verify each fix with a
test.

## Symptoms reported (user, live desktop + wasm sessions, 2026-10-30)

1. Mangled relay URL `wss:/nrl.ceskar.xyz` (missing slash) dial-loops with
   `context deadline exceeded`; push ingestion stays poll-only, the media
   signaling leg never stands, relay intelligence shows 0 follows reachable.
2. `Discovery ring ingest: begin tx: context deadline exceeded` repeating
   every ~5 s — a writer/reader holds the store beyond the 5 s budget.
3. Cached-media screen doesn't show a just-posted image until app restart;
   adding a relay doesn't appear until restart; "many similar things in UI".
4. Network map shows "Future not complete" (a Dart async error leaks to UI).
5. Feed/post pages render bare npubs — profile picture/username should be
   fetched before rendering posts from that author.
6. wasm build doesn't see desktop posts; every `wss://` connect fails from
   the browser session (offchain.pub, nrl.ceskar.xyz, relay.nostr.net).
7. wasm: RenderFlex overflow (46px) in some screen (Column inside
   MediaQuery/Padding/SafeArea/Align — find and fix).
8. Discovery feed is NOT empty on wasm (so basic read path works there).

## Tickets

- `01-relay-url-normalization.md`
- `02-discovery-ingest-tx-deadline.md`
- `03-ui-staleness-after-mutations.md`
- `04-network-map-future-error.md`
- `05-profile-prefetch-before-posts.md`
- `06-wasm-relay-connectivity.md`
- `07-wasm-renderflex-overflow.md`

## Non-goals

- Hyfsim world rerun (separate validation task once these are green).
