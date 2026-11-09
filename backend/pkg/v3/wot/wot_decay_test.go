package wot

// Ticket 08's forgetting acceptance, hand-computed against the adopted
// half-life (180 days, sources.md §2) and all day-aligned to the
// day-granular DecayFactor: f(d) = 2^(-d/180) for whole d.
//
// Baseline clock arithmetic: t0 := 2026-01-01 00:00:00 UTC.

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var decayT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

const decayDay = 24 * time.Hour

// days returns the instant exactly d days after decayT0. Day-granular
// decay makes exact alignment the whole game, so the helper asserts
// whole days by construction.
func days(d float64) time.Time { return decayT0.Add(time.Duration(d) * decayDay) }

// clockedEngine builds an engine whose now is the pointer's target —
// advance by writing to the returned pointer.
func clockedEngine(cfg Config) (*WoTEngine, *time.Time) {
	e := NewWoTEngine(cfg)
	now := decayT0
	clk := &now
	e.SetNow(func() time.Time { return *clk })
	return e, clk
}

func TestDecayed_HandComputedHalfLife(t *testing.T) {
	// One half-life: mass halves, lean untouched.
	ev := Decayed(Evidence{R: 4, W: 2}, decayT0, days(180))
	assert.InDelta(t, 2.0, ev.R, 1e-12)
	assert.InDelta(t, 1.0, ev.W, 1e-12)
	// Two half-lives: quarter mass.
	ev = Decayed(Evidence{R: 4, W: 2}, decayT0, days(360))
	assert.InDelta(t, 1.0, ev.R, 1e-12)
	assert.InDelta(t, 0.5, ev.W, 1e-12)
	// Sub-day ages do not move the factor at all (day granularity).
	ev = Decayed(Evidence{R: 4, W: 2}, decayT0, decayT0.Add(23*time.Hour))
	assert.Equal(t, Evidence{R: 4, W: 2}, ev)
	// A future stamp is clock skew, not amplification.
	ev = Decayed(Evidence{R: 4, W: 2}, decayT0, decayT0.Add(-10*decayDay))
	assert.Equal(t, Evidence{R: 4, W: 2}, ev)
}

// TestDecayed_LazyEqualsPerRow is the ticket's headline equivalence:
// decaying the stored aggregate lazily from its last stamp composes
// exactly with decaying every historical row from its own commit time.
func TestDecayed_LazyEqualsPerRow(t *testing.T) {
	row := Evidence{R: 3, W: 1} // committed at t0
	add := Evidence{R: 2, W: 0} // committed 100 days later

	// The write discipline: decay stored to the write time, add,
	// restamp — then read lazily another 200 days on.
	stored := Decayed(row, decayT0, days(100)).Add(add)
	lazy := Decayed(stored, days(100), days(300))

	// Per-row ground truth at the same read moment.
	perRow := Decayed(row, decayT0, days(300)).Add(Decayed(add, days(100), days(300)))

	assert.InDelta(t, perRow.R, lazy.R, 1e-12, "lazy decay must compose exactly with per-row decay")
	assert.InDelta(t, perRow.W, lazy.W, 1e-12)
}

// TestWoT_ForgettingRaisesUncertainty is the ticket's acceptance pin:
// after one half-life a one-rating history's u has risen from 2/3 to
// exactly 0.8; after two, mass is 0.25 and u = 8/9 — thin, not absent:
// the prune threshold (mass 0.1) instead falls at log2(10) half-lives.
func TestWoT_ForgettingRaisesUncertainty(t *testing.T) {
	e, clk := clockedEngine(DefaultConfig())
	e.SetSelf("rust", "bob", Evidence{R: 1, W: 0})
	e.RecalculateScores()

	*clk = days(180) // one half-life: {0.5, 0}, mass 0.5
	p, u, found := e.GetOpinion("rust", "bob")
	require.True(t, found)
	assert.InDelta(t, 0.8, u, 1e-12, "u = 2/(2+0.5) exactly")
	assert.InDelta(t, (0.5+1)/2.5, p, 1e-12, "P = (r+1)/(mass+2) = 0.6: lean intact, certainty halved")

	*clk = days(360) // two half-lives: mass 0.25, u = 2/2.25 = 8/9
	_, u, found = e.GetOpinion("rust", "bob")
	require.True(t, found, "mass 0.25 is thin but still present (above the 0.1 prune threshold)")
	assert.InDelta(t, 8.0/9.0, u, 1e-12)
}

// TestWoT_ForgettingPrunesAtTheMassThreshold brackets the prune
// crossing at exact whole days: one unit of mass crosses 0.1 at
// 180·log2(10) = 597.95 days — so day 597 still reads and day 598 is
// honest absence again.
func TestWoT_ForgettingPrunesAtTheMassThreshold(t *testing.T) {
	e, clk := clockedEngine(DefaultConfig())
	e.SetSelf("rust", "bob", Evidence{R: 1, W: 0})
	e.RecalculateScores()

	*clk = days(597) // mass = 2^(-597/180) = 0.10037 > 0.1
	_, _, found := e.GetOpinion("rust", "bob")
	assert.True(t, found, "day 597: mass 0.1004 still above the threshold")

	*clk = days(598) // mass = 2^(-598/180) = 0.09997 < 0.1
	_, _, found = e.GetOpinion("rust", "bob")
	assert.False(t, found, "day 598: decayed under the threshold reads absent, never a lying zero")
	_, ok := e.GetSelfEvidence("rust", "bob")
	assert.False(t, ok)
}

// TestWoT_DecayedAwayReadsAbsentEverywhere is the serving gate's stake in
// ticket 08's forgetting: a reputation that expired must return to "no
// evidence", not to "bad". OverallOpinion follows the prune, while Known —
// which asks whether the name appears in the graph at all — keeps answering
// true, so a consumer that reached for Known as its found flag would file an
// expired reputation as a bad one and go silent on a former friend.
func TestWoT_DecayedAwayReadsAbsentEverywhere(t *testing.T) {
	e, clk := clockedEngine(DefaultConfig())
	e.SetSelf("rust", "bob", Evidence{R: 1, W: 0})
	e.RecalculateScores()

	score, found := e.OverallOpinion("bob")
	require.True(t, found)
	assert.InDelta(t, 2.0/3.0, score, 1e-12, "one positive rating: P = (1+1)/3")

	*clk = days(598) // the crossing the prune test above pins
	score, found = e.OverallOpinion("bob")
	assert.False(t, found, "pruned is absent, on the overall read as on the per-tag one")
	assert.Zero(t, score)
	assert.True(t, e.Known("bob"), "and Known still says otherwise, which is why the gate does not use it")
}

// TestWoT_ManualOverrideRelaxesTowardBaseRate is the human story of the
// same arithmetic: a stated 0.8-trust override (mass 4 = four ratings
// of pseudo-evidence) does not freeze authority — one half-life on it
// relaxes P from 0.7 to 0.65 as its certainty halves.
func TestWoT_ManualOverrideRelaxesTowardBaseRate(t *testing.T) {
	e, clk := clockedEngine(DefaultConfig())
	e.SetSelf("rust", "bob", FromLean(0.8, OverrideMass)) // {3.2, 0.8}
	e.RecalculateScores()

	p, u, found := e.GetOpinion("rust", "bob")
	require.True(t, found)
	assert.InDelta(t, 17.0/22, p, 1e-12, "P = (2.4+1)/4.4")
	assert.InDelta(t, 5.0/11, u, 1e-12)

	*clk = days(180) // {1.6, 0.4}, mass 2
	p, u, _ = e.GetOpinion("rust", "bob")
	assert.InDelta(t, 11.0/16, p, 1e-12, "P = (1.2+1)/3.2")
	assert.InDelta(t, 5.0/8, u, 1e-12, "u = 2/3.2")
}

// TestWoT_DecayThenAddIsTheWriteDiscipline walks the accumulation path
// the module's mutation sites take: read the decayed view, add new
// testimony, restamp — and verifies against the per-row truth one
// half-life later.
func TestWoT_DecayThenAddIsTheWriteDiscipline(t *testing.T) {
	e, clk := clockedEngine(DefaultConfig())
	e.SetSelf("rust", "bob", FromLean(0.8, OverrideMass)) // {3.2, 0.8} at t0
	e.RecalculateScores()

	*clk = days(180) // one half-life on the override
	cur, ok := e.GetSelfEvidence("rust", "bob")
	require.True(t, ok)
	assert.InDelta(t, 1.2, cur.R, 1e-12, "the write-side read already sees the decayed cell")
	assert.InDelta(t, 0.0, cur.W, 1e-12)

	e.SetSelf("rust", "bob", cur.Add(Evidence{R: 0, W: 1})) // {1.6, 1.4} restamped at day 180
	e.RecalculateScores()

	*clk = days(360) // another half-life on {1.6, 1.4}
	after, ok := e.GetSelfEvidence("rust", "bob")
	require.True(t, ok)
	assert.InDelta(t, 0.6, after.R, 1e-12)
	assert.InDelta(t, 0.5, after.W, 1e-12)
}

// stampedFakeStore feeds Rehydrate with persisted cells and stamps.
type stampedFakeStore struct {
	cells []StampedEvidence
	peers map[string]map[string]map[string]Evidence
}

func (s stampedFakeStore) LoadSelfVectorStamped(context.Context) ([]StampedEvidence, error) {
	return s.cells, nil
}

func (s stampedFakeStore) LoadPeerMatrix(context.Context) (map[string]map[string]map[string]Evidence, error) {
	return s.peers, nil
}

// TestRehydrate_CarriesStampsAcrossRestart: a cell written two
// half-lives ago must not resurrect at full mass after a restart — the
// store's stamps are the forgetting timeline, and the cold path
// preserves them exactly.
func TestRehydrate_CarriesStampsAcrossRestart(t *testing.T) {
	store := stampedFakeStore{
		cells: []StampedEvidence{{
			Tag: "rust", Target: "bob",
			Ev:             Evidence{R: 4, W: 0},
			MaterializedAt: decayT0,
		}},
		peers: map[string]map[string]map[string]Evidence{},
	}
	e, err := Rehydrate(context.Background(), store)
	require.NoError(t, err)

	now := days(360)
	e.SetNow(func() time.Time { return now })

	p, u, found := e.GetOpinion("rust", "bob")
	require.True(t, found, "mass 1 after two half-lives: thin, not absent")
	assert.InDelta(t, (1.0+1)/3.0, p, 1e-12, "{1,0}: P = 2/3")
	assert.InDelta(t, 2.0/3.0, u, 1e-12)
}

// sanity: the half-life constant the whole module graph shares.
func TestDecayed_HalfLifeConstantIsTheAdoptedParameter(t *testing.T) {
	assert.Equal(t, 180.0, HalfLifeDays)
	f := DecayFactor(decayT0, days(180))
	assert.InDelta(t, 0.5, f, 1e-12, math.Float64bits(f))
}

// TestDecayed_SustainedAccrualConvergesToTheBound is the ticket's
// Eq-16.8 sanity cited in the mechanism section: one unit of evidence
// accreting daily forever does not blow up — the geometric sum caps at
// ~= 260 * m. The exact discrete cap for daily accrual is the closed
// form 1 / (1 - 2^(-1/t_half)); the book's t_half/ln2 is the
// continuous-integral approximation and sits exactly 1/2 below the
// discrete sum (the trapezoid correction). Simulated directly, at 20
// half-lives the running total is within 1e-6 of the discrete cap.
func TestDecayed_SustainedAccrualConvergesToTheBound(t *testing.T) {
	discreteCap := 1 / (1 - math.Pow(2, -1/HalfLifeDays)) // ~= 260.185
	assert.InDelta(t, 0.5, discreteCap-HalfLifeDays/math.Ln2, 1e-3,
		"discrete cap sits 1/2 (+ k/12 ~= 3.2e-4) above the continuous integral bound, as Euler-Maclaurin says")
	mass := 0.0
	for d := 0; d < 20*int(HalfLifeDays); d++ {
		// The cell holding today's accrual read d days from now.
		mass += DecayFactor(decayT0, days(float64(d)))
	}
	assert.InDelta(t, discreteCap, mass, 1e-6*discreteCap,
		"daily unit accrual mass = %v, want the closed-form cap %v", mass, discreteCap)
}
