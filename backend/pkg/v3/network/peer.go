package network

// PeerID identifies a participant by its Nostr public key. Relay serving uses
// the same identity for contribution accounting and follow-aware policy.
// Event transfer itself uses the relay want-list protocol, not direct sessions.
type PeerID string
