// The tag-atlas half of NetworkView: per-tag relay activity tallies,
// peer-participation deltas, discovered relay sets, and the coverage
// selection that ranks relays by tag activity. These methods share the
// NetworkView's mutex with the relay-health and directory methods — the
// split is file-level for readability; a mutex-level split is the
// follow-up that operates on this clearly-bounded surface.

package network

import (
	"context"
	"log"
	"sort"
	"time"
)

// RecordTagActivity increments the observation counter for a tag on a relay.
// Called by Subscriber for every tag on every note it sees, building a picture of
// where each topic actually lives.
func (v *NetworkView) RecordTagActivity(tag, relayID string) {
	if tag == "" || relayID == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	byRelay := v.tagActivity[tag]
	if byRelay == nil {
		byRelay = make(map[string]relayActivity)
		v.tagActivity[tag] = byRelay
	}
	entry := byRelay[relayID]
	entry.count++
	entry.last = v.clock()
	byRelay[relayID] = entry
	// Ticket 02's write-behind: the durable atlas's delta, drained by
	// the healer's flush.
	if byDelta := v.tagActivityDeltas[tag]; byDelta != nil {
		byDelta[relayID]++
	} else {
		v.tagActivityDeltas[tag] = map[string]int{relayID: 1}
	}
}

// RecordPeerTagActivity notes that peer published content carrying the
// tag (people-discovery ticket 01): the posting half of "active in
// tag". Called by the event pump for every delivered tagged note.
func (v *NetworkView) RecordPeerTagActivity(tag, peer string) {
	v.recordPeerDelta(tag, peer, v.tagActivityPeerDeltas)
}

// RecordPeerServe notes that peer answered a tag-shaped want with
// content (people-discovery ticket 01): the serving half — the scarcer
// cooperation signal that outranks posting in the people read. Called
// by the backfill when its own want hears a Have.
func (v *NetworkView) RecordPeerServe(tag, peer string) {
	v.recordPeerDelta(tag, peer, v.tagActivityServeDeltas)
}

// recordPeerDelta is the two peer-kind recorders' shared write: an
// in-memory delta only — the people read goes to the durable atlas,
// never to a hot map, so there is no live count to maintain.
func (v *NetworkView) recordPeerDelta(tag, peer string, deltas map[string]map[string]int) {
	if tag == "" || peer == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	// Network-pooling ticket 10: activity from a capable peer feeds the
	// want planner's recency index (the relay-list composition's "who
	// was recently active" half).
	v.touchCapableActiveLocked(peer)
	if byPeer := deltas[tag]; byPeer != nil {
		byPeer[peer]++
	} else {
		deltas[tag] = map[string]int{peer: 1}
	}
}

// SeedTagActivity loads the durable atlas into the in-memory map
// (network-resilience ticket 02): the boot half of restart persistence.
// Called once by the composition root before the first plan reads.
// Existing in-memory counts win where both exist — fresh observation
// is strictly better evidence than a row.
func (v *NetworkView) SeedTagActivity(ctx context.Context, atlas TagActivityAtlas) {
	if atlas == nil {
		return
	}
	rows, err := atlas.ListTagActivity(ctx, TagActivityKindRelay)
	if err != nil {
		log.Printf("network: tag activity seed: %v\n", err)
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, row := range rows {
		byRelay := v.tagActivity[row.Tag]
		if byRelay == nil {
			byRelay = make(map[string]relayActivity)
			v.tagActivity[row.Tag] = byRelay
		}
		if byRelay[row.Subject].count == 0 {
			// Ticket 07: the row restores at its raw count with the
			// row's last_seen as the stamp — decay is applied exactly
			// once, at read time, never once here and again on the read
			// (double-decaying a row would have a three-half-life-old
			// tally halved six times). A fresh in-memory observation
			// (count > 0) still wins outright.
			last := time.Unix(row.LastSeen, 0)
			byRelay[row.Subject] = relayActivity{
				count: row.Observations,
				last:  last,
			}
		}
	}
}

// FlushTagActivity drains the accumulated deltas into the durable
// atlas and prunes rows past the retention horizon (ticket 02). The
// healer's one-minute tick calls this; a flush failure logs and keeps
// the deltas — the next tick retries them, so observation evidence is
// lossy only when the process dies inside a minute.
func (v *NetworkView) FlushTagActivity(ctx context.Context, atlas TagActivityAtlas, now time.Time) {
	if atlas == nil {
		return
	}
	v.mu.Lock()
	deltas := v.tagActivityDeltas
	peerDeltas := v.tagActivityPeerDeltas
	serveDeltas := v.tagActivityServeDeltas
	v.tagActivityDeltas = make(map[string]map[string]int)
	v.tagActivityPeerDeltas = make(map[string]map[string]int)
	v.tagActivityServeDeltas = make(map[string]map[string]int)
	v.mu.Unlock()

	nowUnix := now.Unix()
	for tag, byRelay := range deltas {
		for relayID, count := range byRelay {
			entry := TagActivityEntry{
				Tag: tag, Subject: relayID, Kind: TagActivityKindRelay,
				Observations: count, LastSeen: nowUnix,
			}
			if err := atlas.RecordTagActivity(ctx, entry); err != nil {
				log.Printf("network: tag activity flush %s/%s: %v\n", tag, relayID, err)
				// Keep the delta for the next flush rather than
				// dropping the evidence on a transient store error.
				v.mu.Lock()
				if existing := v.tagActivityDeltas[tag]; existing != nil {
					existing[relayID] += count
				} else {
					v.tagActivityDeltas[tag] = map[string]int{relayID: count}
				}
				v.mu.Unlock()
			}
		}
	}
	// The people-discovery half (ticket 01): both peer-kind deltas
	// ride the same flush, the same retry-on-failure discipline as the
	// relay loop above (a failed row goes back into its delta map).
	for tag, byPeer := range peerDeltas {
		for peer, count := range byPeer {
			entry := TagActivityEntry{Tag: tag, Subject: peer, Kind: TagActivityKindPeer,
				Observations: count, LastSeen: nowUnix}
			if err := atlas.RecordTagActivity(ctx, entry); err != nil {
				log.Printf("network: tag activity flush %s/%s: %v\n", tag, peer, err)
				v.recordPeerDelta(tag, peer, v.tagActivityPeerDeltas)
			}
		}
	}
	for tag, byPeer := range serveDeltas {
		for peer, count := range byPeer {
			entry := TagActivityEntry{Tag: tag, Subject: peer, Kind: TagActivityKindPeerServe,
				Observations: count, LastSeen: nowUnix}
			if err := atlas.RecordTagActivity(ctx, entry); err != nil {
				log.Printf("network: tag activity flush %s/%s: %v\n", tag, peer, err)
				v.recordPeerDelta(tag, peer, v.tagActivityServeDeltas)
			}
		}
	}
	if err := atlas.PruneTagActivity(ctx, nowUnix-int64(TagActivityRetention.Seconds())); err != nil {
		log.Printf("network: tag activity prune: %v\n", err)
	}
}

// RelaysByTagActivity returns up to max relays where tag is most active, most
// active first. Relays whose addresses are unknown are returned as bare IDs.
// Congested relays are omitted while the tag has a healthy source, so they
// cannot consume the selection budget and hide a less active healthy relay.
// If every source is congested, activity order is retained as a last resort.
func (v *NetworkView) RelaysByTagActivity(tag string, max int) []Relay {
	v.mu.RLock()
	counts := v.tagActivity[tag]
	if len(counts) == 0 {
		v.mu.RUnlock()
		return nil
	}
	ids := make([]string, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	// Sort by decayed score desc — count × 2^(-age/half-life), ticket
	// 07: where the tag is most active NOW, not where it was loudest
	// cumulatively — then ID for determinism.
	now := v.clock()
	scores := make(map[string]float64, len(ids))
	for _, id := range ids {
		scores[id] = counts[id].score(now)
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] != scores[ids[j]] {
			return scores[ids[i]] > scores[ids[j]]
		}
		return ids[i] < ids[j]
	})
	relays := make([]Relay, 0, len(ids))
	for _, id := range ids {
		relays = append(relays, v.relayByID(id))
	}
	v.mu.RUnlock()

	healthy := make([]Relay, 0, len(relays))
	congested := make([]Relay, 0, len(relays))
	for _, relay := range relays {
		if v.CongestionPenalty(relay.ID) > 0 {
			congested = append(congested, relay)
		} else {
			healthy = append(healthy, relay)
		}
	}
	out := healthy
	if len(out) == 0 {
		out = congested
	}
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

// SelectByCoverage greedily picks up to max relays that together cover the most
// of audience, where a relay covers a member if that member reads from it (its
// inbox relays). weight scores each member's importance; nil weights every
// member 1. This is the "reach the most followers with the fewest relays" plan.
func (v *NetworkView) SelectByCoverage(audience []string, max int, weight func(pubkey string) float64) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.selectByCoverageLocked(audience, max, weight, RelayInbox)
}

// SelectByCoverageOutbox greedily picks up to max relays that together cover
// the most of audience, where a relay covers a member if that member
// publishes to it (its outbox relays). This is the read-side counterpart to
// SelectByCoverage: "reach the most followed authors with the fewest relays",
// used by Convergence to pick which relays to read the people we follow from.
func (v *NetworkView) SelectByCoverageOutbox(audience []string, max int, weight func(pubkey string) float64) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.selectByCoverageLocked(audience, max, weight, RelayOutbox)
}

// selectByCoverageLocked prefers relays without a wiped verdict. A second
// pass admits wiped relays only when the first cannot cover the audience:
// their canary clears on a hit, and permanently excluding them removes the
// very read path that can prove recovery (the covered-set trim's deadlock).
// Callers hold at least the read lock.
func (v *NetworkView) selectByCoverageLocked(audience []string, max int, weight func(pubkey string) float64, relayType RelayType) []Relay {
	if len(audience) == 0 || max == 0 {
		return nil
	}
	chosen, covered := v.selectByCoverageCandidatesLocked(audience, max, weight, relayType, false)
	if covered == len(audience) {
		return chosen
	}
	chosen, _ = v.selectByCoverageCandidatesLocked(audience, max, weight, relayType, true)
	return chosen
}

// selectByCoverageCandidatesLocked runs one greedy pass. allowWiped is true
// only for the recovery pass above; healthy candidates still win through the
// existing relay-preference rank whenever they offer equivalent coverage.
func (v *NetworkView) selectByCoverageCandidatesLocked(audience []string, max int, weight func(pubkey string) float64, relayType RelayType, allowWiped bool) ([]Relay, int) {
	// coverage[relayID] = set of audience members reachable through it.
	// Congested relays stay out while any healthy candidate remains. They
	// are admitted when that is the only coverage available; returning no
	// source would otherwise discard even congested-but-present delivery.
	coverage := make(map[string]map[string]struct{})
	for _, member := range audience {
		for _, r := range v.relayLists[member] {
			if r.Type != relayType {
				continue
			}
			if !allowWiped && v.liveness[r.ID].WipedForMe {
				continue
			}
			set := coverage[r.ID]
			if set == nil {
				set = make(map[string]struct{})
				coverage[r.ID] = set
			}
			set[member] = struct{}{}
		}
	}
	if len(coverage) == 0 {
		return nil, 0
	}
	healthy := false
	now := time.Now()
	for id := range coverage {
		if !v.congestedLocked(id, now) {
			healthy = true
			break
		}
	}
	if healthy {
		for id := range coverage {
			if v.congestedLocked(id, now) {
				delete(coverage, id)
			}
		}
	}

	weightOf := func(pubkey string) float64 {
		if weight == nil {
			return 1
		}
		return weight(pubkey)
	}

	// isBetter is the whole selection rule, in the order the project wants
	// it: reach first, then which relay has actually delivered for us
	// (RelayRanker, ticket 03), then relay ID so that a Go map iteration
	// order can never decide which relay a user connects to. The last clause
	// is the one that has always been there, and between relays covering the
	// same people it was the only one — the idle relay won if its ID sorted
	// first.
	isBetter := func(id string, gain float64, bestID string, bestGain float64) bool {
		if gain != bestGain {
			return gain > bestGain
		}
		if gain <= 0 || bestID == "" {
			return false
		}
		if v.relayPref != nil {
			if p, best := v.relayPref(id), v.relayPref(bestID); p != best {
				return p > best
			}
		}
		return id < bestID
	}

	covered := make(map[string]struct{})
	var chosen []Relay
	for len(chosen) < max || max < 0 {
		bestID := ""
		bestGain := 0.0
		for id, members := range coverage {
			gain := 0.0
			for m := range members {
				if _, done := covered[m]; done {
					continue
				}
				gain += weightOf(m)
			}
			if isBetter(id, gain, bestID, bestGain) {
				bestGain = gain
				bestID = id
			}
		}
		if bestID == "" || bestGain == 0 {
			break // nothing left to cover
		}
		for m := range coverage[bestID] {
			covered[m] = struct{}{}
		}
		chosen = append(chosen, v.relayByID(bestID))
		delete(coverage, bestID)
	}
	return chosen, len(covered)
}

// SetDiscoveredRelays replaces the per-tag relay set adopted from trusted
// peers' kind:30002 signals. Written by the topic module whenever a new
// signal edition lands; read by ticket 20's tag-scoped query routing (and
// by Convergence, which keeps every discovered relay connected — the
// union-with-coverage contract). An empty relays slice clears the tag,
// which is what a retraction leaves behind.
func (v *NetworkView) SetDiscoveredRelays(tag string, relays []Relay) {
	if tag == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(relays) == 0 {
		delete(v.discovered, tag)
		return
	}
	// Folded like SetRelayList, for the same reason: a kind-30002 signal names
	// relay IDs, and writing the bare claim over the registry used to forget the
	// address a pin or a dial had recorded for one. Folding here also gives the
	// adopted entry its address on the read side, which DiscoveredRelaysByTag
	// hands straight to the planner.
	out := make([]Relay, 0, len(relays))
	for _, r := range relays {
		if r.ID == "" {
			continue
		}
		folded := v.foldedLocked(r)
		out = append(out, folded)
		v.registry[r.ID] = folded
	}
	v.discovered[tag] = out
}

// DiscoveredRelaysByTag returns the relays adopted for tag from trusted
// peers' topic signals, in the order they were set (most-trusted first —
// the topic module sorts before writing). Empty when no signal for the tag
// cleared the trust gate.
func (v *NetworkView) DiscoveredRelaysByTag(tag string, max int) []Relay {
	v.mu.RLock()
	defer v.mu.RUnlock()
	relays := v.discovered[tag]
	if max > 0 && len(relays) > max {
		relays = relays[:max]
	}
	out := make([]Relay, 0, len(relays))
	out = append(out, relays...)
	return out
}

// DiscoveredRelayTags returns every tag that currently has discovered
// relays, sorted for determinism — the enumeration Convergence unions
// into its target set.
func (v *NetworkView) DiscoveredRelayTags() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.discovered))
	for tag := range v.discovered {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// TagActivityTags lists every tag the relay-kind atlas holds observations
// for, lexicographic for determinism — the map readout's tag axis
// (network-pooling ticket 05).
func (v *NetworkView) TagActivityTags() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.tagActivity))
	for tag := range v.tagActivity {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}
