package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The peer half of relays-as-trackers ticket 03: a peer with positive ledger
// entries outranks an unknown peer for direct asks. These tests fix the tier
// table and the arithmetic; peerrank_select_test.go fixes the consequence —
// that SourceSelector's candidate order actually changes.

// refNow is the shared deterministic clock for the decay tests.
var refNow = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

func peerRankWith(follows ...PeerID) (*PeerRanker, *time.Time) {
	clock := refNow
	known := make(map[PeerID]bool, len(follows))
	for _, p := range follows {
		known[p] = true
	}
	r := NewPeerRanker(func(p PeerID) bool { return known[p] })
	r.now = func() time.Time { return clock }
	return r, &clock
}

func TestPeerRanker_ServedBeatsFollowsBeatsUnknown(t *testing.T) {
	r, _ := peerRankWith("bob")

	// carol has served us; alice is a stranger bob's own graph says nothing about.
	r.RecordServed("carol", []string{"n1"})

	served, follows, unknown := r.Score("carol"), r.Score("bob"), r.Score("alice")
	assert.Greater(t, served, follows,
		"a peer that answered one of our fetches is a measured bet, a follow is an intention")
	assert.Greater(t, follows, unknown,
		"and a peer we already subscribe through still beats a stranger")

	assert.Equal(t, PeerServed, r.Tier("carol"))
	assert.Equal(t, PeerFollows, r.Tier("bob"))
	assert.Equal(t, PeerUnknown, r.Tier("alice"), "an unknown peer is not penalised, merely unpreferred")
}

// The bands the tiers produce must not overlap: that is what the decade in
// budgets.go buys, and it is only true because measured credit is capped below
// the width of a tier. Asserted as the whole band, not one pair, so a future
// widening of UsefulnessCredit has to break something here rather than quietly
// let a stranger out-score a peer who has served us.
func TestPeerRanker_BandsDoNotOverlap(t *testing.T) {
	r, _ := peerRankWith("bob")
	r.RecordServed("carol", []string{"n1"})

	// Bottom of the served band (one want's credit) against the top a follows
	// score could ever reach — its base plus every credit the ceiling allows,
	// which a peer in that band cannot actually earn, since earning any credit
	// moves it up. Spelled as the band rather than as one pair so widening
	// UsefulnessCredit breaks this instead of quietly letting a stranger
	// out-score a peer who has served us.
	minServed := r.Score("carol")
	maxFollows := PeerTierFollows + UsefulnessCredit
	assert.Greater(t, minServed, maxFollows, "the served band stays above the follows band end to end")
	assert.Greater(t, r.Score("bob"), UsefulnessCredit, "and the follows band above a stranger's ceiling")
}

func TestPeerRanker_CreditDecaysThenStopsBeingEvidence(t *testing.T) {
	// carol is both followed and a server, so this shows what the evidence is
	// worth on its own: lose it and she lands back where a follow sits.
	r, clock := peerRankWith("bob", "carol")
	r.RecordServed("carol", []string{"n1"})
	full := r.Score("carol")

	*clock = refNow.Add(UsefulnessHalfLife)
	half := PeerTierServed + (full-PeerTierServed)/2
	assert.InDelta(t, half, r.Score("carol"), 1e-9,
		"the tier holds — the peer did serve us — while the strength of that evidence halves")

	*clock = refNow.Add(6*UsefulnessHalfLife + time.Second)
	assert.InDelta(t, PeerTierFollows, r.Score("carol"), 1e-12,
		"past the floor the credit is gone and the peer is a follow again, not a server: the reason shown and the order seen must agree")
	assert.Equal(t, PeerFollows, r.Tier("carol"))
}

func TestPeerRanker_SeedRestoresLedgerEvidenceWithoutResuscitatingIt(t *testing.T) {
	r, _ := peerRankWith()
	r.Seed("carol", 3, refNow)
	assert.Equal(t, PeerServed, r.Tier("carol"),
		"a restart must not flatten the ranking the last session earned: the ledger is the durable copy of this fact")

	// The same row, a month old: the ledger keeps it for its own week-scale
	// reputation axis, but "will this peer answer me now" is not answered by a
	// month of silence, and the ranker's own horizon says so.
	r.Seed("dave", 3, refNow.Add(-30*24*time.Hour))
	assert.Equal(t, PeerUnknown, r.Tier("dave"))
	assert.Zero(t, r.Score("dave"))
}

func TestPeerRanker_SeedMergesRowsAndSaturates(t *testing.T) {
	// One follow, two ledger rows about her from different sessions: the older
	// row has decayed by exactly one half-life, so the arithmetic is exact.
	r, _ := peerRankWith("carol")
	r.Seed("carol", 3, refNow.Add(-UsefulnessHalfLife))
	r.Seed("carol", 4, refNow)
	assert.InDelta(t, PeerTierServed+5.5, r.Score("carol"), 1e-9,
		"two rows of one peer are one tally, and the older row is worth what it is worth today, not what it was worth then")

	r.Seed("carol", 4, refNow)
	assert.Equal(t, PeerTierServed+UsefulnessCredit, r.Score("carol"),
		"the same ceiling as the relay ranker: past the point where the question is answered, more history is noise")

	// An out-of-order row (older than what we hold) must not move the clock back
	// and re-decay fresh evidence.
	r.Seed("carol", 1, refNow.Add(-3*time.Hour))
	assert.Equal(t, PeerTierServed+UsefulnessCredit, r.Score("carol"))
}

func TestPeerRanker_NoSocialInputAndNoHistoryIsAllUnknown(t *testing.T) {
	bare, _ := peerRankWith()
	bare.follows = nil
	assert.Equal(t, PeerUnknown, bare.Tier("bob"), "without a follow graph the ranking is serving-only")

	var nilRanker *PeerRanker
	assert.Zero(t, nilRanker.Score("anyone"))
	assert.Equal(t, PeerUnknown, nilRanker.Tier("anyone"))
	nilRanker.RecordServed("anyone", []string{"n1"}) // must not panic
	nilRanker.Seed("anyone", 1, refNow)
	assert.Zero(t, nilRanker.Score("anyone"), "which is DefaultPeerScore's answer, so an unwired node is unchanged")

	// Junk is ignored rather than remembered: the recorder fires with whatever a
	// marker carried, and a marker naming nobody or nothing is not evidence.
	r, _ := peerRankWith("bob")
	before := r.Score("bob")
	r.RecordServed("", []string{"n1"})
	r.RecordServed("bob", nil)
	assert.Equal(t, before, r.Score("bob"))
	assert.Equal(t, PeerFollows, r.Tier("bob"))
}
