# FriendBridge rescoped: cross-transport bridging only

FriendBridge's purpose is narrower than originally framed: it is not a general fix for relay-convergence lag (ADR 0013 already addresses that), but specifically for bridging users isolated on different transports — a Tor-only user and a clearnet user, for instance — who cannot share a relay at all regardless of how well convergence works, because they are not on the same network layer. A friend running multiple transports acts as the courier between two otherwise-disconnected networks.

Deferred until Tor/I2P support exists — both are enum-only today in every tree, outside the WSS + Yggdrasil transport scope adopted for the least-viable product (ADR 0012).
