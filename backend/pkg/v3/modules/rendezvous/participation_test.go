package rendezvous

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// participationFoldFromEntries builds a fold the way the op does, from
// ledger rows, so the classification tests read the real arithmetic.
func participationFoldFromEntries(t *testing.T, entries []repository.ParticipationEntry) *participationFold {
	t.Helper()
	now := time.Now()
	day, week, month := participationWindowBuckets(now)
	f := &participationFold{}
	for _, e := range entries {
		slot := participationSlot(e.Day, day, week, month)
		if slot < 0 {
			continue
		}
		dir, plane := e.Direction, e.Plane
		w := f.side(dir, plane)
		w[slot].Items += e.Items
		w[slot].Bytes += e.Bytes
		w[slot].Requests += e.Requests
		w[slot].Answered += e.Answered
		w[slot].Declined += e.Declined
		f.setSide(dir, plane, w)
	}
	return f
}

func todayBucket() string {
	return repository.ParticipationDay(time.Now())
}

func TestParticipation_ClassificationsAreDistinguishable(t *testing.T) {
	today := todayBucket()

	// A seed: served well over what it took, above the evidence floor.
	seed := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "out", Plane: "event", Day: today, Items: 400},
		{Peer: "p", Direction: "in", Plane: "event", Day: today, Items: 100},
	})
	if got := seed.peer("p").Classification; got != "seed" {
		t.Fatalf("seed classification = %q, want seed", got)
	}

	// Balanced: close to even, both sides above the floor.
	balanced := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "out", Plane: "event", Day: today, Items: 100},
		{Peer: "p", Direction: "in", Plane: "event", Day: today, Items: 100},
	})
	if got := balanced.peer("p").Classification; got != "balanced" {
		t.Fatalf("balanced classification = %q, want balanced", got)
	}

	// A leech: took far more than it gave.
	leech := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "out", Plane: "event", Day: today, Items: 10},
		{Peer: "p", Direction: "in", Plane: "event", Day: today, Items: 400},
	})
	if got := leech.peer("p").Classification; got != "leech" {
		t.Fatalf("leech classification = %q, want leech", got)
	}

	// Little evidence stays neutral, whatever the ratio says: 3 items out,
	// nothing in, is a 1.25+ ratio of almost nothing.
	neutral := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "out", Plane: "event", Day: today, Items: 3},
	})
	if got := neutral.peer("p").Classification; got != "" {
		t.Fatalf("neutral classification = %q, want empty (little evidence)", got)
	}
}

func TestParticipation_EvidenceFloorCountsBytes(t *testing.T) {
	today := todayBucket()
	// 64 KiB served, no items: the byte half of the evidence floor.
	byBytes := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "out", Plane: "event", Day: today, Bytes: 64 << 10},
	})
	if got := byBytes.peer("p").Classification; got != "seed" {
		t.Fatalf("bytes-only classification = %q, want seed (64 KiB is the floor)", got)
	}
}

func TestParticipation_RelayHelpBonusIsCapped(t *testing.T) {
	today := todayBucket()
	// A coordination-only peer: every point it earns is relay help. The
	// bonus caps at a quarter even then. The row mirrors the writer's
	// shape: one help event is one item, the Answered counter rides beside.
	relayOnly := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "in", Plane: "relay", Day: today, Items: 50, Answered: 50},
	})
	p := relayOnly.peer("p")
	if p.RelayHelpBonus > 0.25 {
		t.Fatalf("relay help bonus = %v, want at most 0.25", p.RelayHelpBonus)
	}
	if p.RelayHelpBonus <= 0 {
		t.Fatalf("relay help bonus = %v, want positive for a coordination-only peer", p.RelayHelpBonus)
	}
}

func TestParticipation_WindowsNest(t *testing.T) {
	now := time.Now()
	today := repository.ParticipationDay(now)
	threeDaysAgo := repository.ParticipationDay(now.Add(-3 * 24 * time.Hour))
	tenDaysAgo := repository.ParticipationDay(now.Add(-10 * 24 * time.Hour))

	// Today's row shows in all three windows; the 3-day row in week and
	// month; the 10-day row in month only.
	f := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "p", Direction: "out", Plane: "event", Day: today, Items: 3},
		{Peer: "p", Direction: "out", Plane: "event", Day: threeDaysAgo, Items: 5},
		{Peer: "p", Direction: "out", Plane: "event", Day: tenDaysAgo, Items: 7},
	})
	p := f.peer("p")
	if p.Day.Out.Items != 3 {
		t.Fatalf("day items = %d, want 3", p.Day.Out.Items)
	}
	if p.Week.Out.Items != 8 {
		t.Fatalf("week items = %d, want 8 (today + 3 days ago)", p.Week.Out.Items)
	}
	if p.Month.Out.Items != 15 {
		t.Fatalf("month items = %d, want 15", p.Month.Out.Items)
	}
}

func TestParticipation_SelfSumsBothDirections(t *testing.T) {
	today := todayBucket()
	f := participationFoldFromEntries(t, []repository.ParticipationEntry{
		{Peer: "a", Direction: "out", Plane: "event", Day: today, Items: 40},
		{Peer: "b", Direction: "in", Plane: "event", Day: today, Items: 10},
	})
	self := f.peer("self")
	if self.Day.Out.Items != 40 || self.Day.In.Items != 10 {
		t.Fatalf("self out/in = %d/%d, want 40/10", self.Day.Out.Items, self.Day.In.Items)
	}
}
