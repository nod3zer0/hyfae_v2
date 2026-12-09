# 01 — Harness skeleton: build, serve, hub, drive

Status: resolved (resolved — the harness builds the site, serves it, stands the hub, drives Chromium; boot flow proved the frame)

## The ticket

`tool/wasm_e2e.dart` boots the whole loop end to end, proving the
plumbing before any flow rides it:

1. `flutter build web --wasm` into `frontend/build/web-e2e`
   (with `make wasm`'s engine artifact in `frontend/web/` first);
2. a static server over `http://localhost:<port>` (Dart
   `HttpServer` + `package:shelf`-free — a 40-line static handler is
   enough; the Pages contract is plain files);
3. a `localrelay` hub — spawn `backend/build/wasm-e2e-relay`, a tiny
   Go main (new: `backend/cmd/relayhub`, ~80 lines wrapping
   `pkg/localrelay.Start("127.0.0.1:0")` + a stdout URL line) that the
   harness runs as a subprocess; reuse beats duplicating khatru
   wiring in Dart;
4. headless Chromium via `package:puppeteer` (pub.dev, CDP over the
   browser the runner has) OR a `--browser-own` mode documented for
   interactive runs;
5. a page driver helper: `goto`, `waitForText`,
   `evaluateWindowBridge(module, op, payload)` — the ticket 06 probe
   path through `window.hyfaeWorkerBridge.send` (its id/status reply
   contract makes every op awaitable from the page world);
6. worker-console capture: the bridge forwards worker logs? — no: the
   page context sees worker logs only via the worker's own console
   plumbing. The harness reads the MAIN page console AND, for engine
   log lines, polls a diagnostics op instead of scraping worker
   stdout. The gate line "media: signaling leg standing" is NOT in the
   main console — assert network-up through `netstate`'s op surface
   instead (find the op; `netstate_host.go` owns it).

## Acceptance

`dart run tool/wasm_e2e.dart --flow boot` drives: page loads, the
app's boot UI reaches the lock/create screen (a `Semantics` label or a
stable widget key must exist to find it — add one if absent),
`evaluateWindowBridge('identity','whoami',{})` answers, and the
localrelay subprocess started and printed its URL. No assertion on
flows yet — this ticket is the frame.

## Non-goals

- No CI wiring yet (ticket 07).
- No flows beyond boot (02+).

## Notes

- `frontend/build/` is gitignored; the harness writes nothing tracked.
- The bridge's `send()` id/status parity (ticket 06 post-resolution)
  is what makes `evaluateWindowBridge` trustworthy — assert a failed
  op rejects, not resolves 0.
