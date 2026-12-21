package rendezvous

// Own presence publication (post-notice forwarding ticket).
//
// The forwarding family's single periodic emission: every
// PresencePublishCadence the module re-issues its presence edition — the
// relays the node currently holds standing connections to — signed through
// the same seam every state publication here uses. The edition's timestamp
// is the whole freshness story: forwarder claims borrow their liveness from
// it (a claim without a fresh presence is stale), so nothing else in the
// family republishes on a timer and no per-subject emission tier is ever
// stressed. Peers record the edition through the view's RecordPresence,
// emission-gated at their side; our own claim freshness never depends on
// the echo coming back.
//
// A node with no standing connections publishes nothing — the honest
// answer to "am I active", the same silence-first rule the relay-list
// edition follows for a node with no pins. Best-effort throughout: a
// failure skips this round and retries the next cadence, never blocking
// anything.

import (
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// PresencePublishCadence is how often the Run worker re-issues the presence
// edition. Package-level var, not a const, so tests can shrink it before
// the engine is constructed (the WatermarkCadence rule).
var PresencePublishCadence = network.PresenceRepublishCadence

// buildPresence reads the live connection set and signs the edition.
func (r *Rendezvous) buildPresence() (network.Note, error) {
	var relays []string
	if r.conn != nil {
		relays = r.conn.ConnectedRelayIDs()
	}
	return r.buildPresenceFrom(relays)
}

// buildPresenceFrom signs the presence edition for the given relay set —
// the pure half, so tests can pin the wire shape without a dialed pool.
// An empty set is an error, not an empty edition — silence, not a claim of
// holding nothing.
func (r *Rendezvous) buildPresenceFrom(relays []string) (network.Note, error) {
	if r.self == "" {
		return network.Note{}, fmt.Errorf("rendezvous: no identity configured")
	}
	if r.signer == nil {
		return network.Note{}, fmt.Errorf("rendezvous: no signer configured")
	}
	if len(relays) == 0 {
		return network.Note{}, fmt.Errorf("rendezvous: no standing connections to advertise")
	}
	relays = append([]string(nil), relays...)
	sort.Strings(relays)
	if len(relays) > network.BudgetPresenceRelays {
		relays = relays[:network.BudgetPresenceRelays]
	}
	note := network.Presence{Relays: relays}.ToNote(
		social.Contact{Node: social.NewNode(r.self, "")})
	if r.resourceBinder != nil {
		bound, err := r.resourceBinder(note)
		if err != nil {
			return network.Note{}, fmt.Errorf("rendezvous: bind family presence: %w", err)
		}
		return bound, nil
	}
	signed, err := network.SignNote(r.signer, note)
	if err != nil {
		return network.Note{}, fmt.Errorf("rendezvous: sign presence: %w", err)
	}
	return signed, nil
}
