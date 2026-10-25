package wot

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// ─── Evidence and the opinion view (ADR 0038) ─────────────────────────────────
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

// FromLean builds mass units of evidence leaning lean ∈ [0,1] positive —
// one rating of quality q is FromLean(q, 1); a manual override of t is
// FromLean(t, OverrideMass). Lean is clamped to [0,1].
func FromLean(lean, mass float64) Evidence {
	if lean < 0 {
		lean = 0
	}
	if lean > 1 {
		lean = 1
	}
	return Evidence{R: lean * mass, W: (1 - lean) * mass}
}

// FromQualitySummary converts a ratings table's (average quality, sample
// count) summary into evidence: each of the n samples contributed q to r
// and (1−q) to w (sources.md §2: one evidence unit per rating), so the
// whole history is r = avg·n, w = n−r. Recomputing from the summary —
// rather than accumulating per rating — keeps a re-rated post honest:
// the table holds one row per post, so the sum can never double-count.
func FromQualitySummary(avg float64, n int) Evidence {
	if n <= 0 {
		return Evidence{}
	}
	r := avg * float64(n)
	mass := float64(n)
	if r < 0 {
		r = 0
	}
	if r > mass {
		r = mass
	}
	return Evidence{R: r, W: mass - r}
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

// BulkUpdate is a sender's reported evidence for one tag — the wire
// carries (r, w) counts, never a score (ADR 0038: the receiver must see
// the sender's certainty, which a projected probability has already
// collapsed away; ticket 03's discounting reads it).
type BulkUpdate = map[string]Evidence

// ScoredOpinion is the materialised read of one position: the projected
// probability P every ranker consumes, plus the uncertainty u of the
// fused evidence behind it — own testimony and discounted peer testimony
// alike (ticket 03), so a peer-only position reports its real u, not a
// placeholder 1.
type ScoredOpinion struct {
	P float64
	U float64
}

// WoTEngine is a generic, single-axis 2-hop scoring engine.
//
// Instantiate one engine per scoring axis, e.g.:
//
//	trustGraph   := NewWoTEngine(cfg)
//	qualityGraph := NewWoTEngine(cfg)
//
// Scores are materialised only when RecalculateScores is called explicitly,
// making GetFeedScores an O(1) cache read with zero computation on every call.
type WoTEngine struct {
	mu     sync.RWMutex
	config Config

	// selfVector[tag][targetID] = accumulated evidence (r, w).
	// The local user's direct ratings. Only this node writes here.
	selfVector map[string]map[string]Evidence

	// peerMatrix[tag][senderID][targetID] = sender-reported evidence.
	// Network gossip written by IngestBulk after passing gatekeeping.
	peerMatrix map[string]map[string]map[string]Evidence

	// scores[tag][nodeID] = materialised read — populated by RecalculateScores.
	scores map[string]map[string]ScoredOpinion
}

// NewWoTEngine constructs an engine with the given configuration.
func NewWoTEngine(cfg Config) *WoTEngine {
	return &WoTEngine{
		config:     cfg,
		selfVector: make(map[string]map[string]Evidence),
		peerMatrix: make(map[string]map[string]map[string]Evidence),
		scores:     make(map[string]map[string]ScoredOpinion),
	}
}

// ─── Self vector (local user's own ratings) ───────────────────────────────────

// SetSelf sets the local user's direct evidence for targetID under tag.
// Positions with negligible mass (below Config.Threshold testimony units)
// are pruned — that is honest absence, never a lying zero. Distrust is
// real data and never prunes: a w-heavy position has full mass. No
// recalculation is triggered; call RecalculateScores() when ready.
func (e *WoTEngine) SetSelf(tag, targetID string, ev Evidence) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, ok := e.selfVector[tag]; !ok {
		e.selfVector[tag] = make(map[string]Evidence)
	}
	if ev.Mass() < e.config.Threshold {
		delete(e.selfVector[tag], targetID)
	} else {
		e.selfVector[tag][targetID] = ev
	}
}

// RemoveSelf removes the local user's direct score for targetID under tag.
func (e *WoTEngine) RemoveSelf(tag, targetID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if v, ok := e.selfVector[tag]; ok {
		delete(v, targetID)
	}
}

// GetSelfEvidence returns this node's own direct evidence for (tag,
// targetID) — the write-side read mutation paths need (the dispute
// penalty scales self testimony, never the fused score, which mixes in
// peer testimony and must stay read-only).
func (e *WoTEngine) GetSelfEvidence(tag, targetID string) (Evidence, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	ev, ok := e.selfVector[tag][targetID]
	return ev, ok
}

// ─── Peer matrix (network gossip) ─────────────────────────────────────────────

// IngestBulk processes a trust payload from senderID — always a full
// current snapshot of the sender's opinions for each included tag, never
// an incremental diff (this is what "bulk" means here: the wire mechanism
// this exists for, ADR 0009's "own-opinion broadcast," always sends the
// sender's entire self vector). Accordingly, each included tag's row for
// senderID is REPLACED wholesale, not merged into: a target present in a
// previous payload but absent from this one has been retracted by the
// sender and must not linger. A tag omitted from updates entirely is left
// untouched — if a sender's every rating in some tag has been retracted,
// nothing here can distinguish "no news" from "everything revoked" for
// that tag, since an empty/absent tag key looks the same either way; that
// narrower edge case is a known residual gap, not attempted here.
//
// Gatekeeping: the sender's materialised score must be >= Config.IngestThreshold
// in at least one tag, otherwise the entire payload is silently discarded and
// false is returned.
//
// Batching: all accepted updates are written to the peer matrix in one pass
// without triggering recalculation — call RecalculateScores() separately.
//
// updates: tag → targetID → reported evidence (r, w)
func (e *WoTEngine) IngestBulk(senderID string, updates map[string]BulkUpdate) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.isSenderTrusted(senderID) {
		return false
	}

	for tag, targets := range updates {
		if _, ok := e.peerMatrix[tag]; !ok {
			e.peerMatrix[tag] = make(map[string]map[string]Evidence)
		}
		row := make(map[string]Evidence, len(targets))
		for targetID, ev := range targets {
			if ev.Mass() >= e.config.Threshold {
				row[targetID] = ev
			}
		}
		e.peerMatrix[tag][senderID] = row
	}
	return true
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
	for _, tagScores := range e.scores {
		if so, ok := tagScores[senderID]; ok && so.P >= e.config.IngestThreshold {
			return true
		}
	}
	// Fallback: owner explicitly trusts this sender in selfVector.
	for _, tagVec := range e.selfVector {
		if ev, ok := tagVec[senderID]; ok && ev.P() >= e.config.IngestThreshold {
			return true
		}
	}
	return false
}

// ─── Scoring ──────────────────────────────────────────────────────────────────

// RecalculateScores rematerialises the score cache for every known tag.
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

	// Union of all known tags across both data sources.
	tags := make(map[string]struct{}, len(e.selfVector)+len(e.peerMatrix))
	for tag := range e.selfVector {
		tags[tag] = struct{}{}
	}
	for tag := range e.peerMatrix {
		tags[tag] = struct{}{}
	}

	newScores := make(map[string]map[string]ScoredOpinion, len(tags))
	for tag := range tags {
		newScores[tag] = e.computeTag(tag)
	}
	e.scores = newScores
}

// computeTag computes the fused projected-probability vector for one tag
// (ticket 03; formula on Config). Must be called with e.mu held for
// writing.
func (e *WoTEngine) computeTag(tag string) map[string]ScoredOpinion {
	t := e.selfVector[tag]
	M := e.peerMatrix[tag]

	// Own evidence counts at face value; then every owner-trusted peer's
	// report, discounted by the owner's trust opinion of that peer, fuses
	// in by count addition. Iterates only the peers the owner trusts
	// (sparse t), then their outgoing edges (sparse M rows) — never
	// touches the full N×N space, and never iterates a second hop: M
	// rows are the senders' own self vectors, so a node carried only
	// through a peer's own fused read simply isn't in any row here.
	fused := make(map[string]Evidence, len(t))
	for nodeID, ev := range t {
		fused[nodeID] = ev
	}
	for peerID, trust := range t {
		peerRow, ok := M[peerID]
		if !ok {
			continue
		}
		for nodeID, reported := range peerRow {
			fused[nodeID] = fused[nodeID].Add(Discount(trust, reported))
		}
	}

	result := make(map[string]ScoredOpinion, len(fused))
	for nodeID, ev := range fused {
		_, _, u := ev.Opinion()
		result[nodeID] = ScoredOpinion{P: ev.P(), U: u}
	}
	return result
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

// GetFeedScores returns a copy of the materialised projected probabilities
// for tag. O(1) cache read.
// Returns an empty map if RecalculateScores has never been called for this tag.
func (e *WoTEngine) GetFeedScores(tag string) map[string]float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()

	src, ok := e.scores[tag]
	if !ok {
		return map[string]float64{}
	}
	out := make(map[string]float64, len(src))
	for id, so := range src {
		out[id] = so.P
	}
	return out
}

// GetScore returns the materialised projected probability P for a single
// node under a tag. The second return value is false if the node has no
// position for that tag.
func (e *WoTEngine) GetScore(tag, nodeID string) (float64, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if tagScores, ok := e.scores[tag]; ok {
		so, found := tagScores[nodeID]
		return so.P, found
	}
	return 0, false
}

// GetOpinion is the full-triple read the confidence displays and
// u-thresholds need (ticket 02's acceptance): the projected probability,
// plus the uncertainty of the evidence behind it. u = 1 is full
// uncertainty — either no direct evidence (a peer-carried position,
// until ticket 03's fused u) or a single thin data point. Absent means
// absent: found=false, and only u distinguishes a balanced history from
// an empty one (both project to the base rate).
func (e *WoTEngine) GetOpinion(tag, nodeID string) (p, u float64, found bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if tagScores, ok := e.scores[tag]; ok {
		so, found := tagScores[nodeID]
		return so.P, so.U, found
	}
	return 0, 0, false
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

	scored := make([]ScoredNode, len(items))
	for i, item := range items {
		var s float64
		if tagScores, ok := e.scores[item.Tag]; ok {
			s = tagScores[item.NodeID].P
		}
		scored[i] = ScoredNode{ID: item.NodeID, Score: s}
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
// tag, over the peers whose friendship this node has already honored by
// ingesting their vectors (IngestBulk's gatekeeping wrote only accepted
// friends' rows — see ingestTrustShare's sender check). This is the
// inbound view the own-profile radar renders: "how the people who share
// their trust with me rate me, per tag". Self's own self-vector scores
// never appear here; a target nobody reported on is simply absent from
// every row, not zero.
func (e *WoTEngine) PeerTrustIn(tag, targetID string) (float64, int) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	sum, n := 0.0, 0
	for _, row := range e.peerMatrix[tag] {
		if ev, ok := row[targetID]; ok {
			sum += ev.P()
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
// expertise axes ride the existing 2-hop recalculation, IngestBulk
// gossip snapshots, and gatekeeping with zero schema change. Ticket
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
// IngestBulk's gatekeeping reads the score cache). Rating itself keeps
// its in-Provision copy for performance; this is the cold path — the
// topic module re-reads the trust graph per candidates call so a revoked
// friendship takes effect on the very next read.
func Rehydrate(ctx context.Context, store WoTStore) (*WoTEngine, error) {
	e := NewWoTEngine(DefaultConfig())
	if store == nil {
		return e, nil
	}
	selfVector, err := store.LoadSelfVector(ctx)
	if err != nil {
		return nil, fmt.Errorf("wot: load self vector: %w", err)
	}
	for tag, targets := range selfVector {
		for target, ev := range targets {
			e.SetSelf(tag, target, ev)
		}
	}
	e.RecalculateScores()

	peerMatrix, err := store.LoadPeerMatrix(ctx)
	if err != nil {
		return nil, fmt.Errorf("wot: load peer matrix: %w", err)
	}
	// Reshape tag->sender->target into IngestBulk's own
	// sender->tag->target shape.
	bySender := make(map[string]map[string]BulkUpdate)
	for tag, senders := range peerMatrix {
		for sender, targets := range senders {
			if bySender[sender] == nil {
				bySender[sender] = make(map[string]BulkUpdate)
			}
			bySender[sender][tag] = targets
		}
	}
	for sender, updates := range bySender {
		e.IngestBulk(sender, updates)
	}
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
	best := 0.0
	for _, tagScores := range e.scores {
		if so := tagScores[nodeID]; so.P > best {
			best = so.P
		}
	}
	return best
}

// WoTStore is the persistence half wot.Rehydrate reads: the two halves
// the rating module already persists (repository.WoTRepository satisfies
// it). Declared here rather than importing repository so wot stays
// dependency-free of the storage layer.
type WoTStore interface {
	LoadSelfVector(ctx context.Context) (map[string]map[string]Evidence, error)
	LoadPeerMatrix(ctx context.Context) (map[string]map[string]map[string]Evidence, error)
}
