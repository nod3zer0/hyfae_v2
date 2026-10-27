# 06 - Sign the healer.go coordination publishes

Type: task
Status: resolved

## Purpose

The WSS publish path refuses unsigned notes ("cannot publish a note with
no signed Raw form"), and the coordination-plane events (FetchRequest /
WantList / Have / Marker / FetchReject) were all built unsigned — Layer-2
peer fetch was wire-dead on any real relay while invisible on the fake bus
(finding RL-S 1, fixed for backfill/fulfiller/rendezvous via
`network.SignCoordinationNote` + signer wiring). `healer.go`'s
congestion/migration publish sites were **deliberately left out of that
change** as relay-robustness scope (finding RL-S 8): they build the same
event classes and are refused the same way — the heal paths through them
never leave the process.

## Approach

Same recipe as the signing fix, at the healer sites: construct →
`SignCoordinationNote` (device signer threaded from the composition
root, as `startBackfill` does), at every healer publish site; the fake
bus stays signer-agnostic so no test rewiring is expected.

## Definition of done

- A test (or extended gate) that a healer congestion/migration event
  crosses a real hub (ephemeral capture — the protocol kinds are never
  stored, see `ephemeralCapture` in `relaybackfill_test.go`).
- Finding RL-S 8 marked fixed in `~/hyfsim_runs/relay-scale-status.md`.

## Comments

Implemented. `Healer` gained `Signer SignerOfEvents` (nil = old behavior,
the in-memory nets' contract) and a `signed()` helper copying Backfill's
best-effort contract verbatim; both `reroute()` Enqueue sites (migration +
congestion) sign. The signer threads through
`startRelayRobustness(self, signer, …)` from `id.Signer` — the one
composition-root construction site; the sim never builds a Healer, so no
test rewiring was needed and none broke.

The DoD gates went into `pkg/v3/network/healer_signing_relay_test.go`
rather than hyfsim: the healer is a network-package type with no sim
wiring, and `testbench/localrelay` imports nothing from v3, so the gate
stands its own khatru hubs without a cycle. One refinement over the ticket
text: only the congestion notice (21002) is ephemeral — `RelayMigration`
is kind 11002, replaceable, and khatru **stores** it. So the migration
gate reads its event back from the store (via `QuerySync` on the new
home) rather than a live capture, and pins the sharper contract: the
announcement lands on the NEW outbox, not the abandoned relay, because
`reroute` applies the migration before enqueueing and Publish plans
against the author's outbox *at publish time*. Both gates verify the
captured event's id and signature and that From = the signer. `q.
Pending()==0` right after `heal()` separates "the hub accepted it" from
"the queue is nursing a refusal" — the pre-fix failure mode is silent,
this makes it loud.
