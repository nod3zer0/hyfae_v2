package resourcepolicy

import (
	"testing"
	"time"
)

// The evaluator's table is the feature's whole contract: every condition
// × policy shape must land on the posture the settings screen promises.
// Exhaustive, table-driven, no device.

func TestEffectiveDefaultPolicyIsFullEverywhere(t *testing.T) {
	p := DefaultPolicy()
	conditions := []Condition{
		{},
		{Metered: true},
		{Metered: true, Charging: true, BatteryPct: 5},
		{BatteryPct: 5}, // low battery, unknown charging
		{BatteryPct: -1, Metered: true},
	}
	for _, c := range conditions {
		if got := Effective(p, c, 0); got != Full {
			t.Fatalf("default policy on %+v: got %v, want Full", c, got)
		}
	}
}

func TestEffectiveMeteredRule(t *testing.T) {
	p := Policy{MeteredPosture: MaintenanceOff, ServeParticipation: true}
	if got := Effective(p, Condition{Metered: true}, 0); got != MaintenanceOff {
		t.Fatalf("metered with MaintenanceOff rule: got %v", got)
	}
	// Unmetered stays full: the rule is the plan's, not the device's.
	if got := Effective(p, Condition{}, 0); got != Full {
		t.Fatalf("unmetered with only a metered rule: got %v", got)
	}
	// Unknown metering reads as unmetered.
	if got := Effective(p, Condition{BatteryPct: -1}, 0); got != Full {
		t.Fatalf("unknown metering must read as unmetered: got %v", got)
	}
	// Quiet carries through too.
	p.MeteredPosture = Quiet
	if got := Effective(p, Condition{Metered: true}, 0); got != Quiet {
		t.Fatalf("metered with Quiet rule: got %v", got)
	}
}

func TestEffectiveBatteryRule(t *testing.T) {
	p := Policy{BatteryPosture: MaintenanceOff, BatteryThresholdPct: 30, ServeParticipation: true}
	if got := Effective(p, Condition{BatteryPct: 29}, 0); got != MaintenanceOff {
		t.Fatalf("battery 29 with threshold 30: got %v", got)
	}
	// At the threshold counts (<=).
	if got := Effective(p, Condition{BatteryPct: 30}, 0); got != MaintenanceOff {
		t.Fatalf("battery at threshold: got %v", got)
	}
	// Above it: full.
	if got := Effective(p, Condition{BatteryPct: 31}, 0); got != Full {
		t.Fatalf("battery above threshold: got %v", got)
	}
	// Charging outranks the battery: a plugged-in device is not constrained.
	if got := Effective(p, Condition{BatteryPct: 5, Charging: true}, 0); got != Full {
		t.Fatalf("charging at low battery: got %v", got)
	}
	// Unknown battery level fails open.
	if got := Effective(p, Condition{BatteryPct: -1}, 0); got != Full {
		t.Fatalf("unknown battery with rule set: got %v", got)
	}
	// A threshold of 0 is an explicit off.
	off := p
	off.BatteryThresholdPct = 0
	if got := Effective(off, Condition{BatteryPct: 0}, 0); got != Full {
		t.Fatalf("threshold 0 must disable the rule: got %v", got)
	}
	// A battery posture of Full is an unset rule even with a threshold.
	unset := p
	unset.BatteryPosture = Full
	if got := Effective(unset, Condition{BatteryPct: 10}, 0); got != Full {
		t.Fatalf("battery posture Full must disable the rule: got %v", got)
	}
}

func TestEffectiveBatteryAppliesOnBothNetworkClasses(t *testing.T) {
	// The battery rule is about the battery, not the plan: it narrows
	// the metered posture too, and never widens it.
	p := Policy{
		MeteredPosture:      Quiet,
		BatteryPosture:      MaintenanceOff,
		BatteryThresholdPct: 30,
		ServeParticipation:  true,
	}
	if got := Effective(p, Condition{Metered: true, BatteryPct: 10}, 0); got != Quiet {
		t.Fatalf("metered+battery-low with metered=Quiet, battery=MaintenanceOff: got %v (narrower must win)", got)
	}
}

func TestEffectiveDailyCap(t *testing.T) {
	p := Policy{DailyCapBytes: 1000, ServeParticipation: true}
	// Under the cap: normal evaluation.
	if got := Effective(p, Condition{}, 999); got != Full {
		t.Fatalf("usage 999 under cap 1000: got %v", got)
	}
	// At the cap: bound.
	if got := Effective(p, Condition{}, 1000); got != MaintenanceOff {
		t.Fatalf("usage at cap: got %v", got)
	}
	// Over the cap on an unmetered network, charging: the spent bytes
	// bind hardest.
	if got := Effective(p, Condition{Charging: true}, 2000); got != MaintenanceOff {
		t.Fatalf("over cap while charging: got %v", got)
	}
	// Cap 0 is no cap.
	none := p
	none.DailyCapBytes = 0
	if got := Effective(none, Condition{}, 1<<40); got != Full {
		t.Fatalf("cap 0 must never bind: got %v", got)
	}
	// Over cap + metered-saver: the cap already reached MaintenanceOff;
	// the metered rule can narrow it to Quiet but never widen it.
	p.MeteredPosture = Quiet
	if got := Effective(p, Condition{Metered: true}, 2000); got != Quiet {
		t.Fatalf("over cap with metered Quiet: got %v", got)
	}
}

func TestEffectiveServeParticipationOutranksNothing(t *testing.T) {
	// ServingAllowed reads the policy directly (Source's gate); Effective
	// itself never widens or narrows on it — posture and participation
	// are independent axes.
	p := Policy{MeteredPosture: Quiet, ServeParticipation: false}
	if got := Effective(p, Condition{Metered: true}, 0); got != Quiet {
		t.Fatalf("participation must not change the posture: got %v", got)
	}
}

func TestDayMeterRollsAtLocalMidnight(t *testing.T) {
	zone := time.FixedZone("test", 0)
	var savedDay time.Time
	var savedUsed int64
	m := NewDayMeter(zone, func(day time.Time, used int64, _ []UsageBucket) {
		savedDay, savedUsed = day, used
	})
	// Dates relative to the real clock (NewDayMeter seeds its day from
	// time.Now()): hardcoded dates rotted once the real Dec 5 arrived —
	// the constructor's day was TODAY, and a fixture day at-or-before
	// it could never trigger the roll. today0 = this machine's local
	// midnight; day1 = the current day, day2 = the next.
	today0 := startOfDay(time.Now(), zone)
	day1 := today0.Add(10 * time.Hour)
	if got := m.Add(500, day1); got != 500 {
		t.Fatalf("first add: got %d", got)
	}
	// Same day: accumulates.
	if got := m.Add(300, day1.Add(time.Hour)); got != 800 {
		t.Fatalf("same-day add: got %d", got)
	}
	// Next day: rolls to zero plus the new charge.
	day2 := today0.AddDate(0, 0, 1)
	if got := m.Add(100, day2); got != 100 {
		t.Fatalf("post-midnight add: got %d, want 100 (reset)", got)
	}
	if savedUsed != 100 || !savedDay.Equal(startOfDay(day2, zone)) {
		t.Fatalf("checkpoint after roll: day %v used %d", savedDay, savedUsed)
	}
	// Used rolls too, even with no adds.
	if got := m.Used(day2.Add(time.Hour)); got != 100 {
		t.Fatalf("used same day: got %d", got)
	}
	if got := m.Used(day2.AddDate(0, 0, 1)); got != 0 {
		t.Fatalf("used next day without adds: got %d", got)
	}
}

func TestDayMeterHistoryTrailing24HoursAndRestore(t *testing.T) {
	zone := time.FixedZone("test", 0)
	now := startOfDay(time.Now(), zone).Add(12 * time.Hour)
	m := NewDayMeter(zone, nil)
	m.Add(999, now.Add(-24*time.Hour))
	m.Add(100, now.Add(-time.Hour))
	m.Add(200, now)

	history := m.History(now)
	if len(history) != 24 {
		t.Fatalf("history length = %d, want 24", len(history))
	}
	if !history[0].Start.Equal(startOfHour(now.Add(-23*time.Hour), zone)) {
		t.Fatalf("first bucket starts %v, want the trailing 24h window", history[0].Start)
	}
	if history[22].Bytes != 100 || history[23].Bytes != 200 {
		t.Fatalf("last buckets = %+v, want 100 then 200", history[22:])
	}
	var total int64
	for _, bucket := range history {
		total += bucket.Bytes
	}
	if total != 300 {
		t.Fatalf("history total = %d, want 300 (the expired bucket is excluded)", total)
	}

	restored := NewDayMeter(zone, nil)
	restored.RestoreHistory(history, now)
	got := restored.History(now)
	if got[22].Bytes != 100 || got[23].Bytes != 200 {
		t.Fatalf("restored buckets = %+v, want the checkpointed traffic", got[22:])
	}
}

func TestDayMeterRestoreSameDayOnly(t *testing.T) {
	zone := time.FixedZone("test", 0)
	m := NewDayMeter(zone, nil)
	// Clock-relative, same reason as the roll test above: a hardcoded
	// fixture date went stale the day the real clock reached it.
	today0 := startOfDay(time.Now(), zone)
	day1 := today0.Add(8 * time.Hour)
	m.Restore(day1, 700)
	if got := m.Used(day1); got != 700 {
		t.Fatalf("restored usage: got %d", got)
	}
	// A checkpoint from another day is dead on arrival.
	m2 := NewDayMeter(zone, nil)
	m2.Restore(today0.AddDate(0, 0, -1).Add(8*time.Hour), 700)
	if got := m2.Used(day1); got != 0 {
		t.Fatalf("stale-day restore must be ignored: got %d", got)
	}
}

func TestSourceGatesFollowPosture(t *testing.T) {
	s := NewSource()
	// Default: everything on.
	if !s.MaintenanceAllowed() || !s.ServingAllowed() {
		t.Fatal("default source must allow maintenance and serving")
	}
	if got := s.IngestPaceScale(); got != 1 {
		t.Fatalf("default ingest scale: got %v", got)
	}
	// MaintenanceOff closes the sweep but keeps serving and pacing.
	s.Update(&Policy{MeteredPosture: MaintenanceOff, ServeParticipation: true}, &Condition{Metered: true})
	if s.MaintenanceAllowed() {
		t.Fatal("MaintenanceOff must close the sweep gate")
	}
	if !s.ServingAllowed() {
		t.Fatal("MaintenanceOff must keep serving on")
	}
	if got := s.IngestPaceScale(); got != 1 {
		t.Fatalf("MaintenanceOff must not change ingest pacing: got %v", got)
	}
	// Quiet keeps serving, halves the rotation batch, scales ingest.
	s.Update(&Policy{MeteredPosture: Quiet, ServeParticipation: true}, nil)
	if !s.ServingAllowed() || s.MaintenanceAllowed() {
		t.Fatal("Quiet must stop maintenance and keep serving")
	}
	if got := s.IngestPaceScale(); got != 0.4 {
		t.Fatalf("Quiet ingest scale: got %v", got)
	}
	if got := s.RotationBatchScale(); got != 0.5 {
		t.Fatalf("Quiet rotation scale: got %v", got)
	}
	// Serve participation off is posture-independent.
	s.Update(&Policy{ServeParticipation: false}, nil)
	if s.ServingAllowed() {
		t.Fatal("participation off must close the serve gate in every posture")
	}
}

func TestSourceNilIsFullAndServing(t *testing.T) {
	var s *Source
	if !s.MaintenanceAllowed() || !s.ServingAllowed() {
		t.Fatal("nil source must read as the default posture")
	}
	if s.Meter() != nil {
		t.Fatal("nil source has no meter")
	}
}
