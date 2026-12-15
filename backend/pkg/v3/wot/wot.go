package wot

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// ─── Evidence and the opinion view (ADR 0039) ─────────────────────────────────
//
// Trust is stored as Dirichlet evidence counts (r, w) per position, never
// as a score: writers only ever add testimony, and every read derives the
// subjective-logic opinion ⟨b, d, u⟩ at compute time (ticket 02; page
// references live in .scratch/subjective-logic/sources.md).

const (
	// PriorWeight is the non-informative prior weight W — forced to 2 for
	// binary domains so the vacuous opinion maps to the uniform Beta(1,1)
	// at base rate ½ (book pp.27-28; "value of choice", p.297).
	PriorWeight = 2.0
	// OverrideMass is the pseudo-evidence strength E of a manual trust
	// slider-set: one stated trust is worth four unit ratings — enough to
	// dominate a thin rating history, drowned by a thick one by
	// construction (cumulative fusion is count addition, Thm 12.2 p.227).
	OverrideMass = 4.0
	// BaseRate is the fixed base rate a for every opinion (map.md
	// decision 4): per-tag priors are future work, explicitly.
	BaseRate = 0.5
)

// Evidence is one position's accumulated testimony: R units positive,
// W units negative (the wrong-side letter W colliding with the prior
// weight is the book's own notation — r/s in ch.3, here w for "wrong" to
// keep the two distinct in prose). Mass is what decays and what fusion
// adds; the lean is what the projected probability approaches.
type Evidence struct {
	R float64 `json:"r"`
	W float64 `json:"w"`
}

// FromLean converts a directional quality judgment into evidence. The
// distance from neutral measures confidence: 0.5 is abstention and carries
// no evidence, 1 and 0 are fully positive and negative. [mass] scales that
// directional evidence without paying both sides for a neutral judgment.
func FromLean(lean, mass float64) Evidence {
	if lean < 0 {
		lean = 0
	}
	if lean > 1 {
		lean = 1
	}
	if lean < 0.5 {
		return Evidence{W: (1 - 2*lean) * mass}
	}
	return Evidence{R: (2*lean - 1) * mass}
}

// Mass is the total testimony behind the position. Mass 0 is honest
// absence; halving the mass is what forgetting does.
func (e Evidence) Mass() float64 { return e.R + e.W }

// Opinion derives the binomial opinion ⟨b, d, u⟩ under the fixed prior:
// b = r/(r+w+W), d = w/(r+w+W), u = W/(r+w+W) — Def 3.3, Eq 3.11, p.28.
func (e Evidence) Opinion() (b, d, u float64) {
	den := e.Mass() + PriorWeight
	return e.R / den, e.W / den, PriorWeight / den
}

// P is the projected probability b + a·u with the fixed base rate —
// the single scalar read every ranker and threshold consumes. P of an
// absent (zero-mass) position is exactly the base rate ½; only u
// distinguishes it from a genuinely balanced history (the sentence
// ticket 02 buys).
func (e Evidence) P() float64 {
	return (e.R + BaseRate*PriorWeight) / (e.Mass() + PriorWeight)
}

// Add fuses two independent bodies of testimony: count addition —
// Theorem 12.2, p.227.
func (e Evidence) Add(o Evidence) Evidence { return Evidence{R: e.R + o.R, W: e.W + o.W} }

// Scale multiplies both counts — decay (λ < 1) and dependence
// discounting both act on mass, never on the derived opinion.
func (e Evidence) Scale(k float64) Evidence { return Evidence{R: e.R * k, W: e.W * k} }

// ─── Forgetting (ticket 08) ───────────────────────────────────────────────────
//
// Evidence fades: a cell's mass (both counts) is scaled by
// 2^(−days/half-life), whole days only (SL §16.5's aging decay — the
// ticket-01 parameter table, sources.md §2, defines λ_d = 2^(−1/180)
// per day; sub-day smoothness buys nothing a trust graph can feel).
// Storage never holds rolling sums at two scales: every cell carries
// the stamp of the last write, reads decay lazily from that stamp, and
// a write first decays the stored aggregate to now, adds the new
// testimony, and restamps — exactly equivalent to decaying every
// historical row (λ^(d1+d2) = λ^d1·λ^d2 holds for the day-floored
// ages because each horizon is a whole number of days), which the
// decay test proves numerically.

// HalfLifeDays is the evidence half-life in days from ticket 01's
// parameter table (sources.md §2): after 180 days testimony carries
// half its weight; P relaxes back toward the base rate as uncertainty
// grows. Exported and fixed (not per-engine) because the rating
// module's recompute sites decay per-row aggregates offline — outside
// any engine — and the two must agree exactly, or the stored cells and
// the SQL-side sums would describe different histories.
const HalfLifeDays = 180.0

// DecayFactor is the forgetting multiplier 2^(−age/half-life) for
// testimony stamped at materializedAt and read at now, clamped at 1 —
// clock skew ages evidence by zero, never amplifies it. Aging is
// day-granular: the factor steps on whole days since the stamp, not on
// seconds — sources.md §2's λ_d = 2^(−1/180) is per-day by definition,
// and a trust horizon that never needs sub-day precision must not
// drift on every wall-clock tick (lazy readings at sub-second spacing
// would otherwise fight every exact-value pin in the test suites).
// Callers that walk per-row masses directly (the rating module's
// alignment pooling) read the factor rather than round-tripping
// through Decayed.
func DecayFactor(materializedAt, now time.Time) float64 {
	age := now.Sub(materializedAt)
	if age <= 0 {
		return 1
	}
	return math.Pow(2, -math.Floor(age.Hours()/24)/HalfLifeDays)
}

// Decayed returns ev with its mass scaled by the forgetting multiplier
// from materializedAt to now. The lean never moves — decay acts on
// mass alone, so a forgetting opinion relaxes toward the vacuous
// opinion (P → a, u → 1) without ever flipping sides.
func Decayed(ev Evidence, materializedAt, now time.Time) Evidence {
	if ev.R == 0 && ev.W == 0 {
		return ev
	}
	return ev.Scale(DecayFactor(materializedAt, now))
}

// StampedEvidence is one persisted self-vector cell with the stamp
// forgetting decays from (ticket 08). A cell with no stamp — one
// written by a build predating this column — reads as stamped at
// materializedAt zero: it has been decaying ever since, which is the
// honest reading of legacy scalar data, and practically it retires
// itself long before anyone reruns the backfill.
type StampedEvidence struct {
	Tag            string
	Target         string
	Ev             Evidence
	MaterializedAt time.Time
}

// Config controls the pruning threshold and ingestion gatekeeping.
//
// Scoring is trust-discounted cumulative fusion (ticket 03):
//
//	E[a] = t[a]  +  Σₙ discount(t[n], M[n][a])
//
//	t       = selfVector  — the local user's direct evidence (1-D sparse)
//	M       = peerMatrix  — gossip from the network         (2-D sparse)
//
// Each reporting peer's evidence is discounted by the owner's trust
// opinion of that peer (Def 14.6, p.256 — belief and disbelief mass
// shrink toward uncertainty as trust drops) and the discounted bodies
// fuse by count addition (Thm 12.2, p.227); the node's own evidence
// counts at face value alongside. There is deliberately no blend weight:
// the old W1/W2/W3 constants were the weighted-average formula's
// scalar patch — with fusion the own-vs-referred split falls out of the
// evidence masses, and boundedness the old [0, W2·W3] clamp bought is
// structural: discounting never inflates a count (u′ ≥ bT·u ⇒ r′ ≤ r)
// and a fused opinion's P is always in [0,1]. More independent trusted
// witnesses of the same opinion now *raise* its mass — that is the
// point of fusion, not a sybil backdoor: only owner-trusted peers
// contribute at all (whose word is in the room is unchanged, ADR 0028).
type Config struct {
	Threshold       float64 // edges below this mass are pruned on write (e.g. 0.1)
	IngestThreshold float64 // sender score below this → bulk payload rejected
}

// DefaultConfig returns sensible starting values.
func DefaultConfig() Config {
	return Config{
		Threshold:       0.1,
		IngestThreshold: 0.1,
	}
}

// ScoredNode pairs a node ID with its computed score.
type ScoredNode struct {
	ID    string
	Score float64
}

// PeerCell is one gossiped trust cell plus the freshness bookkeeping
// stamps-on-the-wire give every receiver (trust-share-slices). Ev is the
// sender's raw aggregate as of their own last write — never pre-decayed
// by the sender, because the receiver ages every cell itself from
// Stamp, and a pre-decayed value would decay twice over. LastSeen is
// when this receiver last heard the cell in any event from its sender —
// the GC backstop's clock, distinct from Stamp: a stable opinion the
// sender keeps re-enumerating is old-stamped but recently-heard, and
// only silence kills it. Sender is whose testimony the cell carries —
// persisted rows and store loads keep it, so a flat cell list is the
// one shape every layer speaks.
type PeerCell struct {
	Sender   string
	Tag      string
	Target   string
	Ev       Evidence
	Stamp    time.Time
	LastSeen time.Time
}

// ScoredOpinion is the materialised read of one position: the projected
// probability P every ranker consumes, plus the uncertainty u of the
// fused evidence behind it — own testimony and discounted peer testimony
// alike (ticket 03), so a peer-only position reports its real u, not a
// placeholder 1.
type ScoredOpinion struct {
	P float64
	U float64
}

// WoTEngine is a generic, single-axis peer-report scoring engine.
//
// Instantiate one engine per scoring axis, e.g.:
//
//	trustGraph   := NewWoTEngine(cfg)
//	qualityGraph := NewWoTEngine(cfg)
//
// Peer contributions are materialised only when RecalculateScores is
// called explicitly, and every read folds in the owner's own evidence
// decayed to that read's moment (ticket 08: forgetting is a read-time
// view, never a stored rewrite) — so reads stay O(1) with exactly one
// power-law evaluation per returned cell.
type WoTEngine struct {
	mu     sync.RWMutex
	config Config

	// selfVector[tag][targetID] = accumulated evidence (r, w).
	// The local user's direct ratings. Only this node writes here.
	selfVector map[string]map[string]Evidence

	// peerMatrix[tag][senderID][targetID] = the sender's cell: their raw
	// aggregate as of their own last write, plus the stamps gossip now
	// carries (trust-share-slices). Network gossip written by
	// MergePeerCells after passing gatekeeping.
	peerMatrix map[string]map[string]map[string]PeerCell

	// scores[tag][nodeID] = materialised read — populated by RecalculateScores.
	// selfStamp[tag][targetID] = the write-time stamp forgetting decays
	// selfVector cells from (ticket 08). Peer cells carry their own
	// stamps on the wire now (trust-share-slices), so both halves age
	// the same way: lazily, from the stamp, at every read and at
	// RecalculateScores.
	selfStamp map[string]map[string]time.Time

	// peerParts[tag][nodeID] = materialised discounted-peer testimony
	// with SELF'S OWN cell deliberately left out. Self evidence decays
	// with wall-clock time (ticket 08) and must be folded in lazily at
	// every read; caching only the parts that never age keeps every
	// read at current-time exactness without re-fusing the network.
	// Populated by RecalculateScores.
	peerParts map[string]map[string]Evidence

	// structuralAxis[pubkey] = the structural facts and the stamp they
	// were recorded at (moderation-standing ticket 02). Written only by
	// SetStructuralFacts from the local first-seen record — no graph
	// input, no opinion path ever writes here (the one-directional
	// coupling, ADR 0055 section 1: opinion never writes structure).
	// Reads decay lazily from the stamp, like every derived quantity.
	structuralAxis map[string]structuralFacts

	// now is the engine's clock — injectable so decay acceptance tests
	// (and the hyfsim's accelerated clock, ticket 11) can advance time
	// without touching wall time. Set before first use, never
	// concurrently with a running reader — same caveat as the rating
	// module's TrustShareDebounce seam.
	now func() time.Time
}

// NewWoTEngine constructs an engine with the given configuration.
func NewWoTEngine(cfg Config) *WoTEngine {
	return &WoTEngine{
		config:         cfg,
		selfVector:     make(map[string]map[string]Evidence),
		peerMatrix:     make(map[string]map[string]map[string]PeerCell),
		selfStamp:      make(map[string]map[string]time.Time),
		peerParts:      make(map[string]map[string]Evidence),
		structuralAxis: make(map[string]structuralFacts),
		now:            time.Now,
	}
}

// SetNow swaps the engine's clock — the time seam decay tests and the
// hyfsim need (ticket 08's acceptance). Set before first use, as the
// field doc requires.
func (e *WoTEngine) SetNow(clk func() time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = clk
}

// ─── Self vector (local user's own ratings) ───────────────────────────────────

// SetSelf sets the local user's direct evidence for targetID under tag.
// Positions with negligible mass (below Config.Threshold testimony units)
// are pruned — that is honest absence, never a lying zero. Distrust is
// real data and never prunes: a w-heavy position has full mass. The
// caller has already decayed-and-added any prior mass (GetSelfEvidence
// hands writers the decayed-to-now view for exactly that), so the write
// stamps the cell now — the moment forgetting continues from (ticket
// 08). No recalculation is triggered; reads fold the cell in decayed.
func (e *WoTEngine) SetSelf(tag, targetID string, ev Evidence) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setSelfStamped(tag, targetID, ev, e.now())
}

// setSelfStamped is the SetSelf semantics with an explicit stamp — the
// store cold path (Rehydrate) carries persisted stamps it must not
// lose, or every restart would restart forgetting. Must be called with
// e.mu held.
func (e *WoTEngine) setSelfStamped(tag, targetID string, ev Evidence, at time.Time) {
	if _, ok := e.selfVector[tag]; !ok {
		e.selfVector[tag] = make(map[string]Evidence)
		e.selfStamp[tag] = make(map[string]time.Time)
	}
	if ev.Mass() < e.config.Threshold {
		delete(e.selfVector[tag], targetID)
		delete(e.selfStamp[tag], targetID)
	} else {
		e.selfVector[tag][targetID] = ev
		e.selfStamp[tag][targetID] = at
	}
}

// RemoveSelf removes the local user's direct score for targetID under tag.
func (e *WoTEngine) RemoveSelf(tag, targetID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if v, ok := e.selfVector[tag]; ok {
		delete(v, targetID)
	}
	if s, ok := e.selfStamp[tag]; ok {
		delete(s, targetID)
	}
}

// decayedSelfLocked returns the cell's evidence decayed from its write
// stamp to now (ticket 08), pruned out of existence when the aged mass
// fell below Config.Threshold — the same honest absence SetSelf enforces
// for unsalvageably thin writes, read-side. A stamp present at mass
// above the threshold never goes missing in-engine; Rehydrate persists
// it. Must be called with e.mu held.
func (e *WoTEngine) decayedSelfLocked(tag, targetID string, now time.Time) (Evidence, bool) {
	ev, ok := e.selfVector[tag][targetID]
	if !ok {
		return Evidence{}, false
	}
	if at, stamped := e.selfStamp[tag][targetID]; stamped {
		ev = Decayed(ev, at, now)
	}
	if ev.Mass() < e.config.Threshold {
		return Evidence{}, false
	}
	return ev, true
}

// GetSelfEvidence returns this node's own direct evidence for (tag,
// targetID), decayed from its write stamp to now — the write-side read
// mutation paths need (the dispute penalty scales self testimony, never
// the fused score, which mixes in peer testimony and must stay
// read-only). The decayed view is what makes every accumulate-write
// under ticket 08's discipline automatic: read decayed → add the new
// testimony → SetSelf restamps, exactly equivalent to decaying every
// historical row.
func (e *WoTEngine) GetSelfEvidence(tag, targetID string) (Evidence, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.decayedSelfLocked(tag, targetID, e.now())
}

// ─── Peer matrix (network gossip) ─────────────────────────────────────────────

// MergePeerCells ingests gossip cells (trust-share-slices): merge-only,
// never a replacement. Cells carry their Sender; the payload is grouped
// by sender and each sender's group is gated separately — the sender's
// materialised score must be >= Config.IngestThreshold in at least one
// tag, else that sender's cells are silently discarded. Each cell
// upserts by stamp arbitration — an incoming cell wins on a strictly
// newer Stamp, or an equal Stamp with more mass (the sender
// re-broadcasting the same cell later in a refresh decays nothing, so
// equal-stamp-smaller-mass is the same testimony seen later and must
// not regress the stored one). LastSeen is adopted unconditionally: the
// sender re-asserted the cell, which is what the GC backstop measures,
// independent of any value change. Cells below Config.Threshold raw
// mass are skipped — the same prune the row-building ingest always
// applied.
//
// Returns true when every sender group passed the gate (cells were
// merged); false when any group was declined. No recalculation is
// triggered — call RecalculateScores() separately; the rating module
// batches the call after a whole payload lands. Persisted rows arbitrate
// identically in SQL (SavePeerCells' upsert), so a cell whose value lost
// arbitration here still gets its last_seen recorded — the sender did
// re-assert it, and the GC backstop must see that even across a restart.
func (e *WoTEngine) MergePeerCells(cells []PeerCell) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	acceptedAny := false
	bySender := make(map[string][]PeerCell)
	for _, cell := range cells {
		bySender[cell.Sender] = append(bySender[cell.Sender], cell)
	}
	for senderID, group := range bySender {
		if !e.isSenderTrusted(senderID) {
			continue
		}
		acceptedAny = true
		for _, cell := range group {
			if cell.Ev.Mass() < e.config.Threshold {
				continue
			}
			row, ok := e.peerMatrix[cell.Tag]
			if !ok {
				row = make(map[string]map[string]PeerCell)
				e.peerMatrix[cell.Tag] = row
			}
			cellsByTarget, had := row[senderID]
			if !had {
				cellsByTarget = make(map[string]PeerCell)
			}
			cur, ok := cellsByTarget[cell.Target]
			if ok {
				newer := cell.Stamp.After(cur.Stamp)
				equalFresher := cell.Stamp.Equal(cur.Stamp) && cell.Ev.Mass() > cur.Ev.Mass()
				if !newer && !equalFresher {
					// Stale or regressing value: keep the stored counts and
					// stamp, but the cell WAS heard — adopt LastSeen.
					cur.LastSeen = cell.LastSeen
					cellsByTarget[cell.Target] = cur
					row[senderID] = cellsByTarget
					continue
				}
			}
			cellsByTarget[cell.Target] = cell
			row[senderID] = cellsByTarget
		}
	}
	return acceptedAny
}

// CompletePeerRefresh is the GC half of the trust-share-slices ingest:
// after a sender's refresh sequence assembles verified-complete, every
// cell of that sender's matrix not named in keep is retracted — the
// sender enumerated what it still holds, and omissions are retracts.
// keep maps tag → set of target ids the pass carried. Returns the cells
// it dropped, so the caller that owns persistence can delete them too —
// an in-memory-only retraction would resurrect on the next restart.
// Decayed-below-threshold cells vanish from the sender's enumeration and
// GC identically — no special case. A pass that failed its chunk-
// integrity check must never reach here (the assembler owns that check);
// nothing in the engine re-verifies it.
func (e *WoTEngine) CompletePeerRefresh(senderID string, keep map[string]map[string]struct{}) []PeerCell {
	e.mu.Lock()
	defer e.mu.Unlock()

	var dropped []PeerCell
	for tag, row := range e.peerMatrix {
		cells, ok := row[senderID]
		if !ok {
			continue
		}
		kept := keep[tag]
		for target, cell := range cells {
			if _, ok := kept[target]; ok {
				continue
			}
			delete(cells, target)
			dropped = append(dropped, cell)
		}
		if len(cells) == 0 {
			delete(row, senderID)
		}
	}
	return dropped
}

// PrunePeerCellsBefore is the GC backstop: a cell this receiver has not
// heard in any event from its sender since cutoff dies, sender reachable
// or not. The primary retraction mechanism is CompletePeerRefresh; this
// only bounds how long a cell can outlive a sender gone silent entirely
// (TrustCellGCDays). Returns the cells it dropped, for the same
// persistence reason CompletePeerRefresh does.
func (e *WoTEngine) PrunePeerCellsBefore(cutoff time.Time) []PeerCell {
	e.mu.Lock()
	defer e.mu.Unlock()

	var dropped []PeerCell
	for tag, row := range e.peerMatrix {
		for senderID, cells := range row {
			for target, cell := range cells {
				if cell.LastSeen.Before(cutoff) {
					delete(cells, target)
					dropped = append(dropped, cell)
				}
			}
			if len(cells) == 0 {
				delete(row, senderID)
			}
		}
		if len(row) == 0 {
			delete(e.peerMatrix, tag)
		}
	}
	return dropped
}

// isSenderTrusted returns true if the sender should be allowed to write to the
// peer matrix. Must be called with e.mu held.
//
// Check order:
//  1. IngestThreshold == 0 → accept unconditionally (open network mode).
//  2. Materialised score cache — the primary signal after RecalculateScores.
//  3. selfVector fallback — the owner explicitly trusts this sender,
//     cache or no cache (a never-recalculated entry must not gate its
//     owner's word out).
func (e *WoTEngine) isSenderTrusted(senderID string) bool {
	if e.config.IngestThreshold <= 0 {
		return true
	}
	now := e.now()
	for tag := range e.allTagsLocked() {
		if ev, ok := e.fusedEvidenceLocked(tag, senderID, now); ok && ev.P() >= e.config.IngestThreshold {
			return true
		}
	}
	return false
}

// allTagsLocked lists every tag either data source knows. Must be
// called with e.mu held.
func (e *WoTEngine) allTagsLocked() map[string]struct{} {
	tags := make(map[string]struct{}, len(e.selfVector)+len(e.peerMatrix))
	for tag := range e.selfVector {
		tags[tag] = struct{}{}
	}
	for tag := range e.peerMatrix {
		tags[tag] = struct{}{}
	}
	return tags
}

// fusedEvidenceLocked composes the read-time view of (tag, node): the
// materialised discounted-peer testimony plus the owner's own cell
// decayed to now (ticket 08). found=false means absence in both halves
// — a cell decayed under the threshold, never a lying zero. Must be
// called with e.mu held.
func (e *WoTEngine) fusedEvidenceLocked(tag, nodeID string, now time.Time) (Evidence, bool) {
	peers, hasPeers := e.peerParts[tag][nodeID]
	self, hasSelf := e.decayedSelfLocked(tag, nodeID, now)
	if !hasPeers && !hasSelf {
		return Evidence{}, false
	}
	return self.Add(peers), true
}

// ─── Scoring ──────────────────────────────────────────────────────────────────

// RecalculateScores rematerialises the discounted-peer cache for every
// known tag — the only parts of the fused view that never age on their
// own (ticket 08 leaves the owner's self evidence to the read-time
// decay fold).
//
// Uses the fusion formula documented on Config.
//
// Complexity per tag: O(|t| · avg_out_degree_of_peers) — only existing edges
// are visited; no N×N dense matrix is ever constructed.
//
// This is the only method that updates the cache; it is safe to call from a
// debounce timer or a manual API trigger.
func (e *WoTEngine) RecalculateScores() {
	e.mu.Lock()
	defer e.mu.Unlock()

	newParts := make(map[string]map[string]Evidence, len(e.selfVector)+len(e.peerMatrix))
	for tag := range e.allTagsLocked() {
		newParts[tag] = e.computeTag(tag)
	}
	e.peerParts = newParts
}

// computeTag materialises the discounted-PEER half of one tag's fused
// view (ticket 03; formula on Config); the owner's own cell never
// enters this cache, so forgetting can fold it in decayed at every read
// (ticket 08) rather than being frozen at recalc time. The trust
// opinion each discount reads, though, decays with everything else —
// folding self evidence at face value INTO a peer's discount weight
// would let stale trust over-credit stale referrals forever. Must be
// called with e.mu held.
//
// Peer cells decay by their own stamps now (trust-share-slices): the
// wire carries the sender's raw aggregate at their last write, so the
// same lazy decay folds both halves of the fused view. The materialised
// cache still freezes at recalc time — the same day-rollover drift the
// explain sheet documents, healed by the next recalc, which every
// accepted share triggers.
func (e *WoTEngine) computeTag(tag string) map[string]Evidence {
	M := e.peerMatrix[tag]
	now := e.now()

	// Every owner-trusted peer's report, decayed to now from the
	// sender's stamp, discounted by the owner's (decayed) trust opinion
	// of that peer, fused by count addition. Iterates only the peers
	// the owner trusts (sparse t), then their outgoing edges (sparse M
	// rows) — never touches the full N×N space, and never iterates a
	// second hop: M rows are the senders' own self vectors, so a node
	// carried only through a peer's own fused read simply isn't in any
	// row here.
	fused := make(map[string]Evidence, len(e.selfVector[tag]))
	for peerID := range e.selfVector[tag] {
		trust, ok := e.decayedSelfLocked(tag, peerID, now)
		if !ok {
			continue
		}
		peerRow, ok := M[peerID]
		if !ok {
			continue
		}
		for nodeID, cell := range peerRow {
			reported := Decayed(cell.Ev, cell.Stamp, now)
			fused[nodeID] = fused[nodeID].Add(Discount(trust, reported))
		}
	}
	return fused
}

// Discount is Def 14.6's uncertainty-favouring trust discounting (p.256)
// in evidence space: a peer the owner holds trust opinion ⟨bT, dT, uT⟩
// about reports ⟨b, d, u⟩ and contributes
//
//	b′ = bT·b,  d′ = bT·d,  u′ = dT + uT + bT·u
//
// which converts back to counts r′ = W·b′/u′, w′ = W·d′/u′ (the inverse
// of Eq 3.11 under the shared prior W = 2) so fusing is count addition.
// A peer the owner has no trust in (bT = 0) contributes exactly nothing.
// The u′ = 0 corner is unreachable from finite counts (uT, u > 0
// always), but guarded for completeness. Exported: moderation's label
// tally and both vote modules' foreign-vote accrual discount incoming
// testimony the same way (ticket 05).
func Discount(trust, reported Evidence) Evidence {
	bT, dT, uT := trust.Opinion()
	return DiscountOpinion(bT, dT, uT, reported)
}

// DiscountOpinion is Discount for a trust position held as an opinion
// ⟨bT, dT, uT⟩ rather than stored counts — callers whose trust view is
// composed in opinion space (the module's fused GetOpinion reads:
// b = P − a·u recovers b exactly under the engine's base rate) have no
// unique counts to hand. Same Def 14.6 arithmetic.
func DiscountOpinion(bT, dT, uT float64, reported Evidence) Evidence {
	b, d, u := reported.Opinion()
	bp := bT * b
	dp := bT * d
	up := dT + uT + bT*u
	if up <= 0 {
		return Evidence{}
	}
	return Evidence{R: PriorWeight * bp / up, W: PriorWeight * dp / up}
}

// ─── Read API ─────────────────────────────────────────────────────────────────
//
// Every read folds the owner's own evidence in decayed to the read's
// moment (ticket 08), so two reads of an untouched graph correctly
// drift apart in time — that is forgetting, not a cache miss.

// tagScoresLocked materialises one tag's read view: every node either
// half of the fusion knows, with the self half decayed to now. Must be
// called with e.mu held.
func (e *WoTEngine) tagScoresLocked(tag string, now time.Time) map[string]ScoredOpinion {
	peers := e.peerParts[tag]
	out := make(map[string]ScoredOpinion, len(peers)+len(e.selfVector[tag]))
	for nodeID := range peers {
		ev, _ := e.fusedEvidenceLocked(tag, nodeID, now)
		_, _, u := ev.Opinion()
		out[nodeID] = ScoredOpinion{P: ev.P(), U: u}
	}
	for nodeID := range e.selfVector[tag] {
		ev, ok := e.fusedEvidenceLocked(tag, nodeID, now)
		if !ok {
			continue // decayed under the threshold — honest absence
		}
		_, _, u := ev.Opinion()
		out[nodeID] = ScoredOpinion{P: ev.P(), U: u}
	}
	return out
}

// GetFeedScores returns a copy of the tag's projected probabilities:
// discounted-peer testimony from the materialised cache fused with the
// owner's own evidence decayed to now. Empty if nothing is known under
// the tag.
func (e *WoTEngine) GetFeedScores(tag string) map[string]float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()

	scores := e.tagScoresLocked(tag, e.now())
	out := make(map[string]float64, len(scores))
	for id, so := range scores {
		out[id] = so.P
	}
	return out
}

// GetScore returns the projected probability P for a single node under
// a tag (same fold as GetFeedScores). The second return value is false
// if the node has no position for that tag.
func (e *WoTEngine) GetScore(tag, nodeID string) (float64, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	ev, found := e.fusedEvidenceLocked(tag, nodeID, e.now())
	if !found {
		return 0, false
	}
	return ev.P(), true
}

// GetOpinion is the full-triple read the confidence displays and
// u-thresholds need (ticket 02's acceptance): the projected probability,
// plus the uncertainty of the evidence behind it. u = 1 is full
// uncertainty — either no direct evidence (a peer-carried position,
// until ticket 03's fused u) or a single thin data point. Absent means
// absent: found=false, and only u distinguishes a balanced history from
// an empty one (both project to the base rate). Ticket 08: a node whose
// only evidence decayed under the prune threshold reads as absent, not
// as barely-there.
func (e *WoTEngine) GetOpinion(tag, nodeID string) (p, u float64, found bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// The point read: this node's fused evidence only. The old shape
	// built the WHOLE tag's score map (a full tagScoresLocked walk)
	// to answer one node — O(N_tag) of decay folds and map inserts
	// per read, on the wasm tier seconds of the single connection
	// per screen. The per-node fold below is byte-for-byte the same
	// arithmetic tagScoresLocked runs for this entry (its loop body
	// IS fusedEvidenceLocked), so the answers are identical; only the
	// neighbors' wasted work is gone.
	ev, found := e.fusedEvidenceLocked(tag, nodeID, e.now())
	if !found {
		return 0, 0, false
	}
	_, _, u = ev.Opinion()
	return ev.P(), u, true
}

// ─── Explain read (the trust-breakdown sheet's backend) ──────────────────────
//
// Everything above this section reads LOSSY-ON-PURPOSE caches: peerParts
// collapsed every reporting sender into one summed cell when
// RecalculateScores last ran. A sheet that wants to say "these people said
// that, at these weights" needs the per-sender rows, so this read re-walks
// the matrix. The walk is exact on the same whole day: fusion is count
// addition, the discount weights come from the same decayedSelfLocked gate
// computeTag uses (wot.go computeTag), and decay is whole-day-floored, so
// own + Σ discounted rows == the fused total GetScore reports. Across a day
// rollover the split and the materialised cache drift apart until the next
// RecalculateScores — the cache froze yesterday's decay while this read
// uses today's. That drift is a property of the cache, not of the split;
// the split never recomputes the cache.

// ExplainRow is one reporting peer's path into a fused position.
type ExplainRow struct {
	// SenderID is the raw peer identity; naming belongs to the caller
	// (the rating module returns pubkeys through, per the
	// friendAgreements precedent).
	SenderID string `json:"senderId"`
	// TrustP/TrustU are the OWNERS decayed trust opinion of the sender —
	// the discount weight the reported evidence was multiplied by.
	TrustP float64 `json:"trustP"`
	TrustU float64 `json:"trustU"`
	// Reported is the sender's own testimony decayed to this read's
	// moment from the stamp the wire carried (trust-share-slices); the
	// raw aggregate behind it is the cell the sender last wrote.
	Reported Evidence `json:"reported"`
	// Discounted is the body that actually reached the fused pot:
	// Discount(trust, reported). Zero mass is a real row — the sender
	// spoke, and the owner's trust in them muted it to nothing, which is
	// information the sheet owes the reader either way.
	Discounted Evidence `json:"discounted"`
}

// Explain is the full decomposition of one fused position.
type Explain struct {
	// Own is the owner's evidence decayed to the read moment; Mass 0
	// means the position is carried by peers alone.
	Own Evidence `json:"own"`
	// Peers is every gated sender row, ordered deterministically: by
	// discounted mass descending, ties by SenderID.
	Peers []ExplainRow `json:"peers"`
	// Fused is Own + Σ Discounted — the read-time fused total, plus its
	// projections (the same fold GetScore feeds, so the sheet's badge and
	// the feed's badge are one number).
	Fused  Evidence `json:"fused"`
	FusedP float64  `json:"fusedP"`
	FusedU float64  `json:"fusedU"`
}

// ExplainScore decomposes the fused position of one (tag, nodeID). A
// caller whose badge must compare equal to GetScore across a day rollover
// RecalculateScores first (the materialised cache freezes the weights of
// its own day; the rating module's explain op recalcs before reading).
// The second return value is false when neither the owner nor any gated
// peer has anything to say — absent means absent, never a lying zero
// opinion (the GetOpinion rule, applied to the whole sheet's purpose).
func (e *WoTEngine) ExplainScore(tag, nodeID string) (Explain, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	now := e.now()
	own, hasSelf := e.decayedSelfLocked(tag, nodeID, now)
	fused := own

	peers := make([]ExplainRow, 0, len(e.peerMatrix[tag]))
	for senderID, row := range e.peerMatrix[tag] {
		cell, ok := row[nodeID]
		if !ok {
			continue
		}
		// computeTag's gate, read-side: a sender the owner holds no
		// above-threshold trust cell for — under this tag — contributes
		// nothing, whatever their gossip says.
		trust, ok := e.decayedSelfLocked(tag, senderID, now)
		if !ok {
			continue
		}
		reported := Decayed(cell.Ev, cell.Stamp, now)
		discounted := Discount(trust, reported)
		_, _, trustU := trust.Opinion()
		peers = append(peers, ExplainRow{
			SenderID:   senderID,
			TrustP:     trust.P(),
			TrustU:     trustU,
			Reported:   reported,
			Discounted: discounted,
		})
		fused = fused.Add(discounted)
	}
	if !hasSelf && len(peers) == 0 {
		return Explain{}, false
	}
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].Discounted.Mass() != peers[j].Discounted.Mass() {
			return peers[i].Discounted.Mass() > peers[j].Discounted.Mass()
		}
		return peers[i].SenderID < peers[j].SenderID
	})

	_, _, u := fused.Opinion()
	return Explain{
		Own:    own,
		Peers:  peers,
		Fused:  fused,
		FusedP: fused.P(),
		FusedU: u,
	}, true
}

// FeedItem represents a single item in a feed: who posted it and under which tag.
type FeedItem struct {
	NodeID string
	Tag    string
}

// ScoreFeedItems scores a list of feed items using the materialised cache and
// returns them sorted by descending score. Items with no cached score receive 0.
// This is the primary ranking function for a heterogeneous feed.
func (e *WoTEngine) ScoreFeedItems(items []FeedItem) []ScoredNode {
	e.mu.RLock()
	defer e.mu.RUnlock()

	now := e.now()
	perTag := make(map[string]map[string]ScoredOpinion)
	scored := make([]ScoredNode, len(items))
	for i, item := range items {
		tagScores, ok := perTag[item.Tag]
		if !ok {
			tagScores = e.tagScoresLocked(item.Tag, now)
			perTag[item.Tag] = tagScores
		}
		scored[i] = ScoredNode{ID: item.NodeID, Score: tagScores[item.NodeID].P}
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		return scored[i].ID < scored[j].ID
	})
	return scored
}

// GetRankedFeed returns all scored nodes for tag sorted by descending score.
// Ties are broken alphabetically by ID for deterministic output.
func (e *WoTEngine) GetRankedFeed(tag string) []ScoredNode {
	scores := e.GetFeedScores(tag)
	ranked := make([]ScoredNode, 0, len(scores))
	for id, score := range scores {
		ranked = append(ranked, ScoredNode{ID: id, Score: score})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].Score != ranked[j].Score {
			return ranked[i].Score > ranked[j].Score
		}
		return ranked[i].ID < ranked[j].ID
	})
	return ranked
}

// Known reports whether nodeID is anywhere in this node's trust graph:
// a target of the self vector, a target some ingested peer reported on,
// or an ingested peer themselves (a sender of a trust share). This is
// the feed builder's in-graph test (main-functions ticket 04): an
// unrated post from an in-graph author earns benefit of the doubt —
// shown so it gets rated — while a stranger's path to visibility is the
// discovery ring, not the tag feed's composition. Absent means absent,
// never a lying zero.
func (e *WoTEngine) Known(nodeID string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, targets := range e.selfVector {
		if _, ok := targets[nodeID]; ok {
			return true
		}
	}
	for _, senders := range e.peerMatrix {
		if _, ok := senders[nodeID]; ok {
			return true
		}
		for _, targets := range senders {
			if _, ok := targets[nodeID]; ok {
				return true
			}
		}
	}
	return false
}

// PeerTrustIn averages every peer's reported score for targetID under
// tag, over the peers whose public share passed this node's emission
// allowance and whose cells MergePeerCells admitted. This is the inbound
// view the own-profile radar renders: "how the people who share their
// trust with me rate me, per tag". Self's own self-vector scores
// never appear here; a target nobody reported on is simply absent from
// every row, not zero.
func (e *WoTEngine) PeerTrustIn(tag, targetID string) (float64, int) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	now := e.now()
	sum, n := 0.0, 0
	for _, row := range e.peerMatrix[tag] {
		if cell, ok := row[targetID]; ok {
			sum += Decayed(cell.Ev, cell.Stamp, now).P()
			n++
		}
	}
	if n == 0 {
		return 0, 0
	}
	return sum / float64(n), n
}

// PeerTagsFor lists every tag at least one ingested peer has reported a
// score for targetID under — the axis set for the own-profile radar,
// derived from the data rather than assumed.
func (e *WoTEngine) PeerTagsFor(targetID string) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	tags := make([]string, 0, len(e.peerMatrix))
	for tag, senders := range e.peerMatrix {
		for _, targets := range senders {
			if _, ok := targets[targetID]; ok {
				tags = append(tags, tag)
				break
			}
		}
	}
	sort.Strings(tags)
	return tags
}

// ─── Rehydration ───────────────────────────────────────────────────────────────

// Expertise is the functional-expertise axis's reserved tag prefix
// (main-functions ticket 05): a global axis lives at
// "fn:<axis>" (e.g. fn:contribution) and a per-tag offset at
// "fn:<axis>:<tag>" (e.g. fn:some-axis:golang — contribution itself
// never has one, serving being a node-level behavior). The WoT
// engine is the instance, the tag is the axis — any number of
// expertise axes ride the existing 2-hop recalculation, MergePeerCells
// gossip cells, and gatekeeping with zero schema change. Ticket
// 02's flag / flag:<value> axes are grandfathered as the pattern's
// first instance (kept as-is, no rename) and ARE moderation's
// instance of the pattern — there is no separate fn:moderation.
const Expertise = "fn:"

// AxisContribution names the contribution axis (ticket 05's schema
// frame: an axis is a tag under the reserved prefix). Moderation
// expertise has no separate fn: axis — ticket 02's grandfathered
// flag / flag:<value> axes ARE its instance of the pattern.
const AxisContribution = "contribution"

// ExpertiseTags names an expertise axis's global and per-tag
// position in the engine's tag space.
func ExpertiseTags(axis, tag string) (global, perTag string) {
	return Expertise + axis, Expertise + axis + ":" + tag
}

// AxisStructure names the structural axis (moderation-standing ticket
// 02, ADR 0055 section 1): not an opinion about behavior but a
// structural fact derived from the local first-seen record — earliest
// observation, continuous presence, kind diversity. Nothing on the wire
// carries it (recomputable locally, which is what makes it honest under
// ADR 0049), and it takes no graph input: if who-trusts-whom fed
// structure, a follow ring IS its own graph position and the axis is as
// fakeable as the opinions it rigidifies.
const AxisStructure = "structure"

// StructuralHalfLifeDays is the structure axis's evidence half-life in
// days — year-scale, per ADR 0055 section 1's slow decay for the
// structural axis (vs the opinion axes' 180 days at HalfLifeDays).
// Longevity is the axis's whole point: a tenure signal that halves
// twice a year stops measuring longevity. Constants live in one config
// place (ADR 0039); this is that place for the axis's decay.
const StructuralHalfLifeDays = 365.0

// StructuralEstablishedMass is the decayed-r threshold above which a
// pubkey's structural standing reads established (the carrier rule,
// ticket 03, consumes this read). Below it the key is thin: high u, the
// benefit of the doubt posture of ADR 0043's permissive membership.
const StructuralEstablishedMass = 1.0

// structuralFactor is the structure axis's forgetting multiplier, day-
// floored like DecayFactor but over the year-scale half-life. Whole-day
// aging for the same reason the opinion axes decay that way: a trust
// horizon that never needs sub-day precision must not drift on every
// wall-clock tick.
func structuralFactor(stampedAt, now time.Time) float64 {
	age := now.Sub(stampedAt)
	if age <= 0 {
		return 1
	}
	return math.Pow(2, -math.Floor(age.Hours()/24)/StructuralHalfLifeDays)
}

// structuralFacts is one pubkey's entry in the structural axis: the
// first-seen record's facts plus the stamp they were last recorded at.
// The stamp ages the derived evidence lazily at read, the same shape as
// decayedSelfLocked — storage never holds rolling sums at two scales.
type structuralFacts struct {
	firstSeen time.Time
	lastSeen  time.Time
	kindCount int
	stampedAt time.Time
}

// SetStructuralFacts stores a pubkey's structural facts from the local
// first-seen record (moderation-standing ticket 01's repository is the
// only intended caller). The conversion is r-ONLY: presence tenure,
// presence fraction, and kind diversity mint positive testimony, and
// nothing here — or anywhere on the axis — accepts a w, because a
// negative structural fact would let opinion write structure (ADR 0055
// section 1: a mislabeling campaign could then strip a real newcomer's
// structural standing — a troll weapon). No graph input: the method
// takes only first-seen facts, never follows or trust-shares. The stamp
// is the record's last-seen: the axis decays from when presence was
// last observed, so "went quiet" is decay's job.
//
// Re-observation of the same pubkey updates last_seen and restamps —
// the monotonic merge lives in the repository; here the latest caller's
// view simply replaces the stored facts, and a restamp to a newer
// last_seen is exactly what continuous presence means.
func (e *WoTEngine) SetStructuralFacts(pubkey string, firstSeen, lastSeen time.Time, kindCount int) {
	if firstSeen.After(lastSeen) {
		firstSeen = lastSeen
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.structuralAxis[pubkey] = structuralFacts{
		firstSeen: firstSeen,
		lastSeen:  lastSeen,
		kindCount: kindCount,
		stampedAt: lastSeen,
	}
}

// structuralEvidenceLocked converts the stored facts into the axis's
// r-only evidence, decayed from the stamp to now. Tenure and presence
// fraction and kind diversity each contribute bounded mass: tenure
// years scaled to the unit horizon, continuity (the fraction of the
// tenure span the key was actually observed across) as a multiplier,
// and a bounded per-kind bonus for diversity. Mass is capped at 2 —
// a decade of continuous presence on every kind must saturate, never
// grow unbounded with observation count. Must be called with e.mu held.
func (e *WoTEngine) structuralEvidenceLocked(f structuralFacts, now time.Time) Evidence {
	tenureDays := now.Sub(f.firstSeen).Hours() / 24
	if tenureDays < 0 {
		tenureDays = 0
	}
	// Tenure: one testimony unit per half-year of observed presence,
	// saturated at the 2-mass cap.
	tenure := math.Min(tenureDays/182.5, 2.0)
	// Presence fraction: how continuous presence was across the tenure
	// span — a key seen once a year ago and never since has tenure but
	// no continuity, and the decay from the stale stamp already pushed
	// its mass down; the fraction keeps the lean honest for keys with a
	// fresh last_seen but a sparse history.
	span := f.lastSeen.Sub(f.firstSeen)
	continuity := 1.0
	if span > 0 {
		// A single observation (span 0) counts as fully continuous over
		// its instant; longer spans measure observation spread against it.
		continuity = math.Min(float64(f.kindCount)/1.0, 1.0)
	}
	// Kind diversity: each additional distinct observed kind past the
	// first adds a bounded bonus, but only as tenure earns it — a
	// fresh key that bought every kind in one day must still read
	// thin, or kind diversity alone would be the cheapest thing to
	// fake. Diversity matures with the tenure fraction.
	tenureFraction := math.Min(tenureDays/182.5, 1.0)
	diversity := math.Min(float64(f.kindCount-1)*0.1, 0.5) * tenureFraction
	r := math.Min((tenure*continuity)+diversity, 2.0)
	if r <= 0 {
		return Evidence{}
	}
	return Evidence{R: r}.Scale(structuralFactor(f.stampedAt, now))
}

// StructuralEvidence returns the pubkey's decayed structural evidence —
// the r-only mass the structural axis carries at now. Absent means
// absent: a pubkey never observed locally reads as full uncertainty,
// never as a lying zero.
func (e *WoTEngine) StructuralEvidence(pubkey string) (Evidence, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	f, ok := e.structuralAxis[pubkey]
	if !ok {
		return Evidence{}, false
	}
	ev := e.structuralEvidenceLocked(f, e.now())
	// A fresh key whose only mass is a single observation sits below
	// the prune threshold: honest absence, the same posture
	// decayedSelfLocked applies to thin opinion cells — u=1 vacuous,
	// never a lying sliver of b.
	if ev.Mass() < e.config.Threshold {
		return Evidence{}, false
	}
	return ev, true
}

// StructuralOpinion derives the structural axis's opinion triple for a
// pubkey: b from the r-only evidence, d always zero (no negative
// structural evidence exists), u from the vacuous prior weight.
func (e *WoTEngine) StructuralOpinion(pubkey string) (b, u float64, found bool) {
	ev, ok := e.StructuralEvidence(pubkey)
	if !ok {
		return 0, 1, false
	}
	b, _, u = ev.Opinion()
	return b, u, true
}

// StructuralStanding reads the thin/established threshold the
// structure-scaled carrier rule (ticket 03) consumes: established when
// the decayed structural r mass reaches StructuralEstablishedMass,
// thin otherwise. Thin is the ADR 0043 posture — a fresh key reads thin
// regardless of how many follows it bought, because follows are graph
// input and the axis takes none.
func (e *WoTEngine) StructuralStanding(pubkey string) (established bool, evidence Evidence) {
	ev, ok := e.StructuralEvidence(pubkey)
	if !ok {
		return false, Evidence{}
	}
	return ev.R >= StructuralEstablishedMass, ev
}

// Blend is the Bayesian-shrinkage combination of an expertise axis's
// global score and its per-tag offset (ticket 05's answer 2):
// specific evidence wins when it exists, the global prior carries as
// per-tag evidence thins — the same shape as moderation's
// graph-distance benefit of the doubt. weight ∈ [0,1] is how much
// the per-tag evidence counts once present; below it the global
// score carries alone. Absent per-tag evidence returns the global
// score's presence and value unchanged.
func Blend(global float64, globalFound bool, perTag float64, perTagFound bool, weight float64) (float64, bool) {
	if !globalFound && !perTagFound {
		return 0, false
	}
	if !perTagFound {
		return global, true
	}
	if !globalFound {
		return perTag, true
	}
	return weight*perTag + (1-weight)*global, true
}

// ExpertiseScore reads nodeID's expertise-axis score at the
// engine's current materialisation, blending the axis's global and
// per-tag positions per Blend. Absent means absent — neither the
// global nor the per-tag position holds an opinion.
func (e *WoTEngine) ExpertiseScore(axis, tag, nodeID string) (float64, bool) {
	globalTag, perTagTag := ExpertiseTags(axis, tag)
	global, gOK := e.GetScore(globalTag, nodeID)
	perTag, pOK := e.GetScore(perTagTag, nodeID)
	return Blend(global, gOK, perTag, pOK, 0.7)
}

// Rehydrate rebuilds a fully materialised engine from a persisted trust
// graph: the self vector and peer matrix are loaded, then scores are
// recomputed in the same order rating's own Provision established
// (materialise direct trust before ingesting peers, since
// MergePeerCells' gatekeeping reads the score cache). Rating itself keeps
// its in-Provision copy for performance; this is the cold path — the
// topic module re-reads the trust graph per candidates call so a direct-
// trust change takes effect on the very next read.
func Rehydrate(ctx context.Context, store WoTStore) (*WoTEngine, error) {
	e := NewWoTEngine(DefaultConfig())
	if store == nil {
		return e, nil
	}
	stamped, err := store.LoadSelfVectorStamped(ctx)
	if err != nil {
		return nil, fmt.Errorf("wot: load self vector: %w", err)
	}
	e.mu.Lock()
	for _, cell := range stamped {
		e.setSelfStamped(cell.Tag, cell.Target, cell.Ev, cell.MaterializedAt)
	}
	e.mu.Unlock()
	// No recalculation here: MergePeerCells below unconditionally
	// runs the (only) full RecalculateScores, and computeTag walks
	// every tag in allTagsLocked — self-only tags included — so this
	// intermediate pass's output is dead the moment the second runs.
	// On the wasm tier each recalc is a full-graph discount walk on
	// the single thread; paying two at every boot was half the cold
	// path's cost for nothing.

	cells, err := store.LoadPeerCells(ctx)
	if err != nil {
		return nil, fmt.Errorf("wot: load peer cells: %w", err)
	}
	// Cells carry their sender, so one gated merge covers the whole
	// stored matrix; stamps ride the cells, so a restart loses no aging —
	// and no last-seen, which is what keeps the GC backstop honest
	// across restarts instead of silently resurrecting every cell's
	// freshness.
	e.MergePeerCells(cells)
	e.RecalculateScores()
	return e, nil
}

// OverallScore returns the signaler's highest score across every tag —
// "overall trust" for consumers that have no tag context, per ADR
// 0008/0009's rule that per-tag trust is primary but an overall read is
// available where the trust graph has no tag granularity for the
// question being asked. Zero when nothing is known.
func (e *WoTEngine) OverallScore(nodeID string) float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	now := e.now()
	best := 0.0
	for tag := range e.allTagsLocked() {
		if so := e.tagScoresLocked(tag, now)[nodeID]; so.P > best {
			best = so.P
		}
	}
	return best
}

// OverallOpinion is OverallScore's found-preserving twin: the same highest
// projection across every tag, plus whether any tag holds a live position on
// this node at all.
//
// The extra bool is the whole reason it exists next to a method that already
// answers the value. OverallScore's zero is two different facts wearing one
// number — a node nobody ever rated, and a node whose only evidence decayed
// under the prune threshold (tagScoresLocked's "honest absence") — which a
// ranker can live with, since both sink to the bottom, and a gate cannot,
// since one is "no evidence either way" and the other is a judgement. A
// consumer that has to keep those apart reads this one; GetOpinion's own
// contract ("only u distinguishes a balanced history from an empty one") is
// why found here means a live position exists rather than the name appearing
// somewhere in the graph, which is Known's question.
func (e *WoTEngine) OverallOpinion(nodeID string) (float64, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	now := e.now()
	best, found := 0.0, false
	for tag := range e.allTagsLocked() {
		so, ok := e.tagScoresLocked(tag, now)[nodeID]
		if !ok {
			continue
		}
		if !found || so.P > best {
			best, found = so.P, true
		}
	}
	return best, found
}

// WoTStore is the persistence half wot.Rehydrate reads: the two halves
// the rating module already persists (repository.WoTRepository satisfies
// it). Declared here rather than importing repository so wot stays
// dependency-free of the storage layer.
type WoTStore interface {
	// LoadSelfVectorStamped returns every persisted self-vector cell
	// with the stamp forgetting decays it from (ticket 08) — the cold
	// path cannot rebuild cells without their stamps, or each restart
	// would reset aging to zero.
	LoadSelfVectorStamped(ctx context.Context) ([]StampedEvidence, error)
	// LoadPeerCells returns every persisted gossip cell — sender, stamps
	// and last-seen ride along — so the cold path rebuilds the aging and
	// the GC backstop clocks exactly.
	LoadPeerCells(ctx context.Context) ([]PeerCell, error)
}
