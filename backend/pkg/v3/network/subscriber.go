package network

import "sync"

// Subscriber is a BackgroundService that maintains a caller's standing
// subscriptions — "these tags", "this user" — as live streams, re-establishing
// them on the ConnectionManager whenever relays drop or rotate. It is the
// managed counterpart to the raw ConnectionManager.Subscribe.
//
// Every note it observes is folded back into NetworkView: its tags are recorded
// against the relay it arrived on (building the tag-activity map that drives
// topical relay selection), and relay-coordination events (congestion /
// migration) are ingested — trust-gated inside the view — so peer signals shape
// future relay choices.
type Subscriber struct {
	conn *ConnectionManager
	view *NetworkView

	// subscribedTags are the tags the caller wants followed.
	subscribedTags []string
	// subscribedUsers are the pubkeys the caller wants followed.
	subscribedUsers []string

	// mirror, when set, is offered every observed content note so trusted ones can
	// be amplified to other relays. Optional.
	mirror *Mirror

	// cache, when set, retains every observed content note whole (merging its
	// provenance across relays) so it can later be republished verbatim. Shared
	// with mirror, which reads the cached original when amplifying. Optional.
	cache *NoteCache

	// incoming funnels notes from every active subscription's goroutine into the
	// single Loop, so ingest is serialised without locking the whole view.
	incoming chan Note

	mu   sync.Mutex
	subs []*Subscription
	// queue holds notes confirmed for delivery to the caller.
	queue []Note
	// seen deduplicates notes arriving from multiple relays.
	seen map[string]struct{}

	done chan struct{}
}

// NewSubscriber creates a Subscriber that runs against conn.
func NewSubscriber(conn *ConnectionManager) *Subscriber {
	return &Subscriber{
		conn:     conn,
		view:     conn.view,
		incoming: make(chan Note),
		seen:     make(map[string]struct{}),
		done:     make(chan struct{}),
	}
}

// SetMirror attaches an amplifier that observed content notes are offered to, so
// trusted ones are copied to relays lacking them. Pass nil to disable.
func (s *Subscriber) SetMirror(m *Mirror) {
	s.mirror = m
}

// SetCache attaches a whole-note cache populated from every observed content
// note, so notes can later be republished verbatim. Share the same cache with
// the Mirror (via Mirror.SetCache) so amplification copies the cached original.
// Pass nil to disable caching.
func (s *Subscriber) SetCache(c *NoteCache) {
	s.cache = c
}

// Subscribe registers filter as a standing subscription and returns its live
// handle. Notes matching it are forwarded into Loop for ingest; the subscription
// is kept alive until Cancel (or Stop).
func (s *Subscriber) Subscribe(filter Filter) (*Subscription, error) {
	sub, err := s.conn.Subscribe(filter)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.subs = append(s.subs, sub)
	s.mu.Unlock()

	go s.forward(sub)
	return sub, nil
}

// forward pumps a subscription's notes into the shared incoming channel until the
// subscription closes or the Subscriber stops.
func (s *Subscriber) forward(sub *Subscription) {
	for {
		select {
		case n, alive := <-sub.Notes:
			if !alive {
				return
			}
			select {
			case s.incoming <- n:
			case <-s.done:
				return
			}
		case <-s.done:
			return
		}
	}
}

// Cancel removes a standing subscription and releases its relay resources.
func (s *Subscriber) Cancel(sub *Subscription) {
	sub.Cancel()
	s.mu.Lock()
	for i, existing := range s.subs {
		if existing == sub {
			s.subs = append(s.subs[:i], s.subs[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
}

// Start launches Loop in the background.
func (s *Subscriber) Start() error {
	go s.Loop()
	return nil
}

// Loop drains notes from active subscriptions and ingests each one. Runs until
// Stop.
func (s *Subscriber) Loop() {
	for {
		select {
		case <-s.done:
			return
		case n := <-s.incoming:
			s.ingest(n)
		}
	}
}

// ingest folds one observed note into the view and, unless it is a coordination
// event, promotes it to the delivery queue (deduplicated).
func (s *Subscriber) ingest(n Note) {
	// Record where each of the note's tags was seen, feeding tag-activity routing.
	for _, tag := range n.Tags {
		for _, relayID := range n.SeenOn {
			s.view.RecordTagActivity(tag, relayID)
		}
	}

	// Coordination events shape relay choices rather than reaching the caller.
	switch n.Kind {
	case KindRelayCongestion:
		if notice, ok := ParseCongestion(n); ok {
			s.view.RecordCongestion(notice)
		}
		return
	case KindRelayMigration:
		if m, ok := ParseMigration(n); ok {
			s.view.RecordMigration(m)
		}
		return
	}

	// Retain the whole note (merging provenance across relays) before offering it,
	// so the mirror can copy the cached original verbatim with its full SeenOn set.
	if s.cache != nil {
		s.cache.Put(n)
	}

	// Content note: offer it for amplification (Mirror trust-gates and dedups).
	if s.mirror != nil {
		s.mirror.Offer(n)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if n.ID != "" {
		if _, dup := s.seen[n.ID]; dup {
			return
		}
		s.seen[n.ID] = struct{}{}
	}
	s.queue = append(s.queue, n)
}

// Drain returns the notes confirmed for delivery since the last call and clears
// the queue.
func (s *Subscriber) Drain() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.queue
	s.queue = nil
	return out
}

// Stop signals Loop to exit and cancels all active subscriptions.
func (s *Subscriber) Stop() error {
	close(s.done)
	s.mu.Lock()
	subs := s.subs
	s.subs = nil
	s.mu.Unlock()
	for _, sub := range subs {
		sub.Cancel()
	}
	return nil
}
