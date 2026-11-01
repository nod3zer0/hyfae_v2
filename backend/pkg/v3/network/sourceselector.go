package network

import (
	"sort"
)

// SourceSelector is the one shared decision point (ticket 16) for
// whether fetching a specific piece of content should go direct — to an
// already-connected peer, skipping the relay round trip entirely — or
// fall back to relay-based backfill. Built as an extensible seam: Score
// can be swapped for smarter logic (relay social-proximity, device
// capability) later without any caller changing, per ADR 0017.
type SourceSelector struct {
	peers *PeerManager
	// Score ranks a candidate peer for going direct to it; higher is more
	// preferred. Nil uses DefaultPeerScore. Ticket 03's *PeerRanker.Score is
	// the implementation a real host installs, and it is nil-safe, so
	// installing an absent ranker (var rank *PeerRanker) is the same posture
	// as installing none — see peerrank_select_test.go.
	Score func(candidate PeerID) float64
	// Dialables is the host's address book for the peer plane: every peer we
	// could open a session to right now, dialled or not. Nil means this host
	// has nothing to dial with, which is precisely the sessions-only world
	// this selector lived in before relays-as-trackers ticket 04 — Known
	// then returns the connected set and the fetcher never dials.
	//
	// It is a func and not a field because the answer changes between two
	// calls in the same fetch (a contact sync lands, a session's address
	// expires), and because the alternative — the selector owning a table —
	// would make this package the author of peer addresses, which it has no
	// way to validate. Where the addresses come from (contact metadata, a
	// referral, a test fixture) is the composition root's business.
	Dialables func() []PeerAddr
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
	return s.rank(s.peers.ConnectedPeers())
}

// Known returns every peer this node could put a fetch in front of right
// now — the connected sessions plus the dialable addresses — ranked by the
// same Score as Candidates and de-duplicated, so a peer we are already
// connected to appears once, at its connected rank.
//
// The two sets are ranked together rather than concatenated on purpose: an
// address book entry is not a reason to prefer a peer over one we have a
// live session with, and a ranker that has measured a stranger's usefulness
// (ticket 03) should be able to say "dial her first" over a session that
// happens to exist. Cost is stated at the dial, not here — DirectFetcher
// charges a hop for the dialling it does, so ranking a dialling candidate
// highly buys it the first attempt, not the cheapest one.
//
// Entries no registered dialer can act on are dropped (PeerManager.CanDial):
// "known" means reachable, and a peer this node cannot address is neither
// reachable nor free — the fetcher would spend its one hop finding that out.
func (s *SourceSelector) Known() []PeerID {
	out := s.peers.ConnectedPeers() // a fresh slice, and already unique: map keys
	seen := make(map[PeerID]bool, len(out))
	for _, id := range out {
		seen[id] = true
	}
	if s.Dialables != nil {
		for _, addr := range s.Dialables() {
			if seen[addr.Peer] || !s.peers.CanDial(addr.Transport) {
				continue
			}
			seen[addr.Peer] = true
			out = append(out, addr.Peer)
		}
	}
	return s.rank(out)
}

// rank is the one author of the candidate order: Score descending, peer id
// ascending to break ties. Candidates and Known both go through it, so the
// two views of the same ranker cannot disagree about who is first — a
// disagreement no test would catch until a fetch knocked on a different door
// than the panel said it would.
func (s *SourceSelector) rank(peers []PeerID) []PeerID {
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
