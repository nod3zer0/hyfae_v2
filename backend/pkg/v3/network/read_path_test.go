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
	// A congestion event from a (trusted, no oracle) peer.
	conn.subCh <- CongestionNotice{CrowdedRelay: "rX", SuggestedRelay: "rY"}.ToNote(contact("peer"))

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
