# 06: wasm build: no desktop posts, every wss dial fails

Status: done
Blocked by: none

## Question

Browser session logs `WebSocket connection to 'wss://...' failed` for every
relay (offchain.pub, nrl.ceskar.xyz, relay.nostr.net), and no desktop posts
arrive — yet discovery is NOT empty, so some read path works. Determine what
dialer the wasm tier uses (driver_js-era: js WebSocket), what's failing
(mixed content? relay rejecting non-nostr Origin? the gojs valueNew path?),
and whether it's environmental (relays down at that moment) or a real
browser-tier channel break.

## Closeout (2026-10-30)

**Dialer path: no browser-tier channel break.** The js tier compiles the same
`cmd/hyfae_ffi` engine root (`main_js.go`) and reuses `WSSDialer`
(`pkg/v3/network/dialer_wss.go`) → `nostr.RelayConnect` → the coder/websocket
browser build (browser-native WebSocket, no Origin/header control). Nothing
wasm-specific to break; mixed content does not apply (wss from an http(s)
page), and a relay cannot reject by Origin here — go's coder/websocket sends
whatever the browser sends.

**Relay health, measured twice ~40 min apart** (`cmd/relayprobe`, one run each
time per its rate-limit caution):

- `wss://offchain.pub` — nip11 ok, dial 500ms, kind:1 AND the custom kinds
  answered. Healthy.
- `wss://relay.nostr.net` — nip11 ok, dial 200ms, same. Healthy.
- `wss://nrl.ceskar.xyz` — UNREACHABLE both times, from this machine as well
  as the user's browser: nip11 times out, handshake never sends. This is a
  server-side outage, not a client bug.

**The real defect (fixed): a dead boot stand never retried.** When a pump
stand's every relay dial fails — exactly the user's wasm session, whatever
blocked the two healthy relays there — `startEventPump`
(`cmd/hyfae_ffi/engine.go:1067`) logged "…not started … this session" and
stood zero subscriptions, and nothing ever retried: the liveness re-stand
(`pkg/v3/network/subscription_liveness.go`) only covers legs a subscription
STOOD, and every replan trigger (pin, follow, convergence gain) needs a live
relay to fire. A transient boot failure was therefore session-permanent —
poll-only until restart, the same bad-design class as tickets 01–03.

Fix: `standPump` now detects a stand that came up with zero dialed relays and
arms `restandDeadPump(gen, doneRef)` — one `pumpRestandPeriod` (30s) timer,
one replan via the `pumpRestandReplan` seam (production: `replanNetPump`).
If the replanned stand dies the same way, its own failure branch arms the
next wait, so retries chain through the stands; any real replan (pin/follow/
convergence — or the previous retry's own claim) bumps `pumpGen` and disarms
the pending timer. A stand that reached ≥1 relay is untouched: its own legs
re-stand through the liveness ladder. Verified the bootstrap fallback plans
seeds regardless of recorded dial failures (`rankEndpoints`, not
Alive-filtered), so post-heal retries genuinely re-dial.

**Explains all three observed symptoms:**

- "Discovery is not empty": the ring is OPFS-persisted (`dsn_js.go`) from
  earlier working sessions, and the poll/query path dials on demand per
  request — reads can succeed while the standing subscriptions are dead.
- "Wasm doesn't see my desktop posts": the desktop's only configured relay
  was the malformed `wss:/nrl.ceskar.xyz` (ticket 01) at publish time, and
  nrl.ceskar.xyz is down besides — those posts never left the desktop onto
  any relay the wasm build could read. Not a cross-tier bug; resolves once
  the desktop republishes with ticket 01's healed URL onto a live relay.
- "Every wss dial fails" for nrl: real outage (probed twice from here). For
  offchain.pub/relay.nostr.net both probes say healthy NOW — the user's
  all-three failure was either a transient on the relays' side or a
  browser-context block (extension/policy/network); either way the retry
  above turns it from restart-required into self-healing within 30s.

**Pins:** `cmd/hyfae_ffi/pump_restand_test.go` — dead fleet chains replans
until it heals, and then a live subscription stands; a superseding gen claim
disarms the pending retry (no teardown of the fresh stand); a healthy stand
arms nothing. Three runs of the full `cmd/hyfae_ffi` suite clean after the
change (one earlier run flaked on yggdrasil listener teardown noise,
unrelated to this path).

**Gates:** `go test -race -run TestStandPump ./cmd/hyfae_ffi/` green;
`go vet` clean; gofmt applied to the new test file only. Wasm build not
exercised here (no browser in this environment) — the fix is in the shared
engine root that `main_js.go` compiles, and `go build ./cmd/hyfae_ffi/`
plus the harness fakes cover the logic; a live wasm re-check is on the user.

**Open follow-ups:** (a) the user's two healthy-but-failed relays in the
browser session were not reproduced — if the retry still shows dial failures
after this fix, the next instrument is the browser console's close code on
the failing WebSocket; (b) `nrl.ceskar.xyz` outage is the user's server to
revive; (c) partial-stand failure (some subs stood, one REQ refused) still
waits for the next natural replan — polled reads cover it meanwhile; noted
in `restandDeadPump`'s doc comment, deliberately out of scope.
