package network

import "time"

// Canary is the loss-detection half of relay robustness (main-functions
// ticket 06), riding the Healer's existing 1-minute tick: for every
// relay this node has published to, it re-requests the newest own note
// known to be there (the view's publish-target record). Three
// consecutive misses — a relay that answers but no longer carries the
// note — is a wiped verdict: the mark lands in NetworkView
// (detection), and one verdict hook fires (the composition root's
// healing: a convergence kick plus a self-redelivery). A single hit
// resets the counter and clears the mark.
//
// The canary deliberately probes by note id, not by "anything from
// me": a relay that prunes old events but retains new ones keeps its
// newest-target record fresh by construction (the target moves with
// each publish), so pruning is not falsely convicted as wiping.
type canary struct {
	healer *Healer
	// misses counts consecutive probe failures per relay.
	misses map[string]int
	// abandon, when set, bounds every canary probe: a probe still in
	// flight when the channel closes is abandoned (the wipe scenario's
	// wedged hub holds one Query for the transport's full timeout, and
	// Stop waits for the whole tick). The Healer wires its own done.
	abandon <-chan struct{}
	// identityMisses counts consecutive probe failures per (relay, kind)
	// for the identity-critical kinds (ticket 17) -- a relay can be fine
	// for the author's ordinary notes while silently dropping just their
	// profile, so this needs its own counter per kind, not the shared
	// per-relay one above.
	identityMisses map[identityMissKey]int
	// onWiped, when set, receives the relay ID once per verdict.
	onWiped func(relayID string)
	// verdictPublished is when each (relay, verdict) pair last left the
	// node as a kind-21008 notice (network-pooling ticket 04): at most one
	// per pair per RelayVerdictEmissionGate, so a persistently wiped relay
	// costs one notice a day, never a notice per tick.
	verdictPublished map[string]time.Time
}

// identityMissKey is one relay's miss counter for one identity-critical
// kind.
type identityMissKey struct {
	relay string
	kind  int
}

// CanaryIdentityKinds are the identity-critical kinds canary tracks with a
// dedicated per-relay freshness target, independent of the general
// newest-publish target above (relays-as-trackers ticket 17): low publish
// frequency, high loss cost if dropped, and no other recovery mechanism.
// Profile (0), follow-list (3), and relay-list (10002) -- the complete set
// of low-frequency identity-critical kinds this node publishes. A retired
// direct-event capability announcement is deliberately not tracked.
var CanaryIdentityKinds = []int{0, 3, 10002}

// isCanaryIdentityKind reports whether kind is one of CanaryIdentityKinds.
func isCanaryIdentityKind(kind int) bool {
	for _, k := range CanaryIdentityKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// CanaryMisses reports the current consecutive-miss count for a relay
// (0 for relays the canary does not track). Test-facing read.
func (h *Healer) CanaryMisses(relayID string) int {
	h.canaryMu.Lock()
	defer h.canaryMu.Unlock()
	return h.canary.misses[relayID]
}

// SetWipedCallback installs the verdict hook the composition root uses
// to heal: it fires once per wiped verdict, on the canary's goroutine
// (the Healer's tick), with the relay that was lost. Safe to set before
// Start.
func (h *Healer) SetWipedCallback(fn func(relayID string)) {
	h.canaryMu.Lock()
	defer h.canaryMu.Unlock()
	h.canary.onWiped = fn
}

// TickCanary runs one canary pass synchronously — the test hook that
// mirrors Convergence.Tick. heal() calls it after its latency probes,
// so production rides the Healer's 1-minute ticker.
func (h *Healer) TickCanary() {
	for _, relayID := range h.view.PublishTargetRelays() {
		noteID, _, ok := h.view.PublishTarget(relayID)
		if !ok {
			continue
		}
		conn, pooled := h.conn.pooledByRelay()[relayID]
		if !pooled {
			// Not pooled: no live connection to probe over. The
			// miss counter does not move — an unpooled relay is
			// convergence's business, not the canary's.
			continue
		}
		if hit, absent := h.canary.boundedHits(conn, noteID); hit {
			h.canaryMu.Lock()
			delete(h.canary.misses, relayID)
			h.canaryMu.Unlock()
			h.view.ClearWiped(relayID)
			// A single healthy observation clears the peer-reported
			// verdicts too (ticket 04: one hit cures all — the canary
			// discipline applied to the shared store, not just our own
			// flag).
			h.view.ClearRelayVerdict(relayID)
			continue
		} else if !absent {
			// Indeterminate (a query error): the miss counter does
			// not move in either direction — the Healer's latency
			// probe already records the reachability problem.
			continue
		}
		h.canaryMu.Lock()
		h.canary.misses[relayID]++
		misses := h.canary.misses[relayID]
		// The view's own verdict is the edge-trigger: a relay already
		// marked wiped fires no second callback even if a later miss
		// run re-crosses the threshold (see the cooldown comment on
		// Redeliverer). Read under the canary lock so the view's
		// lock nests inside it, never the other way — the same order
		// MarkWiped below establishes.
		_, alreadyWiped := h.view.WipedAt(relayID)
		h.canaryMu.Unlock()
		if misses < CanaryMissThreshold {
			continue
		}
		h.view.MarkWiped(relayID)
		// Network-pooling ticket 04: the fresh conviction is also a
		// publishable verdict — one-hop, gate-bounded by the canary's
		// own record below. Peers need a second reporter before it moves
		// any of their plans; ours alone is one anecdote.
		h.emitRelayVerdict(relayID, VerdictWipedContent)
		h.canaryMu.Lock()
		h.canary.misses[relayID] = 0 // the verdict consumes the counter
		onWiped := h.canary.onWiped
		h.canaryMu.Unlock()
		if alreadyWiped || onWiped == nil {
			continue
		}
		onWiped(relayID)
	}

	// The identity-critical kinds (ticket 17) get their own dedicated
	// per-relay freshness target, independent of the general loop above:
	// a relay can keep serving the author's newest ordinary note while
	// silently dropping just their profile, follow-list, or relay-list, and
	// the general loop's target would never notice. This loop deliberately does NOT touch
	// MarkWiped/ClearWiped/WipedForMe -- that single relay-level flag
	// keeps meaning exactly what it already means (the general note
	// target is missing); an identity-kind miss fires the same healing
	// callback directly instead; Redeliverer.Redeliver already rebuilds
	// and re-sends the full state-revision bundle (profile, follow list,
	// relay list, peer capability) on every call regardless of which
	// signal triggered it, so no new republish path is needed.
	for _, kind := range CanaryIdentityKinds {
		for _, relayID := range h.view.IdentityTargetRelays(kind) {
			noteID, _, ok := h.view.IdentityTarget(relayID, kind)
			if !ok {
				continue
			}
			conn, pooled := h.conn.pooledByRelay()[relayID]
			if !pooled {
				continue
			}
			key := identityMissKey{relay: relayID, kind: kind}
			if hit, absent := h.canary.boundedHits(conn, noteID); hit {
				h.canaryMu.Lock()
				delete(h.canary.identityMisses, key)
				h.canaryMu.Unlock()
				continue
			} else if !absent {
				continue
			}
			h.canaryMu.Lock()
			h.canary.identityMisses[key]++
			misses := h.canary.identityMisses[key]
			if misses < CanaryMissThreshold {
				h.canaryMu.Unlock()
				continue
			}
			h.canary.identityMisses[key] = 0 // the verdict consumes the counter
			onWiped := h.canary.onWiped
			h.canaryMu.Unlock()
			// Outside the lock: emitRelayVerdict takes canaryMu itself,
			// and Go mutexes are not reentrant — an in-lock call
			// deadlocks the tick goroutine the moment an identity-kind
			// verdict crosses the threshold (the wipe scenario's sim
			// healer was the first caller to ever reach it).
			h.emitRelayVerdict(relayID, VerdictWipedIdentity)
			if onWiped == nil {
				continue
			}
			onWiped(relayID)
		}
	}
}

// CanaryMissThreshold is how many consecutive canary misses make a
// wiped verdict. Three, per the ticket's draft: at the Healer's
// 1-minute cadence, that is ~3 minutes of a relay not carrying our
// newest content — long enough to not flap on a slow query, short
// enough to heal within the watermark's weekly window.
const CanaryMissThreshold = 3

// hits reports whether the relay currently returns the note. The
// three-way result is the point: a query *error* is not an absence —
// an unreachable-but-pooled relay is the Healer's latency probe's
// business, and conflating it with content loss would let a flaky
// connection accumulate wiped verdicts. Only a successful answer
// without the note is a miss.
func hits(conn Conn, noteID string) (hit bool, absent bool) {
	notes, err := conn.Query(Filter{IDs: []string{noteID}, Limit: 1})
	if err != nil {
		return false, false // indeterminate: neither hit nor miss
	}
	for _, n := range notes {
		if n.ID == noteID {
			return true, false
		}
	}
	return false, true
}

// boundedHits is hits with the canary's abandon channel: a probe still
// in flight when the channel closes reads as indeterminate (neither hit
// nor miss — the counters hold their state), and the caller's own
// abandon check ends the pass. The query result after abandonment is
// dropped; the next tick re-probes.
func (c *canary) boundedHits(conn Conn, noteID string) (hit, absent bool) {
	if c.abandon == nil {
		return hits(conn, noteID)
	}
	done := make(chan struct{}, 1)
	var h2, a2 bool
	go func() {
		h2, a2 = hits(conn, noteID)
		done <- struct{}{}
	}()
	select {
	case <-done:
		return h2, a2
	case <-c.abandon:
		return false, false
	}
}
