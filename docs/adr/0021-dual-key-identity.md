# Dual-key identity and per-device peer-address announcement

> **Retired 2026-11-16.** ADR 0051's follow-up removed the native
> Yggdrasil/libp2p transport and its device key/address announcements. Current
> identity is the Nostr key and its local or browser-extension signer custody;
> no dual-key Yggdrasil identity runs. The text below is design history.

Each identity holds a Nostr secp256k1 key for protocol identity/signing and, per device, an ed25519 key for that device's self-certifying Yggdrasil address — kept independent rather than derived from one keyspace, since a node's Nostr identity and its mesh addresses should be able to rotate separately. Multi-device is real and near-term (phone, server, PC with different capabilities, kept in sync), not a someday concern, though cross-device signing delegation (`RemoteSigner`, ADR 0004) is deferred separately.

A device's address is never bound to identity via shared key material — it is tied via a signed, periodically-refreshed peer-address announcement event (see ADR 0012), which is simpler and already working. This supersedes the `Reachability`/`DeviceLink` design as originally specified in early architecture notes, which was never built.
