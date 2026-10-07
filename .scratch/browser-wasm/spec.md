# Browser (wasm) tier — finalized design

**Status:** implemented — all six tickets resolved (2026-10-08); see `issues/`

The /grilling design tree concluded (all questions answered; the OPFS
reload-persistence probe was waived by the user — "we can skip that test I
trust the authors" — and was exercised anyway in our own app during ticket
05). This spec is the record of the settled decisions plus the
implementation plan; implementation issues follow under `issues/`.

## Claim shape (Q9)

Narrow graded claim: **the v3 core runs unmodified in a browser, and here
is what that costs** (payload size, missing transports, storage
differences). A broad demo is stretch. The absence of mesh transports in
the browser tier is a *documented tier claim*, not a silent gap — the
honesty rule (tickets 25/35) applies: swarm/P2P operations announce
"P2P not available on this platform" rather than disappearing, and
MockHyfaeEngine never appears in a demo.

## Settled decisions

| Q | Decision |
|---|---|
| Q1 | **(c) The Go engine runs entirely in the browser** — `GOOS=js GOARCH=wasm`, loaded by the Flutter web frontend. Not a thin client, not a local server, not a shared gateway. |
| Q3 | Go straight to **dart2wasm** as the Flutter web target (`flutter build web --wasm`). |
| Q4/Q16 | A working, persistent browser SQL database is required, storing the same data as the PC version (full 30-table schema): **ncruces/go-sqlite3 + danmestas/go-sqlite3-opfs VFS**. |
| Q5 | **Relays over wss suffice** for the browser tier; WebRTC P2P is future work / stretch goal. |
| Q6 | Media upload works in the browser **via Blossom** (CORS verified on blossom.primal.net and cdn.satellite.earth). |
| Q7 | Key custody: **generate in browser + IndexedDB + explicit export/import**. Unencrypted storage is fine for the demo (Q21). NIP-07 browser key plugins are future work — design the identity seam so an external signer is possible. |
| Q14 | HTTPS/TLS on ceskar.xyz is a non-issue per the user; nrl.ceskar.xyz is not the only relay. |
| Q15 | Payload size: "almost any size is acceptable just try to keep it minimal" — measured: Flutter app ~536KB gz + skwasm 1438KB gz; Go core probe 8.7MB raw; + ncruces+OPFS 14MB raw. |
| Q22 | Store the same things as the PC version (full schema), leaving things out only if trivially cheap. |
| Q23 | No migrations during development — schema.sql applied to empty DB is enough. |

## Measured facts (the design's evidence base)

- **Relay connectivity from Go wasm works**: go-nostr → coder/websocket →
  browser WebSocket (`internal/wsjs`) — proven by the /tmp/wstest probe
  connecting to wss://relay.damus.io under Node. Raw TCP is the only thing
  Go wasm's `net` fake can't do; WSS never touches it.
- **modernc.org/sqlite is dead for js/wasm** (build constraints exclude all
  libc files). **mattn/go-sqlite3 compiles but is `static_mock.go` on js** —
  registers the driver, every Open errors: silent runtime failure trap.
- **ncruces/go-sqlite3 + danmestas OPFS VFS compiles clean for js/wasm**
  (14,043,830 bytes probe). Author-trusted per the user's waiver.
- **The Flutter web blocker is exactly 3 app files** importing
  `dart:ffi`/`package:ffi` (hyfae_bindings.dart, hyfae_event_bridge.dart,
  hyfae_loader.dart); `dart:io` imports are tolerated by dart2wasm
  (measured). The `HyfaeEngine` abstract seam (FfiHyfaeEngine +
  MockHyfaeEngine) is the porting mechanism — a WasmHyfaeEngine third
  implementation + conditional imports.
- **30/32 pkg/v3 packages compile for js/wasm**; only modules/standard
  (blank-import manifest) + modules/swarm (v3 wrapper over pkg/swarm) fail
  — both via the existing nop2p stub pattern, which needs extending (the
  v3 swarm module gained OnHostChanged/SwarmHost after the stub was last
  touched; `nop2p` is currently broken on linux too).

## Architecture

```
index.html
  └─ main.dart.js/dart2wasm (Flutter web, skwasm renderer)
       └─ WasmHyfaeEngine (implements HyfaeEngine)
            └─ JS interop over hy_init/hy_send_json/hy_poll_event_json
                 (same names & JSON envelopes as the cgo ABI)
                 └─ Go wasm binary (cmd/hyfae_wasm, syscall/js exports)
                      └─ InitEngine/EnqueueRequest/ShutdownEngine
                           (the same composition root as the FFI shim)
                            └─ v3 engine: modules/standard (nop2p swarm),
                                ncruces+OPFS SQLite store, WSS dialer
```

Same `EngineRequest`/`EngineEvent` JSON envelopes, same module/operation
vocabulary as the PC FFI tier — the frontend's providers don't change,
only the engine implementation behind the HyfaeEngine seam does.

### OPFS worker requirement

The Go wasm binary runs in a dedicated **Worker** (OPFS sync access
handles are Worker-only). The worker pre-opens the SQLite file's sync
access handles and calls `_opfs_init(handles)` before starting Go. The
Flutter UI runs on the main thread and talks to the worker over
postMessage. Serving requires COOP/COEP headers
(`Cross-Origin-Opener-Policy: same-origin`,
`Cross-Origin-Embedder-Policy: require-corp`) for SharedArrayBuffer
(wazero/ncruces uses it). Storage configuration:
`sql.Open("sqlite3", "file:hyfae_v3.db?vfs=opfs")`, `SetMaxOpenConns(1)`,
WAL with `PRAGMA locking_mode=EXCLUSIVE`.

### Identity

`loadOrGenerateIdentity` currently writes a mnemonic to
`os.WriteFile(DataDir/mnemonic.txt, 0o600)` — the browser has no writable
DataDir. Identity persists via the OPFS file (same code path, the VFS
makes the path work) if the path prefix resolves, else IndexedDB via
syscall/js. The seam stays: an external signer (NIP-07) can replace
loadOrGenerateIdentity without touching the composition root.

## Implementation tickets

- **01** — Backend wasm buildability: fix nop2p (v3 swarm module stub
  twin), so `GOOS=js GOARCH=wasm go build -tags nop2p ./pkg/v3/...` is
  green and the linux nop2p build is green again.
- **02** — Storage: ncruces + OPFS driver seam in pkg/v3/repository/sql
  (driver registration by build tag, DSN/pragma handling, schema apply).
- **03** — `cmd/hyfae_wasm`: the syscall/js export layer (hy_init,
  hy_send_json, hy_poll_event_json, hy_free_string, hy_shutdown) over the
  same InitEngine/EnqueueRequest/ShutdownEngine composition root, with
  the wasm-side split of the engine.go swarm wiring.
- **04** — Frontend: WasmHyfaeEngine (third HyfaeEngine implementation)
  + conditional imports cutting dart:ffi out of the web build; bootstrap
  wiring.
- **05** — Makefile + worker + serving: backend wasm build targets, the
  worker.js bootstrap, COOP/COEP dev server, so `flutter run -d chrome
  --wasm` works against the real wasm engine.
- **06** — E2E validation: `flutter build web --wasm` green, headless
  Chrome smoke test (engine init, SQLite persistence across reload,
  relay connect), honesty-rule audit (no mock engine, announced
  unavailability).

Status lives in `issues/NN-*.md` per convention.
