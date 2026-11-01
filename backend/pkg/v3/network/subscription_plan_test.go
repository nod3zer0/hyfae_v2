package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// What a node says about where it listens (kind 11003) has to be the answer to the
// same question Subscribe answers by dialling. These pin the read half of that —
// and specifically the peer leg's filter shape, graph-scoped and p-tagged, whose
// plan is the one the announcement quotes.

// peerLegFilter is the relayleg subscription's shape as the announcement quotes
// it. Built through SignalFilter rather than spelled out, because the whole value
// of StandRelays is that the publisher and the socket ask about the same filter —
// a test with its own copy would pass while the two drifted apart.
func peerLegFilter(self string) Filter {
	return SignalFilter(self, KindMediaSignal, KindPeerSignal)
}

func seedIDs() []string {
	out := make([]string, 0, len(DefaultBootstrapRelays))
	for _, r := range DefaultBootstrapRelays {
		out = append(out, r.ID)
	}
	return out
}

// TestStandRelays_ADayZeroPlanNamesTheBootstrapSeeds is the mechanism the discovery
// kind depends on: a node with no pins and no graph still reads coordination kinds
// somewhere, because Subscribe refuses to stand a subscription on nothing. Naming
// those relays is therefore true — and it is why joining CoordinationKinds() buys
// peer discovery without a new connection.
func TestStandRelays_ADayZeroPlanNamesTheBootstrapSeeds(t *testing.T) {
	view := NewNetworkView()
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	assert.Equal(t, seedIDs(), conn.StandRelays(peerLegFilter("self")),
		"a graph-scoped filter with no graph falls to the same fallback Subscribe dials")
}

func TestStandRelays_APinJoinsThePlanAndIsNamedOnce(t *testing.T) {
	view := NewNetworkView()
	home := relayA("wss://home.example", RelayOutbox)
	view.PinRelay(home)
	// The same relay as a seed too: pin and fallback are two names for one relay,
	// and an announcement listing it twice would spend the listen budget on a
	// duplicate rather than on two places a peer can reach us.
	seed := DefaultBootstrapRelays[0]
	view.PinRelay(Relay{ID: seed.ID, Addresses: seed.Addresses, Type: RelayTemp})

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	got := conn.StandRelays(peerLegFilter("self"))

	require.Contains(t, got, "wss://home.example")
	seen := map[string]int{}
	for _, id := range got {
		seen[id]++
	}
	for id, n := range seen {
		assert.Equalf(t, 1, n, "relay %q named %d times — a peer would dial it twice for one offer", id, n)
	}
}

// TestStandRelays_OmitsARelayItCouldNotDial is the honesty property the published
// announcement leans on: rankEndpoints drops an address-less relay, so what this
// returns is a set this node could itself subscribe to, not a list of names it
// once heard.
func TestStandRelays_OmitsARelayItCouldNotDial(t *testing.T) {
	view := NewNetworkView()
	follows := social.NewFollowGraph()
	follows.Follow("self", "lena")
	// One of lena's outbox relays we have an address for, one we do not — the
	// shape a peer's kind-10002 leaves behind when our registry knows nothing.
	view.SetRelayList("lena", []Relay{
		{ID: "wss://known.example"},
		relayA("wss://reachable.example", RelayOutbox),
	})

	conn := NewConnectionManager(NewRendezvous(view, "self", follows), view)
	got := conn.StandRelays(peerLegFilter("self"))

	require.Contains(t, got, "wss://reachable.example")
	assert.NotContains(t, got, "wss://known.example",
		"naming a relay we cannot dial spends a peer's dial on a dead end")
}

// A host that built no planner gets an empty answer, not a panic: the announcement
// is the only caller that asks this without dialling, and it treats empty as
// "cannot say".
func TestStandRelays_WithoutAPlannerSaysNothing(t *testing.T) {
	var conn *ConnectionManager
	assert.Nil(t, conn.StandRelays(peerLegFilter("self")))

	view := NewNetworkView()
	assert.Nil(t, NewConnectionManager(nil, view).StandRelays(peerLegFilter("self")))
}
