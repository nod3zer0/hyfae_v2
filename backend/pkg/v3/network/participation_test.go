package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ─── participation sinks (relays-as-trackers ticket 05) ───────────────────────

// TestFulfiller_ParticipationRowsFollowTheServing pins the fulfiller's
// fires: a delivered fetch is an event-plane out row with the bytes that
// moved, and a want the gate refused is a relay-plane declined row. The
// score never counts a decline — the row exists for the service ratio.
func TestFulfiller_ParticipationRowsFollowTheServing(t *testing.T) {
	f, _, _ := fulfillerSetup(t, nil, 0)
	var rows []ParticipationRecord
	f.SetParticipationSink(func(rec ParticipationRecord) { rows = append(rows, rec) })

	require.True(t, f.OnFetch(fetchRequest(nil)))
	require.Len(t, rows, 1)
	assert.Equal(t, ParticipationOut, rows[0].Direction)
	assert.Equal(t, ParticipationPlaneEvent, rows[0].Plane)
	assert.Equal(t, "requester", rows[0].Peer)
	assert.Positive(t, rows[0].Items)
	assert.Positive(t, rows[0].Bytes)

	// A distrusted requester's want: the want plane answers at every
	// tier now (the no-cap decision) — the relay-plane row records the
	// answered have, and the tier's rank lives in the serve queue.
	f2, _, _ := fulfillerSetup(t, oracle{"requester": 0.1}, 0.5)
	var rows2 []ParticipationRecord
	f2.SetParticipationSink(func(rec ParticipationRecord) { rows2 = append(rows2, rec) })
	require.True(t, f2.OnDiscovery(discoveryRequest()))
	require.Len(t, rows2, 1)
	assert.Equal(t, ParticipationPlaneRelay, rows2[0].Plane)
	assert.Equal(t, ParticipationOut, rows2[0].Direction)
	assert.Positive(t, rows2[0].Items)
	assert.Equal(t, 0, rows2[0].Declined)
	assert.Equal(t, 1, rows2[0].Requests)
}

// TestBackfill_ParticipationRowsFollowTheRequesterSide pins the backfill's
// two fires: a marker attributing one of our fetches is an event-plane in
// row; a Have answering one of our tracked wants is a relay-plane in row,
// one per answering peer, our own echo excluded.
func TestBackfill_ParticipationRowsFollowTheRequesterSide(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	var published []Note
	q := NewDeliveryQueueFunc(func(n Note) error { published = append(published, n); return nil })
	b := NewBackfill(mgr, store, store, contact("self"), q)
	b.newHandle = func() string { return "h1" }

	var rows []ParticipationRecord
	b.SetParticipationSink(func(rec ParticipationRecord) { rows = append(rows, rec) })

	// Our fetch for an unheld id, then the peer's marker: event-plane in.
	// The peer is proven (it completed a delivery before), so the marker
	// is honored immediately (relays-as-trackers ticket 07).
	b.mu.Lock()
	b.deliveredPeers["peer"] = struct{}{}
	b.mu.Unlock()
	b.issueFetch([]string{"P"}, nil, nil)
	require.Len(t, published, 1)
	b.RecordMarker(FulfillmentMarker{Request: "h1"}.ToNote(contact("peer")))
	require.Len(t, rows, 1)
	assert.Equal(t, ParticipationIn, rows[0].Direction)
	assert.Equal(t, ParticipationPlaneEvent, rows[0].Plane)
	assert.Equal(t, "peer", rows[0].Peer)
	assert.Equal(t, 1, rows[0].Items)

	// A tracked want of ours, then a peer's Have naming it: relay-plane
	// in, one help event. Our own echo files nothing.
	b.mu.Lock()
	b.wantTrackPublished["w1"] = wantTrack{publishedAt: b.now()}
	b.mu.Unlock()
	b.RecordHave(Have{Request: "w1", IDs: []string{"x"}}.ToNote(contact("peer")))
	b.RecordHave(Have{Request: "w1", IDs: []string{"x"}}.ToNote(contact("self")))
	require.Len(t, rows, 2)
	assert.Equal(t, ParticipationPlaneRelay, rows[1].Plane)
	assert.Equal(t, ParticipationIn, rows[1].Direction)
	assert.Equal(t, "peer", rows[1].Peer)
	assert.Equal(t, 1, rows[1].Items)
	assert.Equal(t, 1, rows[1].Answered)
}
