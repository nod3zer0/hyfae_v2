# Dual-key identity: Nostr + Yggdrasil

Each node/identity holds two keypairs — a Nostr secp256k1 key for protocol identity/signing, and an ed25519 key for its self-certifying Yggdrasil address — rather than deriving one from the other or picking a single keyspace. The two protocols require different curves/key shapes, and keeping them independent lets a node's Nostr identity and its mesh-network address rotate or be revoked separately.
