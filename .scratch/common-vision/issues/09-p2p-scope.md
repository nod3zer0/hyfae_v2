# P2P layer scope for the least-viable product

Type: grilling
Status: resolved
Blocked by: 01

## Question

What must the P2P layer actually do for the least-viable product?

Current state:

- Live tree has **embedded Yggdrasil wrapped as a libp2p transport** (`pkg/yggdrasil` + `pkg/swarm`, `yggdrasil-go` v0.5.14 + yggstack), behind a `!nop2p` build tag with no-op stubs. libp2p (bitswap/DHT) is real.
- v3 has a `Transport` enum (WSS/Yggdrasil/P2P/I2P/Tor) and `Dialer`/`Conn`/`Endpoint` interfaces with **zero non-test implementations**.
- Multi-relay handling and CID/content-addressing were both named as broken.
- WebRTC is an indirect dependency only; I2P and Tor are enum constants with no code.

**Partially pre-answered while resolving [Minimum rendezvous](06-minimum-rendezvous.md):** both WSS and Yggdrasil are required for the LVP, not WSS-only. Yggdrasil provides persistent device addresses used to find friends directly, and is wanted for P2P media (images/video) since it simplifies that path. This ticket still owns the full design: how Yggdrasil addressing integrates with friend-finding, and the CID/media question below.

Decide:

- Confirm and detail: Yggdrasil for direct friend-reachability (persistent device address) and P2P media transport — what concretely does "finding a friend via Yggdrasil" look like, and how does a client learn a friend's Yggdrasil address in the first place (a `Reachability`-style event, or something simpler for the LVP)?
- Does Yggdrasil stay *a libp2p transport* (as it's embedded today, wrapped via `pkg/yggdrasil`+`pkg/swarm`) or become a peer of libp2p? Note this composition contradicts how `design_notes.md` framed them as alternatives.
- What CID/content-addressing is for, given media is the only obvious consumer.

Outcome revisits ADR 0006 (Yggdrasil native / WebRTC browser).

## Answer

### Headline correction: `pkg/swarm` is the most mature subsystem in the live backend, and this reopens part of the migration route decision

The audit found real, working infrastructure, not scaffolding: `pkg/yggdrasil` embeds `yggdrasil-go` as a genuine libp2p `TransportConstructor`; `pkg/swarm` runs real Bitswap content exchange over a working `SQLiteBlockstore`, plus a custom `/hyfae/route` gossip protocol; CID is real CIDv1/SHA2-256/multihash with UnixFS-DAG chunking for large files; friend addresses are already discoverable via a signed, periodically-refreshed Kind-10094 Nostr event with an `imeta`-tag fallback and Blossom HTTP mirroring; there's working frontend UI (P2P Swarm settings, P2P Stats, cached media). None of this matches the description of what was reported broken (rendezvous convergence, WoT computation) — the user described this specific area as "wonky," not failed.

**Resolved: `pkg/swarm` is excluded from [Migration route](01-migration-route.md)'s "not ported" list.** It is kept as a standalone module, wired into whatever new engine/router substrate emerges, while `pkg/network`/`pkg/relay`/`pkg/rendezvous` are still replaced by v3/network as originally decided — v3 has zero P2P transport implementations of any kind, so replacing working Bitswap/CID/Yggdrasil with nothing would be a regression, not progress. **Caveat, not resolved here**: this call is based on an audit of surface completeness, not a deep correctness review — the user has not personally read this code, and a real quality/security pass on `pkg/swarm` before it carries production traffic is recommended, not assumed done.

### Devices are a real, near-term concept — not deferred as informal

Corrected from the initial recommendation: devices matter now, not just as future scaffolding. One identity spans multiple devices (phone, server, PC) with different capabilities, and this is load-bearing for keeping data in sync across them — consistent with `CONTEXT.md`'s existing `Identity`/`Device` split and ADR 0019's dual-key model.

**Resolved on the redundancy question**: the Yggdrasil address lives **only** in the dedicated, periodically-refreshed peer-address event — never duplicated into the slow-changing profile (kind 0 metadata). A device's network address changes far more often than profile data; storing it in both places creates a stale-profile-vs-live-event drift bug for no benefit, since the event already carries its own freshness via periodic republication.

**Not resolved, deferred**: full `DeviceLink` delegation (remote-signing, NIP-46-style asymmetry between a key-holding device and a delegate) is bigger than the LVP needs — a 10-friend, one-month test is unlikely to need cross-device signing delegation, since each tester most likely runs one device. What's built today (each device independently announces its own address, signed by the shared identity key) is kept and is naturally multi-device-capable in principle; whether concurrent multi-device announcements need explicit disambiguation (so two live devices under one identity don't overwrite each other's address record) is an implementation detail for whoever builds this, not a vision-level decision.

### No DHT — confirmed, for a sharper reason than originally offered

Bitswap's no-op content router (`routinghelpers.Null{}`) stays. The real reasoning: Hyfae's peers are not stable, long-lived nodes the way a DHT assumes — they're mobile/personal devices — and relay-gossiped local signaling is faster and better suited to what P2P is actually for here (fast local sharing: memes, synchronized video watching, small-group real-time exchange) than Kademlia routing would be. This is a better justification than "avoids duplicating relay-based discovery," though both hold.

**Named as a real future idea, not decided now**: a dedicated IPFS-style pinning-service module (a stable/server-tier node offering content permanence) was raised and set aside — the user's own read is that relay-based rendezvous plus local signaling is sufficient and faster for this network's actual shape, but a pinning service remains a live idea for later, not ruled out.
