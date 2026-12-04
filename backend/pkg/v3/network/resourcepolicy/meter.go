package resourcepolicy

import (
	"sync"
	"time"
)

// DayMeter counts one local day's wire spend and reports when its day
// rolled over. In-memory per day, checkpointed by the owner (the
// composition root throttles the write) so a process death loses at
// most the checkpoint interval; the local-midnight reset uses the
// device's own zone because "a day" is a user-facing boundary, not a
// UTC one.
type DayMeter struct {
	mu sync.Mutex
	// zone is the day boundary's location, captured at construction
	// so a DST-shifting test can inject a fixed zone and a live host
	// gets the device's own.
	zone *time.Location
	// day is the start-of-day instant the current usage belongs to.
	day      time.Time
	used     int64
	// checkpoint persists {day, used} on the owner's cadence; nil
	// keeps the meter memory-only (tests, tierless shapes).
	checkpoint func(day time.Time, used int64)
}

// NewDayMeter starts a meter whose day is zone's local day. checkpoint,
// when non-nil, fires under the meter's lock whenever the usage or the
// day changes — the owner's throttle decides how often that actually
// writes.
func NewDayMeter(zone *time.Location, checkpoint func(day time.Time, used int64)) *DayMeter {
	if zone == nil {
		zone = time.Local
	}
	now := time.Now().In(zone)
	return &DayMeter{
		zone:       zone,
		day:        startOfDay(now, zone),
		checkpoint: checkpoint,
	}
}

// startOfDay truncates t to the zone's local midnight.
func startOfDay(t time.Time, zone *time.Location) time.Time {
	t = t.In(zone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
}

// Add charges n bytes to the current day, rolling the day first when
// the clock has crossed local midnight since the last call. Returns the
// day's new total.
func (m *DayMeter) Add(n int64, now time.Time) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rollLocked(now)
	m.used += n
	if m.used < 0 {
		m.used = 0 // a correction never makes the day negative
	}
	m.checkpointLocked()
	return m.used
}

// Used reports the current day's usage, rolling the day first. The
// policy evaluation calls this, so a meter whose owner stopped adding
// (no traffic) still flips over at midnight.
func (m *DayMeter) Used(now time.Time) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rollLocked(now)
	m.checkpointLocked()
	return m.used
}

// rollLocked advances the day and zeroes the usage when now has crossed
// the local midnight after m.day. Lock required.
func (m *DayMeter) rollLocked(now time.Time) {
	today := startOfDay(now, m.zone)
	if today.After(m.day) {
		m.day = today
		m.used = 0
		m.checkpointLocked()
	}
}

// Restore reseeds the meter from a persisted checkpoint: the day whose
// usage this was and the amount. A checkpoint from a different day is
// ignored — the usage died with its day.
func (m *DayMeter) Restore(day time.Time, used int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !startOfDay(day, m.zone).Equal(m.day) {
		return
	}
	if used > 0 {
		m.used = used
	}
}

// checkpointLocked fires the owner's callback when one is installed.
// Lock required — the callback must be cheap and non-reentrant (the
// composition root's throttled settings write qualifies; anything that
// calls back into the meter would deadlock, and the doc comment says
// so on the constructor).
func (m *DayMeter) checkpointLocked() {
	if m.checkpoint != nil {
		m.checkpoint(m.day, m.used)
	}
}
