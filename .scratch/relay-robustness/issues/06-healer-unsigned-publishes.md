# 06 - Sign the healer.go coordination publishes

Type: task
Status: open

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
