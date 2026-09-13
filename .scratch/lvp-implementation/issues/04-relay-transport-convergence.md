# 04: Relay transport + convergence

**What to build:** A live connection to real Nostr relays over WSS on the new network layer, plus the relay-selection behavior that makes Hyfae's networking actually resilient rather than a fixed list a user types in once. On first run, the client connects to a small hardcoded set of bootstrap relays (day-zero ignition only). From there, it actively converges toward better-coverage relays as it learns which relays the people it follows actually use — reusing the existing greedy set-cover selection logic already proven in the old codebase, not reinventing the algorithm. This selection keeps running and adjusting over time; it isn't a one-time choice made at startup.

**Blocked by:** 02 (publishing/reading relay lists needs a signer)

**Status:** ready-for-agent

- [ ] A fresh install with no configured relays can still connect to the network and start operating, via the hardcoded bootstrap seed.
- [ ] The client can publish an event to and read events from a real relay over WSS.
- [ ] As the client learns which relays the people it follows use (via their published relay lists), it converges its connections toward better-coverage relays rather than staying fixed on the bootstrap set.
- [ ] Convergence is ongoing, not one-time — introducing a new followed person with different relay usage visibly shifts which relays the client prefers.
- [ ] A user can still manually add a relay, and manual and automatic selection coexist without one silently overriding the other in a surprising way.
