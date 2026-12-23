# 02: Establish authenticated volunteer recovery sessions through NAT

Type: task
Status: open
Blocked by: 01

## Change

Add the transport foundation for scoped peer recovery using the existing
native/browser WebRTC implementation and Nostr-relay signaling. This ticket does
not add event discovery or general direct-fetch semantics; ticket 03 consumes
the session seam.

Define a signed, expiring volunteer-service capability distinct from
`webrtc-media`. Advertise only the roles the node actually offers: recovery
service, dial-back verification, STUN, and optional TURN forwarding. Presence
and capability freshness remain separate from measured service quality.

Implement the connection ladder:

1. Maintain ordinary outbound WSS discovery/signaling/fallback.
2. For native volunteers, attempt explicitly enabled port mapping and IPv6 where
   available, then verify individual candidates through independent dial-back
   helpers. Never advertise an observed or mapped address as reachable merely
   because it exists.
3. Exchange authenticated SDP offer/answer and trickle ICE through the relay
   room, binding the peer service identity to the session.
4. Prefer direct or STUN-assisted WebRTC. Record recent per-address and per-peer
   outcomes without assigning permanent NAT types.
5. Use TURN only when the selected workload and sharing rule justify ongoing
   forwarding. For routine background recovery, permit ordinary Nostr-relay
   fallback instead of requiring TURN.
6. On network change, use ICE restart plus scoped backfill/resumption; do not
   invent a parallel packet-migration protocol.

Reuse media transport primitives where they express the same concern, but do
not reuse media-only capabilities or silently widen kind-21006 into an event
protocol. Specify any recovery signaling vocabulary alongside the ADR 0051
amendment rather than reviving retired direct-fetch kinds.

Role policy:

- Reachable PC/server nodes may provide verification, STUN, TURN, and stable
  recovery service.
- NATed desktop nodes may provide recovery service after signaling.
- WASM nodes may serve opportunistically only while storage and session lifetime
  are adequate.
- Browser and mobile clients are never required to become introducers, TURN
  servers, or public WSS infrastructure.

Apply authentication, expiry, connection/round limits, anti-amplification
checks, short-lived TURN credentials, and local sharing-rule budgets. Public
service records contain no detailed quotas or requester history.

## Acceptance

- A native volunteer and a WASM client establish an authenticated scoped session
  through relay signaling with at least one endpoint behind NAT; both verify the
  expected peer identity.
- Public, port-mapped, STUN-assisted, and direct-failure paths select explicit
  outcomes. A mapped/observed address that fails independent dial-back is not
  advertised as directly reachable.
- Two NATed endpoints that cannot establish direct ICE preserve ordinary relay
  recovery. Routine background recovery does not consume TURN by default.
- An explicitly TURN-enabled recovery case uses short-lived credentials, counts
  allocation duration/bytes against local policy, and stops cleanly at its
  budget or expiry.
- UDP-blocked and network-change cases either recover through the supported
  TURN TCP/TLS path or fall back honestly; they never report a healthy direct
  session.
- Capability/helper records expire, and stale or contradictory claims trigger
  fresh verification rather than repeated doomed dials.
- No Yggdrasil, SSU2, BitDHT, Circuit Relay, retired direct-event vocabulary, or
  full libp2p dependency is introduced.
