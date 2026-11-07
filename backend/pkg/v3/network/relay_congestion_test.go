package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetOptimalRelaysCongestionExclusionAndRecovery(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("owner", []Relay{
		relayA("r-crowded", RelayOutbox),
		relayA("r-healthy", RelayOutbox),
	})
	view.RecordTagActivity("go", "r-crowded")
	view.RecordTagActivity("go", "r-crowded")
	view.RecordTagActivity("go", "r-healthy")
	r := NewRendezvous(view, "self", nil)

	view.SetCongested("r-crowded", true)
	assert.Equal(t, []string{"r-healthy"}, endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}})))

	view.SetCongested("r-crowded", false)
	assert.Equal(t, []string{"r-crowded", "r-healthy"}, endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}})))
}

func TestGetOptimalRelaysCongestedCandidatesDoNotConsumeTagBudget(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("owner", []Relay{
		relayA("r-crowded-a", RelayOutbox),
		relayA("r-crowded-b", RelayOutbox),
		relayA("r-healthy", RelayOutbox),
	})
	for _, id := range []string{"r-crowded-a", "r-crowded-b"} {
		view.RecordTagActivity("go", id)
		view.RecordTagActivity("go", id)
		view.SetCongested(id, true)
	}
	view.RecordTagActivity("go", "r-healthy")
	r := NewRendezvous(view, "self", nil)

	assert.Equal(t, []string{"r-healthy"}, endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}})))
}

func TestGetOptimalRelaysRetainsCongestedOnlyAndDisabledSources(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("owner", []Relay{
		relayA("r-crowded-a", RelayOutbox),
		relayA("r-crowded-b", RelayOutbox),
		relayA("r-disabled", RelayOutbox),
	})
	for _, id := range []string{"r-crowded-a", "r-crowded-b", "r-disabled"} {
		view.RecordTagActivity("go", id)
		view.SetCongested(id, true)
	}
	view.SetUserDisabled("r-disabled", true)
	r := NewRendezvous(view, "self", nil)

	assert.ElementsMatch(t, []string{"r-crowded-a", "r-crowded-b"}, endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}})))
}

func TestGetOptimalRelaysPeerCongestionRecoversOnExpiry(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("owner", []Relay{
		relayA("r-crowded", RelayOutbox),
		relayA("r-healthy", RelayOutbox),
	})
	view.RecordTagActivity("go", "r-crowded")
	view.RecordTagActivity("go", "r-healthy")
	r := NewRendezvous(view, "self", nil)
	require.True(t, view.RecordCongestion(CongestionNotice{
		From:         "peer",
		CrowdedRelay: "r-crowded",
		ExpiresAt:    time.Now().Add(20 * time.Millisecond),
	}))
	assert.False(t, view.Health("r-crowded").Congested, "an expiring report must not become a persistent local verdict")
	assert.Equal(t, []string{"r-healthy"}, endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}})))
	assert.Eventually(t, func() bool {
		return assert.ObjectsAreEqual(
			[]string{"r-crowded", "r-healthy"},
			endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}})),
		)
	}, time.Second, 10*time.Millisecond, "the last report's expiry must re-admit the relay")
}

func TestSelectByCoverageOutboxCongestedFallbackAndRecovery(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("alice", []Relay{relayA("r-crowded", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-healthy", RelayOutbox)})
	view.SetCongested("r-crowded", true)
	assert.Equal(t, []string{"r-healthy"}, endpointIDsFromRelays(view.SelectByCoverageOutbox([]string{"alice", "bob"}, 4, nil)))
	view.SetCongested("r-crowded", false)
	assert.ElementsMatch(t, []string{"r-crowded", "r-healthy"}, endpointIDsFromRelays(view.SelectByCoverageOutbox([]string{"alice", "bob"}, 4, nil)))

	onlyCrowded := NewNetworkView()
	onlyCrowded.SetRelayList("alice", []Relay{relayA("r-crowded", RelayOutbox)})
	onlyCrowded.SetCongested("r-crowded", true)
	assert.Equal(t, []string{"r-crowded"}, endpointIDsFromRelays(onlyCrowded.SelectByCoverageOutbox([]string{"alice"}, 4, nil)))
}

func TestBestAlternativeHonorsAndExpiresPeerCongestion(t *testing.T) {
	view := NewNetworkView()
	view.registry["r-crowded"] = relayA("r-crowded", RelayTemp)
	require.True(t, view.RecordCongestion(CongestionNotice{
		From:         "peer",
		CrowdedRelay: "r-crowded",
		ExpiresAt:    time.Now().Add(20 * time.Millisecond),
	}))
	_, ok := view.BestAlternative("self")
	assert.False(t, ok, "Healer must not migrate onto a currently reported-congested relay")
	assert.Eventually(t, func() bool {
		relay, ok := view.BestAlternative("self")
		return ok && relay.ID == "r-crowded"
	}, time.Second, 10*time.Millisecond, "an expired report must no longer disqualify the alternative")
}

func TestSubscriberRebalanceReadsRedirectsFromCongestedRelay(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	registerTagRelays(view, "A", "B")
	view.RecordTagActivity("mycology", "A")
	view.RecordTagActivity("mycology", "B")
	connA, connB := &fakeConn{}, &fakeConn{}
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&addressAwareDialer{
		transport: TransportWSS,
		byAddr:    map[string]Conn{"wss://A": connA, "wss://B": connB},
	})
	subscriber := NewSubscriber(conn)
	require.NoError(t, subscriber.Start())
	defer subscriber.Stop()

	firstSub, err := subscriber.Subscribe(Filter{Tags: []string{"mycology"}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"A", "B"}, firstSub.Relays)

	view.SetCongested("A", true)
	subscriber.RebalanceReads(Relay{ID: "A"}, Relay{ID: "B"})

	subscriber.mu.Lock()
	defer subscriber.mu.Unlock()
	require.Len(t, subscriber.subs, 1)
	assert.NotSame(t, firstSub, subscriber.subs[0])
	assert.Equal(t, []string{"B"}, subscriber.subs[0].Relays)
}
