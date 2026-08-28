package network

import (
	"encoding/json"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Relay-coordination event kinds. Both are trust-gated on ingest so a hostile
// peer cannot steer honest clients off a relay.
//
// The split follows the relay's lifetime:
//   - a temp/topical relay getting crowded is transient news → an ephemeral kind
//     (relays are not expected to store it);
//   - a change to a stable outbox/inbox relay is durable state → a replaceable
//     kind (the latest one per author wins, like a NIP-65 relay list).
const (
	// KindRelayCongestion announces that a temp/topical relay is overloaded and
	// suggests an alternative. Ephemeral range (20000-29999); sits with the
	// 21000/21001 want-list family.
	KindRelayCongestion = 21002
	// KindRelayMigration announces that the author moved one of its own
	// outbox/inbox relays. Replaceable range (10000-19999). 11002 is used rather
	// than 10063 to avoid the Blossom BUD-03 server-list overlap.
	KindRelayMigration = 11002
)

// CongestionNotice says "the relay CrowdedRelay is too busy for Tag; use
// SuggestedRelay instead". It is advisory and expires — receivers apply a
// temporary ranking penalty, they do not drop the relay outright.
type CongestionNotice struct {
	From           string    `json:"from"`            // sender pubkey
	CrowdedRelay   string    `json:"crowded_relay"`   // relay ID that is overloaded
	SuggestedRelay string    `json:"suggested_relay"` // relay ID to use instead
	Tag            string    `json:"tag,omitempty"`   // topic the congestion applies to, if any
	ExpiresAt      time.Time `json:"expires_at"`      // after this the notice is ignored
}

// RelayMigration says "I, From, moved my OldRelay to NewRelay" for the given
// relay role. Receivers rewrite that pubkey's relay list, mirroring a NIP-65
// update, so future delivery to From follows the move.
type RelayMigration struct {
	From      string    `json:"from"`       // author whose relay list changes
	OldRelay  string    `json:"old_relay"`  // relay ID being retired
	NewRelay  string    `json:"new_relay"`  // relay ID replacing it
	Type      RelayType `json:"relay_type"` // RelayOutbox or RelayInbox
	Addresses []Address `json:"addresses"`  // how to reach NewRelay
}

// ToNote encodes the notice as a publishable Note. author is the sender, whose
// pubkey also fills From so the ingest side can trust-gate on it.
func (n CongestionNotice) ToNote(author social.Contact) Note {
	n.From = author.Node.Pubkey
	return eventNote(author, KindRelayCongestion, n)
}

// ParseCongestion decodes a congestion notice from a note, returning false if the
// note is not one or is malformed. From is taken from the note author, not the
// payload, so it always reflects who actually signed it.
func ParseCongestion(note Note) (CongestionNotice, bool) {
	if note.Kind != KindRelayCongestion {
		return CongestionNotice{}, false
	}
	var n CongestionNotice
	if err := json.Unmarshal([]byte(note.Content), &n); err != nil {
		return CongestionNotice{}, false
	}
	n.From = note.Author.Node.Pubkey
	if n.CrowdedRelay == "" {
		return CongestionNotice{}, false
	}
	return n, true
}

// ToNote encodes the migration as a publishable Note.
func (m RelayMigration) ToNote(author social.Contact) Note {
	m.From = author.Node.Pubkey
	return eventNote(author, KindRelayMigration, m)
}

// ParseMigration decodes a migration from a note, returning false if the note is
// not one or is malformed.
func ParseMigration(note Note) (RelayMigration, bool) {
	if note.Kind != KindRelayMigration {
		return RelayMigration{}, false
	}
	var m RelayMigration
	if err := json.Unmarshal([]byte(note.Content), &m); err != nil {
		return RelayMigration{}, false
	}
	m.From = note.Author.Node.Pubkey
	if m.NewRelay == "" {
		return RelayMigration{}, false
	}
	return m, true
}

// eventNote is the shared JSON-in-Content encoding for coordination events.
func eventNote(author social.Contact, kind int, payload any) Note {
	body, _ := json.Marshal(payload)
	return Note{
		Author:    author,
		Kind:      kind,
		Content:   string(body),
		Timestamp: time.Now(),
	}
}
