# Prior-art research: cooperation protocols over Nostr

Date: 2026-11-12
Scope: benchmark of Hyfae's cooperation plane (NIP-HR content requests,
kind-21006 WebRTC media signaling, compromise/migration labels, relay
coordination machinery) against existing decentralized-cooperation systems.
Sister file: `research.md` (current media-sharing state). Reassessment against
the current ticket state: `issues/08-cooperative-incentives-reassessment.md`.
Thesis frame: ADR 0007 — WoT replaces payment as the anti-free-rider mechanism;
this file is what the rest of the field does instead.

## 1. Nostr ecosystem

- **Search and location — [NIP-50](https://github.com/nostr-protocol/nips/blob/master/50.md), [NIP-65](https://github.com/nostr-protocol/nips/blob/master/65.md), [NIP-66](https://github.com/nostr-protocol/nips/blob/master/66.md).**
  NIP-50 adds implementation-defined full-text `search` filters; NIP-65
  advertises author read/write relays; NIP-66 publishes measured relay liveness
  and capabilities. All locate *servers and text*. Hyfae's want-list discovers
  *peers holding matching events* with WoT admission control — a different
  question no NIP answers.
- **Set reconciliation — [NIP-77 Negentropy](https://github.com/nostr-protocol/nips/blob/master/77.md).**
  Client–relay or relay–relay peers recursively compare fingerprints over
  timestamp/ID ranges, reveal only differing IDs, then transfer events with
  ordinary `EVENT`/`REQ`. Far more bandwidth-efficient than holder discovery
  for mostly-overlapping collections, but selects no trustworthy responders
  and carries no blobs.
- **HTTP media — [NIP-96](https://github.com/nostr-protocol/nips/blob/master/96.md), [NIP-B7 Blossom](https://github.com/nostr-protocol/nips/blob/master/B7.md), [BUD-02](https://github.com/hzrd149/blossom/blob/master/buds/02.md), [BUD-03](https://github.com/hzrd149/blossom/blob/master/buds/03.md), [NIP-98](https://github.com/nostr-protocol/nips/blob/master/98.md).**
  Blossom stores immutable bytes at `GET /<sha256>`; BUD-02 uploads, BUD-03
  mirrors lists, NIP-98 HTTP-auth. Hyfae already uses this as the HTTP tier
  (tickets 06–07); what Blossom never does is live-holder discovery or
  chunk-routing between clients.
- **File-attachment events — [NIP-94](https://github.com/nostr-protocol/nips/blob/master/94.md), [nostr-torrent](https://github.com/lovvtide/nostr-torrent).**
  Both carry `url` + hash metadata only; neither offers a P2P transfer plane.
- **Collaboration surfaces — [NIP-54 wiki](https://github.com/nostr-protocol/nips/blob/master/54.md), [NIP-72 moderated communities](https://github.com/nostr-protocol/nips/blob/master/72.md), [NIP-29 relay-enforced groups](https://github.com/nostr-protocol/nips/blob/master/29.md).**
  NIP-54 and NIP-72 are client-enforced (now preferred); NIP-29 is
  relay-enforced. Hyfae's trust-weighted, viewer-local variants generalize
  them.
- **App/identity plumbing — [NIP-89](https://github.com/nostr-protocol/nips/blob/master/89.md), [NIP-07](https://github.com/nostr-protocol/nips/blob/master/07.md), [NIP-05](https://github.com/nostr-protocol/nips/blob/master/05.md).**
  Handler recommendations are WoT-shaped already; nothing there does
  resource sharing.
- **[NIP-57 zaps](https://github.com/nostr-protocol/nips/blob/master/57.md).**
  Payment events. Receipts are wallet assertions, not independently
  verifiable delivery proofs — they cannot enforce service budgets. Rejected
  by ADR 0007 regardless.
- **Nostr WebRTC prior art — [issue #771](https://github.com/nostr-protocol/nips/issues/771), [NIP-AC PR #2461](https://github.com/nostr-protocol/nips/pull/2461).**
  #771 prototyped relay-message + STUN WebRTC setup; NIP-AC proposes encrypted
  p-addressed SDP/ICE events and "who holds identifier" announcements. Hyfae
  is not the first relay-signaled WebRTC design, but is the only one with
  UnixFS swarm transfer, WoT budgets and duplicate suppression. Swarmstr
  ([repo](https://github.com/ptrio42/swarmstr.com)) is a Q&A client despite
  the name — not file swarming.

## 2. Other P2P / federated networks

- **BitTorrent — [BEP 3](https://www.bittorrent.org/beps/bep_0003.html), [BEP 5](https://www.bittorrent.org/beps/bep_0005.html).**
  Trackers return peers by infohash; Kademlia DHT distributes the same
  function; verified-piece exchange with choke/request/cancel state. Mature
  swarm scheduling and trackerless scale beyond Hyfae, but exposes IPs and has
  no identities or per-requester WoT policy.
- **IPFS — [Bitswap](https://specs.ipfs.tech/bitswap-protocol/), [UnixFS](https://specs.ipfs.tech/unixfs/).**
  Want-lists, `DontHave` messages, ledgers, content-addressed DAGs (Hyfae
  reuses the chunk vocabulary). Bitswap's exchange state machine (cancels,
  in-flight limits, peer scoring) is the piece Hyfae's blob plane only
  partially mirrors.
- **Secure Scuttlebutt — [protocol guide](https://ssbc.github.io/scuttlebutt-protocol-guide/), [EBT](https://github.com/ssbc/epidemic-broadcast-trees).**
  Hash-linked per-author logs, epidemic broadcast trees, sequence-directed
  replication. Elegant feed sync without servers; single-device identities,
  no relay fallback.
- **Matrix — [federation API](https://spec.matrix.org/latest/server-server-api/).**
  Signed HTTPS PDUs, room-DAG `/backfill` and `/get_missing_events`.
  Bounded interactive gap-filling between servers — the federated analogue of
  NIP-HR — but homeserver-centric.
- **ATProto/Bluesky — [sync spec](https://atproto.com/specs/sync), [backfill guide](https://atproto.com/guides/backfilling).**
  CAR files, signed commit DAG, firehose replay. Deterministic gap detection
  stronger than Hyfae's counters, but aggregation concentrates in big
  PDSes/relays and full-network backfill is resource-intensive.
- **Farcaster — [architecture](https://docs.farcaster.xyz/learn/architecture/overview), [Snapchain](https://snapchain.farcaster.xyz/whitepaper).**
  Onchain identity, offchain messages ordered into validator-gossiped blocks
  with sequence-gap recovery and pruning. Ordered blocks beat heuristic relay
  convergence for convergence; cost is validator consensus and sacrificed
  long-term history.
- **Briar — [BSP](https://code.briarproject.org/briar/briar-spec/-/blob/master/protocols/BSP.md).**
  `OFFER`/`REQUEST`/`MESSAGE`/`ACK` over Tor with exponential retransmit and
  batch/eager modes. Closest published analogue to NIP-HR's two-phase shape;
  built for intermittent high-latency transports, no public discovery.
- **Ricochet Refresh — [protocol v3](https://github.com/blueprint-freespeech/ricochet-refresh/blob/main/doc/protocol-v3.md).**
  Every contact a Tor onion service, channels per stream. Stronger metadata
  privacy, weaker offline replication and multi-source retrieval.

## 3. WebRTC signaling / media delivery

- **WebTorrent — [bittorrent-tracker](https://github.com/webtorrent/bittorrent-tracker).**
  HTTP/UDP trackers return endpoints; WebSocket trackers relay browser WebRTC
  offers/answers keyed by infohash. Same relay-as-signaling pattern as kind
  21006, production-tested at scale — without identity, trust, or budgets.
- **PeerTube — [architecture](https://docs.joinpeertube.org/contribute/architecture).**
  HTTP/webseed + HLS, WebSocket tracker signaling, P2P opt-in per video.
  NAT-resilient, browser-compatible delivery; administrator-driven rather
  than requester/WoT-driven.
- **Matrix VoIP — [client-server API](https://spec.matrix.org/latest/client-server-api/#voice-over-ip).**
  WebRTC with TURN relayed through homeservers; the SFU model for hard NATs.

## 4. Identity compromise / migration

- **Nostr primitives — [NIP-26](https://github.com/nostr-protocol/nips/blob/master/26.md), [NIP-39](https://github.com/nostr-protocol/nips/blob/master/39.md), [NIP-49](https://github.com/nostr-protocol/nips/blob/master/49.md).**
  Delegation, external-identity verification, encrypted key storage — none
  supplies a post-compromise social migration path.
- **Social rotation proposal — [issue #101](https://github.com/nostr-protocol/nips/issues/101) (closed, unstandardized).**
  Old-key revocation + transitive endorsements + client quarantine pending
  verification. Hyfae advances the idea with explicit self/compromise/migration
  labels and viewer-weighted decisions instead of a global threshold.
- **ATProto — [account recovery](https://atproto.com/guides/account-recovery).**
  DID documents with replaceable repo signing keys and pre-registered
  prioritized rotation keys. Deterministic recovery without social
  agreement; requires advance setup and `did:plc` governance.
- **Farcaster — [contracts](https://docs.farcaster.xyz/learn/architecture/contracts), [recovery guide](https://docs.farcaster.xyz/developers/guides/accounts/recover-account), [Safe](https://docs.safe.global/advanced/smart-account-overview).**
  Recovery address (possibly m-of-n) transfers the stable FID to a new key.
  Objective finality and separated custody; chain fees and infrastructure.

## 5. Backfill / syndication / archival

- **NNTP — [RFC 3977](https://www.rfc-editor.org/rfc/rfc3977).**
  `IHAVE`/`CHECK`, `NEWNEWS`, article-by-ID retrieval: ID-before-body
  exchange decades before NIP-HR; server-to-server transfer included.
- **RSS 2.0 — [specification](https://www.rssboard.org/rss-specification).**
  GUID/date polling; no multi-provider reconciliation.
- **IPFS — [persistence](https://docs.ipfs.tech/concepts/persistence/).**
  Pinning as the explicit archival act; Hyfae's protected-state vs
  refetchable-cache split is the trust-scoped generalization.

## 6. Trust-weighted fact-checking

- **X Community Notes — [ranking docs](https://github.com/twitter/communitynotes/blob/main/documentation/under-the-hood/ranking-notes.md).**
  Notes need agreement from raters who usually disagree (bridging), plus
  sufficient ratings. Hyfae's WoT-weighted checks can miss cluster
  coordination; CN needs a large shared corpus and centralized recomputation.

## Incentives literature relevant to ADR 0007 (cooperative, not paid)

- **Levin et al., "BitTorrent is an Auction" ([SIGCOMM 2008](http://ccr.sigcomm.org/online/files/p243-levin.pdf))** — BitTorrent's
  tit-for-tat does not actually give users incentives to follow the protocol;
  micro-accounting breeds strategic clients.
- **Private-community measurement ([Meulpolder et al., IPTPS 2010](http://static.usenix.org/event/iptps10/tech/full_papers/Meulpolder.pdf))** —
  where tit-for-tat fails, effective communities substitute *social* ratio
  enforcement and reputation — structurally what Hyfae's WoT does.
- **One-hop reputations ([Piatek et al., NSDI 2008](https://static.usenix.org/events/nsdi08/tech/full_papers/piatek/piatek_html/index.html))** —
  reciprocity through one-hop reputation beats byte-accounting for altruistic
  seeding participation.
- **WebTorrent** ships with no tit-for-tat at all: browser seeding is
  automatic, invisible, and altruistic; participation comes from
  zero-friction defaults, not enforcement.
- **PeerTube** keeps P2P opt-in-but-default-on per video, invisible to the
  user; contribution is a side effect of watching, never a task.

## What this means for the thesis

The field splits three ways: pay (zaps, storage deals), enforce
(tit-for-tat, ratio), or make sharing frictionless and social
(WebTorrent/PeerTube defaults, private-tracker communities, one-hop
reputation). Hyfae's bet — trust-tiered generosity — is closest to the third
family, and the literature says that family works best when serving is
automatic, visible enough to feel meaningful, and never a strategic game. See
`issues/08-cooperative-incentives-reassessment.md` for the per-recommendation
reassessment against the current ticket state.
