package resourcepolicy

import (
	"sync"
	"time"
)

// Source is the gate seam: spenders ask one question ("may I run my
// proactive half?") and read the answer's details from the fields. The
// composition root installs one Snapshot whose Update re-evaluates on
// every condition or policy change; the gates read it lock-free.
//
// The zero Source is armed and Full: a node built before any policy
// lands runs today's shape, which is the default posture's whole point.
type Source struct {
	mu sync.RWMutex

	policy Policy
	posture Posture
	// meter carries the current day's usage; nil in tests and in any
	// shape without a cap (Used reads 0).
	meter *DayMeter
	// lastCondition is the host's latest observation, kept for the
	// diagnostics read (net.dataSaver.get answers "why this posture").
	lastCondition Condition
	// nowFunc injects the clock; nil = time.Now.
	nowFunc func() time.Time
}

// NewSource arms a source with the default policy: Full, no cap.
func NewSource() *Source {
	return &Source{policy: DefaultPolicy(), posture: Full, nowFunc: time.Now}
}

// SetClock injects the evaluation clock (tests). Call before Update.
func (s *Source) SetClock(f func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nowFunc = f
}

// SetMeter installs the daily-usage meter (composition root, once).
func (s *Source) SetMeter(m *DayMeter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.meter = m
}

// Meter returns the installed meter for the wire paths to charge.
// Nil-safe: a nil Source or nil meter answers nil and callers skip
// charging (no meter = no cap = nothing to enforce).
func (s *Source) Meter() *DayMeter {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meter
}

// Update applies a new policy and/or condition observation and
// re-evaluates the posture. Either argument may be nil to change only
// the other. Returns the new posture so the composition root's apply
// path can log the transition it just drove.
func (s *Source) Update(policy *Policy, condition *Condition) Posture {
	s.mu.Lock()
	defer s.mu.Unlock()
	if policy != nil {
		s.policy = *policy
	}
	if condition != nil {
		s.lastCondition = *condition
	}
	used := int64(0)
	if s.meter != nil {
		used = s.meter.Used(s.clockLocked())
	}
	s.posture = Effective(s.policy, s.lastCondition, used)
	return s.posture
}

// Posture returns the current evaluation. Lock-free read.
func (s *Source) Posture() Posture {
	if s == nil {
		return Full
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.posture
}

// MaintenanceAllowed reports whether the proactive half may run this
// tick. This is the sweep's gate — one read per sweep, never per note.
func (s *Source) MaintenanceAllowed() bool {
	return s.Posture() == Full
}

// IngestPaceScale returns the multiplier the background ingest pacer's
// rate applies in the current posture. Full is 1 (today's shape); Quiet
// is 0.4 (the 5/s admission limiter idles to 2/s). MaintenanceOff does
// not change ingest pacing — its gate is the sweep itself.
func (s *Source) IngestPaceScale() float64 {
	switch s.Posture() {
	case Quiet:
		return 0.4
	default:
		return 1
	}
}

// RotationBatchScale returns the multiplier the freshness rotations'
// batch sizes apply. Full is 1; MaintenanceOff never runs (its gate is
// the sweep); Quiet halves the per-sweep ask count — a dying battery
// still keeps the rotation's coverage ceiling, just spread over twice
// the sweeps.
func (s *Source) RotationBatchScale() float64 {
	switch s.Posture() {
	case Quiet:
		return 0.5
	default:
		return 1
	}
}

// ServingAllowed reports whether the Fulfiller may answer peers. The
// explicit ServeParticipation switch outranks every posture — the user
// asked the device to stop serving, which no condition overrides.
func (s *Source) ServingAllowed() bool {
	if s == nil {
		return true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.policy.ServeParticipation
}

// Reading is the diagnostics view: what the user set, what the host
// last reported, and what the evaluation produced — the "why this
// posture" answer net.dataSaver.get serves.
type Reading struct {
	Policy    Policy    `json:"policy"`
	Condition Condition `json:"condition"`
	Posture   Posture   `json:"posture"`
	// UsedBytes is the current day's metered spend; -1 when no meter
	// is installed (no cap configured).
	UsedBytes int64 `json:"usedBytes"`
	// DayStart is the local-midnight instant the usage belongs to;
	// zero without a meter.
	DayStart time.Time `json:"dayStart"`
}

// Reading snapshots the current state for the diagnostics op.
func (s *Source) Reading() Reading {
	s.mu.RLock()
	policy, condition, posture := s.policy, s.lastCondition, s.posture
	meter := s.meter
	s.mu.RUnlock()

	reading := Reading{Policy: policy, Condition: condition, Posture: posture, UsedBytes: -1}
	if meter != nil {
		reading.UsedBytes = meter.Used(s.now())
		reading.DayStart = meter.dayStart()
	}
	return reading
}

func (s *Source) clockLocked() time.Time {
	if s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

func (s *Source) now() time.Time { return s.clockLocked() }

// dayStart is the meter's current day boundary, read for Reading.
func (m *DayMeter) dayStart() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.day
}
