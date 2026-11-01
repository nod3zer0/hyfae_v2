package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Where relay-usefulness credit comes from — the write half of
// relays-as-trackers ticket 03, and the half the ticket's problem statement
// calls "measured and then thrown away". The rule under test is narrower than
// "traffic from a relay": credit is earned by a note this node went and dug for
// and did not already hold, on the relay its own query asked.

// backfillRank wires a Backfill over a fake fabric whose relays answer from
// conn, with a fresh ranker installed, and returns all four.
func backfillRank(t *testing.T, view *NetworkView, conn *fakeConn) (*Backfill, *NoteStore, *RelayRanker, *recordingSink) {
	t.Helper()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	sink := &recordingSink{store: store}
	b := NewBackfill(mgr, store, sink, contact("self"), NewDeliveryQueueFunc(func(Note) error { return nil }))
	rank := NewRelayRanker()
	// Frozen clock: two serves recorded microseconds apart would otherwise read as
	// slightly less than two credits through the decay, and every assertion here
	// is about counting, not about decay (relayrank_test.go owns that).
	rank.now = func() time.Time { return refNow }
	b.SetRelayRanker(rank)
	return b, store, rank, sink
}

// recordingSink is the store with a listener on it: it records each Put so a
// test can count what one call delivered — the thing the credit is supposed to
// track one-for-one — while the store behind it stays the source of truth for
// "did the gap close".
type recordingSink struct {
	store *NoteStore
	put   []Note
}

func (s *recordingSink) Put(n Note) {
	s.put = append(s.put, n)
	s.store.Put(n)
}

func TestBackfill_AFilledWantCreditsTheRelayThatAnswered(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// A dangling parent whose thread home we know: the sweep goes and fetches it.
	conn := &fakeConn{queryNotes: []Note{{ID: "P", Author: contact("bob"), Content: "parent"}}}
	b, store, rank, _ := backfillRank(t, view, conn)

	store.Put(Note{
		ID: "r1", Author: contact("alice"), Timestamp: time.Unix(2000, 0),
		SeenOn: []string{"home-relay"}, ReplyTo: &NoteRef{ID: "P", Root: "P"},
	})

	b.sweep()

	require.True(t, store.Has("P"), "control: the gap was filled, so the credit below is about a real fill")
	assert.Positive(t, rank.Score("home-relay"),
		"the relay we asked is the relay credited — SeenOn is stamped by our own query, not by anything a peer claimed")
	assert.Equal(t, []string{"home-relay"}, usefulnessIDs(rank.Readout()),
		"and nothing else is: knowing a relay exists is not the same measurement as being served by it")
}

// One query, one relay, two notes back — one of them already held. The credit
// must be one, not two.
func TestBackfill_OnlyWhatWeLearnedCounts(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	conn := &fakeConn{queryNotes: []Note{
		{ID: "held", Author: contact("alice"), Timestamp: time.Unix(1000, 0)},
		{ID: "fresh", Author: contact("alice"), Timestamp: time.Unix(900, 0)},
	}}
	b, store, rank, sink := backfillRank(t, view, conn)
	store.Put(Note{ID: "held", Author: contact("alice"), Timestamp: time.Unix(1000, 0)})

	b.fetch(Filter{Authors: []string{"alice"}, Mode: QueryHistorical})

	require.Len(t, sink.put, 1, "control: exactly the new note was handed to the sink")
	assert.Equal(t, "fresh", sink.put[0].ID)
	assert.Equal(t, 1.0, rank.Score("alice-outbox"),
		"re-showing us a thing we know proved reachability, which liveness already measures; usefulness is 'I asked, and it was there'")
}

// The author-gap path pages history a note at a time and stores only what is
// strictly older than the cursor, so the credit counts the notes that arrived
// and not the page that came back.
func TestBackfill_AnAuthorGapPageCreditsItsDeliveredNotes(t *testing.T) {
	cursor := time.Unix(1_700_000_000, 0)
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	conn := &fakeConn{queryNotes: []Note{
		{ID: "older-1", Author: contact("alice"), Timestamp: cursor.Add(-5 * time.Second)},
		{ID: "older-2", Author: contact("alice"), Timestamp: cursor.Add(-9 * time.Second)},
		{ID: "cursor-note", Author: contact("alice"), Timestamp: cursor},
	}}
	b, store, rank, _ := backfillRank(t, view, conn)
	store.Put(Note{ID: "cursor-note", Author: contact("alice"), Timestamp: cursor})

	b.paginate(Gap{Authors: []string{"alice"}, Until: cursor})

	require.True(t, store.Has("older-1") && store.Has("older-2"))
	assert.Equal(t, 2.0, rank.Score("alice-outbox"),
		"two notes learned, two credits — the cursor note riding back with the page is not a third")
}

func TestBackfill_ARelayThatAnswersNothingEarnsNothing(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	conn := &fakeConn{} // dials fine, answers with nothing
	b, _, rank, sink := backfillRank(t, view, conn)

	b.fetch(Filter{Authors: []string{"alice"}, Mode: QueryHistorical})

	require.Len(t, conn.queries, 1, "control: the query did go out, so the silence below is the relay's and not the fixture's")
	assert.Empty(t, sink.put)
	assert.Empty(t, rank.Readout(),
		"reachable-and-silent must not read as service — that is the relay this ranking exists to demote")
	assert.Zero(t, rank.Score("alice-outbox"))
}

// An unwired node is the posture of every host that has not installed a ranker
// and of every test written before this seam existed: the fill behaves exactly
// as it did, and the absence is a missing preference rather than a failed fetch.
func TestBackfill_UnwiredRankerChangesNothing(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "alice-outbox", "wss://alice-outbox")
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn := &fakeConn{queryNotes: []Note{{ID: "older", Author: contact("alice"), Timestamp: time.Unix(900, 0)}}}
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	b := NewBackfill(mgr, store, store, contact("self"), NewDeliveryQueueFunc(func(Note) error { return nil }))

	assert.NotPanics(t, func() {
		b.fetch(Filter{Authors: []string{"alice"}, Mode: QueryHistorical})
	})
	assert.True(t, store.Has("older"), "the fetch itself is untouched by the measurement being absent")
}
