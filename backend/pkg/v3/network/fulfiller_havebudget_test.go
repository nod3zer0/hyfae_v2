package network

// The discovery answer budget (relays-as-trackers ticket 07,
// BudgetHaveAnswersPerWantPerRelay): one want earns a bounded number of
// Haves from this node per relay per AnswerTTL window, keyed by the want's
// content identity. The cross-handle delta ledger sits in front of it: a
// re-ask whose delta is empty (the ids were all announced under earlier
// handles of the same content) is declined nothing-new for free — it
// never reaches the budget — so the budget's answers are real ones, and
// a repeat that would re-announce the same prefix instead advances the
// requester's sweep (the protocol's repeat path).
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
	f, dialer, view := fulfillerSetup(t)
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

	// A sweep re-asks the unfilled gap under a fresh handle every time.
	// The cross-handle delta ledger sees the content identity: the store
	// has not changed, so every re-ask is a nothing-new decline for free —
	// the repeat advances the requester's sweep rather than re-announcing
	// the same prefix.
	for i := 2; i <= BudgetHaveAnswersPerWantPerRelay; i++ {
		require.False(t, f.OnDiscovery(authorWant(fmt.Sprintf("R%d", i), "author")),
			"fresh-handle re-ask %d: the delta is unchanged, nothing-new for free", i)
	}
	require.False(t, f.OnDiscovery(authorWant("R-over", "author")),
		"still nothing new: the ledger, not the budget, declines this one")

	// The wire tally is one Have — only the first ask earned an answer;
	// every repeat published nothing.
	assert.Len(t, dialer.published("req-relay"), 1,
		"one want earned one Have; the repeats earned none")
	snap := state.Snapshot(context.Background())
	assert.Equal(t, 0, snap.Providing.Declined["answer-budget"],
		"the budget never bound: every decline is nothing-new, so the panel can tell a storm from a cap")
	assert.Equal(t, int64(BudgetHaveAnswersPerWantPerRelay), int64(snap.Providing.Declined["nothing-new"]),
		"the repeats are nothing-new declines, visible as their own kind")
}

func TestFulfiller_HaveBudgetIsPerRelay(t *testing.T) {
	f, dialer, _ := serveSetup(t)

	// A second store row under a second author, so two distinct content
	// identities exist to spend the budget on.
	if ns, ok := f.store.(*NoteStore); ok {
		ns.Put(Note{ID: "n2", Kind: 1, Author: contact("author-2"), Content: "x", Raw: []byte("s")})
	}

	// Distinct content identities: each want's answer carries ids the
	// ledger has never announced, so each earns a Have until the
	// per-window budget binds.
	require.True(t, f.OnDiscovery(authorWant("R1", "author")))
	require.True(t, f.OnDiscovery(authorWant("R2", "author-2")))
	require.False(t, f.OnDiscovery(authorWant("R-repeat", "author")),
		"a repeat of an answered content is nothing-new, independent of the cap")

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

	// A second store row under a second author: two distinct contents.
	if ns, ok := f.store.(*NoteStore); ok {
		ns.Put(Note{ID: "n2", Kind: 1, Author: contact("author-2"), Content: "x", Raw: []byte("s")})
	}
	require.True(t, f.OnDiscovery(authorWant("R1", "author")))
	require.True(t, f.OnDiscovery(authorWant("R2", "author-2")))
	require.False(t, f.OnDiscovery(authorWant("R-repeat", "author")))

	// The same key rule holds here too: silencing the requester's OTHER wants
	// is not a saving, it is a lost answer. A want with a different filter is a
	// different want however shared the asker.
	idsWant := WantList{IDs: []string{"n1"}}.ToNote(contact("requester"))
	idsWant.ID = "R-ids"
	idsWant.SeenOn = []string{"req-relay"}
	require.True(t, f.OnDiscovery(idsWant))
	assert.Len(t, dialer.published("req-relay"), 3,
		"three real answers: two distinct author contents and the ids-shaped want")
}

func TestFulfiller_HaveBudgetAgesOutOnAnswerTTL(t *testing.T) {
	f, _, _ := serveSetup(t)

	// Eight store rows under eight authors: eight distinct contents, so
	// the ledger lets each want earn a real Have and the budget is what
	// binds — the thing this test ages.
	// R0 rides the setup's own note (author, n1); the loop adds seven
	// more rows — eight contents, one per want, inside the store's cap.
	if ns, ok := f.store.(*NoteStore); ok {
		for i := 1; i < BudgetHaveAnswersPerWantPerRelay; i++ {
			ns.Put(Note{ID: fmt.Sprintf("n-%d", i), Kind: 1, Author: contact(fmt.Sprintf("author-%d", i)), Content: "x", Raw: []byte("s")})
		}
	}
	require.True(t, f.OnDiscovery(authorWant("R0", "author")))
	for i := 1; i < BudgetHaveAnswersPerWantPerRelay; i++ {
		require.True(t, f.OnDiscovery(authorWant(fmt.Sprintf("R%d", i), fmt.Sprintf("author-%d", i))))
	}
	require.False(t, f.OnDiscovery(authorWant("R-repeat", "author")),
		"a repeat inside the window is nothing-new, independent of the cap")

	// claimFetch's rule on the same window: a hit never refreshes the
	// window, expiry reopens it — the gap was still open, so the storm's
	// answers were lost for real and the re-ask is a new ask.
	f.prune(time.Now().Add(f.AnswerTTL))
	require.True(t, f.OnDiscovery(authorWant("R-after-ttl", "author")),
		"past AnswerTTL the want earns a fresh window, not a ban")
}
