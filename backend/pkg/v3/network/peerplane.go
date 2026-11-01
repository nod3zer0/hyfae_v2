package network

// peerplane.go is the fetch side of the direct-fetch plane's composition
// (relays-as-trackers ticket 04d): the three objects a node needs before a fetch
// can think of asking a stranger over WebRTC — a selector that ranks live
// sessions and announced peers together, the address book behind it, and the
// fetcher Backfill tries first — built in the order that works, in one call.
//
// It exists as a function rather than as three lines at each root because the
// alternative is two copies of the same assembly drifting apart: the app's FFI
// root and the sim's fabric test must run the same lines, or the fabric result is
// a property of the harness. That is the same argument relayleg.Stand makes for
// the dial side, and this is its mirror image — this half needs no rtc at all, so
// it lives here, below the adapter.
//
// What the call cannot do is stand the DIAL side. `peers` must already have a
// dialer registered for TransportWebRTC (relayleg's leg does that), because an
// address book with no dialer behind it is read by SourceSelector.Known and
// DirectFetcher.addressOf and answers "no peers" both times, silently: CanDial is
// a bare lookup in the dialer table, so every announcement is filtered out as a
// path this node does not speak. A node that wires this function and forgets the
// leg is a node that knows every hyfae peer in the network and asks none of them
// for anything, which is ticket 04's inertness a third time.

// StandPeerFetch assembles the fetch side of the direct plane and installs it.
//
// peers is the pool the leg hands sessions to (both the ones this node dialled
// and the ones that accepted our dial, via the accept hook); view is the address
// book the 11003 announcements live in; self is this node's pubkey, excluded from
// the candidates because a node is not its own direct source; score is the
// ranking to use (ticket 03's *PeerRanker.Score — nil-safe, so passing an absent
// ranker is the same posture as passing nil, which is what a node without the
// measurement runs).
//
// It returns the fetcher rather than only installing it, so a harness can call
// Fetch directly; b may be nil, which means "build it, wire it somewhere else".
func StandPeerFetch(peers *PeerManager, view *NetworkView, self PeerID, score func(PeerID) float64, b *Backfill) *DirectFetcher {
	sel := NewSourceSelector(peers)
	sel.Score = score
	sel.Dialables = AnnouncedPeers(view, self)
	f := NewDirectFetcher(peers, sel)
	if b != nil {
		b.SetDirectFetcher(f)
	}
	return f
}

// AnnouncedPeers is the host's address-book function for
// SourceSelector.Dialables: everyone whose kind-11003 this node still believes,
// as the addresses that announcement names.
//
// Two properties are worth stating because the readers depend on both.
//
// Self is skipped. HyfaePeers deliberately includes our own announcement (the
// view's job is to remember, and self-exclusion is the reader's decision —
// netview.go says where), and the fetcher's candidate list is a list of people to
// ask, so including self here would offer our own pubkey as a peer to dial:
// signaling addressed to ourselves, a session with ourselves, and an ask we would
// answer from our own store — one hop spent to prove a tautology, charged against
// the same MaxHops budget a real candidate needed.
//
// A peer's addresses keep the ORDER that peer published, and one entry per relay
// rather than one per peer. Known dedupes by pubkey, but DirectFetcher.addressOf
// takes the first match it finds — so the relay that gets our offer is the first
// one the peer named, which is the peer's own ranking (its listen set is a prefix
// of a ranked subscription plan, not a set). Flattening to one address per peer
// would keep that property by accident rather than by rule, and sorting the list
// would silently replace the peer's ranking with a sort of URLs.
//
// A nil view answers nil: no address book is a host with no announcements yet,
// which is the same answer as an empty one and must not panic on the fetch path.
func AnnouncedPeers(view *NetworkView, self PeerID) func() []PeerAddr {
	return func() []PeerAddr {
		if view == nil {
			return nil
		}
		var out []PeerAddr
		for _, peer := range view.HyfaePeers() {
			if peer == self {
				continue
			}
			claim, ok := view.PeerCapabilityOf(string(peer))
			if !ok {
				// Past the freshness floor: HyfaePeers already skipped it, and
				// this is the second read of the same clock. The two can disagree
				// by microseconds at the boundary, and the answer then is no
				// address — never a stale one.
				continue
			}
			out = append(out, claim.DialAddrs()...)
		}
		return out
	}
}
