package resourcepolicy

import (
	"sync"
	"time"
)

// UsageBucket is one hour of signed-event traffic. Start carries the local
// hour boundary and its zone offset, so a chart does not mistake UTC for the
// device's day. Bytes includes received and successfully published events.
type UsageBucket struct {
	Start time.Time `json:"start"`
	Bytes int64     `json:"bytes"`
}

// DayMeter counts one local day's wire spend and reports when its day
// rolled over. In-memory per day, checkpointed by the owner (the
// composition root throttles the write) so a process death loses at
// most the checkpoint interval; the local-midnight reset uses the
// device's own zone because "day" is a user-facing boundary, not a UTC
// one. Hourly buckets retain the trailing 24 hours independently of
// that daily reset.
type DayMeter struct {
	mu sync.Mutex
	// zone is the day boundary's location, captured at construction
	// so a DST-shifting test can inject a fixed zone and a live host
	// gets the device's own.
	zone *time.Location
	// day is the start-of-day instant the current usage belongs to.
	day    time.Time
	used   int64
	hourly map[int64]int64
	// checkpoint persists {day, used, hourly} on the owner's cadence; nil
	// keeps the meter memory-only (tests, tierless shapes).
	checkpoint func(day time.Time, used int64, hourly []UsageBucket)
}

// NewDayMeter starts a meter whose day is zone's local day. checkpoint,
// when non-nil, fires under the meter's lock whenever the usage or the
// day changes — the owner's throttle decides how often that actually
// writes. The hourly snapshot is passed through the callback because
// querying the meter re-entrantly from here would deadlock.
func NewDayMeter(zone *time.Location, checkpoint func(day time.Time, used int64, hourly []UsageBucket)) *DayMeter {
	if zone == nil {
		zone = time.Local
	}
	now := time.Now().In(zone)
	return &DayMeter{
		zone:       zone,
		day:        startOfDay(now, zone),
		hourly:     make(map[int64]int64),
		checkpoint: checkpoint,
	}
}

// startOfDay truncates t to the zone's local midnight.
func startOfDay(t time.Time, zone *time.Location) time.Time {
	t = t.In(zone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
}

func startOfHour(t time.Time, zone *time.Location) time.Time {
	t = t.In(zone)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, zone)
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
	if m.hourly == nil {
		m.hourly = make(map[int64]int64)
	}
	hour := startOfHour(now, m.zone).Unix()
	m.hourly[hour] += n
	if m.hourly[hour] < 0 {
		m.hourly[hour] = 0
	}
	m.pruneHourlyLocked(startOfHour(now, m.zone).Add(-23 * time.Hour).Unix())
	m.checkpointLocked(now)
	return m.used
}

// Used reports the current day's usage, rolling the day first. The
// policy evaluation calls this, so a meter whose owner stopped adding
// (no traffic) still flips over at midnight.
func (m *DayMeter) Used(now time.Time) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rollLocked(now)
	m.checkpointLocked(now)
	return m.used
}

// rollLocked advances the day and zeroes the usage when now has crossed
// the local midnight after m.day. Lock required.
func (m *DayMeter) rollLocked(now time.Time) {
	today := startOfDay(now, m.zone)
	if today.After(m.day) {
		m.day = today
		m.used = 0
		m.checkpointLocked(now)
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

// RestoreHistory reseeds the trailing-24-hour series from the same
// checkpoint. Older buckets are outside the chart and are discarded.
func (m *DayMeter) RestoreHistory(buckets []UsageBucket, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hourly = make(map[int64]int64, len(buckets))
	for _, bucket := range buckets {
		if bucket.Bytes > 0 {
			m.hourly[startOfHour(bucket.Start, m.zone).Unix()] = bucket.Bytes
		}
	}
	m.pruneHourlyLocked(startOfHour(now, m.zone).Add(-23 * time.Hour).Unix())
}

// History returns all 24 hourly slots ending at now, including zero-use
// hours so a chart never joins disjoint points into a misleading trend.
func (m *DayMeter) History(now time.Time) []UsageBucket {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.historyLocked(now)
}

func (m *DayMeter) historyLocked(now time.Time) []UsageBucket {
	first := startOfHour(now, m.zone).Add(-23 * time.Hour)
	m.pruneHourlyLocked(first.Unix())
	out := make([]UsageBucket, 0, 24)
	for i := range 24 {
		start := first.Add(time.Duration(i) * time.Hour)
		out = append(out, UsageBucket{Start: start, Bytes: m.hourly[start.Unix()]})
	}
	return out
}

func (m *DayMeter) pruneHourlyLocked(cutoff int64) {
	for hour := range m.hourly {
		if hour < cutoff {
			delete(m.hourly, hour)
		}
	}
}

// checkpointLocked fires the owner's callback when one is installed.
// Lock required — the callback must be cheap and non-reentrant.
func (m *DayMeter) checkpointLocked(now time.Time) {
	if m.checkpoint != nil {
		m.checkpoint(m.day, m.used, m.historyLocked(now))
	}
}
