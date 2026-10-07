# 05 — Makefile targets + Worker + COOP/COEP serving

Status: resolved

## Answer

All four pieces landed and are verified by execution in real Chrome
(headless, CDP):

- `backend/Makefile` `wasm` target: `GOOS=js GOARCH=wasm go build
  -tags nop2p -trimpath -ldflags "-s -w" -o ../frontend/web/hyfae.wasm
  ./cmd/hyfae_ffi` + copies the toolchain's matching wasm_exec.js.
  34.7MB raw trimmed.
- `frontend/web/hyfae_worker.js`: the engine Worker — OPFS pre-open
  (bare-name handles at OPFS root for DSN
  file:hyfae_v3.db?vfs=opfs, + -journal/-wal siblings), wasm_exec +
  hyfae.wasm bootstrap, `_opfs_init(handles)` after go.run (the VFS
  blocks on initReady, so the order is safe), then hy_init with the
  OPFS DSN + persisted mnemonic. A 50ms event pump drains
  hy_poll_event_json and postMessages each event. Message protocol
  {t:"init"|"send"|"shutdown"} / {t:"ready"|"event"|"error"|.
- `frontend/web/hyfae_bridge.js`: main-thread glue installing
  window.hyfaeWorkerBridge — promise API matching the Dart contract
  (hyfae_worker_bridge.dart), IndexedDB identity store (mnemonic read
  at init, new mnemonic persisted after ready; unreadable store is
  warned loudly, persistence failure warns that a reload generates a
  NEW identity).
- `frontend/web/index.html`: bridge script tag before
  flutter_bootstrap.js.
- COOP/COEP: measured BOTH WAYS in Chrome. Under the headered server
  crossOriginIsolated is true and everything works. Under plain HTTP
  (no headers) the engine ALSO boots and serves requests — this
  ncruces/wazero build does not actually need SharedArrayBuffer for
  the single-threaded Worker path, contradicting the danmestas README
 's blanket requirement. Consequences: (a) `flutter run -d chrome
  --wasm` on Flutter's plain dev server should work directly (the
  web/ dir's hyfae.wasm/worker/bridge are served as assets);
  (b) COOP/COEP is still recommended for production serving (skwasm
  renders multithreaded only under crossOriginIsolated) but is not
  a correctness requirement for the engine; (c) per-origin storage:
  different ports are different origins — OPFS/IndexedDB do not
  carry across them (measured: fresh identity on 8901 vs persisted
  one on 8902).

VERIFIED IN CHROME (headless CDP smoke):
- Engine boots in the Worker (OPFS VFS registered, hy_init with
  file:hyfae_v3.db?vfs=opfs).
- Full request round trip from page JS through the real bridge:
  identity.whoami -> pubkey.
- IDENTITY PERSISTENCE: the same restored mnemonic appears in
  hy_init's config across separate Chrome processes.
- DB PERSISTENCE (the waived probe, exercised in our own app):
  profile.set name=persist-probe-marker in phase 1; a fresh Chrome
  process in phase 2 profile.get returns exactly that name. OPFS
  SQLite survives reload.
- Relay dials attempt (wss://relay.damus.io answered 503 from the
  test network; nos.lol/nostr.band time out in the sandbox — network
  environment, not code; the WSS path itself is the same dialer the
  Node probe proved connected).

## Comments

- relay.add CANNOT be used as a persistence marker: it requires the
  relay to actually connect (module behavior, not an OPFS bug) —
  discovered while building the probe; profile.set writes locally
  first and is the right marker.

The user's mid-design request: "when you finish add wasm to makefile and
set the codebase so I can then run flutter and chrome as target".

- Backend Makefile: `wasm` target — `GOOS=js GOARCH=wasm go build -tags
  nop2p -trimpath -ldflags "-s -w" -o ../frontend/web/hyfae.wasm
  ./cmd/hyfae_wasm` plus copying
  `$(go env GOROOT)/lib/wasm/wasm_exec.js` alongside.
- `frontend/web/`: worker bootstrap (`hyfae_worker.js`) that (a) imports
  wasm_exec.js, (b) pre-opens the OPFS sync access handles for
  hyfae_v3.db (+ -wal/-journal suffixes, the danmestas convention) and
  calls `_opfs_init(handles)`, (c) instantiates the Go module, (d)
  bridges main-thread postMessages to hy_init/hy_send_json/
  hy_poll_event_json and back. Also a main-thread `hyfae_glue.js` the
  WasmHyfaeEngine talks to.
- COOP/COEP: `flutter run -d chrome --wasm` uses Flutter's own dev
  server, which does NOT send COOP/COEP by default. Options: (a) run
  `flutter run -d web-server --wasm` with a local proxy adding headers,
  (b) add a `serve` Makefile target running a tiny Go/Caddy static
  server with the headers over `flutter build web --wasm` output,
  (c) check if `flutter run` has a --web-header flag. Whatever works
  with the least moving parts; the user runs chrome as target from
  their normal workflow.
- `flutter run -d chrome --wasm` must reach a first frame with the wasm
  engine (not the mock, not a stub) behind the HyfaeEngine seam.

## Comments

- COOP/COEP + require-corp breaks cross-origin subresource loading
  without CORP headers — for the dev server this only affects external
  images (media). Acceptable for dev; note in ticket 06.
