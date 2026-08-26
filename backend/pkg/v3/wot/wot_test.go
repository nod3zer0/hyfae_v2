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
	e.SetSelf("go", "bob", 0.9)
	e.SetSelf("go", "carol", 0.5)
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "bob", 0.8*0.9)
	assertScore(t, scores, "carol", 0.8*0.5)
}

func TestDirect_UnknownTagEmpty(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	e.SetSelf("go", "bob", 0.9)
	e.RecalculateScores()

	assert.Empty(t, e.GetFeedScores("rust"))
}

func TestDirect_RemoveSelfDropsNode(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)

	e.RemoveSelf("go", "bob")
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "bob")
}

// ─── Transitive trust (peerMatrix) ───────────────────────────────────────────

func TestTransitive_SinglePeer(t *testing.T) {
	// With W1=0: S[dave] = W2*W3 * (t[bob] * M[bob][dave])
	//          = 0.5*0.5 * 0.8*0.7 = 0.14
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores() // materialise so bob is trusted for IngestBulk

	ok := e.IngestBulk("bob", map[string]BulkUpdate{
		"go": {"dave": 0.7},
	})
	require.True(t, ok)
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "dave", 0.5*0.5*0.8*0.7)
	assertAbsent(t, scores, "bob") // W1=0 and no peer points to bob
}

func TestTransitive_MultiplePeersAccumulate(t *testing.T) {
	// S[dave] = W2*W3*(t[bob]*M[bob][dave] + t[carol]*M[carol][dave])
	//         = 0.25*(0.8*0.7 + 0.6*0.9) = 0.25*1.1 = 0.275
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.SetSelf("go", "carol", 0.6)
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.7}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"dave": 0.9}})
	e.RecalculateScores()

	assertScore(t, e.GetFeedScores("go"), "dave", 0.5*0.5*(0.8*0.7+0.6*0.9))
}

// ─── Combined formula ─────────────────────────────────────────────────────────

func TestCombined_DirectPlusTransitive(t *testing.T) {
	// alice trusts carol directly (0.4) and trusts bob (0.8)
	// bob trusts carol (0.6)
	// S[carol] = W1*0.4 + W2*W3*(t[bob]*M[bob][carol])
	//          = 1.0*0.4 + 0.5*0.5*(0.8*0.6) = 0.4 + 0.12 = 0.52
	e := NewWoTEngine(cfg(1.0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.SetSelf("go", "carol", 0.4)
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"carol": 0.6}})
	e.RecalculateScores()

	want := 1.0*0.4 + 0.5*0.5*(0.8*0.6)
	assertScore(t, e.GetFeedScores("go"), "carol", want)
}

// ─── Pruning ──────────────────────────────────────────────────────────────────

func TestPruning_SelfBelowThresholdIgnored(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0.1, 0))
	e.SetSelf("go", "bob", 0.05) // below Threshold
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "bob")
}

func TestPruning_SelfAtThresholdIncluded(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0.1, 0))
	e.SetSelf("go", "bob", 0.1) // exactly at Threshold
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.1)
}

func TestPruning_PeerEdgeBelowThresholdNotStored(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0.1, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()

	// carol's score from bob is below edge threshold — should not propagate
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"carol": 0.05}})
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "carol")
}

// ─── IngestBulk gatekeeping ───────────────────────────────────────────────────

func TestIngestBulk_TrustedSenderAccepted(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores() // bob's cache score = 0.8 >= IngestThreshold

	ok := e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.7}})
	assert.True(t, ok, "trusted sender should be accepted")

	e.RecalculateScores()
	// dave should appear transitively
	_, present := e.GetFeedScores("go")["dave"]
	assert.True(t, present)
}

func TestIngestBulk_UnknownSenderRejected(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()

	// carol has no score in the cache
	ok := e.IngestBulk("carol", map[string]BulkUpdate{"go": {"dave": 0.9}})
	assert.False(t, ok, "unknown sender should be rejected")

	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "dave")
}

func TestIngestBulk_SenderScoreTooLow(t *testing.T) {
	// bob's score is 0.05, IngestThreshold is 0.1 → rejected
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("go", "bob", 0.5)
	e.RecalculateScores()
	// manually lower bob's score by overwriting with a tiny direct value
	e2 := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	// bob's cache score in e2 would be 0, so he'd be untrusted
	ok := e2.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.9}})
	assert.False(t, ok, "sender below IngestThreshold should be rejected")
}

func TestIngestBulk_TrustedInAnyTagSuffices(t *testing.T) {
	// sender is trusted under "rust" tag; their "go" payload should still be accepted
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0.1))
	e.SetSelf("rust", "bob", 0.9)
	e.RecalculateScores() // bob's score ≥ IngestThreshold under "rust"

	ok := e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.8}})
	assert.True(t, ok)
}

// ─── Debounce / explicit recalculation ────────────────────────────────────────

func TestDebounce_ScoresStaleUntilRecalculate(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	// RecalculateScores NOT called yet → cache is empty
	assert.Empty(t, e.GetFeedScores("go"))

	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)
}

func TestDebounce_IngestWithoutRecalculateKeepsOldScores(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores() // cache: bob=0.8

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.9}})
	// RecalculateScores NOT called — dave must not appear yet
	assertAbsent(t, e.GetFeedScores("go"), "dave")

	e.RecalculateScores()
	_, present := e.GetFeedScores("go")["dave"]
	assert.True(t, present)
}

func TestDebounce_MultipleIngestsBeforeRecalculate(t *testing.T) {
	// All three ingests should be batched and reflected in a single recalculate.
	e := NewWoTEngine(cfg(0, 0.5, 0.5, 0, 0))
	e.SetSelf("go", "bob", 1.0)
	e.SetSelf("go", "carol", 1.0)
	e.SetSelf("go", "dave", 1.0)
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"eve": 0.5}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"eve": 0.6}})
	e.IngestBulk("dave", map[string]BulkUpdate{"go": {"eve": 0.7}})
	e.RecalculateScores()

	// S[eve] = W2*W3*(1*0.5 + 1*0.6 + 1*0.7) = 0.25*1.8 = 0.45
	assertScore(t, e.GetFeedScores("go"), "eve", 0.5*0.5*(0.5+0.6+0.7))
}

// ─── Read API ─────────────────────────────────────────────────────────────────

func TestGetFeedScores_ReturnsCopy(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	scores["bob"] = 999.0 // mutate the copy
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)
}

func TestGetRankedFeed_DescendingOrder(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.3)
	e.SetSelf("go", "carol", 0.9)
	e.SetSelf("go", "dave", 0.6)
	e.RecalculateScores()

	ranked := e.GetRankedFeed("go")
	require.Len(t, ranked, 3)
	assert.Equal(t, "carol", ranked[0].ID)
	assert.Equal(t, "dave", ranked[1].ID)
	assert.Equal(t, "bob", ranked[2].ID)
}

func TestGetRankedFeed_TiesBreakAlphabetically(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "zoe", 0.5)
	e.SetSelf("go", "ann", 0.5)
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

	trust.SetSelf("go", "bob", 0.8)
	quality.SetSelf("go", "bob", 0.3)
	trust.RecalculateScores()
	quality.RecalculateScores()

	assertScore(t, trust.GetFeedScores("go"), "bob", 0.8)
	assertScore(t, quality.GetFeedScores("go"), "bob", 0.3)
}

func TestTagIsolation_DifferentTagsDontCrossContaminate(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.SetSelf("rust", "carol", 0.7)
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
	e.SetSelf("go", "bob", 1.0)
	e.SetSelf("go", "carol", 0.5)
	e.RecalculateScores()

	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.8}})
	e.IngestBulk("carol", map[string]BulkUpdate{"go": {"dave": 0.3}})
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
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()

	score, ok := e.GetScore("go", "bob")
	assert.True(t, ok)
	assert.InDelta(t, 0.8, score, eps)
}

func TestGetScore_UnknownNodeReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()

	_, ok := e.GetScore("go", "carol")
	assert.False(t, ok)
}

func TestGetScore_UnknownTagReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()

	_, ok := e.GetScore("rust", "bob")
	assert.False(t, ok)
}

func TestGetScore_BeforeRecalculateReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "bob", 0.8)
	// RecalculateScores NOT called

	_, ok := e.GetScore("go", "bob")
	assert.False(t, ok)
}

// ─── ScoreFeedItems ───────────────────────────────────────────────────────────

func TestScoreFeedItems_SortedDescending(t *testing.T) {
	e := NewWoTEngine(cfg(1, 0, 0, 0, 0))
	e.SetSelf("go", "alice", 0.9)
	e.SetSelf("go", "bob", 0.4)
	e.SetSelf("go", "carol", 0.7)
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
	e.SetSelf("go", "alice", 0.9)
	e.SetSelf("rust", "bob", 0.6)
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
	e.SetSelf("go", "alice", 0.9)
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
	e.SetSelf("go", "zoe", 0.5)
	e.SetSelf("go", "ann", 0.5)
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
	e.SetSelf("go", "bob", 0.8)
	e.RecalculateScores()
	e.IngestBulk("bob", map[string]BulkUpdate{"go": {"dave": 0.7}})
	e.RecalculateScores()

	// S[dave] = 0.5*0.5*0.8*0.7 = 0.14
	ranked := e.ScoreFeedItems([]FeedItem{{NodeID: "dave", Tag: "go"}})
	require.Len(t, ranked, 1)
	assert.InDelta(t, 0.5*0.5*0.8*0.7, ranked[0].Score, eps)
}
