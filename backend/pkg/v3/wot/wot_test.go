package wot

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const eps = 1e-9

// cfg builds a Config with explicit threshold values (pruneThreshold,
// ingestThreshold) — the fusion formula has no free weights.
func cfg(prune, ingest float64) Config {
	return Config{Threshold: prune, IngestThreshold: ingest}
}

// leanEv builds evidence whose projected probability is EXACTLY lean:
// mass 8 with r = 10·lean − 1, w = 9 − 10·lean gives
// P = (r + a·W)/(r + w + W) = (10·lean)/(10) = lean under the fixed
// prior (W = 2, a = ½), and every leanEv shares opinion (b = lean−0.1,
// d = 0.9−lean, u = 0.2). Test values stay in (0.1, 0.9]: P = 1.0 is
// unreachable at finite mass, and below 0.1 the counts go negative.
func leanEv(lean float64) Evidence {
	return Evidence{R: 10*lean - 1, W: 9 - 10*lean}
}

// ingestPeer adapts the pre-slices bulk-ingest call shape to
// MergePeerCells: one sender, one tag, its targets, stamped at the
// engine's current clock so hand-computed arithmetic pins survive
// exactly — a stamp equal to the following read's clock means zero
// decay at that read.
func ingestPeer(e *WoTEngine, sender, tag string, targets map[string]Evidence) bool {
	now := e.now()
	cells := make([]PeerCell, 0, len(targets))
	for target, ev := range targets {
		cells = append(cells, PeerCell{
			Sender: sender, Tag: tag, Target: target, Ev: ev,
			Stamp: now, LastSeen: now,
		})
	}
	return e.MergePeerCells(cells)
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

// Own evidence counts at face value — fusion has no W1 to damp it with.
func TestDirect_OwnEvidenceAtFaceValue(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.SetSelf("go", "carol", leanEv(0.5))
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "bob", 0.9)
	assertScore(t, scores, "carol", 0.5)
}

func TestDirect_UnknownTagEmpty(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	e.SetSelf("go", "bob", leanEv(0.9))
	e.RecalculateScores()

	assert.Empty(t, e.GetFeedScores("rust"))
}

func TestDirect_RemoveSelfDropsNode(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)

	e.RemoveSelf("go", "bob")
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "bob")
}

// ─── Transitive trust (peerMatrix) ───────────────────────────────────────────

func TestTransitive_SinglePeer(t *testing.T) {
	// Trust in bob is leanEv(0.8) → opinion ⟨0.7, 0.1, 0.2⟩; bob reports
	// dave at leanEv(0.7) → ⟨0.6, 0.2, 0.2⟩. Def-14.6 discounting:
	// b′ = 0.42, d′ = 0.14, u′ = 0.1+0.2+0.7·0.2 = 0.44 — and a single
	// contributor fuses alone, so P = b′+½u′ = 0.64 with real uncertainty
	// u = 0.44 (the old weighted average pinned 0.25·0.7 = 0.175 and
	// reported u = 1 for peer-only positions).
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores() // materialise so bob is trusted for MergePeerCells

	ok := ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.7)})
	require.True(t, ok)
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "dave", 0.42+0.44/2)
	assertScore(t, scores, "bob", 0.8) // bob's own evidence counts at face value
}

func TestTransitive_MultiplePeersAccumulate(t *testing.T) {
	// bob (trust ⟨0.7, 0.1, 0.2⟩) reports dave ⟨0.6, 0.2, 0.2⟩ →
	// discounted ⟨0.42, 0.14, 0.44⟩ → counts (r,w) = (21/11, 7/11);
	// carol (trust ⟨0.5, 0.3, 0.2⟩) reports dave ⟨0.8, 0, 0.2⟩ →
	// discounted ⟨0.4, 0, 0.6⟩ → counts (4/3, 0). Fusion is count
	// addition: r = 107/33, w = 21/33 → P = 140/194 = 70/97.
	// The two witnesses' masses ADD — the old normalized average
	// (0.25·1.10/1.4 ≈ 0.196) cancelled them against each other.
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.SetSelf("go", "carol", leanEv(0.6))
	e.RecalculateScores()

	ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.7)})
	ingestPeer(e, "carol", "go", map[string]Evidence{"dave": leanEv(0.9)})
	e.RecalculateScores()

	assertScore(t, e.GetFeedScores("go"), "dave", 70.0/97.0)
}

func TestTransitive_ConcordantWitnessesAddCertaintyNeverDilute(t *testing.T) {
	// Per witness: trust ⟨0.7, 0.1, 0.2⟩ discounts report ⟨0.8, 0, 0.2⟩
	// to ⟨0.56, 0, 0.44⟩ → counts (28/11, 0). Cumulative fusion of 50
	// concordant witnesses raises mass to 1400/11 → P = 1411/1422 ≈
	// 0.9923, one witness gives P = 39/50 = 0.78. Boundedness the old
	// normalized average bought by clamp (many == few) is now structural:
	// P stays in [0,1] as mass grows, approaching the witnesses' common
	// lean from below — more independent trusted witnesses MEAN more
	// certainty (Thm 12.2), which is the property the formula is for.
	many := NewWoTEngine(cfg(0, 0))
	few := NewWoTEngine(cfg(0, 0))

	for i := 0; i < 50; i++ {
		peer := string(rune('a' + i))
		many.SetSelf("go", peer, leanEv(0.8))
	}
	many.RecalculateScores()
	for i := 0; i < 50; i++ {
		peer := string(rune('a' + i))
		ingestPeer(many, peer, "go", map[string]Evidence{"target": leanEv(0.9)})
	}
	many.RecalculateScores()

	few.SetSelf("go", "solo", leanEv(0.8))
	few.RecalculateScores()
	ingestPeer(few, "solo", "go", map[string]Evidence{"target": leanEv(0.9)})
	few.RecalculateScores()

	manyScore, ok := many.GetScore("go", "target")
	require.True(t, ok)
	fewScore, ok := few.GetScore("go", "target")
	require.True(t, ok)
	assert.InDelta(t, 39.0/50.0, fewScore, eps)
	assert.InDelta(t, 1411.0/1422.0, manyScore, eps)
	assert.Less(t, manyScore, 1.0, "certainty approaches 1 asymptotically, never reaches it")
	assert.Greater(t, manyScore, fewScore, "concordant witnesses add mass, never dilute it")
}

// TestFusion_TrustedDissenterSurvives is ticket 03's first acceptance
// sentence: one highly-trusted peer reporting strong disbelief must keep
// visible d-mass in the fused opinion, even against three lukewarm
// believers. Bob (trusted ⟨0.8, 0, 0.2⟩) reports pure distrust ⟨0, 0.8,
// 0.2⟩ → discounted ⟨0, 0.64, 0.36⟩ → counts (0, 32/9). Three strangers
// (trusted ⟨0.4, 0.4, 0.2⟩) each report ⟨0.8, 0, 0.2⟩ → discounted
// ⟨0.32, 0, 0.68⟩ → counts (16/17, 0) apiece. Fused: r = 48/17,
// w = 32/9 → P = 585/1282 ≈ 0.4563 — below the base rate; the dissenter
// was not averaged away. The old normalized average would give
// 0.25·(0.9·0.1 + 3·0.5·0.9)/2.4 = 0.15: it preserved the lean by
// accident of the weights while throwing the dissenter's uncertainty
// structure away — the fused d-mass (32/9 ≈ 3.56 of 6.38 total) is the
// real dissent signal the debate-rot argument needs.
func TestFusion_TrustedDissenterSurvives(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.SetSelf("go", "x1", leanEv(0.5))
	e.SetSelf("go", "x2", leanEv(0.5))
	e.SetSelf("go", "x3", leanEv(0.5))
	e.RecalculateScores()

	ingestPeer(e, "bob", "go", map[string]Evidence{"target": Evidence{W: 8}})
	for _, s := range []string{"x1", "x2", "x3"} {
		ingestPeer(e, s, "go", map[string]Evidence{"target": leanEv(0.9)})
	}
	e.RecalculateScores()

	assertScore(t, e.GetFeedScores("go"), "target", 585.0/1282.0)
	p, u, found := e.GetOpinion("go", "target")
	require.True(t, found)
	assert.Less(t, p, 0.5, "the trusted dissenter must pull the fused read below the base rate")
	assert.InDelta(t, 306.0/1282.0, u, eps, "fused u = W/(mass+W) = 2/(976/153+2)")
}

// TestFusion_AllPeersUnknownOwnEvidenceOnly is ticket 03's second
// acceptance sentence: peers the owner has no trust opinion about
// contribute exactly nothing — the result is the owner's own evidence
// plus honest uncertainty, never a fabricated certainty.
func TestFusion_AllPeersUnknownOwnEvidenceOnly(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "mine", leanEv(0.7))
	// "stranger" reports loudly but is not in the owner's self vector.
	// (MergePeerCells still needs SOME trusted sender, so let trusted bob
	// ingest a row about a target only strangers otherwise touch.)
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	ingestPeer(e, "bob", "go", map[string]Evidence{"bob's own node only": leanEv(0.9)})
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	assertScore(t, scores, "mine", 0.7)
	assertScore(t, scores, "bob", 0.8)
	// bob's report landed (bob IS trusted); nothing else leaked in.
	require.Len(t, scores, 3)
	// bob (trusted ⟨0.7, 0.1, 0.2⟩) reports ⟨0.8, 0, 0.2⟩ → discounted
	// ⟨0.56, 0, 0.44⟩ → P = 0.78, u = 0.44.
	p, u, found := e.GetOpinion("go", "bob's own node only")
	require.True(t, found)
	assert.InDelta(t, 0.78, p, eps)
	assert.InDelta(t, 0.44, u, eps, "peer-only positions carry their real discounted u, not a placeholder 1")

	// And a sender with no trust row at all never contributes.
	e2 := NewWoTEngine(cfg(0, 0))
	e2.SetSelf("go", "mine", leanEv(0.7))
	e2.RecalculateScores()
	ingestPeer(e2, "stranger", "go", map[string]Evidence{"mine": leanEv(0.9)})
	e2.RecalculateScores()
	assertScore(t, e2.GetFeedScores("go"), "mine", 0.7)
}

// ─── Combined formula ─────────────────────────────────────────────────────────
func TestCombined_DirectPlusTransitive(t *testing.T) {
	// alice trusts carol directly (leanEv(0.4) = counts (3,5)) and trusts
	// bob (⟨0.7, 0.1, 0.2⟩); bob reports carol ⟨0.5, 0.3, 0.2⟩, discounted
	// to ⟨0.35, 0.21, 0.44⟩ → counts (35/22, 21/22). Own and referred
	// fuse by count addition (no W1/W2 blend to tune): r = 101/22,
	// w = 131/22 → P = 123/276 = 41/92 (the old scalar formula pinned
	// 0.4 + 0.25·0.6 = 0.55).
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.SetSelf("go", "carol", leanEv(0.4))
	e.RecalculateScores()

	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": leanEv(0.6)})
	e.RecalculateScores()

	assertScore(t, e.GetFeedScores("go"), "carol", 41.0/92.0)
}

// ─── Pruning ──────────────────────────────────────────────────────────────────

// Since ADR 0039 pruning acts on evidence MASS, not the lean: thin
// testimony is honest absence and drops out, while a lean of any
// strength — including pure distrust — with real mass behind it stays.
func TestPruning_SelfBelowThresholdIgnored(t *testing.T) {
	e := NewWoTEngine(cfg(0.1, 0))
	e.SetSelf("go", "bob", Evidence{R: 0.05, W: 0.025}) // mass 0.075 < Threshold
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "bob")
}

func TestPruning_SelfAtThresholdIncluded(t *testing.T) {
	e := NewWoTEngine(cfg(0.1, 0))
	e.SetSelf("go", "bob", Evidence{R: 0.05, W: 0.05}) // mass exactly at Threshold
	e.RecalculateScores()
	// P of balanced evidence is the base rate ½, not the mass.
	assertScore(t, e.GetFeedScores("go"), "bob", 0.5)
}

// Distrust with real mass is never pruned — only its uncertainty
// distinguishes it from thin support; a lying zero would erase evidence.
func TestPruning_DistrustNeverPrunes(t *testing.T) {
	e := NewWoTEngine(cfg(0.1, 0))
	e.SetSelf("go", "bob", Evidence{W: 8}) // mass 8, pure distrust
	e.RecalculateScores()
	// P = (0 + a·W₀)/(8 + W₀) = 1/10: real distrust reads low, not absent.
	assertScore(t, e.GetFeedScores("go"), "bob", 0.1)
}

func TestPruning_PeerEdgeBelowThresholdNotStored(t *testing.T) {
	e := NewWoTEngine(cfg(0.1, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	// bob's testimony for carol is too thin to keep — pruned on receipt,
	// so it cannot propagate into the score cache either.
	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": Evidence{R: 0.05, W: 0.025}})
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "carol")
}

// ─── Merge/gatekeeping (trust-share-slices) ──────────────────────────────────

func TestMergePeerCells_TrustedSenderAccepted(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0.1))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores() // bob's cache score = 0.8 >= IngestThreshold

	ok := ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.7)})
	assert.True(t, ok, "trusted sender should be accepted")

	e.RecalculateScores()
	// dave should appear transitively
	_, present := e.GetFeedScores("go")["dave"]
	assert.True(t, present)
}

// TestCompletePeerRefresh_RetractsWhatThePassOmits is the retraction
// contract's replacement for the old replace-on-ingest pin: merge-only
// ingest never deletes on arrival — an omission in a hot slice is "no
// news", never "revoked" — and retraction happens only when a
// verified-complete refresh enumerates what the sender still holds.
func TestCompletePeerRefresh_RetractsWhatThePassOmits(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.RecalculateScores()

	// bob is trusted ⟨0.8, 0, 0.2⟩; his report ⟨0.8, 0, 0.2⟩ discounts to
	// ⟨0.64, 0, 0.36⟩ → P = 0.82. dave: ⟨0.4, 0.4, 0.2⟩ discounted by
	// ⟨0.8, 0, 0.2⟩ → ⟨0.32, 0.32, 0.36⟩ → P = 0.5.
	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)})
	ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.5)})
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "carol", 0.82)
	assertScore(t, e.GetFeedScores("go"), "dave", 0.5)

	// A hot slice that no longer mentions carol changes nothing: merge
	// only, no GC, she still contributes.
	ingestPeer(e, "bob", "go", map[string]Evidence{"erin": leanEv(0.6)})
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "carol", 0.82)

	// A verified-complete pass naming dave and erin but not carol is the
	// retraction: she drops, the others survive.
	dropped := e.CompletePeerRefresh("bob", map[string]map[string]struct{}{
		"go": {"dave": {}, "erin": {}},
	})
	e.RecalculateScores()
	assert.Len(t, dropped, 1, "exactly carol's cell is retracted")
	assert.Equal(t, "carol", dropped[0].Target, "the retracted cell is the one the pass omitted")
	assertAbsent(t, e.GetFeedScores("go"), "carol")
	assertScore(t, e.GetFeedScores("go"), "dave", 0.5)
}

// TestCompletePeerRefresh_StaleStampIsNotStaleData is the Q13 guard:
// the prune key is absence from a complete pass, never the cell's own
// stamp age. bob rated carol two years ago, still holds her, and his
// complete pass re-enumerates her — the old-stamped cell survives, aged
// by the half-life but present, never mistaken for silence.
func TestCompletePeerRefresh_StaleStampIsNotStaleData(t *testing.T) {
	e, clk := clockedEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)})
	e.RecalculateScores()

	*clk = days(700) // two years of holding a stable opinion
	e.RecalculateScores()
	p, found := e.GetScore("go", "carol")
	require.True(t, found, "aged evidence is thin, not absent")
	assert.Less(t, p, 0.82, "the half-life aged it — that is forgetting, not deletion")
	assert.Greater(t, p, 0.5, "still an opinion, not the base rate")

	// The complete pass re-enumerates her: nothing drops, however old
	// her stamp is.
	dropped := e.CompletePeerRefresh("bob", map[string]map[string]struct{}{
		"go": {"carol": {}},
	})
	assert.Empty(t, dropped, "re-enumerated is held, however old the stamp")
}

// TestCompletePeerRefresh_IsGlobalAcrossTags pins what "complete" means:
// the pass enumerates the sender's ENTIRE vector, every tag — so a pass
// naming only rust/dave retracts bob's unmentioned go/carol too. This is
// also where the old per-tag-payload gap died: with whole-vector
// refreshes there is no "tag omitted entirely" ambiguity left; the only
// retraction-less case is a sender that never sends a complete pass at
// all, and the 30d backstop (PrunePeerCellsBefore) is that bound.
func TestCompletePeerRefresh_IsGlobalAcrossTags(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.SetSelf("rust", "bob", leanEv(0.8))
	e.RecalculateScores()
	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)})
	ingestPeer(e, "bob", "rust", map[string]Evidence{"dave": leanEv(0.9)})
	e.RecalculateScores()
	require.True(t, e.Known("carol"))

	// bob's complete refresh says: all I hold is rust/dave.
	dropped := e.CompletePeerRefresh("bob", map[string]map[string]struct{}{
		"rust": {"dave": {}},
	})
	assert.Len(t, dropped, 1)
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "carol")
	assertScore(t, e.GetFeedScores("rust"), "dave", 0.78)
}

// TestPrunePeerCellsBefore_IsTheSilenceBackstop: the backstop kills by
// last-heard, not last-write — a cell the sender keeps re-asserting is
// recently heard whatever its stamp.
func TestPrunePeerCellsBefore_IsTheSilenceBackstop(t *testing.T) {
	e, clk := clockedEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)})
	ingestPeer(e, "bob", "rust", map[string]Evidence{"dave": leanEv(0.9)})
	e.RecalculateScores()

	// Thirty-one silent days: both of bob's cells die, whatever their
	// stamps say.
	*clk = days(31)
	dropped := e.PrunePeerCellsBefore(*clk)
	assert.Len(t, dropped, 2)
	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "carol")

	// A re-asserted cell refreshes last-heard: silence, not age, kills.
	e2, clk2 := clockedEngine(cfg(0, 0))
	e2.SetSelf("go", "bob", leanEv(0.8))
	e2.RecalculateScores()
	ingestPeer(e2, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)})
	*clk2 = days(31)
	ingestPeer(e2, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)}) // re-asserted today
	dropped = e2.PrunePeerCellsBefore(*clk2)
	assert.Empty(t, dropped, "heard today is not silent for 31 days")
	e2.RecalculateScores()
	// The re-asserted report is stamp-fresh, but the owner's trust in bob
	// has aged 31 days with everything else — 0.773075, not 0.78. Aging
	// is global; only silence prunes.
	p, found := e2.GetScore("go", "carol")
	require.True(t, found)
	assert.InDelta(t, 0.7730752, p, 1e-6)
}

func TestMergePeerCells_UnknownSenderRejected(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0.1))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	// carol has no score in the cache
	ok := ingestPeer(e, "carol", "go", map[string]Evidence{"dave": leanEv(0.9)})
	assert.False(t, ok, "unknown sender should be rejected")

	e.RecalculateScores()
	assertAbsent(t, e.GetFeedScores("go"), "dave")
}

func TestMergePeerCells_SenderScoreTooLow(t *testing.T) {
	// bob's score is 0.05, IngestThreshold is 0.1 → rejected
	e := NewWoTEngine(cfg(0, 0.1))
	e.SetSelf("go", "bob", leanEv(0.5))
	e.RecalculateScores()
	// manually lower bob's score by overwriting with a tiny direct value
	e2 := NewWoTEngine(cfg(0, 0.1))
	// bob's cache score in e2 would be 0, so he'd be untrusted
	ok := ingestPeer(e2, "bob", "go", map[string]Evidence{"dave": leanEv(0.9)})
	assert.False(t, ok, "sender below IngestThreshold should be rejected")
}

func TestMergePeerCells_TrustedInAnyTagSuffices(t *testing.T) {
	// sender is trusted under "rust" tag; their "go" payload should still be accepted
	e := NewWoTEngine(cfg(0, 0.1))
	e.SetSelf("rust", "bob", leanEv(0.9))
	e.RecalculateScores() // bob's score ≥ IngestThreshold under "rust"

	ok := ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.8)})
	assert.True(t, ok)
}

// TestMergePeerCells_StaleStampLosesButIsHeard is the arbitration rule
// pinned: a cell carrying an older stamp than the stored one keeps the
// stored counts — and still updates last-heard, because the sender did
// re-assert it and the GC backstop must see that even across a restart
// (the SQL upsert mirrors exactly this branch).
func TestMergePeerCells_StaleStampLosesButIsHeard(t *testing.T) {
	e, _ := clockedEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	ingestPeer(e, "bob", "go", map[string]Evidence{"carol": leanEv(0.9)})
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "carol", 0.78)

	// A late-arriving slice with yesterday's stamp and a hostile value
	// must not regress the cell.
	now := e.now()
	e.MergePeerCells([]PeerCell{{
		Sender: "bob", Tag: "go", Target: "carol", Ev: Evidence{R: 0, W: 8},
		Stamp: now.Add(-24 * time.Hour), LastSeen: now,
	}})
	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "carol", 0.78)
}

// ─── Debounce / explicit recalculation ────────────────────────────────────────

func TestDebounce_ScoresStaleUntilRecalculate(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	// Ticket 08 changed what "before recalculate" means: self evidence
	// folds into every read live (and decayed to now) — only the
	// discounted-PEER half waits for RecalculateScores, which is what
	// the debounce actually guards. (Old contract: the feed read empty
	// here.)
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)

	e.RecalculateScores()
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)
}

func TestDebounce_IngestWithoutRecalculateKeepsOldScores(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores() // cache: bob=0.8

	ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.9)})
	// RecalculateScores NOT called — dave must not appear yet
	assertAbsent(t, e.GetFeedScores("go"), "dave")

	e.RecalculateScores()
	_, present := e.GetFeedScores("go")["dave"]
	assert.True(t, present)
}

func TestDebounce_MultipleIngestsBeforeRecalculate(t *testing.T) {
	// All three ingests should be batched and reflected in a single recalculate.
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.9))
	e.SetSelf("go", "carol", leanEv(0.9))
	e.SetSelf("go", "dave", leanEv(0.9))
	e.RecalculateScores()

	ingestPeer(e, "bob", "go", map[string]Evidence{"eve": leanEv(0.5)})
	ingestPeer(e, "carol", "go", map[string]Evidence{"eve": leanEv(0.6)})
	ingestPeer(e, "dave", "go", map[string]Evidence{"eve": leanEv(0.7)})
	e.RecalculateScores()

	// Each sender is trusted ⟨0.8, 0, 0.2⟩ → every report discounts with
	// u′ = 0.36; eve's reports fuse to r = (16+20+24)/9 = 60/9, w = 36/9
	// → P = 69/114 = 23/38 (old plain average: 0.25·0.6 = 0.15).
	assertScore(t, e.GetFeedScores("go"), "eve", 23.0/38.0)
}

// ─── Read API ─────────────────────────────────────────────────────────────────

func TestGetFeedScores_ReturnsCopy(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	scores := e.GetFeedScores("go")
	scores["bob"] = 999.0 // mutate the copy
	assertScore(t, e.GetFeedScores("go"), "bob", 0.8)
}

func TestGetRankedFeed_DescendingOrder(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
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
	e := NewWoTEngine(cfg(0, 0))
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
	trust := NewWoTEngine(cfg(0, 0))
	quality := NewWoTEngine(cfg(0, 0))

	trust.SetSelf("go", "bob", leanEv(0.8))
	quality.SetSelf("go", "bob", leanEv(0.3))
	trust.RecalculateScores()
	quality.RecalculateScores()

	assertScore(t, trust.GetFeedScores("go"), "bob", 0.8)
	assertScore(t, quality.GetFeedScores("go"), "bob", 0.3)
}

func TestTagIsolation_DifferentTagsDontCrossContaminate(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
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

	ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.8)})
	ingestPeer(e, "carol", "go", map[string]Evidence{"dave": leanEv(0.3)})
	e.RecalculateScores()

	for id, score := range e.GetFeedScores("go") {
		assert.False(t, math.IsNaN(score), "score for %q is NaN", id)
		assert.False(t, math.IsInf(score, 0), "score for %q is Inf", id)
		assert.GreaterOrEqual(t, score, 0.0, "score for %q is negative", id)
		assert.LessOrEqual(t, score, 1.0, "score for %q above 1 — fused P is bounded structurally", id)
	}
}

// ─── GetScore ─────────────────────────────────────────────────────────────────

func TestGetScore_KnownNodeReturnsScore(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	score, ok := e.GetScore("go", "bob")
	assert.True(t, ok)
	assert.InDelta(t, 0.8, score, eps)
}

func TestGetScore_UnknownNodeReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	_, ok := e.GetScore("go", "carol")
	assert.False(t, ok)
}

func TestGetScore_UnknownTagReturnsFalse(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	_, ok := e.GetScore("rust", "bob")
	assert.False(t, ok)
}

func TestGetScore_BeforeRecalculateReadsSelfLive(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	// RecalculateScores NOT called: the owner's own cell still reads —
	// ticket 08's read-time fold. (Old contract: found=false.) What
	// recalc still gates is peer testimony, which the debounce tests
	// pin next.
	score, ok := e.GetScore("go", "bob")
	assert.True(t, ok)
	assert.InDelta(t, 0.8, score, 1e-9)
}

// ─── OverallOpinion ───────────────────────────────────────────────────────────
//
// The serving gate (relays-as-trackers ticket 05) is the consumer that made this
// read necessary: it acts differently on "nobody has told me anything" and on
// "somebody has, and it was negative", and OverallScore's bare zero cannot tell
// those apart. These are the two rows the gate's bands are built on.

func TestOverallOpinion_TakesTheStrongestTag(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.4))
	e.SetSelf("rust", "bob", leanEv(0.9))
	e.RecalculateScores()

	score, ok := e.OverallOpinion("bob")
	assert.True(t, ok)
	assert.InDelta(t, 0.9, score, eps, "any-of semantics, as OverallScore's: the strongest context is the answer")
}

func TestOverallOpinion_AbsentNodeIsAbsentsNotZero(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()

	score, ok := e.OverallOpinion("carol")
	assert.False(t, ok, "the distinction OverallScore cannot make: carol is absent, not distrusted")
	assert.Zero(t, score, "the value that comes with found=false is meaningless and stays zero")
}

func TestOverallOpinion_BalancedHistoryIsKnownAndAtTheBaseRate(t *testing.T) {
	// One positive and one negative rating: mass 2, lean nowhere. This is the
	// row a numeric threshold misread as evidence — the gate keeps it exactly
	// above its distrust line, so a neutral history buys the welcome window and
	// not silence.
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", Evidence{R: 1, W: 1})
	e.RecalculateScores()

	score, ok := e.OverallOpinion("bob")
	require.True(t, ok, "a balanced history is a position, unlike an empty one")
	assert.InDelta(t, 0.5, score, eps, "P = (1+1)/(2+2): the base rate, which GetOpinion documents as shared with the void")
}

func TestOverallOpinion_PeerTestimonyAloneIsAPosition(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	require.True(t, ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.7)}))
	e.RecalculateScores()

	score, ok := e.OverallOpinion("dave")
	require.True(t, ok, "a peer-carried position, with nothing of ours behind it, is still a position")
	assert.InDelta(t, 0.42+0.44/2, score, eps, "the same discounted projection GetFeedScores reports")
}

// ─── ScoreFeedItems ───────────────────────────────────────────────────────────

func TestScoreFeedItems_SortedDescending(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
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
	e := NewWoTEngine(cfg(0, 0))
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
	e := NewWoTEngine(cfg(0, 0))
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
	e := NewWoTEngine(cfg(0, 0))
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
	// Ensure transitive scores from MergePeerCells flow through ScoreFeedItems.
	e := NewWoTEngine(cfg(0, 0))
	e.SetSelf("go", "bob", leanEv(0.8))
	e.RecalculateScores()
	ingestPeer(e, "bob", "go", map[string]Evidence{"dave": leanEv(0.7)})
	e.RecalculateScores()

	// Same derivation as TestTransitive_SinglePeer: discounted report
	// ⟨0.42, 0.14, 0.44⟩ fuses alone → P = 0.64.
	ranked := e.ScoreFeedItems([]FeedItem{{NodeID: "dave", Tag: "go"}})
	require.Len(t, ranked, 1)
	assert.InDelta(t, 0.42+0.44/2, ranked[0].Score, eps)
}

// ─── Peer-trust-in reads (trust-surfacing ticket 01) ─────────────────────────

func TestPeerTrustIn_AveragesAcrossSenders(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	ingestPeer(e, "bob", "go", map[string]Evidence{"self": leanEv(0.7)})
	ingestPeer(e, "carol", "go", map[string]Evidence{"self": leanEv(0.9)})

	score, n := e.PeerTrustIn("go", "self")
	assert.InDelta(t, 0.8, score, eps)
	assert.Equal(t, 2, n)
}

func TestPeerTrustIn_NoReportsIsZeroCount(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	score, n := e.PeerTrustIn("go", "nobody")
	assert.Equal(t, 0.0, score)
	assert.Equal(t, 0, n, "an unreported target is (0,0), never a fake zero average")
}

func TestPeerTagsFor_DerivesAxesFromTheMatrix(t *testing.T) {
	e := NewWoTEngine(cfg(0, 0))
	ingestPeer(e, "bob", "go", map[string]Evidence{"self": leanEv(0.8)})
	ingestPeer(e, "bob", "rust", map[string]Evidence{"dave": leanEv(0.9)})
	ingestPeer(e, "carol", "rust", map[string]Evidence{"self": leanEv(0.6)})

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
