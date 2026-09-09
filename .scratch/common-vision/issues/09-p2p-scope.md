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

Decide:

- For 10 friends on mobile and desktop, is P2P required at all, or do public relays over WSS suffice with P2P as post-LVP?
- If required: which transports, and does Yggdrasil stay *a libp2p transport* or become a peer of libp2p? Note this composition contradicts how `design_notes.md` framed them as alternatives.
- What CID/content-addressing is for, given media is the only obvious consumer.

Outcome revisits ADR 0006 (Yggdrasil native / WebRTC browser).
