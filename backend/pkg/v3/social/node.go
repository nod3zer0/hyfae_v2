package social

// Node is one party's public identity record. Name and AvatarURL are
// the NIP-01 kind-0 profile metadata this node has seen for them
// (kind-0-profiles ticket 03): a name set in any standard Nostr
// client arrives here through the profile module's subscription.
// Both empty for a party whose kind-0 this node has never ingested
// -- callers fall back to the pubkey, never a fabricated name.
//
// UpdatedAt is the winning kind-0 event's created_at: the guard a
// stale replayed edition cannot roll back (SaveNode drops it).
type Node struct {
	Pubkey      string
	Description string
	Name        string
	AvatarURL   string
	UpdatedAt   int64
}

func NewNode(pubkey, description string) Node {
	return Node{Pubkey: pubkey, Description: description}
}
