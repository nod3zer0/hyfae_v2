package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The measurement behind relay ranking (relays-as-trackers ticket 03): does a
// relay that hands us what we asked for end up worth more than one that never
// does, and does that worth decay instead of accruing forever?
//
// What these tests fix is the arithmetic and the two ceilings; that the
// number is then *used* is relayrank_select_test.go (coverage) and
// relayrank_backfill_test.go (attribution).

func rankWith(t *testing.T, now time.Time) (*RelayRanker, *time.Time) {
	t.Helper()
	k := NewRelayRanker()
	clock := now
	k.now = func() time.Time { return clock }
	return k, &clock
}

// usefulnessIDs is the readout as a list of relay IDs, for assertions about
// *which* relays a measurement names rather than what each is worth.
func usefulnessIDs(rows []RelayUsefulness) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.RelayID)
	}
	return out
}

func TestRelayRanker_ServingIsMeasuredAndAbsenceIsNot(t *testing.T) {
	k, _ := rankWith(t, refNow)

	assert.Zero(t, k.Score("r-quiet"), "a relay we have never fetched from is not penalised, merely unevidenced")

	k.RecordServed("r-good")
	assert.Positive(t, k.Score("r-good"))
	assert.Len(t, k.Readout(), 1, "and the panel can name the relay we learned this about")
}

func TestRelayRanker_CreditHalvesEveryHalfLife(t *testing.T) {
	k, clock := rankWith(t, refNow)
	k.RecordServed("r-good")
	full := k.Score("r-good")

	*clock = refNow.Add(UsefulnessHalfLife)
	assert.InDelta(t, full/2, k.Score("r-good"), 1e-9,
		"yesterday's service is half the evidence it was — the ranking answers 'lately', not 'ever'")

	*clock = refNow.Add(2 * UsefulnessHalfLife)
	assert.InDelta(t, full/4, k.Score("r-good"), 1e-9)
}

func TestRelayRanker_OldServiceStopsBeingEvidence(t *testing.T) {
	k, clock := rankWith(t, refNow)
	k.RecordServed("r-good")

	// Exactly six half-lives is 1/64 of the serve, which is the floor — and
	// the floor is inclusive, so this is the last instant the evidence still
	// counts. Spelled out because an accept-at-the-deadline gate paired with
	// a reader that refuses there was a real bug once: a value that exists
	// nowhere is how such a boundary survives review.
	*clock = refNow.Add(6 * UsefulnessHalfLife)
	assert.InDelta(t, UsefulnessFloor, k.Score("r-good"), 1e-12,
		"at the floor the tally is still evidence")

	*clock = refNow.Add(6*UsefulnessHalfLife + time.Second)
	assert.Zero(t, k.Score("r-good"),
		"one step past it a tally is the same answer as never having been served, so it must say so")
	assert.Empty(t, k.Readout(),
		"and it leaves the memory: a screen listing expired favours reads as a relay we still trust")
}

func TestRelayRanker_VolumeSaturates(t *testing.T) {
	k, _ := rankWith(t, refNow)
	for i := 0; i < 200; i++ {
		k.RecordServed("r-chatty")
	}
	assert.Equal(t, UsefulnessCredit, k.Score("r-chatty"),
		"served twice a minute for an hour must not outweigh served once an hour for a day: "+
			"past the credit the question is answered, and unbounded tallies would let volume outrank the peer tiers")

	// The ceiling is a ceiling, not a lifetime: a relay that has served once
	// is behind it, and both fall to 0 on the same clock the day the evidence
	// ages out — saturation buys a tie with any other well-used relay, not
	// immunity.
	k.RecordServed("r-once")
	assert.Less(t, k.Score("r-once"), k.Score("r-chatty"))
}

func TestRelayRanker_ReadoutIsOrderedAndStable(t *testing.T) {
	k, _ := rankWith(t, refNow)
	k.RecordServed("r-one")
	k.RecordServed("r-one")
	k.RecordServed("r-two")
	k.RecordServed("r-aaa") // same credit as r-two: the tie must break by ID
	k.RecordServed("")      // a note seen on no relay is not evidence about one

	got := k.Readout()
	require.Len(t, got, 3, "the empty relay ID was recorded as a relay")
	assert.Equal(t, "r-one", got[0].RelayID, "most credit first")
	assert.Equal(t, []string{"r-aaa", "r-two"},
		[]string{got[1].RelayID, got[2].RelayID}, "equal credit sorts by ID, so two polls of one state agree")
	for _, row := range got {
		assert.Positive(t, row.Credit, "a relay with no credit left is absent from the readout, not listed at zero")
	}

	// Reading is not consuming: the screen polls, and a poll that reset the
	// measurement would quietly un-rank everything.
	assert.Equal(t, got, k.Readout())
}

// An unwired node is the normal posture of a unit test and of any host that
// has not installed a ranker: every method answers "no evidence" rather than
// panicking, and the seam hands back nil so the view keeps its old tie-break.
func TestRelayRanker_NilAndUnwiredAnswerNothing(t *testing.T) {
	var nilRanker *RelayRanker
	assert.Zero(t, nilRanker.Score("r-any"))
	assert.Nil(t, nilRanker.Preference())
	assert.Nil(t, nilRanker.Readout())
	nilRanker.RecordServed("r-any") // must not panic

	// A zero-value ranker (struct literal, no clock, no map) is what a host
	// that constructed one by hand looks like.
	var bare RelayRanker
	bare.RecordServed("r-any")
	assert.Positive(t, bare.Score("r-any"), "the zero value works, it is just not wired to anything")
}

func TestRelayRanker_PreferenceIsTheScore(t *testing.T) {
	k, _ := rankWith(t, refNow)
	k.RecordServed("r-good")

	pref := k.Preference()
	require.NotNil(t, pref)
	assert.Equal(t, k.Score("r-good"), pref("r-good"))
	assert.Zero(t, pref("r-quiet"))
}
