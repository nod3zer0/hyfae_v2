package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestQuery_StampsSeenOnAndMergesOrigins fetches the same note from two relays
// and asserts it is returned once with both relays recorded as origins.
func TestQuery_StampsSeenOnAndMergesOrigins(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("author", []Relay{relayA("r1", RelayOutbox), relayA("r2", RelayOutbox)})

	c1 := &fakeConn{queryNotes: []Note{{ID: "n1", Content: "hi"}}}
	c2 := &fakeConn{queryNotes: []Note{{ID: "n1", Content: "hi"}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&multiConnDialer{transport: TransportWSS, conns: []*fakeConn{c1, c2}})

	notes, err := mgr.Query(Filter{Authors: []string{"author"}})
	require.NoError(t, err)
	require.Len(t, notes, 1, "duplicate note merged")
	assert.ElementsMatch(t, []string{"r1", "r2"}, notes[0].SeenOn)
}

// TestSubscriber_RecordsTagActivityAndIngestsCongestion drives a live Subscriber
// loop over a fake relay stream and asserts both the tag-activity and the
// congestion-ingest side effects land in the view.
func TestSubscriber_RecordsTagActivityAndIngestsCongestion(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("author", []Relay{relayA("r1", RelayOutbox)})

	conn := &fakeConn{ep: Endpoint{Relay: Relay{ID: "r1"}}}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	sub := NewSubscriber(mgr)
	require.NoError(t, sub.Start())
	defer sub.Stop()

	_, err := sub.Subscribe(Filter{Authors: []string{"author"}})
	require.NoError(t, err)
	require.NotNil(t, conn.subCh, "Subscribe should have opened the stream")

	// A normal note carrying a tag.
	conn.subCh <- Note{ID: "n1", Tags: []string{"go"}}
	// A congestion event from (trusted, no oracle) peer. The expiry is
	// mandatory at the ingest seam (the sweep's security fix, ticket 01
	// of the quick-fix batch): a zero ExpiresAt would read as a permanent
	// demotion, and ParseCongestion refuses that shape.
	conn.subCh <- CongestionNotice{CrowdedRelay: "rX", SuggestedRelay: "rY", ExpiresAt: time.Now().Add(time.Hour)}.ToNote(contact("peer"))

	assert.Eventually(t, func() bool {
		tagged := endpointIDsFromRelays(view.RelaysByTagActivity("go", 5))
		return len(tagged) == 1 && tagged[0] == "r1" && view.CongestionPenalty("rX") > 0
	}, time.Second, 10*time.Millisecond)

	// The plain note is delivered to the caller; the congestion event is not.
	assert.Eventually(t, func() bool {
		notes := sub.Drain()
		return len(notes) == 1 && notes[0].ID == "n1"
	}, time.Second, 10*time.Millisecond)
}

// ─── discovered-relay routing (ticket 20) ─────────────────────────────────────

// TestGetOptimalRelays_TagQueryConsultsDiscoveredRelays proves the routing
// half of topic-relay discovery (ticket 20): a tag-scoped read consults
// the relays adopted from trusted kind:30002 signals (ticket 10's
// discovered surface) — appended after the locally-observed tag-activity
// relays, so an adopted relay is additional, never a replacement.
func TestGetOptimalRelays_TagQueryConsultsDiscoveredRelays(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// A relay with observed tag activity always has a known address in the
	// real system (we saw its traffic); register it so bestEndpoint can use it.
	view.SetRelayList("author", []Relay{relayA("r-active", RelayOutbox)})
	view.RecordTagActivity("mycology", "r-active")
	view.SetDiscoveredRelays("mycology", []Relay{relayA("r-discovered", RelayTemp)})

	r := NewRendezvous(view, "self", nil)
	eps := r.GetOptimalRelays(Filter{Tags: []string{"mycology"}})

	ids := endpointIDs(eps)
	assert.Contains(t, ids, "r-active", "tag-activity relay must still be selected")
	assert.Contains(t, ids, "r-discovered", "the adopted (discovered) relay must be consulted")
}

// TestGetOptimalRelays_NoDiscoveredCandidatesIsStatusQuo proves ticket
// 20's never-worse guarantee at the planner level: with no discovered
// relays for the tag, selection is exactly what it was before discovery
// existed — the tag-activity relays alone.
func TestGetOptimalRelays_NoDiscoveredCandidatesIsStatusQuo(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("author", []Relay{relayA("r-active", RelayOutbox)})
	view.RecordTagActivity("mycology", "r-active")

	r := NewRendezvous(view, "self", nil)
	eps := r.GetOptimalRelays(Filter{Tags: []string{"mycology"}})

	assert.Equal(t, []string{"r-active"}, endpointIDs(eps))
}
