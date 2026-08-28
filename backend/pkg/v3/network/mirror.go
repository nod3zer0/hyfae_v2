package network

import "sync"

// Mirror is a BackgroundService that amplifies quality content: when the client
// discovers a note whose author clears a Web-of-Trust threshold, Mirror copies
// that note verbatim to relays that do not yet have it. The goal is a livelier
// network — trusted content spreads beyond the single relay it was found on,
// without any "repost": the original author and event are preserved.
//
// Trust scoring is not Mirror's concern; it takes a TrustOracle (backed by the
// WoT engine in the app) so the network layer stays decoupled from wot. The
// threshold is separate from — and typically stricter than — the one gating
// congestion signals, because mirroring actively republishes on the author's
// behalf.
//
// It is fed by Subscriber (which already observes every note) via Offer, and it
// reuses DeliveryQueue for the actual send + retry, wired to conn.Mirror.
type Mirror struct {
	trust    TrustOracle
	minTrust float64
	self     string
	queue    *DeliveryQueue

	// cache, when set, supplies the whole cached note (original Raw bytes + the
	// union of every relay it has been seen on) so the copy is verbatim and goes
	// only to relays still lacking it. Falls back to the offered note when unset.
	cache *NoteCache

	mu       sync.Mutex
	mirrored map[string]struct{} // note IDs already mirrored, for dedup
}

// NewMirror creates an amplifier for conn. self is the local pubkey (our own
// notes are never mirrored — they already propagate via Publish). trust and
// minTrust set the quality bar; a nil oracle disables mirroring entirely.
func NewMirror(conn *ConnectionManager, self string, trust TrustOracle, minTrust float64) *Mirror {
	return &Mirror{
		trust:    trust,
		minTrust: minTrust,
		self:     self,
		queue:    NewDeliveryQueueFunc(conn.Mirror),
		mirrored: make(map[string]struct{}),
	}
}

// SetCache attaches the whole-note cache to read originals from. Share the same
// cache the Subscriber populates (via Subscriber.SetCache) so mirrored copies
// carry the original signed bytes and full provenance. Pass nil to fall back to
// mirroring the offered note as-is.
func (m *Mirror) SetCache(c *NoteCache) {
	m.cache = c
}

// Offer considers a discovered note for mirroring. If its author clears the
// trust bar and it has not been mirrored before, it is queued to be copied to
// relays that do not yet have it. Cheap to call on every observed note.
func (m *Mirror) Offer(note Note) {
	if !m.qualifies(note) {
		return
	}
	m.mu.Lock()
	if _, dup := m.mirrored[note.ID]; dup {
		m.mu.Unlock()
		return
	}
	m.mirrored[note.ID] = struct{}{}
	m.mu.Unlock()

	// Prefer the cached whole note: it carries the original Raw bytes and the union
	// of every relay the note has been seen on, so the copy is verbatim and targets
	// only relays that still lack it. Fall back to the offered note when uncached.
	if m.cache != nil {
		if cached, ok := m.cache.Get(note.ID); ok {
			note = cached
		}
	}

	m.queue.Enqueue(note)
}

// qualifies reports whether a note is eligible for mirroring.
func (m *Mirror) qualifies(note Note) bool {
	if m.trust == nil || note.ID == "" {
		return false
	}
	if note.Author.Node.Pubkey == m.self {
		return false // our own notes already propagate via Publish
	}
	if isCoordinationKind(note.Kind) {
		return false // relay-coordination events are not content
	}
	return m.trust.Trust(note.Author.Node.Pubkey) >= m.minTrust
}

// isCoordinationKind reports whether a kind is a relay-coordination event rather
// than user content.
func isCoordinationKind(kind int) bool {
	return kind == KindRelayCongestion || kind == KindRelayMigration
}

// Start launches the underlying delivery queue's retry loop.
func (m *Mirror) Start() error { return m.queue.Start() }

// Loop runs the delivery queue's retry loop until Stop.
func (m *Mirror) Loop() { m.queue.Loop() }

// Stop signals the loop to exit.
func (m *Mirror) Stop() error { return m.queue.Stop() }
