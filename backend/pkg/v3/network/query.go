package network

import "time"

// Filter selects notes for a Query or Subscribe call. Zero-valued fields impose
// no constraint. It mirrors the subset of a Nostr REQ filter this layer needs.
type Filter struct {
	IDs     []string  // match these specific note IDs
	Authors []string  // match notes authored by these pubkeys
	Kinds   []int     // match these note kinds
	Tags    []string  // match notes carrying any of these tags
	Since   time.Time // notes at or after this time
	Until   time.Time // notes at or before this time
	Limit   int       // max notes to return (0 = no limit)
}

// Subscription is a live handle to a Subscribe call. Notes matching the filter
// arrive on Notes until the subscription is cancelled. It is returned both by
// ConnectionManager.Subscribe (raw, one call) and Subscriber.Subscribe
// (managed, kept alive across relay churn).
type Subscription struct {
	ID     string
	Filter Filter
	Notes  <-chan Note

	cancel func()
}

// Cancel stops the subscription and releases its relay resources. Safe to call
// more than once.
func (s *Subscription) Cancel() {
	if s.cancel != nil {
		s.cancel()
	}
}
