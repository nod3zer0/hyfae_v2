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
	Website     string
	Name        string
	AvatarURL   string
	// The avatar's P2P identity (identity-presentation ticket 03's
	// parity fix): the same content-addressed extensions posts carry.
	// When AvatarURL is empty but AvatarSHA256 is set, the avatar is
	// resolved through the media plane (local store, P2P, HTTP), the
	// same ladder post attachments ride.
	AvatarCID    string
	AvatarSHA256 string
	UpdatedAt    int64
}

func NewNode(pubkey, description string) Node {
	return Node{Pubkey: pubkey, Description: description}
}
