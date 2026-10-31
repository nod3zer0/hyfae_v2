# Parked: yggdrasil as the ephemeral-relay substrate

Status: parked (do NOT implement with the relays-as-trackers spec)
Recorded: 2026-10-31, at the owner's request — the overlay is retained
for this future role, not ditched.

## Idea

When the network gets crowded on shared hubs, PC / headless clients
(always-on, unmetered) spin up **temporary relays** for their
neighborhood — and accept peers. Hosting a relay needs a stable,
publicly dialable address, which NAT denies most homes. Yggdrasil gives
exactly that: a static cryptographic IPv6 dialable by anyone once
peered, NAT-agnostic. So the overlay's future role is not "the p2p
transfer stack" (WebRTC + relays + Blossom took that) but **the
substrate ordinary machines stand relays on**.

Seeds of this already exist in the tree — none of it new speculation:

- `pkg/v3/network/signaler.go`: "requesting spin-up of an
  embedded/ephemeral relay when no shared one exists" is a documented
  Signaler responsibility today.
- `pkg/v3/network/events.go:33`: `KindRelayCongestion` — "a
  temp/topical relay is overloaded" announcement kind already reserved.
- The convergence machinery (tiered rendezvous, coverage set-cover,
  brokered-pinned discipline) is the selection layer such temp relays
  would plug into; relayfanout's hub-overlap measurements (median 2
  hubs/node) are the capacity model it would relieve.

## How it composes with the relays-as-trackers spec

Tickets 01/02/03 make a temp relay *discoverable and scoreable* the same
day it stands (publish 10002, referrals point at it, usefulness ranking
measures it); nothing in that spec precludes a relay whose listener
address is a ygg IPv6 — the relay-side `WSSDialer`/listener split is
already a transport seam in the network plane, so standing a plain
nostr relay over the retained overlay is an adapter, not new protocol.

## Unresolved, by design

Who is allowed to stand a relay (trust-gated host eligibility?), relay
eviction when the host sleeps, whether temp relays may store (custodian)
or only proxy (tracker), and how a browser client dials a ygg-hosted
relay without the overlay (answer if ever needed: the ws-bridge probe in
`.scratch/wasm-yggdrasil/research.md` — ygg compiles to wasm with the
~6-line ws-dial patch; or a Blossom-style HTTP gateway on the same
host). Revisit when this file is unparked.
