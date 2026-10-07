# 05 — Makefile targets + Worker + COOP/COEP serving

Status: claimed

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
