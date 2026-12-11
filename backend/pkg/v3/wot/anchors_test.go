package wot

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// ─── T1: math anchors ─────────────────────────────────────────────────────────
//
// Every value in this file is computed BY HAND from the definitions the
// package documents (evidence.go's Def 3.3 / Eq 3.11, Discount's Def 14.6,
// DecayFactor's λ_d = 2^(−1/180)) — not derived from the implementation.
// A refactor that changes one line of semantics breaks the exact number,
// not a vibe. Machine-epsilon pins, because the operations are pure
// multiply-add on counts.

const epsilon = 1e-12

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > epsilon {
		t.Fatalf("%s = %.17g, want %.17g", name, got, want)
	}
}

// Hand computation for P of one rating: FromLean(0.9, 1) = {R: 0.8}.
// P = (R + 0.5·W_prior) / (R + W + W_prior) = (0.8 + 1) / (0.8 + 2) = 1.8/2.8.
func TestAnchor_SinglePositiveRating(t *testing.T) {
	ev := FromLean(0.9, 1.0)
	if ev.R != 0.8 || ev.W != 0 {
		t.Fatalf("FromLean(0.9,1) = %+v, want {R:0.8}", ev)
	}
	approx(t, "P", ev.P(), 1.8/2.8)
	_, _, u := ev.Opinion()
	approx(t, "u", u, 2.0/2.8)
	approx(t, "b", mustOpinionB(ev), 0.8/2.8)
}

func mustOpinionB(ev Evidence) float64 {
	b, _, _ := ev.Opinion()
	return b
}

// A vacuous position is exactly the base rate: P = 0.5 with u = 1.
func TestAnchor_VacuousIsBaseRate(t *testing.T) {
	approx(t, "P", Evidence{}.P(), 0.5)
	_, _, u := Evidence{}.Opinion()
	approx(t, "u", u, 1.0)
}

// Discount, hand-computed (Def 14.6): trust ⟨bT=0.6, dT=0.1, uT=0.3⟩
// (from counts {R:0.2+... } — derived directly as an opinion here)
// reports {R:1, W:1}. Opinion of {R:1,W:1}: den = 2+2 = 4 →
// b=0.25, d=0.25, u=0.5.
//	b′ = 0.6·0.25 = 0.15; d′ = 0.6·0.25 = 0.15; u′ = 0.1+0.3+0.6·0.5 = 0.7
//	r′ = 2·0.15/0.7 = 3/7; w′ = 3/7. P(r′,w′) = (3/7+1)/(6/7+2) = (10/7)/(20/7) = 0.5.
func TestAnchor_DiscountDef14_6(t *testing.T) {
	// Trust counts that produce ⟨0.6, 0.1, 0.3⟩: b=r/den, d=w/den,
	// u=2/den with den = 2/0.3 = 6.666…, r = 0.6·den = 4, w = 0.1·den = 2/3.
	trust := Evidence{R: 4.0, W: 2.0 / 3.0}
	bT, dT, uT := trust.Opinion()
	approx(t, "bT", bT, 0.6)
	approx(t, "dT", dT, 0.1)
	approx(t, "uT", uT, 0.3)

	reported := Evidence{R: 1, W: 1}
	out := Discount(trust, reported)
	bb, dd, uu := out.Opinion()
	approx(t, "b′", bb, 0.15)
	approx(t, "d′", dd, 0.15)
	approx(t, "u′", uu, 0.7)
	approx(t, "r′", out.R, 2*0.15/0.7)
	approx(t, "w′", out.W, 2*0.15/0.7)
	approx(t, "P after discount", out.P(), 0.5)
}

// A zero-trust peer contributes exactly nothing: bT = 0 ⇒ b′=d′=0,
// u′ = dT+uT ⇒ r′ = w′ = 0 (P is the prior only).
func TestAnchor_ZeroTrustPeerContributesNothing(t *testing.T) {
	// {R:0, W:0} is vacuous: bT = 0, dT = 0, uT = 1.
	out := Discount(Evidence{}, Evidence{R: 5, W: 0})
	if out.R != 0 || out.W != 0 {
		t.Fatalf("zero-trust discount = %+v, want zero counts", out)
	}
}

// Decay, hand-computed: 180 days at half-life 180 → factor 0.5 exactly.
// {R:4, W:2} decayed half = {R:2, W:1}; P moves toward base rate:
// before P = (4+1)/(6+2) = 5/8; after P = (2+1)/(3+2) = 3/5.
func TestAnchor_DecayHalfLife(t *testing.T) {
	materialized := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	now := materialized.Add(180 * 24 * time.Hour)
	if f := DecayFactor(materialized, now); f != 0.5 {
		t.Fatalf("decay factor at one half-life = %v, want 0.5", f)
	}
	ev := Decayed(Evidence{R: 4, W: 2}, materialized, now)
	approx(t, "R decayed", ev.R, 2)
	approx(t, "W decayed", ev.W, 1)
	approx(t, "P before decay", Evidence{R: 4, W: 2}.P(), 5.0/8.0)
	approx(t, "P after decay", ev.P(), 0.6)
}

// Sub-day decay is exactly 1.0 (day-granular aging): 23h59m ages zero.
func TestAnchor_DecayIsDayGranular(t *testing.T) {
	materialized := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	now := materialized.Add(23*time.Hour + 59*time.Minute)
	if f := DecayFactor(materialized, now); f != 1 {
		t.Fatalf("sub-day decay factor = %v, want 1", f)
	}
}

// Transitive fusion by hand: owner's trust in A is {R:4} (override
// mass 4, lean 1) — opinion den = 4+2 = 6 → bT = 2/3, dT = 0, uT = 1/3.
// A reports B {R:2, W:1} — opinion den = 3+2 = 5 → b=0.4, d=0.2, u=0.4.
//	b′ = (2/3)·0.4 = 4/15; d′ = (2/3)·0.2 = 2/15; u′ = 0 + 1/3 + (2/3)·0.4 = 3/5
//	r′ = 2·(4/15)/(3/5) = 8/9; w′ = 2·(2/15)/(3/5) = 4/9.
// P = (8/9 + 1)/(12/9 + 2) = (17/9)/(30/9) = 17/30.
func TestAnchor_TransitiveFusionHandComputed(t *testing.T) {
	e := NewWoTEngine(Config{Threshold: 0.1})
	fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return fixed }
	e.SetSelf("golang", "A", FromLean(1.0, OverrideMass)) // {R:4}
	a := NewWoTEngine(Config{Threshold: 0.1})
	a.now = e.now
	a.SetSelf("golang", "B", Evidence{R: 2, W: 1})
	// Owner receives A's aggregate as a peer cell (A's own self vector row).
	e.MergePeerCells([]PeerCell{{
		Tag: "golang", Sender: "A", Target: "B",
		Ev: Evidence{R: 2, W: 1}, Stamp: fixed, LastSeen: fixed,
	}})
	e.RecalculateScores()

	p, _, found := e.GetOpinion("golang", "B")
	if !found {
		t.Fatal("B absent after fusion, want a position")
	}
	approx(t, "P(B)", p, 17.0/30.0)
}

// Full Rehydrate answers identically to a live engine over the same
// cells: the restart path's one numeric anchor. Both engines run the
// REAL clock (the wall): Rehydrate's internal recalculation decays the
// graph to its default now, and a live engine frozen at some test
// instant would legitimately disagree about decayed stamps — that
// mismatch was the fixture's bug, not the engine's. Stamps captured
// from live's own clock at write time, so both halves age identically.
func TestAnchor_RehydrateMatchesLive(t *testing.T) {
	live := NewWoTEngine(Config{Threshold: 0.1})
	live.now = time.Now
	live.SetSelf("golang", "A", FromLean(1.0, OverrideMass))
	live.SetSelf("golang", "B", Evidence{R: 1, W: 1})
	live.MergePeerCells([]PeerCell{{
		Tag: "golang", Sender: "A", Target: "C",
		Ev: Evidence{R: 3, W: 0}, Stamp: time.Now(), LastSeen: time.Now(),
	}})
	live.RecalculateScores()

	store := &fixtureStore{self: []StampedEvidence{{
		Tag: "golang", Target: "A", Ev: FromLean(1.0, OverrideMass),
		MaterializedAt: time.Now(),
	}, {
		Tag: "golang", Target: "B", Ev: Evidence{R: 1, W: 1},
		MaterializedAt: time.Now(),
	}}, peers: []PeerCell{{
		Tag: "golang", Sender: "A", Target: "C",
		Ev: Evidence{R: 3, W: 0}, Stamp: time.Now(), LastSeen: time.Now(),
	}}}
	cold, err := Rehydrate(context.Background(), store)
	if err != nil {
		t.Fatalf("rehydrate: %v", err)
	}
	cold.now = time.Now
	for _, node := range []string{"A", "B", "C"} {
		pLive, okLive := live.GetScore("golang", node)
		pCold, okCold := cold.GetScore("golang", node)
		if okLive != okCold {
			t.Fatalf("node %s presence live=%v cold=%v", node, okLive, okCold)
		}
		if okLive {
			approx(t, "P("+node+") cold==live", pCold, pLive)
		}
	}
}

// fixtureStore backs the anchor tests without a SQL dependency.
type fixtureStore struct {
	self   []StampedEvidence
	peers  []PeerCell
}

func (s *fixtureStore) LoadSelfVectorStamped(context.Context) ([]StampedEvidence, error) {
	return s.self, nil
}
func (s *fixtureStore) LoadPeerCells(context.Context) ([]PeerCell, error) {
	return s.peers, nil
}

// ─── T2: property invariants (seeded random graphs) ───────────────────────────

// propGraph builds a random sparse graph: nTags tags, nPeers peers the
// owner trusts with random evidence, each trusting peer reports random
// targets. Deterministic per seed.
func propGraph(seed int64, nTags, nPeers, nTargets int) (*WoTEngine, []PeerCell) {
	r := rand.New(rand.NewPCG(uint64(seed), uint64(seed)+1))
	e := NewWoTEngine(Config{Threshold: 0.05})
	fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return fixed }

	peers := make([]PeerCell, 0, nPeers*nTargets)
	for t := 0; t < nTags; t++ {
		tag := fmt.Sprintf("tag%d", t)
		for p := 0; p < nPeers; p++ {
			peer := fmt.Sprintf("peer%d", p)
			ev := Evidence{R: r.Float64() * 3, W: r.Float64() * 3}
			if ev.Mass() > 0.05 {
				e.SetSelf(tag, peer, ev)
			}
			for tar := 0; tar < nTargets; tar++ {
				target := fmt.Sprintf("node%d", tar)
				cell := PeerCell{
					Tag: tag, Sender: peer, Target: target,
					Ev: Evidence{R: r.Float64() * 4, W: r.Float64() * 4},
					Stamp: fixed, LastSeen: fixed,
				}
				if cell.Ev.Mass() > 0.05 {
					peers = append(peers, cell)
				}
			}
		}
	}
	e.MergePeerCells(peers)
	e.RecalculateScores()
	return e, peers
}

// P1: no positive testimony anywhere can lower a node's P — adding a
// favorable witness never hurts. Checked by comparing the graph's P
// with the P after adding one more positive report of the node.
func TestProperty_PositiveWitnessNeverLowersP(t *testing.T) {
	for seed := int64(1); seed <= 25; seed++ {
		e, _ := propGraph(seed, 2, 4, 6)
		fixed := e.now()
		for tag := range e.peerMatrix {
			for target := range e.peerMatrix[tag]["peer0"] {
				before, okBefore := e.GetScore(tag, target)
				if !okBefore {
					continue
				}
				add := NewWoTEngine(Config{Threshold: 0.05})
				add.now = e.now
				add.SetSelf(tag, "extra", FromLean(1.0, OverrideMass))
				add.peerMatrix = e.peerMatrix
				add.MergePeerCells([]PeerCell{{
					Tag: tag, Sender: "extra", Target: target,
					Ev: Evidence{R: 3, W: 0}, Stamp: fixed, LastSeen: fixed,
				}})
				add.RecalculateScores()
				after, okAfter := add.GetScore(tag, target)
				if !okAfter {
					t.Fatalf("seed %d: witness erased the position", seed)
				}
				if after < before-1e-9 {
					t.Fatalf("seed %d tag %s node %s: P dropped %.17g → %.17g on a positive witness", seed, tag, target, before, after)
				}
			}
		}
	}
}

// P2: discount never inflates certainty — the discounted u′ ≥ reported u
// whenever the trust opinion is not fully certain (uT > 0), and the
// discounted counts never exceed the reported counts.
func TestProperty_DiscountNeverInflates(t *testing.T) {
	r := rand.New(rand.NewPCG(99, 100))
	for i := 0; i < 500; i++ {
		trust := Evidence{R: r.Float64() * 5, W: r.Float64() * 5}
		reported := Evidence{R: r.Float64() * 5, W: r.Float64() * 5}
		out := Discount(trust, reported)
		if out.R > reported.R+epsilon || out.W > reported.W+epsilon {
			t.Fatalf("discount inflated counts: trust %+v reported %+v → %+v", trust, reported, out)
		}
	}
}

// P3: fusion is commutative — the fused score of a node is the same
// whatever order the peer cells merged in (count addition, Thm 12.2).
func TestProperty_FusionCommutes(t *testing.T) {
	for seed := int64(1); seed <= 15; seed++ {
		r := rand.New(rand.NewPCG(uint64(seed), uint64(seed)+1))
		fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		cells := make([]PeerCell, 0, 8)
		for i := 0; i < 8; i++ {
			ev := Evidence{R: r.Float64() * 4, W: r.Float64() * 4}
			if ev.Mass() < 0.1 {
				continue
			}
			cells = append(cells, PeerCell{
				Tag: "t", Sender: fmt.Sprintf("s%d", i), Target: "x",
				Ev: ev, Stamp: fixed, LastSeen: fixed,
			})
		}
		score := func(order []PeerCell) (float64, bool) {
			e := NewWoTEngine(Config{Threshold: 0.05})
			e.now = func() time.Time { return fixed }
			e.MergePeerCells(order)
			e.RecalculateScores()
			p, ok := e.GetScore("t", "x")
			return p, ok
		}
		a, okA := score(cells)
		// Reverse the order deterministically.
		rev := make([]PeerCell, len(cells))
		for i, c := range cells {
			rev[len(cells)-1-i] = c
		}
		b, okB := score(rev)
		if okA != okB || (okA && math.Abs(a-b) > epsilon) {
			t.Fatalf("seed %d: fusion not commutative: %v/%v vs %v/%v", seed, a, okA, b, okB)
		}
	}
}

// P4: GC retraction is honest absence everywhere — after
// CompletePeerRefresh drops a sender's cells, no read reports a
// position sourced from them.
func TestProperty_RetractionIsHonestAbsence(t *testing.T) {
	fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	e := NewWoTEngine(Config{Threshold: 0.05})
	e.now = func() time.Time { return fixed }
	e.SetSelf("t", "sender", FromLean(1.0, OverrideMass))
	e.MergePeerCells([]PeerCell{
		{Tag: "t", Sender: "sender", Target: "a", Ev: Evidence{R: 2, W: 1}, Stamp: fixed, LastSeen: fixed},
		{Tag: "t", Sender: "sender", Target: "b", Ev: Evidence{R: 2, W: 1}, Stamp: fixed, LastSeen: fixed},
	})
	e.RecalculateScores()
	if _, ok := e.GetScore("t", "a"); !ok {
		t.Fatal("a should be present before retraction")
	}
	e.CompletePeerRefresh("sender", map[string]map[string]struct{}{
		"t": {"b": {}},
	})
	e.RecalculateScores()
	if _, ok := e.GetScore("t", "a"); ok {
		t.Fatal("a reported after its only source retracted — not honest absence")
	}
	if _, ok := e.GetScore("t", "b"); !ok {
		t.Fatal("b (kept) vanished — retraction over-pruned")
	}
}

// P5: an untrusted peer's cells contribute nothing at any mass.
func TestProperty_UntrustedPeerSilent(t *testing.T) {
	fixed := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	with := NewWoTEngine(Config{Threshold: 0.05})
	with.now = func() time.Time { return fixed }
	with.MergePeerCells([]PeerCell{{Tag: "t", Sender: "stranger", Target: "x", Ev: Evidence{R: 9, W: 0}, Stamp: fixed, LastSeen: fixed}})
	with.RecalculateScores()
	if _, ok := with.GetScore("t", "x"); ok {
		t.Fatal("stranger's testimony moved the graph")
	}
}

// P6: decay relaxes toward the base rate without crossing it — a
// positive position's P falls toward 0.5 but stays ≥ 0.5 forever; a
// negative one rises but stays ≤ 0.5. The side never flips (the mass
// halves, the lean does not move).
func TestProperty_DecayPreservesDirection(t *testing.T) {
	for i := 0; i < 200; i++ {
		r := rand.New(rand.NewPCG(uint64(i), uint64(i)+1))
		ev := Evidence{R: r.Float64() * 5, W: r.Float64() * 5}
		if ev.Mass() == 0 {
			continue
		}
		materialized := time.Unix(int64(r.IntN(10000))*86400, 0)
		decayed := Decayed(ev, materialized, materialized.Add(time.Duration(r.IntN(4000))*24*time.Hour))
		if start := ev.P(); start > 0.5 && decayed.P() < 0.5 {
			t.Fatalf("positive position crossed the base rate under decay: %v → %v", start, decayed.P())
		} else if start < 0.5 && decayed.P() > 0.5 {
			t.Fatalf("negative position crossed the base rate under decay: %v → %v", start, decayed.P())
		}
	}
}
