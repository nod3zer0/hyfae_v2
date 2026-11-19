package network

import (
	"sync"
	"time"
)

// IntakeLimiter is the per-sender intake budget for coordination events
// (relays-as-trackers ticket 07): one sliding minute per sender, the
// budget a budget.go symbol owns. It sits in front of the marker, Have
// and media-signal intake paths, so an anonymous peer's flood costs one
// counter per sender, not unbounded processing — and a sender past its
// budget is dropped, not queued, because queueing a flood is the flood.
type IntakeLimiter struct {
	mu      sync.Mutex
	window  time.Duration
	budget  int
	seen    map[string][]time.Time
	now     func() time.Time
	maxSend int
}

func NewIntakeLimiter(budget int, maxSenders int) *IntakeLimiter {
	return &IntakeLimiter{
		window:  time.Minute,
		budget:  budget,
		seen:    make(map[string][]time.Time),
		now:     time.Now,
		maxSend: maxSenders,
	}
}

// Allow reports whether one more event from sender fits its budget. The
// sender map is bounded by maxSend (least-recently-active evicted), so a
// flood of fresh identities grows the limiter only up to that bound.
func (l *IntakeLimiter) Allow(sender string) bool {
	if sender == "" {
		return false
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	stamps := l.seen[sender][:0:0]
	stamps = append(stamps, l.seen[sender]...)
	cutoff := now.Add(-l.window)
	start := 0
	for start < len(stamps) && stamps[start].Before(cutoff) {
		start++
	}
	stamps = stamps[start:]
	if len(stamps) >= l.budget {
		l.seen[sender] = stamps
		return false
	}
	if _, known := l.seen[sender]; !known && len(l.seen) >= l.maxSend {
		// Evict the least-recently-active sender: the one whose newest
		// stamp is oldest. Ties resolve on the map scan; the bound is the
		// point, the victim is not.
		var stale string
		var staleAt time.Time
		for p, s := range l.seen {
			if len(s) == 0 {
				delete(l.seen, p)
				continue
			}
			if stale == "" || s[len(s)-1].Before(staleAt) {
				stale, staleAt = p, s[len(s)-1]
			}
		}
		if stale != "" {
			delete(l.seen, stale)
		}
	}
	stamps = append(stamps, now)
	l.seen[sender] = stamps
	return true
}

// allowIntake is the nil-receiver-safe wrapper the intake paths call: a
// limiter that was never installed admits everything, the pre-ticket
// posture byte for byte.
func (l *IntakeLimiter) allowIntake(sender string) bool {
	if l == nil {
		return true
	}
	return l.Allow(sender)
}
