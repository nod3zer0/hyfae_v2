package network

import (
	"sync"
	"time"
)

// PeerTier is why a direct-fetch candidate ranks where it does. The tiers are
// decades, not increments: a peer that has served us is a different *kind* of
// bet than a stranger, and no amount of strangeness-specific evidence is
// supposed to close that gap.
//
// The order of this const block is the order of preference, and peerTierTable
// below is the same order — the two must be edited together.
type PeerTier int

const (
	// PeerUnknown is a peer this node has never fetched from and does not
	// follow: still a legitimate direct target (it is connected, which is the
	// whole qualification), just not a preferred one.
	PeerUnknown PeerTier = iota
	// PeerFollows is a peer in our own follow graph — someone we already trust
	// with our subscription traffic, which is the reason to prefer them over a
	// stranger for a direct ask.
	PeerFollows
	// PeerServed is a peer that has answered one of this node's fetches inside
	// the usefulness window. Measured, not asserted: this is the only tier the
	// node has evidence for rather than an intention about.
	PeerServed
)

// tierInfo is one row of the ranking table: the name a decision path reports
// and the score that name is worth.
type tierInfo struct {
	name string
	base float64
}

// peerTierTable is the whole tier policy, as a table rather than a chain of
// ifs (relays-as-trackers spec, code shape rule 4). The bases are the budgets
// file's, ten apart, while measured credit saturates at UsefulnessCredit —
// eight — so history can reorder candidates *inside* a tier and never lift a
// stranger past a peer who has served us.
var peerTierTable = []tierInfo{
	PeerUnknown: {name: "unknown", base: 0},
	PeerFollows: {name: "follows", base: PeerTierFollows},
	PeerServed:  {name: "served", base: PeerTierServed},
}

// String is the reason a candidate was chosen, for the diagnostics that read a
// ranking decision rather than recomputing it.
func (t PeerTier) String() string {
	if int(t) < 0 || int(t) >= len(peerTierTable) {
		return "unknown"
	}
	return peerTierTable[t].name
}

// base is the tier's starting score, straight from the table. The bounds check
// is not a policy about unranked peers — every PeerID gets a tier from Tier
// above — it is the guard against a PeerTier value outside the const block,
// which would otherwise panic on the index inside a fetch path.
func (t PeerTier) base() float64 {
	if int(t) < 0 || int(t) >= len(peerTierTable) {
		return 0
	}
	return peerTierTable[t].base
}

// PeerRanker ranks peers for direct asks: whom should this node ask first when
// it can talk to a peer without going through a relay at all.
//
// Before this, SourceSelector.Score fell back to DefaultPeerScore — every
// connected peer equal, order decided by pubkey, with a "smarter logic later"
// comment on it (sourceselector.go). Later is now: the ledger already knows
// which peers answered our fetches, and a peer that has delivered is a better
// bet than one that has not (relays-as-trackers ticket 03, acceptance 3).
//
// Two inputs, deliberately: measured serving (the tiers' PeerServed) and the
// follow graph (PeerFollows). Serving is evidence about *this node's* wants, so
// it is what the score is anchored to; a follow is a claim about trust rather
// than about fetching, and sits a decade lower.
//
// The relationship to the contribution ledger is worth stating exactly, because
// the same fact has two decay curves in this codebase now. The ledger's own
// read (rendezvous.go's decay, contributionHalfLife = 7 days) is a
// *reputation*, and its week fits what a reputation is used for here: the number
// is written into the WoT self vector and gossiped, so a standing that moved
// every day would mean a re-publish and a neighbourhood-wide recalculation every
// day, and a node that was offline for a week would return to a wiped score.
// This ranker's reader is this node alone, picking which connected peer to ask
// first, and the cost of being wrong about that is one query round — so it can
// use the short horizon UsefulnessHalfLife (a day) and answer "who will answer me
// right now" instead. The two horizons differ because the cost of changing your
// mind differs, not because the two components disagree about the past: the
// ledger stays the durable store and a boot reads it back in (see Seed), and the
// ceiling in UsefulnessCredit is what keeps either curve from out-arguing the
// tier table.
//
// Nil is a usable ranker: every peer scores 0, which is DefaultPeerScore's
// answer, so a host that installs nothing behaves exactly as it did before this
// ranking existed.
type PeerRanker struct {
	mu     sync.Mutex
	served map[PeerID]tally
	// follows reports whether a peer is someone we follow. nil means the
	// ranker has no social input at all and every non-serving peer is unknown.
	follows func(PeerID) bool
	// now is the clock seam the tests drive.
	now func() time.Time
}

// NewPeerRanker returns a ranker that has measured nothing yet. follows may be
// nil (no follow graph), in which case ranking is serving-only.
func NewPeerRanker(follows func(PeerID) bool) *PeerRanker {
	return &PeerRanker{served: map[PeerID]tally{}, follows: follows, now: time.Now}
}

// RecordServed credits a peer with having served the named ids. It is the live
// half of the ledger's requester-side attribution: the composition root already
// receives this exact callback from Backfill.SetServedRecorder to write the
// durable row, and installs this one beside it.
//
// The unit of credit is a want filled, not a byte moved: len(ids) is what this
// node asked for and got, and UsefulnessCredit is the point where the question
// "does this peer deliver" has been answered.
func (r *PeerRanker) RecordServed(peer PeerID, ids []string) {
	if r == nil || peer == "" || len(ids) == 0 {
		return
	}
	r.fold(peer, len(ids), r.clock())
}

// Seed credits a peer with service learned after it happened — the boot path,
// where the durable ledger rows this node wrote in an earlier session are the
// only evidence there is. `served` is how many wants that row covered and `at`
// when.
//
// The stamp is kept rather than folded to now on purpose: a row from a month ago
// decays to nothing on the same clock as fresh evidence would, so a restart
// restores the ranking without resuscitating stale favour.
func (r *PeerRanker) Seed(peer PeerID, served int, at time.Time) {
	if r == nil || peer == "" || served <= 0 || at.IsZero() {
		return
	}
	r.fold(peer, served, at)
}

// fold is the shared arithmetic: decay what we already hold to the later of the
// two instants, add the new evidence undecayed at its own stamp, and saturate.
func (r *PeerRanker) fold(peer PeerID, served int, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.served == nil {
		r.served = make(map[PeerID]tally)
	}
	prev := r.served[peer]
	when := at
	if prev.at.After(when) {
		when = prev.at
	}
	credit := prev.creditAt(when) + float64(served)
	if credit > UsefulnessCredit {
		credit = UsefulnessCredit
	}
	r.served[peer] = tally{credit: credit, at: when}
}

// Tier is the peer's standing: served if it delivered recently, follows if we
// follow it, unknown otherwise. Note that "recently" is the same predicate the
// score uses — a peer whose credit has decayed out is unknown in both answers,
// so the reason a screen shows can never contradict the order the fetcher sees.
func (r *PeerRanker) Tier(peer PeerID) PeerTier {
	if r == nil {
		return PeerUnknown
	}
	if r.credit(peer) > 0 {
		return PeerServed
	}
	if r.follows != nil && r.follows(peer) {
		return PeerFollows
	}
	return PeerUnknown
}

// Score is the peer's rank, higher first: its tier's base plus whatever measured
// credit it still holds. This is the shape SourceSelector.Score takes.
func (r *PeerRanker) Score(peer PeerID) float64 {
	if r == nil {
		return 0
	}
	return r.Tier(peer).base() + r.credit(peer)
}

// Credit is the decayed serving tally by itself, without the tier base Score
// adds: how much this peer has delivered for us lately, saying nothing about
// whether we follow it.
//
// The separation is why this exists beside Score rather than being derived from
// it. Ticket 05's serving gate asks "has this peer ever served us", and a
// follow is our own intention rather than evidence about the peer — a policy
// that read Score would answer its own question with the very thing it is
// weighing. Score orders candidates for a fetch; Credit reports the evidence.
//
// Nil is 0: a host with no ranker installed reports no ledger evidence, which
// is the honest answer and lets the gate fall through to its other inputs.
func (r *PeerRanker) Credit(peer PeerID) float64 {
	if r == nil {
		return 0
	}
	return r.credit(peer)
}

// credit is the decayed serving tally, 0 once the evidence has aged out (and the
// entry is dropped at that point, the same way RelayRanker retires one).
func (r *PeerRanker) credit(peer PeerID) float64 {
	now := r.clock()
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.served[peer]
	if t.credit == 0 {
		return 0
	}
	credit := t.creditAt(now)
	if credit == 0 {
		delete(r.served, peer)
	}
	return credit
}

func (r *PeerRanker) clock() time.Time {
	if r.now == nil {
		return time.Now()
	}
	return r.now()
}
