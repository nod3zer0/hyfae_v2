package network

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type homeDialer struct {
	calls map[string]int
	fail  map[string]error
}

func newHomeDialer() *homeDialer {
	return &homeDialer{calls: map[string]int{}, fail: map[string]error{}}
}
func (*homeDialer) Transport() Transport { return TransportWSS }
func (d *homeDialer) Dial(addr Address) (Conn, error) {
	d.calls[addr.Addr]++
	if err := d.fail[addr.Addr]; err != nil {
		return nil, err
	}
	id := addr.Addr
	return newScriptedConn(Endpoint{Relay: Relay{ID: id, Addresses: []Address{addr}}}), nil
}

func homeRelay(id string) Relay {
	return Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: id}}, Type: RelayOutbox}
}

func TestEnsureHomeAnchorsIsIdempotentAndReconnects(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("alice", []Relay{homeRelay("home-a")})
	dialer := newHomeDialer()
	cm := NewConnectionManager(NewRendezvous(view, "alice", social.NewFollowGraph()), view)
	cm.RegisterDialer(dialer)

	require.NoError(t, cm.EnsureHomeAnchors("alice"))
	require.NoError(t, cm.EnsureHomeAnchors("alice"))
	assert.Equal(t, 1, dialer.calls["home-a"], "an unchanged Home configuration must not redial")
	assert.True(t, cm.leases.protected("home-a"))
	require.Len(t, cm.homeRelays(), 1)

	require.NoError(t, cm.disconnect("home-a", true))
	convergence := NewConvergence(cm, view, "alice", social.NewFollowGraph())
	convergence.converge()
	assert.Equal(t, 2, dialer.calls["home-a"], "the persistent Home lease provides an explicit reconnect target")
}

func TestReadPlanIncludesCurrentHomeAnchors(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("someone-else", []Relay{homeRelay("home-fallback")})
	dialer := newHomeDialer()
	cm := NewConnectionManager(NewRendezvous(view, "alice", social.NewFollowGraph()), view)
	cm.RegisterDialer(dialer)
	require.NoError(t, cm.SetHomeAnchors([]Relay{homeRelay("home-fallback")}))

	ids := endpointIDs(cm.readPlan(Filter{GraphScoped: true}))
	assert.Contains(t, ids, "home-fallback",
		"a Home anchor is a subscription target even when the graph plan does not name it")
}

func TestReadPlanUsesHealthyPooledRelayWhenSelectedHomeDegrades(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	dead := homeRelay("home-dead")
	view.SetRelayList("alice", []Relay{dead})
	view.PinRelay(dead)
	view.SetDegraded(dead.ID, true)
	dialer := newHomeDialer()
	cm := NewConnectionManager(NewRendezvous(view, "alice", social.NewFollowGraph()), view)
	cm.RegisterDialer(dialer)
	healthy := homeRelay("home-healthy")
	view.SetRelayList("someone-else", []Relay{healthy})
	require.NoError(t, cm.Connect(healthy))
	// A later failed operation can make Alive false while the pooled
	// connection itself remains healthy. The read fallback uses the live
	// connection, not this later snapshot alone.
	view.RecordDial(Endpoint{Relay: healthy}, fmt.Errorf("incidental read failure"))

	ids := endpointIDs(cm.readPlan(Filter{GraphScoped: true}))
	assert.Contains(t, ids, healthy.ID,
		"a healthy pooled route joins the subscription plan when the selected Home is degraded")
}

func TestHomeReplacementKeepsIncumbentWhenSuccessorFails(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("alice", []Relay{homeRelay("home-a")})
	dialer := newHomeDialer()
	cm := NewConnectionManager(NewRendezvous(view, "alice", social.NewFollowGraph()), view)
	cm.RegisterDialer(dialer)
	require.NoError(t, cm.EnsureHomeAnchors("alice"))

	view.SetRelayList("alice", []Relay{homeRelay("home-b")})
	dialer.fail["home-b"] = fmt.Errorf("dial refused")
	assert.Error(t, cm.EnsureHomeAnchors("alice"))
	assert.NotNil(t, cm.home["home-a"], "failed successor must not evict the working incumbent")
	assert.True(t, cm.leases.protected("home-a"))

	delete(dialer.fail, "home-b")
	require.NoError(t, cm.EnsureHomeAnchors("alice"))
	assert.NotNil(t, cm.home["home-b"])
	assert.Nil(t, cm.home["home-a"])
	assert.False(t, cm.leases.protected("home-a"), "the completed replacement releases the old home lease")
}

func TestEnsureHomeAnchorsFallsBackToTwoSeedsOnlyAtDayZero(t *testing.T) {
	view := NewNetworkView()
	cm := NewConnectionManager(NewRendezvous(view, "alice", social.NewFollowGraph()), view)
	dialer := newHomeDialer()
	cm.RegisterDialer(dialer)
	view.SetTransportUsable(TransportWSS, true)

	require.NoError(t, cm.EnsureHomeAnchors("alice"))
	assert.Len(t, cm.home, homeAnchorTarget)
	assert.Equal(t, homeAnchorTarget, cm.leases.homeExpected)
	for _, seed := range DefaultBootstrapRelays[:homeAnchorTarget] {
		assert.Equal(t, 1, dialer.calls[seed.ID], "each declared day-zero Home seed is dialed once")
	}
}
