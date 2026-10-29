# 02: Delete the pre-v3 testbench, which is the only door left

Status: open
Blocked by: 01

## Question

Eleven legacy feature packages (`chat`, `comment`, `friendship`, `identity`,
`messaging`, `network`, `rendezvous`, `router`, `twitter`, `wiki`, `wot`) are
still linked by something. The plan was to rewrite that something against v3. Is
that real work, or is it a deletion?

## What is measured

Importers of `pkg/testbench/...` from outside `pkg/testbench` itself:

| importer | uses |
|---|---|
| `cmd/testbench/main.go` | `actions`, `engine`, `inspect`, `scenarios`, `sim`, `tui`, `users` |
| `pkg/hyfsim/relaynet.go`, `pkg/hyfsim/relaybackfill_test.go` | `localrelay` |
| `pkg/v3/network/dialer_wss_test.go`, `healer_signing_relay_test.go` | `localrelay` |

And the legacy feature packages each testbench package pulls in:

| testbench pkg | legacy imports | lines |
|---|---|---|
| `actions` | chat, network, twitter | 362 |
| `engine` | chat, comment, friendship, identity, network, rendezvous, router, twitter, wiki | 250 |
| `inspect` | network, twitter | 609 |
| `scenarios` | (via `engine`) | 308 |
| `sim` | friendship, identity | 444 |
| `tui` | (via `engine`) | 1,509 |
| `users` | identity | 691 |
| `e2e` (tests) | relay, store/dbgen + engine, users, localrelay | 1,151 |
| `localrelay` | none | 88 |

So the answer is **a deletion**. The thing holding the eleven packages open is
`cmd/testbench` — the pre-v3 TUI that drives the engine deleted in ticket 01 —
and it has exactly one consumer: itself. The simulation harness the ADR 0035 and
0036 runs went through (`cmd/hyfsim`, `cmd/hyfgraph`, `pkg/hyfsim`) needs only
`localrelay`, which imports nothing legacy.

## Plan

1. Delete `cmd/testbench` and `pkg/testbench/{actions,engine,e2e,inspect,scenarios,sim,tui,users}`
   — about 5.4k lines including tests. The `testbench:` Makefile target
   (Makefile:80) goes with it.
2. Move `pkg/testbench/localrelay` up: `pkg/testbench/` would otherwise exist
   only to hold one 88-line file whose name no longer describes anything. Its
   four importers are two in `pkg/hyfsim` and two in `pkg/v3/network` tests.
3. Delete the eleven legacy feature packages, then re-check the closure:
   `go list -deps ./cmd/hyfae_ffi ./cmd/hyfsim ./pkg/v3/...` should print no
   package outside `pkg/v3` except `blobfile`, `chunking`, `rtc`, `sealedkey`
   and the four blocked on ticket 03.

## Open question

`pkg/testbench/e2e/swarm_e2e_test.go` is the only end-to-end coverage of route
gossip and seeder behaviour — the exact behaviour `docs/route-discovery.mmd`
documents. It runs through the legacy harness, so it cannot survive ticket 02
as it is, and ticket 03 is the first point at which it *could* be rewritten.

Working assumption (change it if you disagree): delete it with the rest and make
ticket 03 carry a replacement test written against v3 — route gossip learned
from a peer, and seeder pruning on its 60 s tick, the two claims the diagram
makes. The alternative is porting `harness_test.go` + `users` to v3 first, which
keeps `pkg/identity` and `pkg/friendship` alive across the whole port for the
sake of one test file.
