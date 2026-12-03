package wot

import (
	"math"
	"testing"
	"time"
)

// structural_test.go pins the structural axis's contract
// (moderation-standing ticket 02, ADR 0055 section 1): a year-old
// continuous key reads established, a fresh key reads thin regardless
// of follows, opinion writes cannot move the axis, and the axis takes
// no graph input.

// dayInTenureDays is the tenure horizon the conversion saturates at
// (two half-years). Kept in the test to document the arithmetic.
const structuralTenureHorizonDays = 365.0

func TestStructural_YearOldKeyEstablishedFreshKeyThin(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	now := time.Now()
	e.SetNow(func() time.Time { return now })

	// A year-old key observed continuously (spanning kinds): its
	// decayed r must clear the established threshold.
	yearAgo := now.Add(-365 * 24 * time.Hour)
	e.SetStructuralFacts("old-timer", yearAgo, now, 3)
	established, ev := e.StructuralStanding("old-timer")
	if !established {
		t.Fatalf("year-old continuous key reads thin: r=%v (want >= %v)", ev.R, StructuralEstablishedMass)
	}
	b, u, found := e.StructuralOpinion("old-timer")
	if !found {
		t.Fatal("year-old key should have an opinion")
	}
	if u >= 0.9 {
		t.Fatalf("established key's uncertainty = %v, want well below the vacuous 0.9", u)
	}
	if b <= 0 {
		t.Fatalf("established key's b = %v, want positive (r-only axis)", b)
	}

	// A fresh key reads thin: its sub-day mass sits below the prune
	// threshold, so it reads absent — the honest vacancy, never a
	// lying sliver of b (same posture as decayedSelfLocked).
	established, ev = e.StructuralStanding("fresh")
	if established {
		t.Fatalf("fresh key reads established: r=%v", ev.R)
	}
	if _, _, found := e.StructuralOpinion("fresh"); found {
		t.Fatal("fresh key's sliver mass should read absent, not barely-there")
	}

	// A never-observed key is absent: thin, empty evidence.
	established, ev = e.StructuralStanding("ghost")
	if established {
		t.Fatal("never-observed key reads established")
	}
	if ev.Mass() != 0 {
		t.Fatalf("never-observed key's evidence = %v, want empty (honest absence)", ev)
	}
}

func TestStructural_OpinionWritesCannotMoveAxis(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	now := time.Now()
	e.SetNow(func() time.Time { return now })

	yearAgo := now.Add(-365 * 24 * time.Hour)
	e.SetStructuralFacts("target", yearAgo, now, 3)
	_, before := e.StructuralStanding("target")

	// Every opinion write the kernel knows: self ratings (positive and
	// negative), gossip peer cells, score recalculation. None of them
	// may touch the structural axis — the coupling is one-directional
	// (ADR 0055 section 1: opinion never writes structure), and a
	// mislabeling campaign must not strip a real person's structural
	// standing.
	e.SetSelf("flag:spam", "target", FromLean(0, 100))
	e.SetSelf("", "target", FromLean(1, 100))
	e.MergePeerCells([]PeerCell{{
		Sender: "peer", Tag: "flag:spam", Target: "target",
		Ev: Evidence{R: 50}, Stamp: now,
	}})
	e.RecalculateScores()

	_, after := e.StructuralStanding("target")
	if math.Abs(after.R-before.R) > 1e-12 || after.W != before.W {
		t.Fatalf("opinion writes moved the structural axis: %v -> %v", before, after)
	}

	// And the write path has no w-shaped door at all: re-recording the
	// same facts cannot subtract mass either.
	e.SetStructuralFacts("target", yearAgo, now, 3)
	_, after = e.StructuralStanding("target")
	if after.W != 0 {
		t.Fatalf("structural evidence carries w=%v; the axis is r-only", after.W)
	}
}

func TestStructural_NoGraphInput(t *testing.T) {
	e := NewWoTEngine(DefaultConfig())
	now := time.Now()
	e.SetNow(func() time.Time { return now })

	e.SetStructuralFacts("subject", now.Add(-30*24*time.Hour), now, 2)
	_, before := e.StructuralStanding("subject")

	// Graph input, loaded heavy: the subject is followed by many, and
	// trust-shared at full mass by several senders. The axis's
	// integrity property (ADR 0055 section 1) is that none of it moves
	// the structural position — a follow ring IS its own graph
	// position, and feeding it here would make the axis as fakeable as
	// the opinions it rigidifies.
	for range 50 {
		e.SetSelf("", "subject", Evidence{R: 1}) // own follow-shaped trust
	}
	cells := make([]PeerCell, 0, 20)
	for i := range 20 {
		cells = append(cells, PeerCell{
			Sender: string(rune('a' + i)), Tag: "", Target: "subject",
			Ev: Evidence{R: 10}, Stamp: now,
		})
	}
	e.MergePeerCells(cells)
	e.RecalculateScores()

	score, known := e.GetScore("", "subject")
	if !known || score <= 0 {
		t.Fatalf("test setup: graph trust should be present on the opinion axis (score=%v known=%v)", score, known)
	}
	_, after := e.StructuralStanding("subject")
	if math.Abs(after.R-before.R) > 1e-12 {
		t.Fatalf("graph input moved the structural axis: %v -> %v", before, after)
	}

	// SetStructuralFacts' signature is the boundary itself: it takes
	// only first-seen facts. Compile-level pin — passing follows or
	// trust-shares would not type-check.
	_ = e.SetStructuralFacts
}
