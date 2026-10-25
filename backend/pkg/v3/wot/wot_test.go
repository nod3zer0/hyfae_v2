package wot

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const eps = 1e-9

// cfg builds a Config with explicit values.
// w1, w2, w3, pruneThreshold, ingestThreshold
func cfg(w1, w2, w3, prune, ingest float64) Config {
	return Config{W1: w1, W2: w2, W3: w3, Threshold: prune, IngestThreshold: ingest}
}

// leanEv builds evidence whose projected probability is EXACTLY lean:
// mass 8 with r = 10·lean − 1, w = 9 − 10·lean gives
// P = (r + a·W)/(r + w + W) = (10·lean)/(10) = lean under the fixed
// prior (W = 2, a = ½). Test values stay in (0.1, 0.9]: P = 1.0 is
// unreachable at finite mass, and below 0.1 the counts go negative.
// Test formulas' literal expectations stay valid because both scoring
// terms are linear in the Evidences' P values (ticket 02's interim).
func leanEv(lean float64) Evidence {
	return Evidence{R: 10*lean - 1, W: 9 - 10*lean}
}

func assertScore(t *testing.T, scores map[string]float64, id string, want float64) {
	t.Helper()
	got, ok := scores[id]
	require.True(t, ok, "expected %q in scores", id)
	assert.InDelta(t, want, got, eps, "score for %q", id)
}

func assertAbsent(t *testing.T, scores map[string]float64, id string) {
	t.Helper()
	_, ok := scores[id]
	assert.False(t, ok, "expected %q to be absent from scores", id)
}

// ─── Direct trust (selfVector only) ──────────────────────────────────────────

func TestDirect_W1Applied(t *testing.T) {
	e := NewWoTEngine(cfg(0.8, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.SetSelf("go", "carol", leanEv(0.5))
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "bob", 0.8*0.9)
	assertScore(t, scores, "carol", 0.8*0.5)
}

func TestDirect_UnknownTagEmpty(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	e.SetSelf("go", "bob", leanEv(0.9))
	e.RecalculateScores()

	assert.Empty(t, e.GetFeedScores("rust"))
}

func TestDirect_RemoveSelfDropsNode(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)

	e.RemoveSelf("go", "bob")
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "bob")
}

// ─── Transitive trust (peerMatrix) ───────────────────────────────────────────

func TestTransitive_SinglePeer(t *testing.T) {
	// With W1=0: S[dave] = W2*W3 * (weighted average of one contributor)
	//          = 0.5*0.5 * 0.7 = 0.175
	// A single contributor's own value flows through unchanged — the
	// weighted average of one term is that term, regardless of how much
	// the owner trusts bob (trust only gates whether bob is used at all).
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores() // materialise so bob is trusted for IngestBulk

	ok := e.IngestBulk("bob", map[string]BulkUpdate{
		"go": {"dave": leanEv(0.7)},
	})
	require.True(t, ok)
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "dave", 0.5*0.5*0.7)
	assertAbsent(t, scores, "bob") // W1=0 and no peer points to bob
}

func TestTransitive_MultiplePeersAccumulate(t *testing.T) {
	// S[dave] = W2*W3 * weighted-average(t[bob]*M[bob][dave], t[carol]*M[carol][dave])
	//         = 0.25 * (0.8*0.7 + 0.6*0.9) / (0.8 + 0.6)
	//         = 0.25 * 1.10 / 1.4 = 0.19642857...
	// A normalized average, not a raw sum: bounded regardless of how many
	// peers contribute (ADR 0009).
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.SetSelf("go", "carol", leanEv(0.6))
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.7)}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"dave": leanEv(0.9)}})
	e.RecalculateScores()

	assertScore(t, e.GetFeedScores("go"), "dave", 0.5*0.5*(0.8*0.7+0.6*0.9)/(0.8+0.6))
}

func TestTransitive_ManyPeersDoesNotOutscoreFewPeers(t *testing.T) {
	// ADR 0009: propagated quality stays bounded and comparable regardless
	// of how many friends contribute to it — a target max-trusted by 50
	// equally-trusted friends must score the same as one rated identically
	// by a single friend, not 50x higher. (0.9, not 1.0: P approaches but
	// never reaches 1 at finite mass — leanEv's doc comment.)
	many := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	few := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))

	for i := 0; i < 50; i++ {
		peer := string(rune('a' + i))
		many.SetSelf("go", peer, leanEv(0.8))
	}
	many.RecalculateScores()
	for i := 0; i < 50; i++ {
		peer := string(rune('a' + i))
		many.IngestBulk(peer, map[string]BulkUpdate{"go": {"target": leanEv(0.9)}})
	}
	many.RecalculateScores()

	few.SetSelf("go", "solo", leanEv(0.8))
	few.RecalculateScores()
	few.IngestBulk("solo", map[string]BulkUpdate{"go": {"target": leanEv(0.9)}})
	few.RecalculateScores()

	manyScore, ok := many.GetScore("go", "target")
	require.True(t, ok)
	fewScore, ok := few.GetScore("go", "target")
	require.True(t, ok)
	assert.InDelta(t, fewScore, manyScore, eps, "50 equally-trusted friends reporting the same opinion must not outscore a single one reporting it")
}

// ─── Combined formula ─────────────────────────────────────────────────────────

func TestCombined_DirectPlusTransitive(t *testing.T) {
	// alice trusts carol directly (0.4) and trusts bob (0.8)
	// bob trusts carol (0.6)
	// S[carol] = W1*0.4 + W2*W3*(weighted average of one contributor, bob's 0.6)
	//          = 1.0*0.4 + 0.5*0.5*0.6 = 0.4 + 0.15 = 0.55
	e := NewWoTEngine(cfg(1.0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.SetSelf("go", "carol", leanEv(0.4))
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"carol": leanEv(0.6)}})
	e.RecalculateScores()

	want := 1.0*0.4 + 0.5*0.5*0.6
	assertScore(t, e.GetFeedScores("go"), "carol", want)
}

// ─── Pruning ──────────────────────────────────────────────────────────────────

// Since ADR 0038 pruning acts on evidence MASS, not the lean: thin
// testimony is honest absence and drops out, while a lean of any
// strength — including pure distrust — with real mass behind it stays.
func TestPruning_SelfBelowThresholdIgnored(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0.1, 0))
	e.SetSelf("go", "bob", Evidence{R: 0.05, W: 0.025}) // mass 0.075 < Threshold
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "bob")
}

func TestPruning_SelfAtThresholdIncluded(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0.1, 0))
	e.SetSelf("go", "bob", Evidence{R: 0.05, W: 0.05}) // mass exactly at Threshold
	e.RecalculateScores()
	// P of balanced evidence is the base rate ½, not the mass.
	assertScore(t, e.GetFeedScores("go"), "bob", 0.5)
}

// Distrust with real mass is never pruned — only its uncertainty
// distinguishes it from thin support; a lying zero would erase evidence.
func TestPruning_DistrustNeverPrunes(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0.1, 0))
	e.SetSelf("go", "bob", Evidence{W: 8}) // mass 8, pure distrust
	e.RecalculateScores()
	// P = (0 + a·W₀)/(8 + W₀) = 1/10: real distrust reads low, not absent.
	assertScore(t, e.GetFeedScores("go"), "bob", 0.1)
}

func TestPruning_PeerEdgeBelowThresholdNotStored(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0.1, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	// bob's testimony for carol is too thin to keep — pruned on receipt,
	// so it cannot propagate into the score cache either.
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"carol": {R: 0.05, W: 0.025}}})
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "carol")
}

// ─── IngestBulk gatekeeping ───────────────────────────────────────────────────

func TestIngestBulk_TrustedSenderAccepted(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores() // bob's cache score = 0.8 >= IngestThreshold

	ok := e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.7)}})
	assert.True(t, ok, "trusted sender should be accepted")

	e.RecalculateScores()
	// dave should appear transitively
	_, present := e.GetFeedScores("go")["dave"]
	assert.True(t, present)
}

func TestIngestBulk_ReplacesRatherThanMergesASendersRowSoRetractionsTakeEffect(t *testing.T) {
	// IngestBulk always receives a full current snapshot from a sender,
	// never a diff: a target present in an earlier payload but absent
	// from a later one for the same tag has been retracted and must stop
	// contributing, not linger forever.
	e := NewWoTEngine(cfg(0, 1, 1, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"carol": leanEv(0.9)}})
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "carol", 0.9)

	// bob's next broadcast no longer mentions carol at all — she has been
	// retracted, not merely left unmentioned in this update.
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.5)}})
	e.RecalculateScores()

	assertAbsent(t, e.GetFeedScores("go"), "carol")
	assertScore(t, e.GetFeedScores("go"), "dave", 0.5)
}

func TestIngestBulk_UnknownSenderRejected(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	// carol has no score in the cache
	ok := e.IngestBulk("carol", map[string]BulkUpdate{"go": {"dave": leanEv(0.9)}})
	assert.False(t, ok, "unknown sender should be rejected")

	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "dave")
}

func TestIngestBulk_SenderScoreTooLow(t *testing.T) {
	// bob's score is 0.05, IngestThreshold is 0.1 → rejected
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("go", "bob", leanEv(0.5))
	e.RecalculateScores()
	// manually lower bob's score by overwriting with a tiny direct value
	e2 := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	// bob's cache score in e2 would be 0, so he'd be untrusted
	ok := e2.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.9)}})
	assert.False(t, ok, "sender below IngestThreshold should be rejected")
}

func TestIngestBulk_TrustedInAnyTagSuffices(t *testing.T) {
	// sender is trusted under "rust" tag; their "go" payload should still be accepted
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("rust", "bob", leanEv(0.9))
	e.RecalculateScores() // bob's score ≥ IngestThreshold under "rust"

	ok := e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.8)}})
	assert.True(t, ok)
}

// ─── Debounce / explicit recalculation ────────────────────────────────────────

func TestDebounce_ScoresStaleUntilRecalculate(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	// RecalculateScores NOT called yet → cache is empty
	assert.Empty(t, e.GetFeedScores("go"))

	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)
}

func TestDebounce_IngestWithoutRecalculateKeepsOldScores(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores() // cache: bob=0.8

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.9)}})
	// RecalculateScores NOT called — dave must not appear yet
	assertAbsent(t, e.GetFeedScores("go"), "dave")

	e.RecalculateScores()
	_, present := e.GetFeedScores("go")["dave"]
	assert.True(t, present)
}

func TestDebounce_MultipleIngestsBeforeRecalculate(t *testing.T) {
	// All three ingests should be batched and reflected in a single recalculate.
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.SetSelf("go", "carol", leanEv(0.9))
	e.SetSelf("go", "dave", leanEv(0.9))
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"eve": leanEv(0.5)}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"eve": leanEv(0.6)}})
	e.IngestBulk("dave", map[string]BulkUpdate{"go": {"eve": leanEv(0.7)}})
	e.RecalculateScores()

	// S[eve] = W2*W3 * weighted-average(1*0.5, 1*0.6, 1*0.7) with equal
	// weights = W2*W3 * plain average = 0.25 * 1.8/3 = 0.15
	assertScore(t, e.GetFeedScores("go"), "eve", 0.5*0.5*(0.5+0.6+0.7)/3)
}

// ─── Read API ─────────────────────────────────────────────────────────────────

func TestGetFeedScores_ReturnsCopy(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	scores["bob"] = 999.0 // mutate the copy
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)
}

func TestGetRankedFeed_DescendingOrder(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.3))
	e.SetSelf("go", "carol", leanEv(0.9))
	e.SetSelf("go", "dave", leanEv(0.6))
	e.RecalculateScores()

	ranked := e.GetRankedFeed("go")
	require.Len(t, ranked, 3)
	assert.Equal(t, "carol", ranked[0].ID)
	assert.Equal(t, "dave", ranked[1].ID)
	assert.Equal(t, "bob", ranked[2].ID)
}

func TestGetRankedFeed_TiesBreakAlphabetically(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "zoe", leanEv(0.5))
	e.SetSelf("go", "ann", leanEv(0.5))
	e.RecalculateScores()

	ranked := e.GetRankedFeed("go")
	require.Len(t, ranked, 2)
	assert.Equal(t, "ann", ranked[0].ID)
	assert.Equal(t, "zoe", ranked[1].ID)
}

// ─── Tag isolation ────────────────────────────────────────────────────────────

func TestTagIsolation_IndependentAxes(t *testing.T) {
	trust := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	quality := NewWoTEngine(cfg(1, 0, 0, 0, 0))

	trust.SetSelf("go", "bob", leanEv(0.8))
	quality.SetSelf("go", "bob", leanEv(0.3))
	trust.RecalculateScores()
	quality.RecalculateScores()

	assertScore(t, trust.GetFeedScores("go"), "bob", 0.8)
	assertScore(t, quality.GetFeedScores("go"), "bob", 0.3)
}

func TestTagIsolation_DifferentTagsDontCrossContaminate(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.SetSelf("rust", "carol", leanEv(0.7))
	e.RecalculateScores()

	goScores := e.GetFeedScores("go")
	assertScore(t, goScores, "bob", 0.8)
	assertAbsent(t, goScores, "carol")

	rustScores := e.GetFeedScores("rust")
	assertScore(t, rustScores, "carol", 0.7)
	assertAbsent(t, rustScores, "bob")
}

// ─── Numerical sanity ─────────────────────────────────────────────────────────

func TestScores_FiniteAndNonNegative(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	e.SetSelf("go", "bob", leanEv(0.9))
	e.SetSelf("go", "carol", leanEv(0.5))
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.8)}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"dave": leanEv(0.3)}})
	e.RecalculateScores()

	for id, score := range e.GetFeedScores("go") {
		assert.False(t, math.IsNaN(score), "score for %q is NaN", id)
		assert.False(t, math.IsInf(score, 0), "score for %q is Inf", id)
		assert.GreaterOrEqual(t, score, 0.0, "score for %q is negative", id)
	}
}

// ─── GetScore ─────────────────────────────────────────────────────────────────

func TestGetScore_KnownNodeReturnsScore(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	score, ok := e.GetScore("go", "bob")
	assert.True(t, ok)
	assert.InDelta(t, 0.8, score, eps)
}

func TestGetScore_UnknownNodeReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	_, ok := e.GetScore("go", "carol")
	assert.False(t, ok)
}

func TestGetScore_UnknownTagReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	_, ok := e.GetScore("rust", "bob")
	assert.False(t, ok)
}

func TestGetScore_BeforeRecalculateReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	// RecalculateScores NOT called

	_, ok := e.GetScore("go", "bob")
	assert.False(t, ok)
}

// ─── ScoreFeedItems ───────────────────────────────────────────────────────────

func TestScoreFeedItems_SortedDescending(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "alice", leanEv(0.9))
	e.SetSelf("go", "bob", leanEv(0.4))
	e.SetSelf("go", "carol", leanEv(0.7))
	e.RecalculateScores()

	items := []FeedItem{
		{NodeID: "bob", Tag: "go"},
		{NodeID: "carol", Tag: "go"},
		{NodeID: "alice", Tag: "go"},
	}
	ranked := e.ScoreFeedItems(items)

	require.Len(t, ranked, 3)
	assert.Equal(t, "alice", ranked[0].ID)
	assert.Equal(t, "carol", ranked[1].ID)
	assert.Equal(t, "bob", ranked[2].ID)
}

func TestScoreFeedItems_MixedTags(t *testing.T) {
	// Each post is scored against its own tag, not a single global tag.
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "alice", leanEv(0.9))
	e.SetSelf("rust", "bob", leanEv(0.6))
	e.RecalculateScores()

	items := []FeedItem{
		{NodeID: "bob", Tag: "rust"}, // score 0.6
		{NodeID: "alice", Tag: "go"}, // score 0.9
	}
	ranked := e.ScoreFeedItems(items)

	require.Len(t, ranked, 2)
	assert.Equal(t, "alice", ranked[0].ID)
	assert.InDelta(t, 0.9, ranked[0].Score, eps)
	assert.Equal(t, "bob", ranked[1].ID)
	assert.InDelta(t, 0.6, ranked[1].Score, eps)
}

func TestScoreFeedItems_UnknownAuthorScoresZero(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "alice", leanEv(0.9))
	e.RecalculateScores()

	items := []FeedItem{
		{NodeID: "alice", Tag: "go"},
		{NodeID: "stranger", Tag: "go"}, // not in engine
	}
	ranked := e.ScoreFeedItems(items)

	require.Len(t, ranked, 2)
	assert.Equal(t, "alice", ranked[0].ID)
	assert.Equal(t, "stranger", ranked[1].ID)
	assert.InDelta(t, 0.0, ranked[1].Score, eps)
}

func TestScoreFeedItems_TiesBreakAlphabetically(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "zoe", leanEv(0.5))
	e.SetSelf("go", "ann", leanEv(0.5))
	e.RecalculateScores()

	ranked := e.ScoreFeedItems([]FeedItem{
		{NodeID: "zoe", Tag: "go"},
		{NodeID: "ann", Tag: "go"},
	})
	require.Len(t, ranked, 2)
	assert.Equal(t, "ann", ranked[0].ID)
	assert.Equal(t, "zoe", ranked[1].ID)
}

func TestScoreFeedItems_EmptyInputReturnsEmpty(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	ranked := e.ScoreFeedItems([]FeedItem{})
	assert.Empty(t, ranked)
}

func TestScoreFeedItems_WithTransitiveScores(t *testing.T) {
	// Ensure transitive scores from IngestBulk flow through ScoreFeedItems.
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": leanEv(0.7)}})
	e.RecalculateScores()

	// S[dave] = 0.5*0.5*0.7 = 0.175 (single contributor's value flows
	// through unchanged under the normalized-average formula)
	ranked := e.ScoreFeedItems([]FeedItem{{NodeID: "dave", Tag: "go"}})
	require.Len(t, ranked, 1)
	assert.InDelta(t, 0.5*0.5*0.7, ranked[0].Score, eps)
}

// ─── Peer-trust-in reads (trust-surfacing ticket 01) ─────────────────────────

func TestPeerTrustIn_AveragesAcrossSenders(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0))
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"self": leanEv(0.7)}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"self": leanEv(0.9)}})

	score, n := e.PeerTrustIn("go", "self")
	assert.InDelta(t, 0.8, score, eps)
	assert.Equal(t, 2, n)
}

func TestPeerTrustIn_NoReportsIsZeroCount(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0))
	score, n := e.PeerTrustIn("go", "nobody")
	assert.Equal(t, 0.0, score)
	assert.Equal(t, 0, n, "an unreported target is (0,0), never a fake zero average")
}

func TestPeerTagsFor_DerivesAxesFromTheMatrix(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0))
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"self": leanEv(0.8)}, "rust": {"dave": leanEv(0.9)}})
	e.IngestBulk("carol", map[string]BulkUpdate{"rust": {"self": leanEv(0.6)}})

	// self is reported under go (by bob) and rust (by carol); dave's
	// presence under rust must not add dave's tags to self's axis set.
	assert.Equal(t, []string{"go", "rust"}, e.PeerTagsFor("self"))
	assert.Equal(t, []string{"rust"}, e.PeerTagsFor("dave"))
}

// ─── Functional-expertise axes (main-functions ticket 05) ─────────────────────

// TestExpertiseTags_NamesGlobalAndPerTag pins the reserved-prefix
// naming frame: a global axis and its per-tag offset.
func TestExpertiseTags_NamesGlobalAndPerTag(t *testing.T) {
	global, perTag := ExpertiseTags("contribution", "")
	assert.Equal(t, "fn:contribution", global)
	assert.Equal(t, "fn:contribution:", perTag)

	global, perTag = ExpertiseTags("curating", "golang")
	assert.Equal(t, "fn:curating", global)
	assert.Equal(t, "fn:curating:golang", perTag)
}

// TestBlend_ShrinkageCombinations pins the Bayesian-shrinkage blend's
// four cases: absent everywhere, global only, per-tag only, and both.
func TestBlend_ShrinkageCombinations(t *testing.T) {
	_, found := Blend(0, false, 0, false, 0.7)
	assert.False(t, found, "absent everywhere must stay absent")

	v, found := Blend(0.5, true, 0, false, 0.7)
	assert.True(t, found)
	assert.InDelta(t, 0.5, v, eps, "no per-tag evidence: global carries alone")

	v, found = Blend(0, false, 0.9, true, 0.7)
	assert.True(t, found)
	assert.InDelta(t, 0.9, v, eps, "no global evidence: per-tag carries alone")

	v, found = Blend(0.5, true, 0.9, true, 0.7)
	assert.True(t, found)
	assert.InDelta(t, 0.7*0.9+0.3*0.5, v, eps, "both: specific wins at weight 0.7")
}

// TestExpertiseScore_BlendsGlobalAndPerTag proves an axis's read path:
// the per-tag position dominates when present, the global carries
// otherwise, and a wholly unscored node stays unscored.
func TestExpertiseScore_BlendsGlobalAndPerTag(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	e.SetSelf("fn:curating", "bob", leanEv(0.5))
	e.SetSelf("fn:curating:golang", "bob", leanEv(0.9))
	e.SetSelf("fn:curating", "carol", leanEv(0.4))
	e.RecalculateScores()

	v, found := e.ExpertiseScore("curating", "golang", "bob")
	assert.True(t, found)
	assert.InDelta(t, 0.7*0.9+0.3*0.5, v, eps, "both positions blend at 0.7 on the specific side")

	v, found = e.ExpertiseScore("curating", "rust", "bob")
	assert.True(t, found)
	assert.InDelta(t, 0.5, v, eps, "no per-tag position: the global prior carries")

	v, found = e.ExpertiseScore("curating", "golang", "carol")
	assert.True(t, found)
	assert.InDelta(t, 0.4, v, eps, "a global-only scorer reads the same on every tag")

	_, found = e.ExpertiseScore("curating", "golang", "nobody")
	assert.False(t, found, "a stranger on the axis stays unscored, not zero")
}
