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

// TestSubscriber_RebalanceReadsRedirectsWhenReplanExcludesRelay proves the
// core mechanism ticket 20 adds: offered a (congested, alternative) pair,
// RebalanceReads only tears down and replaces a subscription whose OWN
// filter, re-planned right now, genuinely no longer includes the congested
// relay — not an assumption that Healer's single alternative pick applies
// to every affected subscription.
//
// Honesty note (recorded in the ticket's Comments too): today's ranking
// pipeline (RelaysByTagActivity, selectByCoverageLocked, rankEndpoints)
// never excludes a relay purely for being Congested — only reorders it —
// so this scenario drives the exclusion through a tag-activity shift
// instead, which is a real, production code path that DOES exclude by
// recomputing membership. It exercises the exact mechanics (replan, skip-
// or-redirect, watermark carryover, old-cancelled/new-live swap) that will
// also be what fires the day something (a future, separate change) makes
// sustained congestion a hard-exclusion criterion the way IsUserDisabled
// already is.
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
// includes the "congested" relay (the common case today, since nothing in
// the ranking pipeline excludes on congestion alone — see the sibling
// test's honesty note), RebalanceReads must not tear anything down. Tearing
// down a subscription that has nowhere better to go trades "slow" for
// "nothing", which is exactly what the ticket's "only act when a materially
// better alternative exists" rule exists to prevent.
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
