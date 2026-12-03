package network

import (
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Relay verdict notices (network-pooling ticket 04): one-hop, trust-gated,
// budgeted peer reports that a relay is dead or wiped content. These are
// the network facts that transfer between observers — reachability and
// retention, never latency — and they ride the congestion-notice
// discipline exactly: a verdict from a single reporter changes nothing
// until a second independent reporter agrees (K=2), a single healthy
// observation clears everything, and the reports expire on their own.

// KindRelayVerdict is the verdict notice's ephemeral kind — 21008, inside
// the coordination family's numeric neighborhood (21006 is the media
// plane's signal).
const KindRelayVerdict = 21008

// The verdict vocabulary. Deliberately three fixed strings, never
// free-form: a verdict is a planning fact, and an open vocabulary would
// make consensus (K=2 agreement) undecidable.
const (
	// VerdictDead is "this relay is unreachable for me" — reachability
	// transfers between observers even though latency never does.
	VerdictDead = "dead"
	// VerdictWipedContent is "the relay lost my recently-published notes"
	// (the canary's 3-strike, scoped to the reporter's own content) — a
	// retention-quality signal for peers planning to publish there.
	VerdictWipedContent = "wiped-content"
	// VerdictWipedIdentity is the same loss narrowed to identity kinds
	// (profile, relay list) — the canary's identity-miss shape.
	VerdictWipedIdentity = "wiped-identity"
)

// RelayVerdict is the wire payload: reporter (from the signature), relay,
// verdict, and when the condition began. Since is the reporter's own
// observation start, not a claim about the relay's history.
type RelayVerdict struct {
	From    string    `json:"from"`
	RelayID string    `json:"relay_id"`
	Verdict string    `json:"verdict"`
	Since   time.Time `json:"since"`
}

func (r RelayVerdict) ToNote(author social.Contact) Note {
	r.From = author.Node.Pubkey
	return eventNote(author, KindRelayVerdict, r)
}

func (r *RelayVerdict) stampFrom(pubkey string) { r.From = pubkey }

// ParseRelayVerdict decodes a verdict note. ok is false for wrong kind,
// malformed JSON, a missing relay, or an unknown verdict word — a verdict
// with a misspelled class is dropped, never guessed into a bucket.
func ParseRelayVerdict(note Note) (RelayVerdict, bool) {
	return parseEvent[RelayVerdict](note, KindRelayVerdict, func(r RelayVerdict) bool {
		switch r.Verdict {
		case VerdictDead, VerdictWipedContent, VerdictWipedIdentity:
			return r.RelayID != ""
		default:
			return false
		}
	})
}

// verdictReport is one reporter's stored verdict about one relay.
type verdictReport struct {
	verdict string
	since   time.Time
	at      time.Time // when this node received the report
}

// verdictReporters is how many independent reporters a verdict needs
// before it may influence a plan (ticket 04's K): two, the same
// "median over monitors, one can be wrong" rule NIP-66 prescribes for
// relay facts. A single trusted reporter is deliberately NOT enough —
// unlike a monitor fact, a verdict is a negative claim about a relay, and
// one grudge or one broken route to us must not be able to demote a relay
// other peers see as fine.
const verdictReporters = 2

// RelayVerdictTTL is how long one report counts: thirty days, the tag
// atlas's own retention horizon — a verdict older than that is no longer
// evidence about the relay today.
const RelayVerdictTTL = 30 * 24 * time.Hour

// RecordRelayVerdict folds one peer's report in: trust-gated (the
// congestion-notice seam — an untrusted sender's verdict is dropped
// whole), emission-budgeted for unknown senders, and TTL-stamped at
// receipt. One report never activates anything — activation is K=2
// agreement decided at read time (RelayVerdictActive), so a second
// reporter arriving later can complete the quorum and a disagreeing one
// cannot erase the first (both stay stored; verdicts are per-reporter).
func (v *NetworkView) RecordRelayVerdict(r RelayVerdict) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.trusted(r.From) {
		return false
	}
	if v.emission != nil && !v.emission.Allow(r.From, KindRelayVerdict, VerdictUnknown, EmissionBudgetCoordinationSignal) {
		return false
	}
	if v.relayVerdicts == nil {
		v.relayVerdicts = map[string]map[string]verdictReport{}
	}
	byReporter := v.relayVerdicts[r.RelayID]
	if byReporter == nil {
		byReporter = map[string]verdictReport{}
		v.relayVerdicts[r.RelayID] = byReporter
	}
	byReporter[r.From] = verdictReport{verdict: r.Verdict, since: r.Since, at: v.clock()}
	return true
}

// RelayVerdictActive reports whether verdict is established for relayID:
// at least verdictReporters distinct reporters asserted it within the TTL.
// The K is the whole defense — one report is an anecdote, two are a fact.
func (v *NetworkView) RelayVerdictActive(relayID, verdict string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.relayVerdictActiveLocked(relayID, verdict)
}

func (v *NetworkView) relayVerdictActiveLocked(relayID, verdict string) bool {
	now := v.clock()
	n := 0
	for _, report := range v.relayVerdicts[relayID] {
		if report.verdict == verdict && now.Sub(report.at) < RelayVerdictTTL {
			n++
			if n >= verdictReporters {
				return true
			}
		}
	}
	return false
}

// ClearRelayVerdict drops every stored report about relayID: the local
// canary's single healthy observation clears the relay, exactly the same
// one-hit-cures-all discipline the local wiped verdict carries. Called by
// the canary path when a relay that had been convicted answers clean.
func (v *NetworkView) ClearRelayVerdict(relayID string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.relayVerdicts, relayID)
}

// relayVerdictsSnapshot copies the verdict store for readouts (ticket 05):
// relay → reporter → verdict, so the map surface can show the evidence
// behind a demotion rather than just the demotion.
func (v *NetworkView) relayVerdictsSnapshot() map[string]map[string]RelayVerdict {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make(map[string]map[string]RelayVerdict, len(v.relayVerdicts))
	for relayID, byReporter := range v.relayVerdicts {
		row := make(map[string]RelayVerdict, len(byReporter))
		for reporter, report := range byReporter {
			row[reporter] = RelayVerdict{
				From: reporter, RelayID: relayID,
				Verdict: report.verdict, Since: report.since,
			}
		}
		out[relayID] = row
	}
	return out
}

// RelayVerdictEmissionGate bounds our own verdict notices: at most one per
// (relay, verdict) pair per gate window, the same daily shape the
// auto-signals and watermark use. A var, not a const, so tests shrink it
// before the healer is constructed (the WatermarkCadence rule).
var RelayVerdictEmissionGate = 24 * time.Hour

// emitRelayVerdict publishes one of this node's own verdicts — the canary's
// fresh wipe convictions — through the healer's queue, at most once per
// (relay, verdict) per RelayVerdictEmissionGate. The gate is checked and
// taken under the canary's lock (the verdict memory lives there), and a
// nil queue keeps the verdict local-only: the view's own bookkeeping never
// depends on the emission, the same rule every healer notice follows.
func (h *Healer) emitRelayVerdict(relayID, verdict string) {
	if h.queue == nil {
		return
	}
	h.canaryMu.Lock()
	key := relayID + "/" + verdict
	if last, ok := h.canary.verdictPublished[key]; ok && time.Since(last) < RelayVerdictEmissionGate {
		h.canaryMu.Unlock()
		return
	}
	h.canary.verdictPublished[key] = time.Now()
	h.canaryMu.Unlock()

	v := RelayVerdict{RelayID: relayID, Verdict: verdict, Since: time.Now()}
	if signed, ok := h.signEmit(v.ToNote(h.self)); ok {
		// Synchronous, deliberately: the verdict emission is
		// test-contracted (one notice per gate, asserted immediately
		// after TickCanary), and the gate bounds it to one per relay
		// per day — the tick-block risk a wedged hub carries is the
		// redeliverer's problem, not this one-note emission's.
		h.queue.Enqueue(signed)
	}
}

// RelayVerdictsSnapshot copies the verdict store — the map readout's
// evidence half (network-pooling ticket 05): relay → reporter → verdict.
func (v *NetworkView) RelayVerdictsSnapshot() map[string]map[string]RelayVerdict {
	return v.relayVerdictsSnapshot()
}
