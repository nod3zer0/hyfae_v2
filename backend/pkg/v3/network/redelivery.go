package network

import (
	"sort"
	"time"
)

// Redeliverer is the healing half of relay robustness (main-functions
// ticket 06): when the canary convicts a relay of wiping our content,
// it re-pushes the node's own recent content — the last N posts within
// a ~1-month cutoff plus the current state revisions — to that relay,
// targeted through FulfillOn (by relay ID, not through a fresh
// Rendezvous plan).
//
// Scope decisions (the ticket's own answers):
//   - only this node's own notes; strangers' content is not our
//     redelivery business;
//   - the state-revision hook is caller-supplied because the network
//     layer cannot read the module system's storage (follow lists,
//     profiles, and relay lists live above this package);
//   - one push per relay per day (the flap bound): a relay flapping
//     between wiped and healthy must not turn into an hourly re-push
//     storm, and the weekly watermark cadence means a missed
//     redelivery is caught by the next week's window anyway.
type Redeliverer struct {
	conn   *ConnectionManager
	source ContentSource
	self   string
	// stateRevisions supplies the current state events to re-push (the
	// follow list, profile, relay list, and watermark's own latest
	// edition). nil means none.
	stateRevisions func() []Note

	// now is injectable for tests; defaults to time.Now.
	now func() time.Time

	// lastPush records when each relay was last re-seeded, keyed by
	// relay ID — the cooldown's clock.
	lastPush map[string]time.Time
}

// RedeliveryCutoff bounds how old a redelivered own post may be: ~1
// month, per the ticket ("scales between active and inactive posters
// better than a pure time window" — the cutoff plus the N-cap
// together).
const RedeliveryCutoff = 30 * 24 * time.Hour

// RedeliveryMaxNotes caps how many own notes one redelivery pushes:
// the "last N" half of the last-N-plus-cutoff scope.
const RedeliveryMaxNotes = 200

// RedeliveryCooldown is how long one relay's re-seed suppresses the
// next (the flap bound): a relay flapping between wiped and healthy
// must not turn into an hourly re-push storm. A package-level var,
// not a const, so tests can shrink it before constructing — the same
// rule rendezvous's WatermarkCadence follows.
var RedeliveryCooldown = 24 * time.Hour

// NewRedeliverer builds a Redeliverer over conn. source supplies the
// node's held content (the store-backed bridge in production), self is
// the local pubkey whose own notes are re-pushed, and stateRevisions
// supplies the current state events (nil-able).
func NewRedeliverer(conn *ConnectionManager, source ContentSource, self string, stateRevisions func() []Note) *Redeliverer {
	return &Redeliverer{
		conn:           conn,
		source:         source,
		self:           self,
		stateRevisions: stateRevisions,
		now:            time.Now,
		lastPush:       map[string]time.Time{},
	}
}

// Redeliver re-seeds relayID with this node's own recent content, if
// the per-relay daily cooldown allows it. Best-effort: a failed push
// is returned as an error the caller logs, never one it must handle —
// the next wiped verdict (a day later, at the earliest) retries.
func (r *Redeliverer) Redeliver(relayID string) error {
	if relayID == "" {
		return nil
	}
	now := r.now()
	if last, ok := r.lastPush[relayID]; ok && now.Sub(last) < RedeliveryCooldown {
		return nil // the cooldown: one re-push per relay per window
	}
	r.lastPush[relayID] = now

	var notes []Note
	if r.source != nil {
		cutoff := now.Add(-RedeliveryCutoff)
		for _, n := range r.source.Snapshot() {
			if n.Author.Node.Pubkey != r.self || n.ID == "" || len(n.Raw) == 0 {
				continue
			}
			if n.Timestamp.Before(cutoff) {
				continue
			}
			notes = append(notes, n)
		}
	}
	// Newest first, capped at the last-N bound.
	sort.Slice(notes, func(i, j int) bool { return notes[i].Timestamp.After(notes[j].Timestamp) })
	if len(notes) > RedeliveryMaxNotes {
		notes = notes[:RedeliveryMaxNotes]
	}

	if r.stateRevisions != nil {
		notes = append(notes, r.stateRevisions()...)
	}
	if len(notes) == 0 {
		return nil
	}
	return r.conn.FulfillOn(notes, []string{relayID}, nil)
}
