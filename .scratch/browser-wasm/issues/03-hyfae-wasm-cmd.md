# 03 — cmd/hyfae_wasm: the syscall/js export layer

Status: claimed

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
