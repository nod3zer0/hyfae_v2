# Peer recovery — relay discovery with direct historical fulfillment

Status: drafted
Date: 2026-12-23
Research: `issues/01-nat-prior-art.md`

## Purpose

Make Hyfae a cooperative public availability backbone for Nostr without
recreating live feed gossip or losing the relay room's main advantage: one
request can ask every present holder what they have.

The proposal divides **discovery and coordination** from **bulk recovery**.
Relays remain the live rooms, holder directory, signaling plane, and fallback.
Direct peers serve selected historical payloads when that is useful and
economical.

This is a design proposal only. ADR 0051 still prohibits direct event transfer
until it is explicitly amended.

## Current assets to reuse

- Relay-mediated `WantList` / `Have` / `FetchRequest` already separates
  discovery from fulfillment. `FetchRequest.transports` and
  `FetchReject.supported` are the existing transport-negotiation seam, currently
  WSS-only (`docs/nips/content-requests.md`).
- Kind-21009 already performs bounded, one-author negentropy reconciliation and
  then fetches missing events separately (`docs/nips/coordination.md`).
- Relay-signaled WebRTC already carries verified media with STUN and optional
  TURN (ADR 0038).
- Resource-scoped sharing rules, honest availability observations, and archive
  checkpoints already define service policy and completeness evidence (ADR
  0061).
- Follow-observed reports and watermarks already select candidate recovery work
  instead of requiring indiscriminate archive gossip.

## Design decision

### Relays for rooms and rendezvous; peers for bulk fulfillment

| Work | Primary plane | Required fallback |
|---|---|---|
| New posts, comments, live subscriptions and notices | Nostr relays | Other relays |
| Historical `WantList` and `Have` discovery | Nostr relay room | Cached known peers, with reduced confidence |
| Capability, presence, coverage and checkpoint discovery | Nostr relays | Previously discovered records within their validity |
| SDP/ICE signaling | Nostr relays | Established peer sessions |
| One or a few small event responses | Usually relay fulfillment | Another holder/relay |
| Large author/thread/tag recovery | Selected direct peer(s) | Ordinary relay fulfillment |
| Large-scope exact delta discovery | Negentropy with the selected peer(s) only | Existing relay reconciliation or plain wants |
| Historical text discovery | Bounded relay-room query, merging matching IDs | Bounded query against a known peer index |
| Media bytes | Existing verified WebRTC/HTTP ladder | Existing Blossom/HTTP sources |

Recovery describes the **operation**, not the event's age. A recently published
post missed by a device is recovery just as much as an old archive.

### Direct recovery sequence

```mermaid
sequenceDiagram
    participant Q as Requester
    participant R as Relay room
    participant H as Selected holder(s)

    Q->>R: Historical WantList
    R-->>Q: Have / coverage / capabilities from holders
    Q->>R: Holder selection + WebRTC signaling
    Q->>H: Open scoped recovery session
    opt Large archive
        Q->>H: Negentropy reconciliation
        H-->>Q: Exact missing IDs
    end
    Q->>H: Fetch original signed events
    H-->>Q: Events for ordinary verification and ingest
    alt Direct setup or transfer fails
        Q->>R: Next holder or ordinary relay fulfillment
    end
```

A holder offer is not delivery. Selecting a direct holder must not complete the
want or permanently suppress other holders. Only verified bytes satisfy the
request. Failure returns to another candidate or the existing relay path with
the original scope and correlation intact.

### Negentropy is selective, not broadcast

Keep room-wide discovery for the small question **who can serve this scope?**
Do not open reconciliation sessions against the whole room. For a specific ID or
small thread, ordinary `WantList` / `Have` is sufficient. For a large scoped
archive, select one or a few holders, reconcile only with them, then transfer
only the missing original signed events.

Negentropy does not implement text search. Historical text discovery needs a
bounded query against a local index, matching event IDs as results, and ordinary
signed-event verification after retrieval.

### Volunteer roles are measured, not platform stereotypes

- **Reachable PC/server volunteers** may provide WSS, STUN, TURN, dial-back
  verification, stable replication, and optionally a full public Nostr relay.
- **NATed desktop volunteers** may serve cached history over WebRTC and
  replicate outbound through relays.
- **WASM/browser clients** may participate opportunistically while open with
  usable persistent storage; they are not availability anchors.
- **Mobile clients** remain primarily outbound consumers under strict resource
  limits.

A full volunteer NIP-01 relay is a separate role for offering arbitrary filters,
long-lived subscriptions, stock-client interoperability, or a new public room.
Stock clients need reachable WSS. Cache synchronization does not need full relay
semantics.

## NAT and transport selection

Use WebRTC/ICE for client-facing direct recovery because browsers already expose
it and Hyfae already has a native/browser media implementation.

- Nostr relays carry discovery, SDP offer/answer, and trickle ICE.
- STUN discovers candidates; ICE checks and selects usable paths.
- TURN is a distinct optional forwarding service for cases where preserving a
  direct volunteer session justifies its cost.
- Routine background recovery should normally fall back to Nostr relays instead
  of spending TURN bytes.
- Native volunteers may use UPnP/NAT-PMP/PCP and IPv6, but observed or mapped
  addresses require independent dial-back verification before advertisement.
- Reachability is recent per-address evidence, never a permanent NAT-type label.

The design borrows libp2p's relay-first-then-upgrade lifecycle, I2P's expiring
helper authorization and peer testing, and RetroShare's explicit budgeted
fallback ladder. It does not adopt SSU2, BitDHT, Circuit Relay, a custom I2P-like
protocol, or a full libp2p dependency. Yggdrasil is not required.

See `issues/01-nat-prior-art.md` for sources and limitations.

## Correctness, privacy, and availability invariants

1. **Original signed events remain the authenticity boundary.** Peers provide
   availability, not truth. Event IDs, signatures, replaceable-event behavior,
   moderation, retention, and deduplication stay unchanged.
2. **Peers do not prove completeness.** “Not found on these peers” never means
   “does not exist.” Archive checkpoints are the stronger author-defined
   denominator; absence elsewhere remains unknown.
3. **Relay fallback remains mandatory.** NAT failure, empty caches, churn, and
   censorship cannot become unrecoverable states.
4. **Replication must be observed before retention is reduced.** Publishing to a
   relay is not evidence that an independent replica holds the event.
5. **Protected content stays on specialized paths.** Generic public recovery
   must not enumerate or transfer circle, DM, family-sync, or membership
   records.
6. **Sharing policy applies per resource and requester.** Discovery fingerprints
   and local-index queries reveal holdings and interests; scopes, rounds,
   results, frames, concurrency, and bytes must be bounded.
7. **Public advertisements do not expose local quotas or request history.**
   Budgets remain local sharing-rule decisions. TURN credentials are short-lived
   and delivered through authenticated signaling.
8. **Direct recovery is non-anonymous by default.** A hardened client/profile is
   a separate design and must not silently enable direct peer address exposure.

## Required ADR changes

- **ADR 0051:** amend narrowly to permit authenticated WebRTC fulfillment of
  already-discovered recovery requests and scoped reconciliation. Relays remain
  the live publication, general discovery, notification, signaling, and fallback
  plane. Do not revive the retired general direct-fetch/gossip fabric.
- **ADR 0038:** define which transport/session primitives are shared with media
  and which recovery capabilities are distinct. `webrtc-media` alone must not
  imply permission to serve events.
- **ADR 0061:** map recovery discovery, event service, dial-back help, STUN, and
  optional TURN forwarding onto resource-aware sharing rules without publishing
  detailed quotas.
- **ADRs 0012, 0017, and 0046:** remain retired. This proposal does not restore
  Yggdrasil/libp2p, old direct-event sessions, or their reserved discovery
  vocabulary.

## Tickets

- `issues/01-nat-prior-art.md` — resolved research and transport selection.
- `issues/02-volunteer-connectivity.md` — authenticated recovery sessions,
  reachability verification, NAT roles, and fallback behavior.
- `issues/03-relay-discovery-direct-fulfillment.md` — preserve room-wide
  discovery while adding selected direct event fulfillment.
- `issues/04-scoped-reconciliation-search.md` — selective negentropy, archive
  scopes, and bounded historical index queries.
- `issues/05-availability-policy-measurement.md` — replica roles, sharing
  policy, honest availability, retention safeguards, and measurements.

## Open questions

1. What measured item/byte/time threshold makes direct setup worthwhile for
   small and large requests, including an already-connected peer discount?
2. Which signed, expiring capability and helper records are needed, and which
   existing presence/capability documents can carry them without conflating
   media and event service?
3. Which native/browser reachability checks can reuse the current WebRTC manager
   without creating a second transport convention?
4. Which historical text-query scopes and result bounds are useful without
   turning stable replicas into unpriced public search infrastructure?
5. What storage persistence and recent-uptime evidence makes a WASM replica
   eligible for a given recovery scope?
6. When is TURN-assisted recovery preferable to ordinary relay fulfillment?
