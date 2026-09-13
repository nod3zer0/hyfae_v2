# 15: Carry `pkg/swarm` into the new contract

**What to build:** The existing P2P layer — Yggdrasil transport, libp2p, Bitswap-based content exchange, content-addressed media — registered as a module under the new module contract (ticket 01), with its internal behavior unchanged. This is integration work, not a rewrite: the existing implementation is real and working and should not be re-architected as part of this ticket. Alongside it, the existing mechanism for a device announcing its own network address (so friends can find it directly) continues to work under the new contract, still stored only in its own dedicated announcement, never duplicated into profile data.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] The P2P subsystem starts and stops correctly as a module under the new engine, using the module contract's lifecycle rather than its own bespoke startup path.
- [ ] Existing P2P functionality (content exchange, address announcement) is verified still working after the move — no behavior regression.
- [ ] A device's network address is discoverable by a friend via the existing announcement mechanism, unchanged.
- [ ] No part of this ticket modifies Yggdrasil, libp2p, Bitswap, or CID handling internals — only how the subsystem plugs into the engine.
