# P2P layer scope for the least-viable product

Type: grilling
Status: open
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
