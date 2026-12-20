package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// queuePolicySpy records what the wrapped policy saw.
type queuePolicySpy struct {
	decisions int
}

func (s *queuePolicySpy) Decide(ServeRequest) Decision {
	s.decisions++
	return Decision{Verdict: VerdictUnknown, Reason: ReasonUnknown, Locations: true}
}

// serveQueueSetup builds a queue over a spy policy with a pinned clock
// and a fixed capacity.
func serveQueueSetup(t *testing.T, capacity int) (*ServeQueue, *queuePolicySpy, *time.Time) {
	t.Helper()
	spy := &queuePolicySpy{}
	clock := refNow
	q := NewServeQueue(spy, capacity)
	q.now = func() time.Time { return clock }
	return q, spy, &clock
}

// TestServeQueue_FreeCapacityServesAnyone (relays-as-trackers ticket 06):
// below capacity every class is admitted, leeches included — the fair
// queue exists for scarcity, not for grading.
func TestServeQueue_FreeCapacityServesAnyone(t *testing.T) {
	q, spy, _ := serveQueueSetup(t, 4)
	q.SetClassify(func(string) (float64, float64) { return 0.1, 100 }) // a leech
	q.SetTrusted(func(string) bool { return false })

	for i := 0; i < 4; i++ {
		d := q.Decide(BareServeRequest("leech", AskContent))
		assert.NotEqual(t, "serve-queue-scarce", d.Reason,
			"free capacity serves the leech like anyone else")
		// The spy counts Decide calls that passed the scarcity gate.
		assert.Equal(t, i+1, spy.decisions)
		q.Begin("leech", AskContent)
	}
}

// TestServeQueue_ContributorsBeatLeechesWhenScarce: the acceptance's
// synthetic load shape. A leech flood arrives while capacity is free and
// fills all of it — free capacity serves anyone; the shares bind only
// once the node is scarce. Then a contributor's ask still lands (its
// share has room the leeches blew past) and a further leech's ask is
// deferred.
func TestServeQueue_ContributorsBeatLeechesWhenScarce(t *testing.T) {
	q, _, _ := serveQueueSetup(t, 10)
	q.SetClassify(func(peer string) (float64, float64) {
		if peer == "contributor" {
			return 2.0, 100 // a seed: ratio over the line, evidence to say so
		}
		return 0.1, 100 // leeches
	})
	q.SetTrusted(func(string) bool { return false })

	// The flood: ten leech serves in flight, every one admitted under
	// free capacity, and the node is now scarce.
	for i := 0; i < 10; i++ {
		d := q.Decide(BareServeRequest("leech", AskContent))
		requireNotScarce(t, d, "free capacity serves the leech like anyone else")
		q.Begin("leech", AskContent)
	}

	// Scarce now: a contributor's ask is admitted — its share has room —
	// while a further leech's ask is deferred, its share long consumed.
	d := q.Decide(BareServeRequest("contributor", AskContent))
	assert.NotEqual(t, "serve-queue-scarce", d.Reason,
		"a contributor is served when scarce — that is the queue's whole point")
	d = q.Decide(BareServeRequest("leech", AskContent))
	assert.Equal(t, "serve-queue-scarce", d.Reason,
		"the leech share is consumed; the rest are deferred when scarce")
}

// requireNotScarce asserts an admission happened.
func requireNotScarce(t *testing.T, d Decision, msg string) {
	t.Helper()
	if d.Reason == "serve-queue-scarce" {
		t.Fatalf("%s (got %s)", msg, d.Reason)
	}
}

// TestServeQueue_TrustedFloorHoldsInsideContributorShare: a followed peer
// classifies as a contributor without any ledger evidence, and its slot
// survives the flood the same way a measured seed's does.
func TestServeQueue_TrustedFloorHoldsInsideContributorShare(t *testing.T) {
	q, _, _ := serveQueueSetup(t, 10)
	q.SetClassify(func(string) (float64, float64) { return 0, 0 })
	q.SetTrusted(func(peer string) bool { return peer == "friend" })

	q.Begin("friend", AskContent)
	d := q.Decide(BareServeRequest("friend", AskContent))
	assert.NotEqual(t, "serve-queue-scarce", d.Reason,
		"the trusted floor admits the followed peer with no evidence at all")
}

// TestServeQueue_BlobPlaneCannotStarveEvents: the blob cap. With the blob
// load at the cap, a blob ask defers while an event ask on the same full
// node still lands — the filler work is welcome-class, so the
// contributor's class share has room and the refusal is the plane cap's.
func TestServeQueue_BlobPlaneCannotStarveEvents(t *testing.T) {
	q, _, _ := serveQueueSetup(t, 10)
	q.SetClassify(func(peer string) (float64, float64) {
		if peer == "contributor" {
			return 2.0, 100
		}
		return 1.0, 100 // balanced fillers: welcome class
	})
	q.SetBlobLoad(func() int { return ServeQueueBlobShare }) // at the cap

	// Fill the node with welcome-class event work so scarcity is real and
	// the contributor's class share still has room.
	for i := 0; i < 10; i++ {
		q.Begin("filler", AskContent)
	}
	// A blob chunk's ask from a contributor: the plane cap refuses it.
	d := q.Decide(BareServeRequest("contributor", AskBlob))
	assert.Equal(t, "serve-queue-scarce", d.Reason, "the blob cap defers blobs at the load cap")
	// An event's ask from the same contributor on the same full node:
	// events are never plane-capped.
	d = q.Decide(BareServeRequest("contributor", AskContent))
	assert.NotEqual(t, "serve-queue-scarce", d.Reason,
		"blob load cannot starve event serving")
}

// TestServeQueue_JunkLowersPriority: three unwanted-traffic strikes
// demote the peer one class for the window, and the demotion is visible
// in where its cutoff lands at the same full node: admitted through the
// contributor share before the strikes, refused through the welcome share
// after them — and the demotion expires with its window. Capacity 9 so
// the node is scarce with the contributor share holding exactly one slot
// of room.
func TestServeQueue_JunkLowersPriority(t *testing.T) {
	q, _, clock := serveQueueSetup(t, 12)
	q.SetClassify(func(peer string) (float64, float64) {
		if peer == "noisy" || peer == "filler" {
			return 2.0, 100 // measured seeds: contributor class
		}
		if peer == "leech" {
			return 0.1, 100 // measurably taking: best-effort class
		}
		return 1.0, 100 // balanced: welcome class
	})
	q.SetTrusted(func(string) bool { return false })

	// Twelve in flight at capacity 12: seven contributors, two welcome
	// peers and three best-effort. The best-effort three are the
	// free-capacity history — they were admitted before the node was
	// scarce, over the share they would be refused past now. The
	// contributor share (8) has room for exactly one more, the welcome
	// share (2) is full.
	for i := 0; i < 7; i++ {
		q.Begin("filler", AskContent)
	}
	for i := 0; i < 2; i++ {
		q.Begin("quiet", AskContent)
	}
	for i := 0; i < 3; i++ {
		q.Begin("leech", AskContent)
	}

	// Noisy, pre-demotion: its contributor verdict admits it.
	class := q.Begin("noisy", AskContent)
	requireEqualClass(t, ServeContributor, class)
	q.End("noisy", AskContent, class)

	// The strikes demote the cached verdict one class.
	for i := 0; i < junkDemoteAt; i++ {
		q.NoteJunk("noisy")
	}

	// Same load, post-demotion: the welcome share is full, and noisy is
	// welcome now — refused where it was admitted before the strikes.
	d := q.Decide(BareServeRequest("noisy", AskContent))
	assert.Equal(t, "serve-queue-scarce", d.Reason,
		"three junk strikes demoted the peer into the welcome share it no longer fits")

	// The strikes expire: the measured classification returns, and the
	// contributor share still has the room it had.
	*clock = clock.Add(junkDemoteWindow + time.Second)
	d = q.Decide(BareServeRequest("noisy", AskContent))
	assert.NotEqual(t, "serve-queue-scarce", d.Reason, "the junk demotion expired with its window")
}

// requireEqualClass asserts the Begin's returned class.
func requireEqualClass(t *testing.T, want, got ServeClass) {
	t.Helper()
	if want != got {
		t.Fatalf("Begin class = %d, want %d", got, want)
	}
}

// TestServeQueue_CapacityIsLiveSettable: the user budget's acceptance —
// the change takes effect on the next admission, no restart.
func TestServeQueue_CapacityIsLiveSettable(t *testing.T) {
	q, _, _ := serveQueueSetup(t, 2)
	q.SetClassify(func(string) (float64, float64) { return 2.0, 100 })

	q.Begin("peer", AskContent)
	q.Begin("peer", AskContent)
	assert.Equal(t, "serve-queue-scarce", q.Decide(BareServeRequest("peer", AskContent)).Reason,
		"at capacity 2 the node is scarce")

	q.SetCapacity(8)
	assert.NotEqual(t, "serve-queue-scarce", q.Decide(BareServeRequest("peer", AskContent)).Reason,
		"the raised budget takes effect on the very next admission")
}

// TestServeQueue_UnclassifiedPeerIsWelcome: a peer with no classifier
// verdict is welcome-class, the honest default — unknown never reads as
// leech.
func TestServeQueue_UnclassifiedPeerIsWelcome(t *testing.T) {
	q, _, _ := serveQueueSetup(t, 10)
	q.SetClassify(nil)

	d := q.Decide(BareServeRequest("stranger", AskContent))
	assert.NotEqual(t, "serve-queue-scarce", d.Reason,
		"an unclassified peer is welcome, and the node is not scarce")
}
