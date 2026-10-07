# 03 — cmd/hyfae_wasm: the syscall/js export layer

Status: resolved

## Answer

Implemented as a build tag, not a new cmd: `cmd/hyfae_ffi/main.go`
(cgo exports) got `//go:build !js`, and a new `main_js.go` in the SAME
package exposes the same six hy_* operations as JS globals via
syscall/js. One package, one engine.go composition root, two transports
— no package-main duplication, engine.go untouched except the two
seams below. (The ticket file originally proposed a separate
cmd/hyfae_wasm; the one-package shape is strictly less code and keeps
the js/native transports provably in lockstep.)

- Event delivery on js: hy_set_event_callback is ABI-symmetric but
  inert (postMessage is the only cross-realm channel); events queue in
  a bounded (1024) Go-side ring and hy_poll_event_json drains them as
  a JSON string array — one poll returns everything since the last.
  eventSink is wired at startup (no callback to wait for).
- Identity seam: engineConfigSpec gained mnemonic + dbDsn fields.
  identity_other.go (!js) is the moved loadOrGenerateIdentity (file
  persistence, mnemonic arg ignored); identity_js.go restores the
  worker-passed mnemonic or generates fresh, publishing it through the
  hyfaeNewIdentityMnemonic global for the worker to persist
  (IndexedDB). Verified: two separate wasm instantiations, phase 1
  generates + publishes, phase 2 restores — identical pubkey.
- dbDsn: when set, replaces DataDir/hyfae_v3.db — the worker passes
  "file:hyfae_v3.db?vfs=opfs", Node tests pass ":memory:".
- main() on js blocks on select{} — wasm_exec returns from run() once
  main returns, which would strand the exports' runtime.

VERIFIED BY EXECUTION under Node (wasm_exec.js + WebAssembly.instantiate):
hy_init(0) + identity.whoami full round trip (result event polled),
profile.get domain error round trip, relay ops, hy_shutdown clean.
Binary: 35MB raw (nop2p, no trim flags yet — Makefile target will add
-s -w -trimpath). File-backed SQLite under Node is impossible (Go's
os bridge lacks lstat on js — the very reason the OPFS VFS exists), so
DB persistence lands in ticket 06's browser e2e.

## Comments

- engine_test.go call sites updated for loadOrGenerateIdentity's new
  (_, mnemonic) signature — mechanical ("", the file owns identity on
  native).

A sibling of cmd/hyfae_ffi that exports the same six-symbol ABI
(hy_init, hy_send_json, hy_set_event_callback, hy_poll_event_json,
hy_free_string, hy_shutdown) as JS globals via syscall/js instead of cgo,
over the same InitEngine/EnqueueRequest/ShutdownEngine composition root
and the same EngineRequest/EngineEvent JSON envelopes.

Design constraints:
- The composition root (engine.go) is shared: hyfae_wasm reuses the
  hyfae_ffi package's engine code by importing it... can't — package
  main isn't importable. Options: (a) move engine.go into an importable
  internal package (large diff, risks the user's uncommitted engine.go
  work — the working copy already carries their modifications, and
  parallel-jj-sessions memory says leave follow-ups separate), or (b)
  build-tag the swarm-wiring block inside a shared file both mains
  include. The cleanest given the repo's twin-file precedent: keep
  `cmd/hyfae_ffi/engine.go` as is (it already has nop2p-relevant wiring
  referencing v3swarm/oldswarm), and give hyfae_wasm its own thin
  composition wiring that calls a shared internal package. Decision:
  extract the platform-neutral core of engine.go (the InitEngine body
  minus cgo/main-specific bits) is too invasive mid-flight; instead,
  create `internal/wasmhost` (or `cmd/hyfae_wasm/` with build tags `js`)
  that duplicates the swarm-wiring block under `!nop2p` and provides a
  nop2p twin — same pattern the module uses. The duplication is
  composition wiring, not business logic, and it's build-tag-symmetric.
  Revisit consolidation after the browser tier works (recorded as a
  follow-up).
- Identity: loadOrGenerateIdentity writes
  `DataDir/mnemonic.txt` via os.WriteFile — under js/wasm os.WriteFile
  fails (no writable FS). For the first cut: the wasm host passes no
  DataDir; identity file persistence moves to IndexedDB via syscall/js
  (identity_js.go twin), keyed "hyfae-identity". The seam stays
  replaceable by a NIP-07 external signer later.
- Events: the cgo path is hy_set_event_callback + hy_poll_event_json
  (the Dart side polls). For wasm, keep the same names/shape so the
  frontend seam is one implementation per platform, not a new protocol:
  hy_poll_event_json drains the same queue. hy_set_event_callback can
  push to a JS function if set, else polling only.
- Build: `GOOS=js GOARCH=wasm go build -tags nop2p -o hyfae.wasm
  ./cmd/hyfae_wasm`; wasm_exec.js loads it in the Worker.

Threading note: OPFS + Worker means the Go binary runs in the Worker;
Flutter main thread postMessages into it. The export layer is agnostic
to which realm it runs in.
