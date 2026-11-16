package rendezvous_test

import (
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Network-pooling ticket 10, module tier: the capabilities person-document
// publishes once at boot, signed, through the delivery queue — and the
// subscription leg ingests a peer's document into the planner map.

func TestRendezvous_PublishesCapabilitiesAtBoot(t *testing.T) {
	h, _, id := newSetup(t)

	// Run's boot publish rides the delivery queue asynchronously — the
	// same leg as the relay list and the watermark.
	require.Eventually(t, func() bool {
		h.pub.mu.Lock()
		defer h.pub.mu.Unlock()
		for _, note := range h.pub.notes {
			if note.Kind == network.KindCapabilities {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond, "the capabilities document publishes at boot")

	h.pub.mu.Lock()
	defer h.pub.mu.Unlock()
	var published network.Note
	for _, note := range h.pub.notes {
		if note.Kind == network.KindCapabilities {
			published = note
			break
		}
	}
	require.Equal(t, id.Signer.Pubkey(), published.Author.Node.Pubkey, "signed by the node's identity")

	doc, ok := network.ParseNodeCapabilities(published)
	require.True(t, ok)
	// The base network protocols are always compiled in; the optional
	// planes key on siblings this engine does not construct.
	assert.True(t, doc.Protocols[network.CapWantlist], "wantlist-v1 is always claimed")
	assert.True(t, doc.Protocols[network.CapNegentropy], "negentropy-v1 is always claimed")
	assert.False(t, doc.Protocols[network.CapWebRTCMedia], "no media module in this engine: not claimed")
}

func TestRendezvous_IngestsCapabilitiesDocument(t *testing.T) {
	h, e, _ := newSetup(t)

	// A peer's document arrives as a wire event through the engine's
	// subscription delivery — the same path ingestRelayList rides.
	doc := network.NodeCapabilities{V: 1, Protocols: map[string]bool{
		network.CapNegentropy: true,
	}}
	body := doc.ToNote(social.Contact{Node: social.NewNode("peer-capable", "")})
	evt := &nostr.Event{
		Kind:      network.KindCapabilities,
		PubKey:    "peer-capable",
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Content:   body.Content,
	}
	e.DeliverEvent(evt)

	// The planner map answers the capability lookup the gap flow makes.
	assert.True(t, h.view.PeerHasCapability("peer-capable", network.CapNegentropy),
		"the ingested document lands in the planner map")
	assert.False(t, h.view.PeerHasCapability("peer-capable", network.CapWebRTCMedia))
	assert.False(t, h.view.PeerHasCapability("stranger", network.CapNegentropy),
		"a pubkey with no document stays a stock nostr client")
}
