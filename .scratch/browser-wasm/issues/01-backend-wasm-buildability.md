# 01 — Backend wasm buildability (nop2p fix + module exclusion)

Status: resolved

## Answer

`GOOS=js GOARCH=wasm go build -tags nop2p ./pkg/v3/...` is green; the
linux nop2p build of cmd/hyfae_ffi is green again; the default linux
build and full test suite are unchanged-green.

- `pkg/v3/modules/swarm/swarm.go` got `//go:build !nop2p`; new
  `swarm_stub.go` twin registers the same module ID + the same
  operation names with in-band "P2P not available on this platform"
  answers (honesty rule). The stub imports nothing from pkg/swarm or
  pkg/store — a js/wasm build must not drag the legacy stack in.
- The composition root's swarm wiring (OnHostChanged Bitswap
  fetch/seed hookup) moved from engine.go into a `wireSwarm` function
  pair: `wire_swarm.go` (!nop2p, real wiring) and
  `wire_swarm_stub.go` (nop2p, registers the stub, wires nothing —
  BitswapSource stays not-yet-wired so Fetch fails fast to HTTP).
- `pkg/v3/apidoc_freshness_test.go` got `//go:build !nop2p`: the
  freshness contract pins the docs generated from the default build's
  registry; under nop2p the registry legitimately differs (no
  media.cached). Discovered this was previously invisible because
  nop2p didn't compile at all. Docs regenerated (no diff — the default
  registry is unchanged).
- Verified pre-existing failure mode: nop2p was broken on LINUX too,
  not only js/wasm — the v3 swarm module had gained OnHostChanged/
  SwarmHost with no stub twin, so `go build -tags nop2p ./cmd/hyfae_ffi`
  failed. Fixed by the same change.

`GOOS=js GOARCH=wasm go build -tags nop2p ./pkg/v3/...` must be green, and
the linux `nop2p` build of `cmd/hyfae_ffi` must be green again.

Measured blocker: `pkg/v3/modules/swarm/swarm.go` references
`oldswarm.SwarmHost`, `svc.OnHostChanged`, `svc.Host` — none of which the
nop2p `pkg/swarm/service_stub.go` defines (the v3 module gained
OnHostChanged/SwarmHost after the stub was last updated; nop2p is broken
on linux today, not just js/wasm).

Approach: the repo's own stub-twin pattern — give `swarm.go` a
`!nop2p` build tag and write a `swarm_stub.go` twin registering the same
module ID with no-op/announced-unavailable behavior, mirroring
`pkg/swarm/service_stub.go`'s honesty style ("P2P not available on this
platform"). The v3 stub must NOT import pkg/swarm at all (js/wasm can't
compile its non-stub files even when tagged — the package is what fails,
not any individual file... verify: pkg/swarm compiles under nop2p on
linux, but under js+wasm+nop2p the package's !nop2p files are excluded
and stub files must be js-clean).

## Comments

- `cmd/hyfae_ffi/engine.go` also references `v3swarm` + `oldswarm` in its
  composition-root wiring (the OnHostChanged Bitswap hookup). That file
  is not js/wasm-relevant directly (cgo builds are linux/android), but
  ticket 03's `cmd/hyfae_wasm` needs the same composition root — so the
  swarm-wiring block gets split out of engine.go into a build-tagged
  pair there, or the wasm shim keeps its own copy. Decide in ticket 03.
