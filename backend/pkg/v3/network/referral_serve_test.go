package network

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The responder leg of the referral (relays-as-trackers ticket 02): a want
// naming authors whose content this node does not hold should be answered with
// where they publish — and only when it should be, only to where the ask was
// seen, and only once per window. What a referral may say at all is
// referral_test.go; what the requester does with one is the backfill's side.
//
// Each test reads both halves of the truth: the notes the recording dialer saw,
// and the snapshot's figures, so the instrument and the assertions cannot drift
// apart behind a passing wire assertion.

// knownList is the directory entry the fulfiller's hook is scripted with: the
// relays an author's last advertised list named, how old that edition is, and
// whether this node has ever heard of them at all.
type knownList struct {
	relays []string
	age    time.Duration
}

// referHook scripts the referral directory: an author absent from lists is one
// this node has never stored a list for (ok=false), the answer a peer that
// knows nothing gives.
func referHook(lists map[string]knownList) func(string) ([]string, time.Time, bool) {
	return func(author string) ([]string, time.Time, bool) {
		entry, known := lists[author]
		if !known {
			return nil, time.Time{}, false
		}
		return entry.relays, time.Now().Add(-entry.age), true
	}
}

// referralSetup is fulfillerSetup with the referral hook installed and a live
// NetState wired as the recorder. Pass nil lists to leave the hook unwired —
// the pre-ticket-02 posture, which must degrade to silence.
func referralSetup(t *testing.T, lists map[string]knownList) (*Fulfiller, *recordingDialer, *NetState) {
	t.Helper()
	f, dialer, view := fulfillerSetup(t, nil, 0)
	if lists != nil {
		f.SetRelayReferrer(referHook(lists))
	}
	state := NewNetState(view, nil)
	f.SetCoordRecorder(state)
	return f, dialer, state
}

// authorWant builds "who holds these authors' posts?" — the shape Backfill's
// gap-fill emits — seen on req-relay under the given handle.
func authorWant(handle string, authors ...string) Note {
	req := WantList{Handle: handle, Authors: authors}.ToNote(contact("requester"))
	req.ID = handle
	req.SeenOn = []string{"req-relay"}
	return req
}

// referrals returns the kind-21007 hints among the notes published to addr.
func referrals(t *testing.T, dialer *recordingDialer, addr string) []Referral {
	t.Helper()
	var out []Referral
	for _, n := range dialer.published(addr) {
		if n.Kind != KindReferral {
			continue
		}
		ref, ok := ParseReferral(n)
		require.True(t, ok, "a referral we emitted must survive our own parser")
		out = append(out, ref)
	}
	return out
}

func TestFulfiller_AuthorMissIsAnsweredWithAReferral(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1", "wss://r2"}, age: time.Hour},
	})

	require.True(t, f.OnDiscovery(authorWant("R", "alice")), "a location is an answer")

	got := referrals(t, dialer, "req-relay")
	require.Len(t, got, 1, "one hint for the one author named")
	assert.Equal(t, "R", got[0].Request, "keyed to the want that earned it")
	assert.Equal(t, "alice", got[0].Author)
	assert.Equal(t, contact("self").Node.Pubkey, got[0].From)
	assert.Equal(t, []string{"wss://r1", "wss://r2"}, got[0].Relays)

	// The instrument says the same thing the wire does.
	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Answered.Referrals)
	assert.Zero(t, snap.Providing.Answered.Have, "we announced no bytes; we hold none")
}

func TestFulfiller_ReferralGoesOnlyToWhereTheWantWasSeen(t *testing.T) {
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	req := authorWant("R", "alice")
	req.SeenOn = []string{"req-relay", "req-relay-2"}

	require.True(t, f.OnDiscovery(req))

	assert.Len(t, dialer.published("req-relay"), 1)
	assert.Len(t, dialer.published("req-relay-2"), 1)
	// The relays the hint is ABOUT are not where it goes: naming r1 to a
	// requester is not the same as publishing there (the reflection rule).
	assert.Empty(t, dialer.published("wss://r1"))
}

func TestFulfiller_AuthorMissStaysSilentWhenTheDirectoryIsUnwired(t *testing.T) {
	f, dialer, state := referralSetup(t, nil)

	assert.False(t, f.OnDiscovery(authorWant("R", "alice")),
		"an unwired hook is today's silence, not a failed protocol")
	assert.Empty(t, dialer.published("req-relay"))
	assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Declined["nothing-new"])
}

func TestFulfiller_AuthorWeDoNotKnowIsNotReferred(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})

	// bob is in the want and not in the directory: silence about bob, and the
	// want as a whole is unanswerable only if nobody in it is known.
	assert.False(t, f.OnDiscovery(authorWant("R", "bob")))
	assert.Empty(t, dialer.published("req-relay"))
	assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Declined["nothing-new"])
}

func TestFulfiller_ReferralDoesNotAnswerAWantWeHold(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	f.store.(*NoteStore).Put(Note{
		ID: "a1", Kind: 1, Author: contact("alice"), Content: "post", Raw: []byte("signed-a1"),
	})

	require.True(t, f.OnDiscovery(authorWant("R", "alice")))

	assert.Empty(t, referrals(t, dialer, "req-relay"),
		"a peer that can be given bytes is not given a hint about them")
	assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Answered.Have)
}

func TestFulfiller_ReferralDoesNotRepeatWhatAnotherPeerAnnounced(t *testing.T) {
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	f.store.(*NoteStore).Put(Note{
		ID: "a1", Kind: 1, Author: contact("alice"), Content: "post", Raw: []byte("signed-a1"),
	})
	// Someone already announced a1 for this handle: our delta is empty, but we
	// do hold the content, so this is not the "we know nothing" case.
	f.RecordHave(Have{Request: "R", IDs: []string{"a1"}}.ToNote(contact("peer-a")))

	assert.False(t, f.OnDiscovery(authorWant("R", "alice")))
	assert.Empty(t, dialer.published("req-relay"),
		"the gap is already being filled with bytes; a hint would only add traffic")
}

func TestFulfiller_ReferralIsNotTheAnswerToANameSearch(t *testing.T) {
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	// A name-search that also names authors, answered by a peer whose index is
	// empty: the searcher owns this want and its empty answer is the answer.
	f.SetNameSearcher(func(string, int) []string { return nil })
	req := WantList{Handle: "R", Authors: []string{"alice"}, Query: "alice", Kinds: []int{0}}.ToNote(contact("requester"))
	req.ID = "R"
	req.SeenOn = []string{"req-relay"}

	assert.False(t, f.OnDiscovery(req))
	assert.Empty(t, referrals(t, dialer, "req-relay"))
}

func TestFulfiller_ReferralSuppressesTheReAskUnderAFreshHandle(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})

	require.True(t, f.OnDiscovery(authorWant("R1", "alice")))
	// Backfill re-asks an unfilled gap under a fresh handle every sweep, which
	// the per-handle memory cannot see. This is the amplification the ledger
	// exists to stop: one hint per window, however many handles ask.
	assert.False(t, f.OnDiscovery(authorWant("R2", "alice")))
	assert.False(t, f.OnDiscovery(authorWant("R3", "alice")))

	assert.Len(t, dialer.published("req-relay"), 1, "one sweep's re-asks, one hint")

	// Two re-asks, two declines — and no "nothing-new" on top of them: one
	// request earns exactly one reason, or the declined tally stops summing to
	// the received one the panel compares it against.
	snap := state.Snapshot(context.Background())
	assert.Equal(t, 2, snap.Providing.Declined["referral-repeat"])
	assert.Zero(t, snap.Providing.Declined["nothing-new"])
	assert.Equal(t, 3, snap.Providing.WantsReceived.Discovery)
}

func TestFulfiller_ReferralAgesOutOfTheLedgerOnPrune(t *testing.T) {
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})

	require.True(t, f.OnDiscovery(authorWant("R1", "alice")))
	assert.False(t, f.OnDiscovery(authorWant("R2", "alice")))

	// Past AnswerTTL the gap is still open on the requester's side, which means
	// the hint was really lost, and the re-ask is answered again.
	f.prune(time.Now().Add(f.AnswerTTL + time.Minute))
	require.True(t, f.OnDiscovery(authorWant("R3", "alice")))

	assert.Len(t, dialer.published("req-relay"), 2)
}

func TestFulfiller_AReferralPastTheFreshnessFloorIsSilence(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: ReferralFreshnessFloor + time.Hour},
	})

	assert.False(t, f.OnDiscovery(authorWant("R", "alice")))
	assert.Empty(t, dialer.published("req-relay"))

	// Counted apart from "never heard of them": the fix for a stale list is a
	// sync, not more time, and the screen has to be able to tell them.
	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Declined["referral-stale"])
	assert.Zero(t, snap.Providing.Declined["nothing-new"])
}

func TestFulfiller_ReferralNamesAtMostTheBudgetOfRelays(t *testing.T) {
	many := make([]string, 0, 9)
	for i := 0; i < 3*BudgetReferralsPerWant; i++ {
		many = append(many, "wss://r"+string(rune('a'+i)))
	}
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: many, age: time.Hour},
	})

	require.True(t, f.OnDiscovery(authorWant("R", "alice")))

	got := referrals(t, dialer, "req-relay")
	require.Len(t, got, 1)
	assert.Len(t, got[0].Relays, BudgetReferralsPerWant,
		"nine known relays do not become nine recommended ones")
}

func TestFulfiller_WideWantIsReferralCappedPerWant(t *testing.T) {
	lists := map[string]knownList{}
	for _, a := range []string{"a", "b", "c", "d", "e"} {
		lists[a] = knownList{relays: []string{"wss://r1"}, age: time.Hour}
	}
	f, dialer, _ := referralSetup(t, lists)

	require.True(t, f.OnDiscovery(authorWant("R1", "a", "b", "c", "d", "e")))

	first := referrals(t, dialer, "req-relay")
	require.Len(t, first, BudgetReferralsPerWant, "a five-author want is not five hints")

	// The suppression is per author, so the next sweep answers the rest rather
	// than truncating the want permanently.
	require.True(t, f.OnDiscovery(authorWant("R2", "a", "b", "c", "d", "e")))
	second := referrals(t, dialer, "req-relay")
	assert.Len(t, second, BudgetReferralsPerWant+2,
		"the two authors the cap reached last time are answered now")
}

func TestFulfiller_ReferralIsSigned(t *testing.T) {
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	signer := newTestSigner(t)
	f.Signer = signer

	require.True(t, f.OnDiscovery(authorWant("R", "alice")))

	sent := dialer.published("req-relay")
	require.Len(t, sent, 1)
	assert.NotEmpty(t, sent[0].Raw,
		"an unsigned coordination event dies at the relay: a hint must be attributable")
}

// The claim is taken AFTER signing, not before, and this is the test for that
// order: a responder that could not sign has sent nothing, so it must not have
// bought a suppression window with it. Reverse the two calls and the first
// failed signature silences this (requester, author) pair for a whole AnswerTTL
// while the panel still says we answered — the peer's gap stays unfilled and
// nothing on the wire explains why.
func TestFulfiller_AReferralWeCouldNotSignDoesNotSpendTheWindow(t *testing.T) {
	f, dialer, state := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	f.Signer = testSigner{priv: "not-a-private-key"}

	require.False(t, f.OnDiscovery(authorWant("R1", "alice")))
	assert.Empty(t, dialer.published("req-relay"), "nothing left this node")
	assert.Equal(t, 1, state.Snapshot(context.Background()).Providing.Declined["referral-unsigned"],
		"and the panel says which half failed, rather than the generic miss")

	// The identity works again — a reloaded key. The re-ask is answered, because
	// the attempt that never emitted bought no window.
	f.Signer = newTestSigner(t)
	require.True(t, f.OnDiscovery(authorWant("R2", "alice")),
		"an answer that never existed must not dampen the one that can")
	assert.Len(t, referrals(t, dialer, "req-relay"), 1)
}

func TestFulfiller_ReferralIsBehindTheTrustGate(t *testing.T) {
	f, dialer, _ := referralSetup(t, map[string]knownList{
		"alice": {relays: []string{"wss://r1"}, age: time.Hour},
	})
	f.trust = oracle{"requester": 0.1}
	f.minTrust = 0.5

	assert.False(t, f.OnDiscovery(authorWant("R", "alice")))
	assert.Empty(t, dialer.published("req-relay"),
		"a hint costs upload too, and an unknown peer does not get our directory")
}
