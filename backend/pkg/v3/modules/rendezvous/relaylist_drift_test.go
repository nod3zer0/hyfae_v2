package rendezvous_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The relay-row drift the world-scale gate proved (subscription-liveness
// ticket 06, finding 5): 13 of 1,000 followed authors' relay rows pointed
// at the wrong hubs mid-run, so their maintenance queries read absence at
// hubs that held nothing, and the coverage plateaued at 989/1,000. The
// rows later healed — which is what made the wobble between runs.
//
// These tests replay a mixed kind-10002 stream through the engine's
// subscription delivery — the exact path the bulk relay-list fetch and
// the live tail both ride — and assert every seeded row still names its
// own hub after the replay, whatever the interleaving.

// staticSigner signs events for a peer without an engine: a real
// generated key whose pubkey the event carries — the event's pubkey is
// the signer's, never something the payload could set.
type staticSigner struct{ id *identity.Identity }

func newPeerSigner(t *testing.T) *staticSigner {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	return &staticSigner{id: id}
}

func (s *staticSigner) Sign(evt *nostr.Event) error { return s.id.Signer.Sign(evt) }
func (s *staticSigner) pubkey() string              { return s.id.Signer.Pubkey() }

// relayListWire builds a peer's kind-10002 wire event the way the peer's
// own publisher would emit it: signed by the peer, relay rows in the
// r-tags, JSON-in-content like every coordination event.
func relayListWire(t *testing.T, signer *staticSigner, relayURL string) nostr.Event {
	t.Helper()
	peer := signer.pubkey()
	body := network.Note{
		Kind:      network.KindRelayList,
		Content:   fmt.Sprintf(`{"relays":1}`),
		Timestamp: time.Now(),
		Author:    social.Contact{Node: social.NewNode(peer, "")},
	}
	signed, err := network.SignNote(signer, body)
	require.NoError(t, err)
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(signed.Raw, &evt))
	evt.Tags = nostr.Tags{
		{"r", relayURL, "write"},
		{"r", relayURL, "read"},
	}
	return evt
}

func TestRelayListIngest_ReplayNeverReplacesForeignRows(t *testing.T) {
	env := relayListSetup(t, nil)

	// Seed 1,000 authors' relay rows — each author's own hub, the shape
	// the sim's gate seeded before the drift appeared.
	const authors = 1000
	for i := range authors {
		pk := fmt.Sprintf("author-%04d", i)
		hub := fmt.Sprintf("wss://hub-%04d.example", i)
		env.h.view.SetRelayList(pk, []network.Relay{
			{ID: hub, Type: network.RelayOutbox},
			{ID: hub, Type: network.RelayInbox},
		})
	}

	// A mixed replay stream: each author's own edition re-delivered
	// (the sweep's re-publish), interleaved with an edition whose rows
	// name ANOTHER author's hub — the drift's suspected shape: rows
	// keyed to an author the event does not belong to.
	signers := make(map[string]*staticSigner, authors)
	for i := range authors {
		pk := fmt.Sprintf("author-%04d", i)
		signers[pk] = newPeerSigner(t)
	}
	for round := range 3 {
		for i := range authors {
			pk := fmt.Sprintf("author-%04d", i)
			evt := relayListWire(t, signers[pk], fmt.Sprintf("wss://hub-%04d.example", i))
			env.e.DeliverEvent(&evt)
			if round%2 == 0 {
				otherHub := fmt.Sprintf("wss://hub-%04d.example", (i+1)%authors)
				crossed := relayListWire(t, signers[pk], otherHub)
				env.e.DeliverEvent(&crossed)
			}
		}
	}

	// Every seeded row still names its own hub — under the correct
	// key, in full, outbox and inbox halves intact.
	for i := range authors {
		pk := fmt.Sprintf("author-%04d", i)
		ownHub := fmt.Sprintf("wss://hub-%04d.example", i)
		assert.Equal(t, []string{ownHub}, relayIDs(env.h.view.OutboxRelays(pk)),
			"author %04d's outbox row drifted to a foreign hub", i)
		assert.Equal(t, []string{ownHub}, relayIDs(env.h.view.InboxRelays(pk)),
			"author %04d's inbox row drifted to a foreign hub", i)
	}
}

func TestRelayListIngest_RapidBurstKeepsEveryRowKeyedToItsAuthor(t *testing.T) {
	env := relayListSetup(t, nil)

	const authors = 300
	for i := range authors {
		pk := fmt.Sprintf("author-%04d", i)
		hub := fmt.Sprintf("wss://hub-%04d.example", i)
		env.h.view.SetRelayList(pk, []network.Relay{
			{ID: hub, Type: network.RelayOutbox},
		})
	}
	// The burst: 300 editions delivered in one fan-in burst, the order
	// the response broker's replay produces under load.
	for i := range authors {
		signer := newPeerSigner(t)
		evt := relayListWire(t, signer, fmt.Sprintf("wss://hub-%04d.example", i))
		env.e.DeliverEvent(&evt)
	}

	for i := range authors {
		pk := fmt.Sprintf("author-%04d", i)
		ownHub := fmt.Sprintf("wss://hub-%04d.example", i)
		assert.Equal(t, []string{ownHub}, relayIDs(env.h.view.OutboxRelays(pk)),
			"author %04d's row did not survive the burst", i)
	}
}
