package network

import "sync"

// consumerDedup is the consumer-level note dedup the rebase's
// dedup-scoping decision calls for: each leg's funnel dedups itself, and
// a note can still reach one consumer through several legs (the pump's
// control leg and the Subscriber's coordination REQ both end at the same
// requester). The consumer dedups its own intake on the note ID, bounded
// like the funnel dedups - a re-seen note after a reset re-delivers
// harmlessly, so the bound trades completeness for the flood cost only.
type consumerDedup struct {
	mu   sync.Mutex
	seen map[string]struct{}
	cap  int
}

func newConsumerDedup(capacity int) *consumerDedup {
	return &consumerDedup{seen: make(map[string]struct{}, capacity), cap: capacity}
}

// seen1st reports whether noteID is new; it marks it on the first call.
// An empty ID (an unsigned or synthetic note) is never deduped.
func (d *consumerDedup) firstTime(noteID string) bool {
	if d == nil || noteID == "" {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.seen[noteID]; ok {
		return false
	}
	if len(d.seen) >= d.cap {
		// Drop the whole map rather than picking victims: the map's age
		// distribution under churn is unknown, and a cold map re-sees a
		// few old notes harmlessly (the handlers are idempotent).
		d.seen = make(map[string]struct{}, d.cap)
	}
	d.seen[noteID] = struct{}{}
	return true
}
