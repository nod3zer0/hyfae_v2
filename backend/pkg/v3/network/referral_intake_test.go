package network

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The requester leg of the referral (relays-as-trackers ticket 02): a hint a
// peer gives us has to become something this node DOES — the next author-shaped
// read aims at the referred relay — while refusing what a hostile or merely
// confused peer can put on the wire: our own echo, an expired claim, a TTL of a
// year, nine relays, a stale copy of a list we already have fresher.
//
// The referral's own grammar lives in referral_test.go and the responder's
// emission rules in referral_serve_test.go.

// hintFrom builds a referral note as a peer sends it, carrying the age and TTL
// the wire holds rather than the ones newReferral would have chosen — so the
// intake's gates are tested against a peer that disagrees with us about both.
func hintFrom(from, author string, relays []string, seenAt time.Time, ttl time.Duration) Note {
	return Referral{
		Request:    "R",
		Author:     author,
		Relays:     relays,
		SeenAt:     seenAt,
		TTLSeconds: int64(ttl / time.Second),
	}.ToNote(contact(from))
}

// intakeSetup is a Backfill over a recording conn with one author gap to fill:
// alice's single held post sets her cursor, and the page older than it is the
// read a hint is meant to aim somewhere better. The clock is fixed to refNow so
// "how old is this claim" has one answer per test.
func intakeSetup(t *testing.T) (*Backfill, *fakeConn, *NetState) {
	t.Helper()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	store := NewNoteStore(8)
	store.Put(Note{ID: "a-old", Author: contact("alice"), Timestamp: time.Unix(1000, 0)})

	b := NewBackfill(mgr, store, store, contact("self"),
		NewDeliveryQueueFunc(func(Note) error { return nil }))
	b.now = func() time.Time { return refNow }
	state := NewNetState(view, nil)
	state.SetBackfill(b) // the snapshot's pending half reads through this pointer
	b.SetCoordRecorder(state)
	return b, conn, state
}

func TestBackfill_ReferralSteersTheNextAuthorRead(t *testing.T) {
	b, conn, state := intakeSetup(t)

	// Without a hint there is nowhere to look: alice's outbox set is empty in
	// this view, so the historical read plans nothing and the conn is never
	// asked. That is the hole the ticket's repro describes.
	b.sweep()
	assert.Empty(t, conn.queriesSnapshot(), "an author we cannot place is not read from anywhere")

	b.RecordReferral(hintFrom("peer", "alice", []string{"wss://home.example"}, refFresh, 6*time.Hour))

	// Accepting a hint acts now rather than on the next tick, so the sweep
	// arrives on its own goroutine.
	require.Eventually(t, func() bool { return len(conn.queriesSnapshot()) > 0 },
		time.Second, 5*time.Millisecond, "the hint is what makes the read happen")

	var aimed *Filter
	for i, f := range conn.queriesSnapshot() {
		if len(f.RelayHints) > 0 {
			aimed = &conn.queriesSnapshot()[i]
			break
		}
	}
	if !assert.NotNil(t, aimed, "the page older than our cursor goes to the referred relay") {
		return
	}
	assert.Equal(t, []string{"wss://home.example"}, aimed.RelayHints)
	assert.Equal(t, []string{"alice"}, aimed.Authors)
	assert.Equal(t, QueryHistorical, aimed.Mode)

	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.WantsReceived.Referrals)
	assert.Equal(t, 1, snap.Reading.Pending.ReferralHints,
		"the screen can say we are holding a live hint")
}

func TestBackfill_NoHintMeansTheReadIsUnaimed(t *testing.T) {
	b, _, state := intakeSetup(t)

	// The pre-ticket-02 shape, kept intact: nothing recorded, nothing invented.
	assert.Empty(t, b.hintsFor([]string{"alice"}))
	assert.Zero(t, b.Pending().ReferralHints)
	assert.Zero(t, state.Snapshot(context.Background()).Reading.Pending.ReferralHints)
}

func TestBackfill_ReferralFromSelfIsIgnored(t *testing.T) {
	b, _, state := intakeSetup(t)

	// Our own hint, echoed back by a relay we published it on: not news.
	b.RecordReferral(hintFrom("self", "alice", []string{"wss://home.example"}, refFresh, 6*time.Hour))

	assert.Empty(t, b.hintsFor([]string{"alice"}))
	assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Declined["referral-from-self"])
}

func TestBackfill_ExpiredAndImpossibleHintsAreIgnored(t *testing.T) {
	cases := []struct {
		name   string
		relays []string
		seenAt time.Time
		ttl    time.Duration
		why    string
	}{
		{
			name: "past its own ttl", relays: []string{"wss://home.example"},
			seenAt: refNow.Add(-3 * time.Hour), ttl: time.Hour, why: "referral-expired",
		},
		{
			// The referrer's TTL is a request, not a grant: budgets.go is the ceiling.
			name: "a TTL of a year", relays: []string{"wss://home.example"},
			seenAt: refNow.Add(-40 * 24 * time.Hour), ttl: 365 * 24 * time.Hour, why: "referral-expired",
		},
		{
			name: "stamped in the future", relays: []string{"wss://home.example"},
			seenAt: refNow.Add(24 * time.Hour), ttl: time.Hour, why: "referral-expired",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, _, state := intakeSetup(t)

			b.RecordReferral(hintFrom("peer", "alice", tc.relays, tc.seenAt, tc.ttl))

			assert.Empty(t, b.hintsFor([]string{"alice"}), "a claim we cannot age is not a lead")
			assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Declined[tc.why])
		})
	}

	t.Run("not a referral", func(t *testing.T) {
		b, _, state := intakeSetup(t)
		bad := hintFrom("peer", "alice", []string{"wss://home.example"}, refFresh, 6*time.Hour)
		bad.Content = `{"author":"alice","relays":["wss://home.example"],"seen_at":"2026-10-31T11:00:00Z","ttl":60}`

		b.RecordReferral(bad)

		// A malformed payload is not even counted as a hint seen: the tally
		// counts messages of the kind, and this one is not one.
		assert.Zero(t, state.Snapshot(context.Background()).Providing.WantsReceived.Referrals)
	})
}

func TestBackfill_ReferralKeepsOnlyTheBudgetOfRelays(t *testing.T) {
	b, _, _ := intakeSetup(t)

	// The cap the responder applies is re-applied here rather than trusted:
	// the wire will carry whatever a peer's build says, and the consumer's
	// budget is the one that bounds our own reads.
	many := make([]string, 0, 9)
	for i := 0; i < 3*BudgetReferralsPerWant; i++ {
		many = append(many, "wss://r"+strconv.Itoa(i))
	}
	b.RecordReferral(hintFrom("peer", "alice", many, refFresh, 6*time.Hour))

	assert.Len(t, b.hintsFor([]string{"alice"}), BudgetReferralsPerWant)
}

func TestBackfill_StaleReferralDoesNotOverwriteAFresherOne(t *testing.T) {
	b, _, state := intakeSetup(t)

	b.RecordReferral(hintFrom("peer-a", "alice", []string{"wss://fresh.example"}, refFresh, 6*time.Hour))
	// Same author, a claim that dies sooner: trustable on its own terms, and
	// still older knowledge. A peer syncing a stale copy of the list must not
	// degrade what we already know — and must not be silently ignored either.
	b.RecordReferral(hintFrom("peer-b", "alice", []string{"wss://stale.example"},
		refNow.Add(-30*time.Minute), 45*time.Minute))

	assert.Equal(t, []string{"wss://fresh.example"}, b.hintsFor([]string{"alice"}))
	assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Declined["referral-not-newer"],
		"a refused hint is a labelled refusal, so the tally reconciles with the directory")

	// The fresher claim, from either peer, does land.
	b.RecordReferral(hintFrom("peer-b", "alice", []string{"wss://newest.example"}, refNow.Add(-time.Minute), 6*time.Hour))
	assert.Equal(t, []string{"wss://newest.example"}, b.hintsFor([]string{"alice"}))
}

func TestBackfill_HintAgesOutOfTheDirectory(t *testing.T) {
	b, _, _ := intakeSetup(t)
	b.RecordReferral(hintFrom("peer", "alice", []string{"wss://home.example"}, refFresh, 6*time.Hour))
	require.Equal(t, 1, b.Pending().ReferralHints)

	// Past the hint's own deadline it stops being a lead: the memory drops it
	// on the next read rather than steering a query at a relay a peer vouched
	// for hours ago.
	clock := refNow.Add(7 * time.Hour)
	b.now = func() time.Time { return clock }

	assert.Empty(t, b.hintsFor([]string{"alice"}))
	assert.Zero(t, b.Pending().ReferralHints)
}

// The deadline is one question with one answer: the gate that accepted the hint
// and the read that uses it must agree at the boundary, or a hint can be taken
// in at 12:00 and be dead at 12:00.
func TestBackfill_HintIsAliveUpToItsDeadlineInclusive(t *testing.T) {
	b, _, _ := intakeSetup(t)
	b.RecordReferral(hintFrom("peer", "alice", []string{"wss://home.example"}, refFresh, time.Hour))

	// refFresh plus its hour is exactly refNow, the node's own now.
	assert.Equal(t, []string{"wss://home.example"}, b.hintsFor([]string{"alice"}),
		"at the deadline the hint still steers the read")

	b.now = func() time.Time { return refNow.Add(time.Second) }
	assert.Empty(t, b.hintsFor([]string{"alice"}), "one second past it, it is gone")
}

func TestBackfill_ReferralMemoryIsBounded(t *testing.T) {
	b, _, _ := intakeSetup(t)
	// The sweeps an accepted hint kicks would only slow this down; the memory
	// is what is under test.
	b.MaxPages = 0

	for i := 0; i < maxAnswered+50; i++ {
		b.RecordReferral(hintFrom("peer", "author-"+strconv.Itoa(i),
			[]string{"wss://home.example"}, refFresh, 6*time.Hour))
	}

	assert.LessOrEqual(t, len(b.authorHints), maxAnswered,
		"a peer flooding hints about every author in the world cannot grow our memory")
	// The eviction is oldest-deadline-first, so the newest arrival survived.
	assert.NotEmpty(t, b.hintsFor([]string{"author-" + strconv.Itoa(maxAnswered+49)}))
}

// The loop guard, at the one place a hint could be re-broadcast: the Subscriber
// routes a referral to the requester and returns before the store, the mirror
// and the app's delivery queue see it, so a hint dies with the node that heard
// it.
//
// The fixture is SIGNED, and that is the test's substance as much as its
// plumbing: NoteStore.Put ignores a note with no ID and Mirror.qualifies refuses
// one, so an unsigned hint would leave all three assertions below passing with
// this routing case deleted outright. Signing is what puts the note in front of
// the code the test is about.
func TestSubscriber_ReferralIsNeitherStoredNorAmplified(t *testing.T) {
	mgr, dialer := mirrorSetup(t)
	store := NewNoteStore(8)
	sub := NewSubscriber(mgr)
	sub.SetStore(store)

	priv := nostr.GeneratePrivateKey()
	pub, err := nostr.GetPublicKey(priv)
	require.NoError(t, err)
	sub.SetMirror(NewMirror(mgr, "self", oracle{pub: 0.9}, 0.5))

	note, err := SignNote(testSigner{priv},
		hintFrom(pub, "alice", []string{"wss://home.example"}, refFresh, 6*time.Hour))
	require.NoError(t, err)
	require.NotEmpty(t, note.ID,
		"an unsigned fixture never reaches the routing below, and the assertions would prove nothing")
	note.SeenOn = []string{"r-cov"}

	rec := &recordingRequester{}
	sub.SetRequester(rec)
	sub.ingest(note)

	assert.Equal(t, 1, rec.referrals, "the requester is the one consumer")
	assert.Empty(t, store.Snapshot(), "a hint is a lead, not content — it is not stored")
	assert.Empty(t, sub.Drain(), "nor is it promoted to the app's queue of things to show")
	// The mirror's own refusal comes from IsCoordinationKind rather than from
	// this case's return, so this assertion pins the registration: a hint the
	// mirror copies is a directory turning into an echo, and the kind list is
	// what says a hint is not content.
	assert.Empty(t, dialer.published("wss://r-self"), "and it is not amplified")
}

// recordingRequester counts what the Subscriber routes to the requester side,
// standing in for Backfill where only the routing is under test.
type recordingRequester struct {
	referrals int
}

func (r *recordingRequester) RecordHave(Note)     {}
func (r *recordingRequester) RecordReject(Note)   {}
func (r *recordingRequester) RecordMarker(Note)   {}
func (r *recordingRequester) RecordReferral(Note) { r.referrals++ }

func (r *recordingRequester) RecordFollowObserved(Note) {}

func (r *recordingRequester) HasReconciliation(string) bool { return false }

func (r *recordingRequester) RecordReconciliationFrame(Note) {}
