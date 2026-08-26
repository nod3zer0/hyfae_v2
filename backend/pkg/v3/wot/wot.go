package wot

import (
	"sort"
	"sync"
)

// Config controls the weights, pruning threshold, and ingestion gatekeeping.
//
// Formula:  S[a] = W1·t[a]  +  W2·W3·Σₙ( t[n]·M[n][a] )
//
//   t       = selfVector  — the local user's direct ratings (1-D sparse)
//   M       = peerMatrix  — gossip from the network        (2-D sparse)
type Config struct {
	W1              float64 // weight applied to direct scores in selfVector
	W2              float64 // weight applied to the transitive sum
	W3              float64 // per-hop weight multiplied inside the sum
	Threshold       float64 // edges below this are pruned on write (e.g. 0.1)
	IngestThreshold float64 // sender score below this → bulk payload rejected
}

// DefaultConfig returns sensible starting weights.
func DefaultConfig() Config {
	return Config{
		W1:              1.0,
		W2:              0.5,
		W3:              0.5,
		Threshold:       0.1,
		IngestThreshold: 0.1,
	}
}

// ScoredNode pairs a node ID with its computed score.
type ScoredNode struct {
	ID    string
	Score float64
}

// BulkUpdate is a sender's assertions for one tag: targetID → score.
type BulkUpdate = map[string]float64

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

	// selfVector[tag][targetID] = score ∈ [0,1]
	// The local user's direct ratings. Only this node writes here.
	selfVector map[string]map[string]float64

	// peerMatrix[tag][senderID][targetID] = score ∈ [0,1]
	// Network gossip written by IngestBulk after passing gatekeeping.
	peerMatrix map[string]map[string]map[string]float64

	// scores[tag][nodeID] = materialised score — populated by RecalculateScores.
	scores map[string]map[string]float64
}

// NewWoTEngine constructs an engine with the given configuration.
func NewWoTEngine(cfg Config) *WoTEngine {
	return &WoTEngine{
		config:     cfg,
		selfVector: make(map[string]map[string]float64),
		peerMatrix: make(map[string]map[string]map[string]float64),
		scores:     make(map[string]map[string]float64),
	}
}

// ─── Self vector (local user's own ratings) ───────────────────────────────────

// SetSelf sets the local user's direct score for targetID under tag.
// Edges below Config.Threshold are pruned. No recalculation is triggered;
// call RecalculateScores() when ready to materialise.
func (e *WoTEngine) SetSelf(tag, targetID string, score float64) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, ok := e.selfVector[tag]; !ok {
		e.selfVector[tag] = make(map[string]float64)
	}
	if score < e.config.Threshold {
		delete(e.selfVector[tag], targetID)
	} else {
		e.selfVector[tag][targetID] = score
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

// ─── Peer matrix (network gossip) ─────────────────────────────────────────────

// IngestBulk processes a trust payload from senderID.
//
// Gatekeeping: the sender's materialised score must be >= Config.IngestThreshold
// in at least one tag, otherwise the entire payload is silently discarded and
// false is returned.
//
// Batching: all accepted updates are written to the peer matrix in one pass
// without triggering recalculation — call RecalculateScores() separately.
//
// updates: tag → targetID → score ∈ [0,1]
func (e *WoTEngine) IngestBulk(senderID string, updates map[string]BulkUpdate) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.isSenderTrusted(senderID) {
		return false
	}

	for tag, targets := range updates {
		if _, ok := e.peerMatrix[tag]; !ok {
			e.peerMatrix[tag] = make(map[string]map[string]float64)
		}
		if _, ok := e.peerMatrix[tag][senderID]; !ok {
			e.peerMatrix[tag][senderID] = make(map[string]float64)
		}
		for targetID, score := range targets {
			if score < e.config.Threshold {
				delete(e.peerMatrix[tag][senderID], targetID)
			} else {
				e.peerMatrix[tag][senderID][targetID] = score
			}
		}
	}
	return true
}

// isSenderTrusted returns true if the sender should be allowed to write to the
// peer matrix. Must be called with e.mu held.
//
// Check order:
//  1. IngestThreshold == 0 → accept unconditionally (open network mode).
//  2. Materialised score cache — the primary signal after RecalculateScores.
//  3. selfVector fallback — covers the case where W1=0 means peers never
//     appear in the score cache even though the owner explicitly trusts them.
func (e *WoTEngine) isSenderTrusted(senderID string) bool {
	if e.config.IngestThreshold <= 0 {
		return true
	}
	for _, tagScores := range e.scores {
		if score, ok := tagScores[senderID]; ok && score >= e.config.IngestThreshold {
			return true
		}
	}
	// Fallback: owner explicitly trusts this sender in selfVector.
	for _, tagVec := range e.selfVector {
		if score, ok := tagVec[senderID]; ok && score >= e.config.IngestThreshold {
			return true
		}
	}
	return false
}

// ─── Scoring ──────────────────────────────────────────────────────────────────

// RecalculateScores rematerialises the score cache for every known tag.
//
// Uses the formula:  S[a] = W1·t[a] + W2·W3·Σₙ( t[n]·M[n][a] )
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

	newScores := make(map[string]map[string]float64, len(tags))
	for tag := range tags {
		newScores[tag] = e.computeTag(tag)
	}
	e.scores = newScores
}

// computeTag computes the score vector for one tag.
// Must be called with e.mu held for writing.
func (e *WoTEngine) computeTag(tag string) map[string]float64 {
	t := e.selfVector[tag]
	M := e.peerMatrix[tag]

	result := make(map[string]float64)

	// Term 1: W1·t[a]
	if e.config.W1 != 0 {
		for nodeID, score := range t {
			result[nodeID] += e.config.W1 * score
		}
	}

	// Term 2: W2·W3·Σₙ(t[n]·M[n][a])
	// Iterate only the peers the owner trusts (sparse t), then their outgoing
	// edges (sparse M row) — never touches the full N×N space.
	if w2w3 := e.config.W2 * e.config.W3; w2w3 != 0 {
		for peerID, myScore := range t {
			peerRow, ok := M[peerID]
			if !ok {
				continue
			}
			contribution := w2w3 * myScore
			for nodeID, peerScore := range peerRow {
				result[nodeID] += contribution * peerScore
			}
		}
	}

	return result
}

// ─── Read API ─────────────────────────────────────────────────────────────────

// GetFeedScores returns a copy of the materialised scores for tag. O(1) cache read.
// Returns an empty map if RecalculateScores has never been called for this tag.
func (e *WoTEngine) GetFeedScores(tag string) map[string]float64 {
	e.mu.RLock()
	defer e.mu.RUnlock()

	src, ok := e.scores[tag]
	if !ok {
		return map[string]float64{}
	}
	out := make(map[string]float64, len(src))
	for id, score := range src {
		out[id] = score
	}
	return out
}

// GetScore returns the materialised score for a single node under a tag.
// The second return value is false if the node has no score for that tag.
func (e *WoTEngine) GetScore(tag, nodeID string) (float64, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if tagScores, ok := e.scores[tag]; ok {
		score, found := tagScores[nodeID]
		return score, found
	}
	return 0, false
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
			s = tagScores[item.NodeID]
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
