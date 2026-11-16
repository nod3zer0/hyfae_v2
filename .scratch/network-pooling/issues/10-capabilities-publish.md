# 10 — Universal capabilities publish

Status: resolved

## Problem

Planners need to know what a pubkey *is*: a hyfae node that serves the coordination plane, or a stock nostr client. Kind 11003 (`KindPeerCapability`) once announced exactly this but only for the direct-event protocol, and ADR 0051 retired it with that protocol. Since then there has been no way to branch planning on peer capability — negentropy support (ticket 09), "can I ask this pubkey for want-lists", "does it take direct WebRTC" — so every such feature would grow its own negotiation surface.

## Design (grilled 2026-11-16)

The fourth **person-document** (profile / relay list / follow list / capabilities):

1. **Kind 11004, plain replaceable** — one live event per node, the ADR 0046 semantics exactly ("a statement about the author's own infrastructure, superseded rather than accumulated"). The number is new: 11003 is retired and not reused per ADR 0023's registry row.
2. **Payload** `{"v":1,"protocols":{...}}` — support flags only. v1 keys: `wantlist-v1` (serves the NIP-HR family), `negentropy-v1` (ticket 09), `webrtc-media` (direct blob transfers), `trust-shares` (publishes public trust shares). Keys are names, not kinds: a fifth capability costs a map entry.
3. **Claim boundary (ADR 0046 doctrine, held)**: support flags yes; quality, resource, uptime claims never — "an announcement that asserted them would be a reputation system smuggled into a discovery packet". Future extension (owner's ruling): if a device LIES about a capability, the existing trust axes penalize the liar — measured by behavior, never asserted in the doc.
4. **Publication**: rendezvous `Run` leg — publish at boot, debounced on change (the relay-list pattern). No cadence timer: capabilities change with builds, not with time.
5. **Ingestion**: standing subscription (the kind-10002 pattern) into a view map `pubkey → protocols` — read by planners as a map lookup, never a probe.
6. **Missing = unsupported** (the owner's Q10 ruling): a pubkey with no capabilities event is treated as a stock nostr client; no timers, no fallback probes.

## Consumers (v1, this workspace)

1. The ticket-09 gap flow: reporter capable → reconciliation; else plain want.
2. People-in-tag rows and the profile page mark hyfae-capable users.
3. The `relay.map` readout carries peer capabilities (the map surface grows peers later).
4. Want emission planning: a want's publish plan adds the kind-10002 relays of recently-active capable peers — composing the capabilities map with relay lists, so wants land where peers who can answer are listening. Additive-only, bounded by existing plan budgets.

## Acceptance

- Wire round-trip of the payload; view map set/read.
- The rendezvous Run publishes one kind-11004 edition at boot.
- Ingestion through the standing subscription updates the view map.
- A stranger's capabilities event needs no trust gate beyond the signature (the claim boundary is what makes that safe).

## Non-goals

- No resource/quality claims, ever (ADR 0046 doctrine; lies handled by the existing trust axes as future work).
- No addresses in the doc — that is the separate peer-address announcement concept.

Status: resolved

## Comments (implemented 2026-11-16)

Implementation: network/capabilities.go (kind 11004 — 11003 stays retired per ADR 0023 — wire round-trip, view map, NodeProtocolsFor, SortedProtocolNames, capableActive index, CapablePeerRelays); rendezvous publishes once at boot (Run leg, module presence is process-fixed) and ingests through a standing subscription (capabilities_test.go both legs). Consumers, all four as grilled: (1) the 09 gap flow's capability branch; (2) people-in-tag rows carry ActivePerson.Capabilities (the marker field ships — the frontend people surface does not exist yet, so the marker renders nowhere until that surface lands; recorded, not silently dropped); the profile's hyfae-node line via profile.get's new field + HyfaeNodeMarker (en+cs ARB); (3) relay.map gains the peers axis; (4) want emission adds CapablePeerRelays(BudgetTagRelays) for coordination notes — additive-only after coverage/tags/pins, fed by the peer-activity recorders' capableActive touches. ADR 0023's kind table needs a 11004 row (docs update pending — the registry table is hand-curated, not generated). Tests: capabilities_test.go (network wire/view), rendezvous capabilities_test.go (boot publish + subscription ingest, wantlist-broadcast suites updated for the second boot publication's race), all green.
