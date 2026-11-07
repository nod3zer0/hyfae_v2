package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The media leg's listen set must agree with the relays Subscribe actually dials.
func mediaLegFilter(self string) Filter {
	return SignalFilter(self, KindMediaSignal)
}

func seedIDs() []string {
	out := make([]string, 0, len(DefaultBootstrapRelays))
	for _, r := range DefaultBootstrapRelays {
		out = append(out, r.ID)
	}
	return out
}

// TestStandRelays_ADayZeroPlanNamesTheBootstrapSeeds guards the media leg's
// day-zero read set: a node with no pins and no graph still reads signaling
// somewhere, because Subscribe refuses to stand a subscription on nothing.
// The media who-has opener therefore has relay candidates without a discovery
// announcement or a new connection.
func TestStandRelays_ADayZeroPlanNamesTheBootstrapSeeds(t *testing.T) {
	view := NewNetworkView()
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)

	assert.Equal(t, seedIDs(), conn.StandRelays(mediaLegFilter("self")),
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
	got := conn.StandRelays(mediaLegFilter("self"))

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
	got := conn.StandRelays(mediaLegFilter("self"))

	require.Contains(t, got, "wss://reachable.example")
	assert.NotContains(t, got, "wss://known.example",
		"naming a relay we cannot dial spends a peer's dial on a dead end")
}

// A host that built no planner gets an empty answer, not a panic: the announcement
// is the only caller that asks this without dialling, and it treats empty as
// "cannot say".
func TestStandRelays_WithoutAPlannerSaysNothing(t *testing.T) {
	var conn *ConnectionManager
	assert.Nil(t, conn.StandRelays(mediaLegFilter("self")))

	view := NewNetworkView()
	assert.Nil(t, NewConnectionManager(nil, view).StandRelays(mediaLegFilter("self")))
}
