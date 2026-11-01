package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The referral across a real fabric, on the shared in-memory relays e2e_test.go
// builds: bob wants an author nobody near him has ever served, carol holds
// nothing either but knows where the author publishes, and the ticket's promise
// is that this exchange — one want out, one hint back, one query aimed
// somewhere new — ends with bytes in bob's store.
//
// The unit tests around this (referral_serve_test.go, referral_intake_test.go)
// prove each half decides correctly when handed a note. This one proves the note
// arrives at all: routed by the Subscriber, answered by the Fulfiller, published
// to where the ask was seen, read back off that relay, and consumed by the
// requester.

func TestReferral_ClosesAnAuthorGapAcrossTwoNodes(t *testing.T) {
	hub := newMemNet()
	// alice is deliberately NOT a participant: no node in this fabric knows her
	// outbox, which is the ticket's repro. Her archive lives on one relay nobody
	// here subscribes to.
	const home = "wss://alice-home.example"
	hub.relay(home).publish(Note{
		ID: "a-older", Kind: 1, Author: contact("alice"), Content: "the post bob has never seen",
		Raw: []byte("signed-a-older"), Timestamp: time.Unix(1000, 0),
	})

	bob := newNode(t, hub, "bob", []string{"bob", "carol"})
	carol := newNode(t, hub, "carol", []string{"bob", "carol"})

	// Bob holds one post by alice, so she is a gap he is chasing: older than this
	// cursor is history he wants and cannot reach.
	bob.store.Put(Note{
		ID: "a-newer", Kind: 1, Author: contact("alice"), Content: "recent",
		Raw: []byte("signed-a-newer"), Timestamp: time.Unix(2000, 0),
	})

	// The control first: without the hint there is nowhere to read from, and the
	// sweep proves it rather than asserting it.
	bob.back.sweep()
	require.False(t, bob.store.Has("a-older"),
		"an author we cannot place is unreachable — if this fails the fixture routed around the referral")

	// Carol has never held a post by alice either, but she has her kind-10002:
	// the directory answer is where to look, not what to send.
	carol.ful.SetRelayReferrer(func(author string) ([]string, time.Time, bool) {
		if author != "alice" {
			return nil, time.Time{}, false
		}
		return []string{home}, time.Now().Add(-time.Hour), true
	})

	// Bob asks, over his own outbox, the way the rendezvous module's author-range
	// broadcast does: an author-shaped want with a handle to correlate answers,
	// and nothing else to go on.
	want := WantList{Authors: []string{"alice"}, Until: time.Unix(2000, 0)}
	want.Handle = "author-range:alice"
	NewDeliveryQueue(bob.conn).Enqueue(want.ToNote(contact("bob")))

	// The hint has to reach bob's requester memory…
	require.Eventually(t, func() bool {
		return len(bob.back.hintsFor([]string{"alice"})) == 1
	}, 2*time.Second, 10*time.Millisecond, "carol's referral should land in bob's directory")
	assert.Equal(t, []string{home}, bob.back.hintsFor([]string{"alice"}))

	// …and then be worth what it cost: accepting a hint sweeps, that sweep pages
	// the referred relay, and the archive there is bob's to keep.
	require.Eventually(t, func() bool { return bob.store.Has("a-older") },
		2*time.Second, 10*time.Millisecond,
		"the hint was for reading, not for holding")

	// Verbatim, like everything else on this plane: what bob got is what alice
	// signed, not a re-encoding of it.
	for _, n := range bob.store.Snapshot() {
		if n.ID == "a-older" {
			assert.Equal(t, []byte("signed-a-older"), n.Raw)
			assert.Equal(t, "alice", n.Author.Node.Pubkey)
		}
	}
}

// The same fabric with nobody who knows: the want must end exactly where it
// ended before this ticket existed, in silence, and must not end with a hint
// invented from a relay that merely happens to be nearby.
func TestReferral_UnknownAuthorStillEndsInSilence(t *testing.T) {
	hub := newMemNet()
	bob := newNode(t, hub, "bob", []string{"bob", "carol"})
	carol := newNode(t, hub, "carol", []string{"bob", "carol"})

	carol.ful.SetRelayReferrer(func(string) ([]string, time.Time, bool) {
		return nil, time.Time{}, false
	})

	want := WantList{Authors: []string{"stranger"}}
	want.Handle = "author-range:stranger" // so the silence is "nobody knows", not "malformed ask"
	NewDeliveryQueue(bob.conn).Enqueue(want.ToNote(contact("bob")))

	// Give the round trip its window, then look: a referral for an author the
	// referrer has no list for must not exist on the wire.
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, bob.back.hintsFor([]string{"stranger"}),
		"silence stays silence: no hint, so no read aimed at anything")
}
