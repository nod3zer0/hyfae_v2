# 01: Evaluate I2P, libp2p, RetroShare, and WebRTC for volunteer recovery

Type: research
Status: resolved
Date: 2026-12-23

## Question

Which existing NAT-traversal architecture best fits browser, mobile, desktop,
and volunteer PC/server Hyfae nodes, when public Nostr relays can provide
discovery and signaling and the base recovery path is non-anonymous?

## Answer

No stack should be adopted wholesale. Use **WebRTC/ICE/STUN/TURN as the wire
transport and Nostr relays as the control plane**, then borrow:

- libp2p's relay-first-then-upgrade lifecycle and per-address verification;
- I2P's peer tests, expiring introducer authorization, and path-validation
  discipline;
- RetroShare's explicit direct/proxy/relay fallback and budgeted forwarding.

Do not require Yggdrasil, implement SSU2 or BitDHT, build a custom I2P-like
protocol, or reintroduce full libp2p.

### Comparison

| Project | NAT pipeline | Failure fallback | Hyfae conclusion |
|---|---|---|---|
| I2P | UPnP; SSU2 Peer Test; introducer-assisted UDP hole punching | SSU2 has no TURN-like data forwarding. I2P tunnels are a separate anonymity layer | Borrow coordination ideas, not transport |
| libp2p | Port mapping; Identify/AutoNAT; Circuit Relay reservation; DCUtR or WebRTC upgrade | Circuit Relay v2 forwards data with reservations and time/byte limits | Best reference architecture, poor dependency fit |
| RetroShare | UPnP/NAT-PMP; DHT/STUN-like discovery; direct or proxy-assisted UDP | Actual UDP relay with class, bandwidth, idle, and lifetime limits | Borrow fallback and policy, not desktop/F2F transport |
| WebRTC | ICE candidate gathering and connectivity checks with STUN | TURN packet forwarding, including TCP/TLS client paths for UDP-blocking networks | Best client-facing foundation |

### I2P findings

Current SSU2 separates NAT traversal from tunnels/garlic routing:

- **Peer Test** reports recent `UNKNOWN`, `OK`, `FIREWALLED`, or `SYMNAT`
  reachability and recommends confirmation for transitions.
- **Relay** performs `RelayRequest` / `RelayIntro` / `RelayResponse` /
  `HolePunch`, followed by a direct session. It is an introduction protocol,
  not ongoing application-data forwarding.
- Introducer records expire, relay messages are signed, and selection prefers an
  already-connected helper rather than spraying every introducer.
- **Connection migration** validates changed endpoints with challenge/response
  before trusting them.
- UPnP and hidden/outbound-only operation are transport deployment choices, not
  anonymity features.

Sources: [SSU2 specification](https://i2p.net/en/docs/specs/ssu2/),
[I2P transport overview](https://i2p.net/en/docs/overview/transport/).

Transferable lessons: signed/expiring helper authorization, separate testing and
introduction roles, anti-amplification limits, and graceful outbound-only
degradation. SSU2 itself is native-only and does not provide the required
browser-compatible relay fallback.

### libp2p findings

libp2p treats NAT traversal as a pipeline:

1. Try UPnP/NAT-PMP port mapping.
2. Gather observed addresses through Identify or STUN-like observations.
3. Verify individual addresses through AutoNAT dial-back.
4. Reserve a Circuit Relay v2 slot if unreachable.
5. Establish a working relayed connection immediately.
6. Attempt direct TCP/QUIC upgrade through DCUtR.
7. Keep bounded relay service if the upgrade fails.

Circuit Relay v2 has expiring reservations, signed vouchers, and per-connection
time/data limits. DCUtR exchanges observed addresses and synchronizes
simultaneous dials over the existing relay connection.

The private-to-private WebRTC specification uses an authenticated relay
connection for SDP and trickle ICE plus STUN. This closely matches the proposed
Nostr-signaled browser shape. However, current go-libp2p's transport still
returns only `P_WEBRTC_DIRECT`; adopting libp2p would also duplicate Hyfae's
identity, discovery, policy, and transport machinery.

Sources: [NAT architecture](https://github.com/libp2p/specs/blob/master/connections/hole-punching.md),
[AutoNAT v2 working draft](https://github.com/libp2p/specs/blob/master/autonat/autonat-v2.md),
[Circuit Relay v2](https://github.com/libp2p/specs/blob/master/relay/circuit-v2.md),
[DCUtR](https://github.com/libp2p/specs/blob/master/relay/DCUtR.md),
[private-peer WebRTC](https://github.com/libp2p/specs/blob/master/webrtc/webrtc.md),
[current Go transport](https://github.com/libp2p/go-libp2p/blob/master/p2p/transport/webrtc/transport.go).

Transferable lessons: establish a useful relay path first, verify each advertised
address independently, reserve bounded fallback capacity, then upgrade.

### RetroShare findings

RetroShare combines UPnP/NAT-PMP, DHT-based friend discovery, STUN-like UDP
endpoint discovery, direct/proxy-assisted UDP, and actual ongoing UDP relaying.
Its connection state machine moves through direct, proxy, relay, and backoff.
Proxy-assisted sessions become direct; relay sessions forward traffic.

The relay implementation separates friend, friend-of-friend, and general
allowances and enforces connection counts, bandwidth, idle timeouts, and maximum
lifetimes. Turtle routing is a separate anonymous multi-hop file/search
mechanism, not the basic NAT connection path.

Sources: [technical overview](https://retroshare.readthedocs.io/en/latest/),
[network and relay settings](https://retroshare.readthedocs.io/en/latest/user-guide/settings),
[connection strategy](https://github.com/RetroShare/libretroshare/blob/c2827b7dcbd5f6a05f718c4a0d87eeedcc9b555b/src/dht/connectstatebox.cc),
[UDP relay](https://github.com/RetroShare/libretroshare/blob/c2827b7dcbd5f6a05f718c4a0d87eeedcc9b555b/src/tcponudp/udprelay.cc),
[BitDHT connection flow](https://github.com/RetroShare/BitDHT/blob/d1af0a357a94c47d0e486bee1e5052df660cfa1f/src/bitdht/bdconnection.cc).

Transferable lessons: keep direct setup, proxy-assisted traversal, and ongoing
forwarding as distinct roles with an explicit budgeted ladder. Do not copy its
custom STUN wire format, BitDHT, TCP-on-UDP, or permanent NAT classifications.

### WebRTC standards findings

ICE assumes an external signaling channel, gathers multiple candidate types,
and performs STUN connectivity checks. TURN supplies relayed candidates when a
direct path cannot be established. WebRTC requires ICE and TURN support,
including TURN over TCP and TLS for UDP-blocking firewalls; data channels run
SCTP over DTLS over ICE.

Sources: [RFC 8445 — ICE](https://www.rfc-editor.org/rfc/rfc8445.html),
[RFC 8656 — TURN](https://www.rfc-editor.org/rfc/rfc8656.html),
[RFC 8835 — WebRTC transports](https://www.rfc-editor.org/rfc/rfc8835.html).

A Nostr relay can carry SDP/ICE and service records, but is not thereby a STUN
or TURN server. Reachable volunteers may co-locate those services while keeping
their protocol roles and budgets distinct.

### Yggdrasil findings

Yggdrasil can make a NATed node reachable on its overlay address after an
outbound peering is established, including behind CGNAT. It still requires a
configured or locally discovered peer. Direct peers can see IP addresses, and
remote Internet peerings are not discovered automatically. Requiring every
client to join another overlay is unnecessary for the selected browser-compatible
architecture.

Sources: [Yggdrasil FAQ](https://yggdrasil-network.github.io/faq.html),
[routing overview](https://yggdrasil-network.github.io/about.html).

### Production evidence and its limits

ProbeLab's IPFS/DCUtR measurements report approximately **70% aggregate
conditional hole-punch success**, **82.9%** for the measured
port-restricted-cone class, and roughly **36% of DCUtR-advertising NATed peers
never obtaining the relay reservation required to attempt punching**. These are
not predicted WebRTC/Hyfae rates. They show that hole punching is valuable but
helper availability and fallback must be first-class state.

Sources: [ProbeLab summary](https://probelab.io/blog/can-libp2p-punch-through-nats/),
[full measurement report](https://github.com/probe-lab/dcutr-project/blob/main/docs/dcutr-final-report.md).

### Resulting design constraints

- Start with a useful relay path, then upgrade; never block recovery on a hole
  punch.
- Verify mapped/observed addresses independently before advertising them.
- Use recent per-address evidence rather than permanent NAT labels.
- Separate verification, introduction, event service, and TURN forwarding
  capabilities.
- Keep helper quotas local, expiring, and resource-aware.
- Use ICE restart and Nostr-level backfill after network changes instead of a
  custom SSU2 migration protocol.
- Measure Hyfae's own setup success, direct-path rate, fallback rate, time to
  recovery, and bytes moved rather than importing IPFS performance claims.
