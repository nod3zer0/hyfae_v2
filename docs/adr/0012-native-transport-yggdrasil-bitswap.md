# Native transport: Yggdrasil-as-libp2p-transport, Bitswap, CID; no DHT

**Retired 2026-11-16.** The native Yggdrasil/libp2p host, Bitswap exchange,
Swarm module, and Swarm UI/configuration are removed. Event traffic stays on
Nostr relays; media uses relay-signaled WebRTC or HTTP/Blossom. The local
content-addressed chunk store remains, but no native Bitswap exchange runs.
The rest of this decision is retained as history.

`pkg/swarm` is kept as-is (see ADR 0001) rather than replaced: Yggdrasil is embedded and wraps as a genuine libp2p `TransportConstructor`, alongside a plain TCP transport; Bitswap runs real content exchange over a working blockstore; content-addressing is real CIDv1/SHA2-256/multihash with UnixFS-DAG chunking for large files. None of this matched what was reported broken (rendezvous convergence, WoT computation). *(2026-10-30: "kept as-is" no longer describes its location — the stack moved to `pkg/v3/network/p2p/swarm` when ADR 0001's exception was discharged, see [0045](0045-the-pre-v3-tree-is-retired.md); the technology decision this ADR makes stands.)*

No DHT — Bitswap's content router is an explicit no-op. Hyfae's peers are mobile, personal devices, not the long-lived nodes a DHT assumes; relay-gossiped local signaling is both faster and better suited to what P2P is actually for here (fast local sharing, synchronized viewing) than Kademlia routing. Peer/content discovery relies entirely on the same relay-based mechanism as topic→relay discovery (ADR 0013), not a second, P2P-native discovery layer.

A device's network address (Yggdrasil, libp2p) lives only in its own signed, periodically-refreshed peer-address announcement — never duplicated into profile metadata, since addresses change far more often than profile data and duplication only invites drift.
