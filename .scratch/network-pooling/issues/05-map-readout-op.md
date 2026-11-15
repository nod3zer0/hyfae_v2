# 05 — Network map readout op

Status: resolved

## Target

`backend/pkg/v3/network/` — new `mapreadout.go`; `cmd/hyfae_ffi/` wiring (the suggesthost/wire_tag_activity pattern).

## Change

One read-only op `network.map` aggregating everything the map surface needs, no new emissions:

- Known relays: ID, URL/addresses, connection state, transport type, `RelayHealth` (alive, latency class, sub-count), wiped/congested verdicts + their scope and reporter count, `RelayFacts` from tickets 01/02 (NIP-11 + NIP-66), `RelayRanker` readout.
- Per-tag atlas rows: tag, top relays with observation counts and last-seen, marked **observed (local)** vs **adopted (peer signal / monitor)** — the distinction the UI must render honestly.
- Own node: pubkey, publish targets, followed count, standing subscription set.
- Signal sources: WoT weight of the peers whose 30002 signals were adopted (edge weights for the map).

Shape: plain JSON payload, one struct per row type, no DB writes; rate-limited like other list ops.

## Acceptance

- Op returns identical output for identical view state (deterministic ordering — the RelayRanker Readout tie-break discipline).
- No coordination emissions result from invoking it (assert emit counters unchanged in a fixture net).
- FFI binding returns the same JSON through the bridge as the Go op (the existing wire_* adapter test pattern).

## Non-goals

- No filtering logic in the op — the UI filters client-side.

## Comments

Resolved in workspace change (2026-11-16). Implementation: `modules/relay/map.go` — `relay.map` op on the relay module (owns relay.list); the relay ID universe is the union of registry, tag atlas, verdict store, and facts store so traffic-only relays render; deterministic ordering throughout; facts/verdict evidence ships with the rows. Docs regenerated (`pkg/v3/API.md`, `frontend/BACKEND_API.md` + ops manifest, census Worker column for topic fixed — `TestArchitectureDoc_ModuleCensus`, `TestAPIDoc_IsUpToDate`, `TestOpsManifest_IsUpToDate` all green). FFI wiring is automatic (module ops pass through the engine generically). Tests: `modules/relay/map_test.go` — full readout shape, observed-vs-adopted distinction, verdict evidence, honest-nil facts.
