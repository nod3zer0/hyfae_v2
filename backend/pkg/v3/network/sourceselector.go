package network

import "sort"

// SourceSelector is the one shared decision point (ticket 16) for
// whether fetching a specific piece of content should go direct — to an
// already-connected peer, skipping the relay round trip entirely — or
// fall back to relay-based backfill. Built as an extensible seam: Score
// can be swapped for smarter logic (relay social-proximity, device
// capability) later without any caller changing, per ADR 0017.
type SourceSelector struct {
	peers *PeerManager
	// Score ranks a connected candidate peer for going direct to it;
	// higher is more preferred. Nil uses DefaultPeerScore.
	Score func(candidate PeerID) float64
}

// NewSourceSelector creates a selector consulting peers for who is
// currently reachable directly.
func NewSourceSelector(peers *PeerManager) *SourceSelector {
	return &SourceSelector{peers: peers}
}

// Candidates returns every currently-connected peer worth trying
// directly for some content, ranked most-preferred first by Score. An
// empty result means direct mode isn't available right now — the caller
// should fall back to relay-based backfill.
func (s *SourceSelector) Candidates() []PeerID {
	peers := s.peers.ConnectedPeers()
	score := s.Score
	if score == nil {
		score = DefaultPeerScore
	}
	sort.Slice(peers, func(i, j int) bool {
		si, sj := score(peers[i]), score(peers[j])
		if si != sj {
			return si > sj
		}
		return peers[i] < peers[j] // deterministic tie-break
	})
	return peers
}

// DefaultPeerScore treats every connected peer as equally preferable —
// the "just try whoever's connected" baseline Score falls back to until
// something smarter (device capability, relay social-proximity) replaces
// it.
func DefaultPeerScore(PeerID) float64 { return 0 }
