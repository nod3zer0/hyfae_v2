package network

// The discovery answer budget (relays-as-trackers ticket 07,
// BudgetHaveAnswersPerWantPerRelay): one want earns a bounded number of
// Haves from this node per relay per AnswerTTL window, keyed by the want's
// content identity — because a sweep mints a fresh handle per re-ask by
// design, and the per-handle delta-suppression cannot see across that.
//
// Every assertion reads a counter (doctrine 3): the dialer's publish tally
// per relay, the answer-budget decline tally, the per-call verdicts. A
// passing run that merely "did not hang" would prove nothing here; the
// numbers are the test.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// authorWant builds "who holds these authors' posts?" — the shape Backfill's
// gap-fill emits — seen on req-relay under the given handle.
func authorWant(handle string, authors ...string) Note {
	req := WantList{Handle: handle, Authors: authors}.ToNote(contact("requester"))
	req.ID = handle
	req.SeenOn = []string{"req-relay"}
	return req
}

// serveSetup is fulfillerSetup with a live NetState wired as the recorder.
func serveSetup(t *testing.T) (*Fulfiller, *recordingDialer, *NetState) {
	t.Helper()
	f, dialer, view := fulfillerSetup(t, nil, 0)
	state := NewNetState(view, nil)
	f.SetCoordRecorder(state)
	return f, dialer, state
}

func TestFulfiller_AWantsHavesAreBudgetedPerWindow(t *testing.T) {
	f, dialer, state := serveSetup(t)

	require.True(t, f.OnDiscovery(authorWant("R1", "author")))
	// The same want re-asked under the SAME handle finds the delta already
	// spent: suppressed for free — the budget counts answers, not asks, and
	// an ask that earned nothing must not spend one.
	require.False(t, f.OnDiscovery(authorWant("R1", "author")),
		"same handle, same want: nothing new, and nothing claimed")

	// A sweep re-asks the unfilled gap under a fresh handle every time —
	// exactly the storm shape the per-handle memory cannot see. Each one
	// earns a full Have until the window's budget is spent.
	for i := 2; i <= BudgetHaveAnswersPerWantPerRelay; i++ {
		require.True(t, f.OnDiscovery(authorWant(fmt.Sprintf("R%d", i), "author")),
			"fresh-handle re-ask %d: still inside the window of %d",
			i, BudgetHaveAnswersPerWantPerRelay)
	}
	require.False(t, f.OnDiscovery(authorWant("R-over", "author")),
		"the window's budget spent: the next re-ask is declined, not answered")

	// The wire tally is the budget, exactly — the free same-handle ask and
	// the declined storm ask both published nothing.
	assert.Len(t, dialer.published("req-relay"), BudgetHaveAnswersPerWantPerRelay,
		"one want earned exactly the budget of Haves on one relay")
	snap := state.Snapshot(context.Background())
	assert.Equal(t, 1, snap.Providing.Declined["answer-budget"],
		"the capped re-ask leaves one decline of its own kind, so the panel can tell a storm from a miss")
}

func TestFulfiller_HaveBudgetIsPerRelay(t *testing.T) {
	f, dialer, _ := serveSetup(t)

	for i := 0; i < BudgetHaveAnswersPerWantPerRelay; i++ {
		require.True(t, f.OnDiscovery(authorWant(fmt.Sprintf("R%d", i), "author")))
	}
	require.False(t, f.OnDiscovery(authorWant("R-over", "author")))

	// The same want, heard on a relay that never saw it: a fresh window.
	// The budget binds the emission per destination because that is the
	// wire the amplification lands on — "already answered elsewhere" is a
	// saving only on paper.
	other := authorWant("R-relay-b", "author")
	other.SeenOn = []string{"relay-b"}
	require.True(t, f.OnDiscovery(other))
	assert.Len(t, dialer.published("relay-b"), 1)
}

func TestFulfiller_HaveBudgetIsPerWantNotPerRequester(t *testing.T) {
	f, dialer, _ := serveSetup(t)

	for i := 0; i < BudgetHaveAnswersPerWantPerRelay; i++ {
		require.True(t, f.OnDiscovery(authorWant(fmt.Sprintf("R%d", i), "author")))
	}
	require.False(t, f.OnDiscovery(authorWant("R-over", "author")))

	// The same key rule holds here too: silencing the requester's OTHER wants
	// is not a saving, it is a lost answer. A want with a different filter is a
	// different want however shared the asker.
	idsWant := WantList{IDs: []string{"n1"}}.ToNote(contact("requester"))
	idsWant.ID = "R-ids"
	idsWant.SeenOn = []string{"req-relay"}
	require.True(t, f.OnDiscovery(idsWant))
	assert.Len(t, dialer.published("req-relay"), BudgetHaveAnswersPerWantPerRelay+1)
}

func TestFulfiller_HaveBudgetAgesOutOnAnswerTTL(t *testing.T) {
	f, _, _ := serveSetup(t)

	for i := 0; i < BudgetHaveAnswersPerWantPerRelay; i++ {
		require.True(t, f.OnDiscovery(authorWant(fmt.Sprintf("R%d", i), "author")))
	}
	require.False(t, f.OnDiscovery(authorWant("R-over", "author")))

	// claimFetch's rule on the same window: a hit never refreshes the
	// window, expiry reopens it — the gap was still open, so the storm's
	// answers were lost for real and the re-ask is a new ask.
	f.prune(time.Now().Add(f.AnswerTTL))
	require.True(t, f.OnDiscovery(authorWant("R-after-ttl", "author")),
		"past AnswerTTL the want earns a fresh window, not a ban")
}
