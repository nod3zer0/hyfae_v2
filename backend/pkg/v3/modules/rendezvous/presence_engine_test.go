package rendezvous_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// findPresence returns the first presence edition the recording publisher
// saw from self.
func findPresence(pub *recordingPublisher, self string) (network.Presence, bool) {
	pub.mu.Lock()
	defer pub.mu.Unlock()
	for _, n := range pub.notes {
		if n.Kind == network.KindPresence && n.Author.Node.Pubkey == self {
			var p network.Presence
			if err := json.Unmarshal([]byte(n.Content), &p); err == nil {
				return p, true
			}
		}
	}
	return network.Presence{}, false
}

// TestPresenceWorker_PublishesOnCadenceWhenConnected pins the Run leg's
// two rules: a node holding no standing connections publishes nothing
// (silence, not an empty edition), and once a connection exists the
// shrunken cadence's next tick emits a signed presence edition listing it.
func TestPresenceWorker_PublishesOnCadenceWhenConnected(t *testing.T) {
	rendezvous.PresencePublishCadence = 50 * time.Millisecond
	t.Cleanup(func() { rendezvous.PresencePublishCadence = network.PresenceRepublishCadence })

	we, id, _ := watermarkSetup(t)
	self := id.Signer.Pubkey()

	// the boot pass finds no standing connections and stays silent —
	// give it a beat, then assert the silence held
	time.Sleep(120 * time.Millisecond)
	_, ok := findPresence(we.pub, self)
	assert.False(t, ok, "no connections, no presence edition")

	// a live standing connection exists: the next cadence tick advertises it
	require.NoError(t, we.h.conn.Connect(network.Relay{
		ID:        "wss://r1",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://r1"}},
	}))
	assert.Eventually(t, func() bool {
		_, ok := findPresence(we.pub, self)
		return ok
	}, 2*time.Second, 10*time.Millisecond, "the presence leg advertises the live connection set")
	p, ok := findPresence(we.pub, self)
	require.True(t, ok)
	assert.Contains(t, p.Relays, "wss://r1")
}
