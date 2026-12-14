package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registerTagRelays makes id1..idN resolvable (an address in the registry)
// without claiming any author relationship — RelaysByTagActivity resolves
// candidates purely by ID, and an unregistered ID has no address, which
// bestEndpoint drops silently (rankEndpoints' "not marked seen" branch).
func registerTagRelays(view *NetworkView, ids ...string) {
	relays := make([]Relay, len(ids))
	for i, id := range ids {
		relays[i] = relayA(id, RelayOutbox)
	}
	view.SetRelayList("registrar", relays)
}

// This historical tag-activity shift drives membership independently of the
// congestion exclusion added in ticket 22. It exercises the redirect mechanics:
// watermark carryover and replacing the old subscription with the fresh plan.
// Ticket 22 has a separate test that drives the same path with SetCongested.
func TestSubscriber_ReplanRetriesFailedCoordinationSubscribe(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.PinRelay(relayA("home", RelayOutbox))
	peer := &fakeConn{subErr: assert.AnError}
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&addressAwareDialer{
		transport: TransportWSS,
		byAddr:    map[string]Conn{"wss://home": peer},
	})
	subscriber := NewSubscriber(conn)
	fulfiller := NewFulfiller(conn, NewNoteStore(8), contact("self"))
	subscriber.SetFulfiller(fulfiller)
	require.NoError(t, subscriber.Start())
	defer subscriber.Stop()
	defer fulfiller.Stop()

	_, err := subscriber.Subscribe(CoordinationFilter())
	require.Error(t, err, "the initial relay outage must be observable")
	peer.mu.Lock()
	peer.subErr = nil
	peer.mu.Unlock()

	subscriber.ReplanCoordination()
	subscriber.mu.Lock()
	registered := len(subscriber.subs)
	pending := subscriber.pendingCoordination
	subscriber.mu.Unlock()
	assert.Equal(t, 1, registered, "the replan retries a failed initial registration")
	assert.Nil(t, pending, "a successful retry clears the pending filter")
}

func TestSubscriber_ReplanKeepsLiveCoordinationOnReplacementFailure(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.PinRelay(relayA("home", RelayOutbox))
	peer := &fakeConn{}
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&addressAwareDialer{
		transport: TransportWSS,
		byAddr:    map[string]Conn{"wss://home": peer},
	})
	subscriber := NewSubscriber(conn)
	require.NoError(t, subscriber.Start())
	defer subscriber.Stop()

	firstSub, err := subscriber.Subscribe(CoordinationFilter())
	require.NoError(t, err)
	peer.mu.Lock()
	peer.subErr = assert.AnError
	peer.mu.Unlock()

	subscriber.ReplanCoordination()
	subscriber.mu.Lock()
	registered := append([]*Subscription(nil), subscriber.subs...)
	pending := subscriber.pendingCoordination
	subscriber.mu.Unlock()
	require.Len(t, registered, 1, "a failed replacement must leave the live leg registered")
	assert.Same(t, firstSub, registered[0])
	assert.Nil(t, pending, "a live leg must not also queue a duplicate pending retry")

	peer.mu.Lock()
	peer.subErr = nil
	peer.mu.Unlock()
	subscriber.ReplanCoordination()
	subscriber.mu.Lock()
	registered = append([]*Subscription(nil), subscriber.subs...)
	subscriber.mu.Unlock()
	require.Len(t, registered, 1)
	assert.NotSame(t, firstSub, registered[0])
	assert.Eventually(t, func() bool {
		select {
		case _, alive := <-firstSub.Notes:
			return !alive
		default:
			return false
		}
	}, time.Second, 5*time.Millisecond, "the old leg closes only after its replacement stands")
}

func TestSubscriber_IgnoresOwnFetchEcho(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.PinRelay(relayA("home", RelayOutbox))
	peer := &fakeConn{}
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&addressAwareDialer{
		transport: TransportWSS,
		byAddr:    map[string]Conn{"wss://home": peer},
	})
	subscriber := NewSubscriber(conn)
	fulfiller := NewFulfiller(conn, NewNoteStore(8), contact("self"))
	subscriber.SetSelf("self")
	subscriber.SetFulfiller(fulfiller)
	require.NoError(t, subscriber.Start())
	defer subscriber.Stop()
	defer fulfiller.Stop()

	fetch := FetchRequest{Handle: "own-fetch", IDs: []string{"missing"}}.ToNote(contact("self"))
	subscriber.ingest(fetch)
	assert.Empty(t, peer.publishedSnapshot(), "a self-echoed fetch must not be answered by its sender")
}

func TestSubscriber_RebalanceReadsRedirectsWhenReplanExcludesRelay(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	registerTagRelays(view, "A", "B", "C")

	// Budget is 2 (BudgetTagRelays). A=3, B=5: both ≤ budget, both selected.
	for i := 0; i < 3; i++ {
		view.RecordTagActivity("mycology", "A")
	}
	for i := 0; i < 5; i++ {
		view.RecordTagActivity("mycology", "B")
	}

	connA, connB, connC := &fakeConn{}, &fakeConn{}, &fakeConn{}
	dialer := &addressAwareDialer{
		transport: TransportWSS,
		byAddr: map[string]Conn{
			"wss://A": connA,
			"wss://B": connB,
			"wss://C": connC,
		},
	}
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(dialer)

	subscriber := NewSubscriber(conn)
	require.NoError(t, subscriber.Start())
	defer subscriber.Stop()

	filter := Filter{Tags: []string{"mycology"}}
	firstSub, err := subscriber.Subscribe(filter)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"A", "B"}, firstSub.Relays, "both candidates fit the budget initially")

	// A note arrives on B before the redirect, advancing the watermark
	// RebalanceReads must carry over.
	seenAt := time.Now().Add(-time.Minute)
	connB.subCh <- Note{ID: "n1", Timestamp: seenAt}
	require.Eventually(t, func() bool {
		subscriber.mu.Lock()
		defer subscriber.mu.Unlock()
		return subscriber.watermarks[firstSub].Equal(seenAt)
	}, time.Second, 5*time.Millisecond, "forward must record the watermark before rebalance reads it")

	// C overtakes A: counts become A=3, B=5, C=4 — top 2 by activity is now
	// [B, C], excluding A. This is the "congestion recorded elsewhere
	// changed the picture" moment ticket 20's RebalanceReads reacts to.
	for i := 0; i < 4; i++ {
		view.RecordTagActivity("mycology", "C")
	}

	subscriber.RebalanceReads(Relay{ID: "A"}, Relay{ID: "C"})

	subscriber.mu.Lock()
	require.Len(t, subscriber.subs, 1, "the excluded subscription is replaced, not added alongside")
	newSub := subscriber.subs[0]
	carriedWatermark := subscriber.watermarks[newSub]
	_, oldWatermarkStillTracked := subscriber.watermarks[firstSub]
	subscriber.mu.Unlock()

	assert.NotSame(t, firstSub, newSub, "a fresh subscription is created, not the old one mutated")
	assert.ElementsMatch(t, []string{"B", "C"}, newSub.Relays, "the replan result, A excluded")
	assert.True(t, carriedWatermark.Equal(seenAt), "the redirect must not refetch backlog the old subscription already watermarked past")
	assert.False(t, oldWatermarkStillTracked, "the old subscription's bookkeeping must not leak")

	assert.Eventually(t, func() bool {
		select {
		case _, alive := <-firstSub.Notes:
			return !alive
		default:
			return false
		}
	}, time.Second, 5*time.Millisecond, "the superseded subscription must actually be cancelled")
}

// TestSubscriber_RebalanceReadsLeavesAloneWithNoBetterAlternative proves the
// ticket's other half: when re-planning the subscription's own filter still
// includes the relay without a congestion verdict, RebalanceReads leaves the
// original subscription untouched. A slow-only source gets the same protection
// through ticket 22's last-resort fallback, separately tested at the planner.
func TestSubscriber_RebalanceReadsLeavesAloneWithNoBetterAlternative(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	registerTagRelays(view, "A", "B")
	view.RecordTagActivity("mycology", "A")
	view.RecordTagActivity("mycology", "B")

	connA, connB := &fakeConn{}, &fakeConn{}
	dialer := &addressAwareDialer{
		transport: TransportWSS,
		byAddr:    map[string]Conn{"wss://A": connA, "wss://B": connB},
	}
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(dialer)

	subscriber := NewSubscriber(conn)
	require.NoError(t, subscriber.Start())
	defer subscriber.Stop()

	firstSub, err := subscriber.Subscribe(Filter{Tags: []string{"mycology"}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"A", "B"}, firstSub.Relays)

	// Nothing about the candidate set changed — a fresh plan still wants both.
	subscriber.RebalanceReads(Relay{ID: "A"}, Relay{ID: "B"})

	subscriber.mu.Lock()
	defer subscriber.mu.Unlock()
	require.Len(t, subscriber.subs, 1)
	assert.Same(t, firstSub, subscriber.subs[0], "the original subscription must be untouched")
}
