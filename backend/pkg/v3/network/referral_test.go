package network

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The referral's own rules, tested apart from the wire: what may be said,
// about whom, how old it may be, how often, and what a receiver is allowed
// to conclude from it. The wire behaviour (who is asked, where the answer
// goes) is fulfiller territory and lives in referral_serve_test.go.

var (
	refNow     = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	refFresh   = refNow.Add(-time.Hour)
	refStaleOK = refNow.Add(-72 * time.Hour)
)

func TestNewReferral_RoundTripsThroughTheWire(t *testing.T) {
	ref, ok := newReferral("h1", "alice", []string{"wss://b.example", "wss://a.example"}, refFresh, refNow)
	require.True(t, ok)

	note := ref.ToNote(contact("peer"))
	got, ok := ParseReferral(note)
	require.True(t, ok, "a referral this node built must be one this node can parse")

	assert.Equal(t, "h1", got.Request)
	assert.Equal(t, "alice", got.Author)
	assert.Equal(t, []string{"wss://a.example", "wss://b.example"}, got.Relays, "sorted, so two honest peers agree byte for byte")
	assert.True(t, got.SeenAt.Equal(refFresh), "the author's own stamp rides along untouched")
	assert.Equal(t, int64(ReferralFreshnessFloor/time.Second), got.TTLSeconds)
}

func TestParseReferral_TakesTheAuthorFromTheNoteNotThePayload(t *testing.T) {
	ref, ok := newReferral("h1", "alice", []string{"wss://a.example"}, refFresh, refNow)
	require.True(t, ok)

	note := ref.ToNote(contact("peer"))
	// A payload claiming a different, better-known sender.
	note.Content = `{"from":"victim","request":"h1","author":"alice",` +
		`"relays":["wss://a.example"],"seen_at":"2026-10-31T11:00:00Z","ttl":60}`

	got, ok := ParseReferral(note)
	require.True(t, ok)
	assert.Equal(t, "peer", got.From,
		"who sent it is the signature's answer, never the payload's")
}

func TestParseReferral_RejectsWhatAReceiverCannotCheck(t *testing.T) {
	good, ok := newReferral("h1", "alice", []string{"wss://a.example"}, refFresh, refNow)
	require.True(t, ok)
	note := good.ToNote(contact("peer"))

	cases := []struct {
		name    string
		content string
	}{
		{"no request", `{"author":"alice","relays":["wss://a.example"],"seen_at":"2026-10-31T11:00:00Z","ttl":60}`},
		{"no author", `{"request":"h1","relays":["wss://a.example"],"seen_at":"2026-10-31T11:00:00Z","ttl":60}`},
		{"no relays", `{"request":"h1","author":"alice","seen_at":"2026-10-31T11:00:00Z","ttl":60}`},
		{"empty relays", `{"request":"h1","author":"alice","relays":[],"seen_at":"2026-10-31T11:00:00Z","ttl":60}`},
		{"no stamp", `{"request":"h1","author":"alice","relays":["wss://a.example"],"ttl":60}`},
		{"zero ttl", `{"request":"h1","author":"alice","relays":["wss://a.example"],"seen_at":"2026-10-31T11:00:00Z","ttl":0}`},
		{"negative ttl", `{"request":"h1","author":"alice","relays":["wss://a.example"],"seen_at":"2026-10-31T11:00:00Z","ttl":-5}`},
		{"malformed", `{not json`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := note
			bad.Content = tc.content
			_, ok := ParseReferral(bad)
			assert.False(t, ok, "a hint the receiver cannot age or attribute is not a hint")
		})
	}

	// A note of another kind never decodes as a referral, however referral-shaped.
	other := note
	other.Kind = KindHave
	_, ok = ParseReferral(other)
	assert.False(t, ok)
}

func TestNewReferral_CapsAndDedupesTheHint(t *testing.T) {
	many := make([]string, 0, BudgetReferralsPerWant+4)
	for i := 0; i < BudgetReferralsPerWant+2; i++ {
		many = append(many, "wss://r"+string(rune('a'+i))+".example")
	}
	many = append(many, many[0]) // a duplicate, and an empty one
	many = append(many, "")

	ref, ok := newReferral("h1", "alice", many, refFresh, refNow)
	require.True(t, ok)
	assert.Len(t, ref.Relays, BudgetReferralsPerWant,
		"a responder never names more relays than a requester will consume")
	assert.True(t, slices.IsSorted(ref.Relays), "canonical order, so the cap is not a lottery")
	for _, id := range ref.Relays {
		assert.NotEmpty(t, id)
	}
}

func TestNewReferral_SilenceIsTheAnswerPastTheFloor(t *testing.T) {
	// One second inside the floor is referable knowledge…
	edge, ok := newReferral("h1", "alice", []string{"wss://a.example"},
		refNow.Add(-ReferralFreshnessFloor+time.Second), refNow)
	require.True(t, ok)
	assert.Equal(t, "wss://a.example", edge.Relays[0])

	// …and one second outside is the same silence a peer that never heard of
	// the author produces. Old knowledge is not weak knowledge here.
	_, ok = newReferral("h1", "alice", []string{"wss://a.example"},
		refNow.Add(-ReferralFreshnessFloor-time.Second), refNow)
	assert.False(t, ok, "older than the floor is silence, not a hint")

	_, ok = newReferral("h1", "alice", nil, refFresh, refNow)
	assert.False(t, ok, "no relays named is nothing to say")

	_, ok = newReferral("h1", "alice", []string{"wss://a.example"}, time.Time{}, refNow)
	assert.False(t, ok, "an unageable hint may not exist on the wire")

	_, ok = newReferral("h1", "", []string{"wss://a.example"}, refFresh, refNow)
	assert.False(t, ok)
}

func TestReferralTrustableAt_ClipsAGenerousPeerAndAnEternalStamp(t *testing.T) {
	floor := int64(ReferralFreshnessFloor / time.Second)

	fresh := Referral{SeenAt: refNow.Add(-time.Hour), TTLSeconds: floor}
	assert.True(t, fresh.trustableAt(refNow))

	// A peer advertising a hint for a year is believed for our floor, no more.
	generous := Referral{SeenAt: refNow.Add(-40 * 24 * time.Hour), TTLSeconds: 365 * 24 * 3600}
	assert.False(t, generous.trustableAt(refNow),
		"the referrer's TTL is a request; budgets.go is the ceiling")

	// SeenAt is their claim, so a future one cannot buy immortality. Skew is
	// tolerated a minute at most.
	skew := Referral{SeenAt: refNow.Add(30 * time.Second), TTLSeconds: floor}
	assert.True(t, skew.trustableAt(refNow))
	future := Referral{SeenAt: refNow.Add(24 * time.Hour), TTLSeconds: floor}
	assert.False(t, future.trustableAt(refNow))

	zeroTTL := Referral{SeenAt: refNow.Add(-time.Hour), TTLSeconds: 0}
	assert.False(t, zeroTTL.trustableAt(refNow),
		"a zero ttl parses to nothing, and cannot reach here — but must not mean forever")
}

func TestReferralLedger_OneAnswerPerWindowPerRequester(t *testing.T) {
	const ttl = 5 * time.Minute
	var l referralLedger

	assert.True(t, l.claim("bob", "alice", refNow, ttl), "the first ask is answerable")
	assert.False(t, l.claim("bob", "alice", refNow.Add(time.Minute), ttl),
		"a sweep's re-ask of the same gap under a fresh handle is not")

	// A different asker is a different audience: damping bob must not mute carol.
	assert.True(t, l.claim("carol", "alice", refNow.Add(time.Minute), ttl))
	// And the same asker wanting a different author is a different gap.
	assert.True(t, l.claim("bob", "dave", refNow.Add(time.Minute), ttl))

	// Past the window the gap is open again, and the answer is worth sending again.
	assert.True(t, l.claim("bob", "alice", refNow.Add(ttl+time.Second), ttl))
}

func TestReferralLedger_PruneForgetsWhatHasAgedOut(t *testing.T) {
	const ttl = 5 * time.Minute
	var l referralLedger
	l.claim("bob", "alice", refNow, ttl)
	l.claim("bob", "dave", refNow.Add(time.Minute), ttl)

	l.prune(refNow.Add(ttl+2*time.Minute), ttl)
	assert.Empty(t, l.answered)
	assert.Empty(t, l.order, "the eviction order cannot outlive the entries it indexes")

	// With the memory empty the ledger answers again rather than staying shut.
	assert.True(t, l.claim("bob", "alice", refNow.Add(ttl+2*time.Minute), ttl))
}

func TestReferralLedger_BoundsItsOwnMemory(t *testing.T) {
	var l referralLedger
	// More distinct (asker, author) pairs than the coordination memory's
	// ceiling, all inside one window: the ledger keeps the newest answers and
	// evicts oldest-first rather than growing without limit.
	for i := 0; i < maxAnswered+50; i++ {
		require.True(t, l.claim(requesterAt(i), "alice", refNow, time.Hour), i)
	}
	assert.Len(t, l.answered, maxAnswered)
	assert.Len(t, l.order, maxAnswered)

	// The evicted end is the oldest: i=0 is gone, so a re-ask is answerable —
	// the bound costs a repeated hint in a flood, never a permanent silence.
	assert.True(t, l.claim(requesterAt(0), "alice", refNow, time.Hour))
	// The newest entry is still suppressed.
	assert.False(t, l.claim(requesterAt(maxAnswered+49), "alice", refNow, time.Hour))
}

// requesterAt names distinct pubkeys for the memory-bound test.
func requesterAt(i int) string { return "requester-" + strconv.Itoa(i) }
