# 06 — E2E validation + honesty audit

Status: resolved

Everything below verified against the REAL built site (`flutter build web --wasm`
output, served over plain HTTP, headless Chrome via CDP), not just compilation.

## Build + smoke

- `flutter build web --wasm` green (ticket 04 removed the dart:ffi blocker; re-run
  green here after the ticket-06 changes below).
- Headless Chrome smoke (CDP, page-target evaluate through the real
  `window.hyfaeWorkerBridge`):
  - engine init completes (worker console shows the full init log);
  - request round trips: `profile.set` -> result `{"published":true}` (phase 1),
    `identity.whoami` + `profile.get` -> the persisted profile back (phase 2);
  - SQLite persists across a cold restart: `profile.set` name=
    `persist-probe-marker` in a fresh Chrome process's phase 1, a different
    process's phase 2 reads it back exactly — OPFS SQLite, exercised in our
    own app (the waived author-harness probe);
  - identity persists across processes (same IndexedDB-restored mnemonic,
    same pubkey from whoami);
  - relay connect visible in worker logs (`wss://relay.damus.io` handshake
    attempt; the 503 was the relay's answer, not a client failure).

## Honesty audit

- **MockHyfaeEngine absent from the web runtime path, proven behaviorally**:
  the mock cannot write OPFS SQLite or restore an IndexedDB mnemonic across
  separate Chrome processes — both persistence probes returning real data is
  the proof. (Statically: `engine_factory_web.dart` never mentions it; the
  fallback only exists in bootstrap.dart behind a loud log + usingMockEngine
  flag.)
- **Swarm announces unavailability in-band** (probed against the real build):
  `status` -> `{"message":"P2P not available on this platform","p2p":false,
  "running":false}`; `peers.list` -> `[]` (not an unknown-module error);
  unknown ops -> explicit engine error. No 404-shaped frontend failure.
- **Mnemonic redaction fix** (found by this audit): `hy_init`'s log used to
  print the raw config JSON — including the worker-passed mnemonic — breaking
  identity_js.go's "never logged" contract. `main_js.go` now logs through
  `redactedConfigJSON` (parses via `engineConfigSpec`, blanks Mnemonic,
  re-marshals — structure-aware, so a future config field cannot slip through
  unredacted; unparseable configs log `<unparseable>`). Verified in Chrome:
  the phase-2 log shows `"mnemonic":""` while the real (non-empty) mnemonic
  still restores the same identity. The JS side (worker/bridge) was audited
  too: clean — the mnemonic travels only postMessage/IndexedDB, never a
  console.
- **Tier claim + measured costs recorded** in
  `.scratch/thesis-assignment/evidence.md` ("Browser (wasm) tier" section,
  under beyond-graded-scope): 34.7 MB trimmed binary, P2P absent with the
  honesty-rule announcement, polling event delivery, OPFS seam, and the
  measured COOP/COEP correction (engine works without crossOriginIsolated;
  only skwasm multithreaded rendering wants the headers).

## Final sweep

- Backend: default build + full `./...` suite green; `nop2p` green over the
  wasm tier's actual scope (`./pkg/v3/...` + `./cmd/hyfae_ffi/...` build and
  test). NOTE: full-tree `nop2p ./...` fails in the LEGACY pre-v3 tree
  (`pkg/media`'s `swarm.NewSQLiteBlockstore`, testbench e2e swarm test) —
  pre-existing (that tree never compiled under nop2p; `pkg/media` has never
  had a nop2p variant) and off the wasm path. Scoped claims only.
- `GOOS=js GOARCH=wasm -tags nop2p` build of pkg/v3 + hyfae_ffi green.
- Frontend: 173 tests green, analyze at the 10 pre-existing infos.
- Fresh `flutter build web --wasm` + rebuilt wasm artifact boot-checked in
  Chrome one last time (swarm honesty probe doubles as the boot check).

## Housekeeping

- `frontend/web/hyfae.wasm` + `wasm_exec.js` are build artifacts — now in
  `frontend/.gitignore` (jj was refusing to snapshot the 34.7 MB binary).
  `make wasm` regenerates both; a fresh checkout must run it before serving.

## Post-resolution fix: `flutter run -d chrome --wasm` showed an empty page

The user hit this on first run; reproduced under headless Chrome against the
real dev server. Root cause is a CORRECTION to ticket 05's both-ways COOP/COEP
measurement: plain header-less HTTP works, but **Flutter's --wasm dev server
DOES send COOP/COEP** (it loads skwasm), putting the page in cross-origin
isolation — and under isolation Chrome refuses to load a Worker script whose
response lacks its own COEP header
(`net::ERR_BLOCKED_BY_RESPONSE coep-frame-resource-needs-coep-header`). Our
`new Worker("hyfae_worker.js")` was blocked, the bridge init hung, the app
stayed empty. The engine-only claim from ticket 05 still holds (no
SharedArrayBuffer needed by our worker) — what broke was worker *script
loading*, not the engine.

Fix: the bridge now fetches the worker source and constructs the Worker from
a **blob URL** (exactly how Flutter loads its own skwasm worker) — blob
workers are exempt from the COEP check. Because a blob URL is opaque, the
worker's relative URLs can't resolve against `location.href`; the bridge
sends the document's URL (`base`) with the init message and the worker
resolves `wasm_exec.js` / `hyfae.wasm` against it (`resolveUrl`). Served as a
plain file, the base falls back to `location.href` — both modes work.

Verified by execution against the real dev server: worker loads from blob,
engine boots (`status:0`, redacted config log, relay dial in worker console),
Flutter renders the actual feed UI (screenshot captured), and the built-site
smoke path (plain HTTP server, `build/web`) is unaffected. Frontend suite
still 173 green, analyze unchanged.

## Post-resolution follow-ups (code review + hardening)

- **Persistent storage requested** at bridge init: `navigator.storage.persist()`
  before the first storage read/write, so a session-generated identity is
  covered. Loud either way (granted logs info; denied/unavailable logs a
  warning naming the risk — never silent). Note the persistence unit is the
  whole origin: post cache and identity cannot be marked separately in
  Chrome, but the loss split is survivable by design (cache re-fetches from
  relays; the identity's real backup is the exportable mnemonic seam).
  Headless Chrome denies the grant (no site-engagement heuristic) — verified
  in three flag configs; a real browsing profile normally gets it.
- **send() parity fixed** (code-review finding): the bridge's `send()` used
  to always resolve 0 even when `hy_send_json` failed. Now each send
  carries an id the worker echoes in a `{t:"sent", id, status}` reply, so
  `WasmHyfaeEngine.send` resolves the real status — parity with
  `FfiHyfaeEngine.send`. Verified in Chrome: three concurrent sends each
  resolve their own status.
- **Junk file removed**: the empty `:memory:?_pragma=...` at repo root
  (debris from the ticket-02 DSN probe) is deleted.
- **`wasm_exec.js` untracked**: it was both tracked and in
  `frontend/.gitignore`; now purely a build artifact (`make wasm`
  regenerates it), consistent with `hyfae.wasm`.

- `frontend/web/hyfae.wasm` + `wasm_exec.js` are build artifacts — now in
  `frontend/.gitignore` (jj was refusing to snapshot the 34.7 MB binary).
  `make wasm` regenerates both; a fresh checkout must run it before serving.
