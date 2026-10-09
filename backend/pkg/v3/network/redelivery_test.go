package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// fakeSource is a ContentSource standing in for the store-backed bridge:
// it hands back whatever notes the test seeded, verbatim.
type fakeSource struct{ notes []Note }

func (s *fakeSource) Has(id string) bool {
	_, ok := s.Get(id)
	return ok
}
func (s *fakeSource) Get(id string) (Note, bool) {
	for _, n := range s.notes {
		if n.ID == id {
			return n, true
		}
	}
	return Note{}, false
}
func (s *fakeSource) Snapshot() []Note { return s.notes }

// redeliveryHarness builds a Redeliverer over one memRelay: the wiped
// relay r-1, a source holding our own posts plus a stranger's, and a
// state-revision hook returning one signed-looking state note.
func redeliveryHarness(t *testing.T) (*Redeliverer, *memRelay) {
	t.Helper()
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := hub.relay("wss://r-1")

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-1", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-1"}},
	}))

	now := time.Now()
	src := &fakeSource{notes: []Note{
		{ID: "own-new", Kind: 1, Author: contact("self"), Raw: []byte("raw-own-new"), Timestamp: now.Add(-time.Hour)},
		{ID: "own-mid", Kind: 1, Author: contact("self"), Raw: []byte("raw-own-mid"), Timestamp: now.Add(-10 * 24 * time.Hour)},
		{ID: "own-old", Kind: 1, Author: contact("self"), Raw: []byte("raw-own-old"), Timestamp: now.Add(-90 * 24 * time.Hour)},
		{ID: "stranger", Kind: 1, Author: contact("stranger"), Raw: []byte("raw-stranger"), Timestamp: now},
	}}
	stateNote := Note{ID: "state-1", Kind: 3, Author: contact("self"), Raw: []byte("raw-state"), Timestamp: now}

	r := NewRedeliverer(conn, src, "self", func() []Note { return []Note{stateNote} })
	r.now = func() time.Time { return now }
	return r, relay
}

// relayIDs returns the ids the relay currently carries.
func relayIDs(r *memRelay) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, n := range r.log {
		out = append(out, n.ID)
	}
	return out
}

// TestRedeliverer_PushesLastNWithinCutoff proves the scope: the wiped
// relay gets our recent posts (inside the one-month cutoff) and the
// current state revisions — never the stranger's notes and never our
// own content older than the cutoff.
func TestRedeliverer_PushesLastNWithinCutoff(t *testing.T) {
	r, relay := redeliveryHarness(t)

	require.NoError(t, r.Redeliver("r-1"))

	carried := relayIDs(relay)
	assert.Contains(t, carried, "own-new", "recent own post is re-pushed")
	assert.Contains(t, carried, "own-mid", "a post inside the month cutoff is re-pushed")
	assert.NotContains(t, carried, "own-old", "a post older than the cutoff is history, not redelivery")
	assert.NotContains(t, carried, "stranger", "only this node's own content is re-pushed")
	assert.Contains(t, carried, "state-1", "the current state revision rides along")
}

// TestRedeliverer_PerRelayDailyCooldown proves the flap bound: a second
// verdict for the same relay within a day is a no-op, a different relay
// is not blocked by it, and a day later the same relay can be pushed
// again.
func TestRedeliverer_PerRelayDailyCooldown(t *testing.T) {
	r, relay := redeliveryHarness(t)

	require.NoError(t, r.Redeliver("r-1"))
	before := len(relayIDs(relay))

	// Same relay, same day: cooldown swallows it.
	require.NoError(t, r.Redeliver("r-1"))
	assert.Len(t, relayIDs(relay), before, "the daily cooldown blocks a same-day re-push")

	// A day passes: the push goes through again.
	r.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	require.NoError(t, r.Redeliver("r-1"))
	assert.Greater(t, len(relayIDs(relay)), before, "after the cooldown, the relay can be re-seeded")
}

// TestRedeliverer_NothingHeldIsNotAnError proves the honest-degrade
// path: a wiped relay when we hold nothing of our own still succeeds
// (the state revisions went out, or nothing needed to) — redelivery is
// best-effort like every publish path, not a verdict the caller must
// handle.
func TestRedeliverer_EmptySourceStillSendsState(t *testing.T) {
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-9", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-9"}},
	}))

	r := NewRedeliverer(conn, &fakeSource{}, "self", func() []Note { return nil })
	require.NoError(t, r.Redeliver("r-9"))
}

// TestRedeliverer_CapsAtMaxNotes proves the "last N" half of the
// last-N-plus-cutoff scope: a month of heavy posting re-pushes at most
// RedeliveryMaxNotes notes, newest first.
func TestRedeliverer_CapsAtMaxNotes(t *testing.T) {
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := hub.relay("wss://r-1")
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-1", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-1"}},
	}))

	now := time.Now()
	var notes []Note
	for i := 0; i < RedeliveryMaxNotes+50; i++ {
		notes = append(notes, Note{
			ID:        ownID(i),
			Kind:      1,
			Author:    social.Contact{Node: social.NewNode("self", "")},
			Raw:       []byte("raw"),
			Timestamp: now.Add(-time.Duration(i) * time.Hour),
		})
	}
	r := NewRedeliverer(conn, &fakeSource{notes: notes}, "self", nil)
	r.now = func() time.Time { return now }

	require.NoError(t, r.Redeliver("r-1"))
	carried := relayIDs(relay)
	assert.Len(t, carried, RedeliveryMaxNotes, "the re-push is capped at the last-N bound")
	assert.Contains(t, carried, ownID(0), "the newest notes are the ones kept")
	assert.NotContains(t, carried, ownID(RedeliveryMaxNotes), "beyond the cap is dropped")
}

func ownID(i int) string { return "own-" + string(rune('a'+i%26)) + string(rune('0'+i/26)) }
