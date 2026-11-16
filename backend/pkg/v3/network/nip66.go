package network

import (
	"sort"
	"strconv"
	"time"
)

// NIP-66 monitor events (network-pooling ticket 02): third parties already
// publish relay knowledge on Nostr (https://nips.nostr.com/66) — kind 30166
// relay discovery events carrying a relay's network type, requirements,
// supported NIPs, accepted kinds, and topic tags. Hyfae reads this pooled
// network indexing instead of building it alone; the reading discipline is
// NIP-66's own risk mitigation, verbatim this codebase's doctrine: a single
// monitor's claim changes no plan — a fact applies only when two
// independent monitors agree, or exactly one monitor passes the reader's
// trust oracle. Nothing here is ever re-emitted (one-hop ingestion only),
// so the feature's emission budget is exactly zero.

const (
	// KindRelayDiscovery is NIP-66's monitor report: parameterized per
	// relay (d-tag = relay URL), authored by the monitor's key.
	KindRelayDiscovery = 30166
	// KindMonitorAnnouncement is NIP-66's monitor self-announcement. Not
	// subscribed in v1: it carries cadence metadata, not relay facts, and a
	// subscription that ingests nothing would be a stub. Deferred, recorded
	// on ticket 02.
	KindMonitorAnnouncement = 10166
)

// RelayMonitorFact is one monitor's report about one relay, held verbatim
// per (relay, monitor): consensus across monitors is computed at read time
// (MonitorConsensus), never merged at write time — two disagreeing monitors
// must both stay visible so agreement is decidable later.
type RelayMonitorFact struct {
	// RelayURL is the d-tag: the relay's normalized URL, used as the relay
	// ID in the view (relay IDs are stable identities, usually the URL).
	RelayURL string
	// Monitor is the reporting monitor's pubkey (the event's author).
	Monitor string
	// Topics are the relay's `t` tags — an externally-maintained tag→relay
	// map, the same shape as this node's private atlas.
	Topics []string
	// RejectedKinds are the `k` tags prefixed `!` — kinds the relay
	// refuses. Only refusals are recorded: a relay listing accepted kinds
	// tells us nothing about the kinds it did not list, so acceptance is
	// never inferred from absence.
	RejectedKinds []int
	// SupportedNIPs are the relay's `N` tags.
	SupportedNIPs []int
	// PaymentRequired / AuthRequired are `R` tags. Nil = the monitor said
	// nothing; set = the monitor's claim, true or false.
	PaymentRequired *bool
	AuthRequired    *bool
	// NetworkType is the `n` tag (clearnet/tor/i2p/loki).
	NetworkType string
	// CreatedAt is the event's created_at, guarding stale replays.
	CreatedAt time.Time
}

// ParseMonitorFact decodes a kind-30166 note into the per-monitor fact. ok
// is false for a wrong kind or a fact with no relay to talk about. The raw
// pairs come from ExtraTags — the note's full Nostr tag array, the same
// field the want-list projection rides.
func ParseMonitorFact(note Note) (RelayMonitorFact, bool) {
	if note.Kind != KindRelayDiscovery {
		return RelayMonitorFact{}, false
	}
	fact := RelayMonitorFact{
		Monitor:   note.Author.Node.Pubkey,
		CreatedAt: note.Timestamp,
	}
	for _, tag := range note.ExtraTags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "d":
			fact.RelayURL = tag[1]
		case "t":
			fact.Topics = append(fact.Topics, tag[1])
		case "n":
			fact.NetworkType = tag[1]
		case "N":
			if n, err := strconv.Atoi(tag[1]); err == nil {
				fact.SupportedNIPs = append(fact.SupportedNIPs, n)
			}
		case "k":
			// Only refusals are recorded: a relay listing accepted kinds
			// tells us nothing about the kinds it did not list, so
			// acceptance is never inferred from absence.
			if value := tag[1]; len(value) > 1 && value[0] == '!' {
				if k, err := strconv.Atoi(value[1:]); err == nil {
					fact.RejectedKinds = append(fact.RejectedKinds, k)
				}
			}
		case "R":
			// Requirements by name, `!` prefix negates. Two names matter
			// to planning (payment, auth); others are recorded nowhere.
			name := tag[1]
			negated := len(name) > 1 && name[0] == '!'
			if negated {
				name = name[1:]
			}
			var slot **bool
			switch name {
			case "payment":
				slot = &fact.PaymentRequired
			case "auth":
				slot = &fact.AuthRequired
			default:
				continue
			}
			value := !negated
			*slot = &value
		}
	}
	if fact.RelayURL == "" {
		return RelayMonitorFact{}, false
	}
	return fact, true
}

// RecordMonitorFact stores one monitor's report, replacing that monitor's
// previous report for the relay wholesale (parameterized-replaceable
// semantics, guarded at the subscription layer by created_at — the store
// itself keeps the newest write; a late replay is the ingester's problem,
// the same division WantList ingestion uses).
func (v *NetworkView) RecordMonitorFact(fact RelayMonitorFact) {
	if fact.RelayURL == "" || fact.Monitor == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.monitorFacts == nil {
		v.monitorFacts = map[string]map[string]RelayMonitorFact{}
	}
	byMonitor := v.monitorFacts[fact.RelayURL]
	if byMonitor == nil {
		byMonitor = map[string]RelayMonitorFact{}
		v.monitorFacts[fact.RelayURL] = byMonitor
	}
	byMonitor[fact.Monitor] = fact
}

// RelayMonitorConsensus is what enough monitors agree on: each field is set
// only where the agreement rule was met. Zero values mean "not established"
// — a field no consensus exists for is never a negative fact.
type RelayMonitorConsensus struct {
	// Topics every agreeing monitor listed (union across agreeing pairs).
	Topics []string
	// RejectedKinds every agreeing monitor named — a kind is rejected only
	// when ≥2 monitors refuse it (or one trusted one does).
	RejectedKinds []int
	// PaymentRequired / AuthRequired: set when agreed.
	PaymentRequired bool
	AuthRequired    bool
}

// MonitorConsensus applies NIP-66's multi-source rule for relayID: a field
// is established when at least two independent monitors assert the same
// value for it, or when exactly one monitor does and that monitor passes
// the trust oracle's minTrust gate (the trusted-single-source exemption —
// the oracle is the same seam congestion notices use). A monitor's own
// 10166 announcement never counts as its own agreement, because nothing
// here reads 10166 at all.
func (v *NetworkView) MonitorConsensus(relayID string) (RelayMonitorConsensus, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	byMonitor := v.monitorFacts[relayID]
	if len(byMonitor) == 0 {
		return RelayMonitorConsensus{}, false
	}
	var out RelayMonitorConsensus
	// trustGate reports whether the single-assertion exemption applies to
	// this monitor. The oracle call happens under RLock — the congestion
	// path's own discipline (TrustOracle must not re-enter the view).
	trustGate := func(monitor string) bool {
		if v.trust == nil {
			return false // no oracle installed: no single-source trust
		}
		return v.trust.Trust(monitor) >= v.minTrust
	}
	agree := func(asserts func(RelayMonitorFact) bool) bool {
		n := 0
		asserters := make([]string, 0, len(byMonitor))
		for monitor, fact := range byMonitor {
			if asserts(fact) {
				n++
				asserters = append(asserters, monitor)
			}
		}
		if n >= 2 {
			return true
		}
		if n == 1 {
			return trustGate(asserters[0])
		}
		return false
	}
	out.PaymentRequired = agree(
		func(f RelayMonitorFact) bool { return f.PaymentRequired != nil && *f.PaymentRequired },
	)
	out.AuthRequired = agree(
		func(f RelayMonitorFact) bool { return f.AuthRequired != nil && *f.AuthRequired },
	)
	// Rejected kinds: kind refuses from ≥2 monitors (or 1 trusted).
	kindRefusals := map[int]int{}
	trustedRefusal := map[int]string{}
	for monitor, fact := range byMonitor {
		for _, k := range fact.RejectedKinds {
			kindRefusals[k]++
			trustedRefusal[k] = monitor
		}
	}
	for k, n := range kindRefusals {
		if n >= 2 || (n == 1 && trustGate(trustedRefusal[k])) {
			out.RejectedKinds = append(out.RejectedKinds, k)
		}
	}
	// Topics: the union of topics ≥2 monitors listed (or 1 trusted's).
	topicCount := map[string]int{}
	topicTrusted := map[string]string{}
	for monitor, fact := range byMonitor {
		for _, topic := range fact.Topics {
			if topicCount[topic] == 0 {
				topicTrusted[topic] = monitor
			}
			topicCount[topic]++
		}
	}
	for topic, n := range topicCount {
		if n >= 2 || (n == 1 && trustGate(topicTrusted[topic])) {
			out.Topics = append(out.Topics, topic)
		}
	}
	if len(out.RejectedKinds) == 0 && len(out.Topics) == 0 && !out.PaymentRequired && !out.AuthRequired {
		return RelayMonitorConsensus{}, false
	}
	return out, true
}

// RelayAcceptsKind reports whether relayID accepts kind: false only when
// monitor consensus has established a refusal for exactly this kind (the
// `k`-tag half of ticket 02 — "does this relay even accept our
// coordination kinds"). Unknown is accepting, never refusing.
func (v *NetworkView) RelayAcceptsKind(relayID string, kind int) bool {
	consensus, ok := v.MonitorConsensus(relayID)
	if !ok {
		return true
	}
	for _, k := range consensus.RejectedKinds {
		if k == kind {
			return false
		}
	}
	return true
}

// MonitorFactRelayIDs lists every relay some monitor has reported on,
// sorted for determinism — the map readout's ID-union member (ticket 05):
// a relay known only through monitor reports renders on the map.
func (v *NetworkView) MonitorFactRelayIDs() []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.monitorFacts))
	for id := range v.monitorFacts {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
