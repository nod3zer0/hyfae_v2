package relayleg

// peerleg.go is the PEER-plane half of this package: the kind-21008 side of the
// one subscription, one signer and one pair of pumps that leg.go stands (relays-
// as-trackers ticket 04).
//
// The two planes share the leg rather than each standing their own for a reason
// with a cost attached: a second subscription would be a second REQ per relay per
// node, and every one of those answers with the same notes, because a relay
// scopes by the p tag and both plans carry the same one. Two legs would also mean
// two places that have to get the anti-reflection rule right, which is the shape
// of the bug where a node publishes its own SDP to a set of relays it never heard
// the request from.
//
// What they do not share is the kind, and that is the isolation that matters: a
// node which does not run the peer plane never subscribes 21008, so a peer-plane
// offer cannot reach it, summon anything on it, or cost it anything. Inbound
// routing is by note.Kind — one read, two parsers — because the kind is the only
// thing on the wire that says which vocabulary the payload speaks.

import (
	"nod3zer0/hyfae-v2/backend/pkg/rtc"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// PeerDeps is the peer plane's configuration, and its existence is the switch:
// Deps.Peers nil means this node runs no peer plane, stands ears for 21006 only,
// and has no 21008 traffic in either direction. A pointer to a zero PeerDeps is
// the fetch-only posture — dial and ask, answer nothing.
//
// It is a struct with one field rather than a bare rtc.PeerAsk plus a bool
// because the two would be a legal-looking combination with no meaning (a serve
// hook on a plane that is not standing), and because this plane is the part of
// the leg the next tickets keep adding to.
type PeerDeps struct {
	// Serve is this node's answer to "may I have this event" — the same
	// decision shape as rtc.PeerAsk, and the same one the relay plane's
	// Fulfiller makes: policy first, then the byte window, then the bytes.
	//
	// nil means this node serves no peer asks. That is a normal configuration
	// and not a degraded one: fetching and serving are separate decisions, and
	// the session a node dials out with still lets it fetch from a peer that
	// serves.
	//
	// A host that runs a Fulfiller on the relay plane must hand this the SAME
	// ServePolicy and ContentMeter it gave the Fulfiller, not a second pair —
	// one requester's welcome window is one window, spent over both rungs
	// together, or the limit is a suggestion.
	Serve rtc.PeerAsk

	// Pool is the host's session pool — the same *network.PeerManager the fetcher
	// consults. Accepted sessions are handed to it; dialled ones reach it through
	// the fetcher's own Connect and need nothing here.
	//
	// nil means this node forgets every session a peer dials into it, which is
	// exactly the asymmetry it looks like from the fetch side: the peer is
	// connected, healthy, holding the event, and never appears in a candidate
	// queue, so no fetch ever thinks to ask them for anything. Nothing errors.
	// Wiring it is one line at the root, and it is the line relays-as-trackers
	// ticket 04 stage 04d adds.
	Pool *network.PeerManager
}

// installAcceptHook is the one translation that makes a peer who dialled US visible
// to our own fetches. rtc hands a dialled session back to whoever dialled it and an
// accepted session to nobody at all — only a goroutine that reads it forever — so
// the pool that ranks fetch candidates never learns the second kind exists.
//
// The wrapper is here rather than in rtc for the standing reason: rtc does not know
// what a network.PeerManager is, and this package is the one allowed to know both.
// It is a named function rather than a line inside Stand so that a test can install
// the same hook production installs, instead of standing a subscription to reach the
// one call site.
func installAcceptHook(peers *rtc.PeerService, pool *network.PeerManager) {
	if peers == nil || pool == nil {
		return
	}
	peers.OnAccept(func(s *rtc.PeerSession) {
		pool.Register(&peerConn{sess: s})
	})
}

// peerSignalFrom turns a parsed, signature-verified 21008 event into the
// transport's view of it. From comes from the author (ParsePeerSignal stamped it,
// and the payload's own claim was overwritten there); SeenOn comes from the note's
// transient provenance, never the payload — the same rule signalFrom applies to
// 21006, and for the same reason: an event that names its own delivery relays is
// the reflection hole.
//
// SHA256, CID and Size stay zero. A peer-plane handshake names no blob; a signal
// that carried them into a 21008 payload would be a field asserting a fact this
// kind never states.
func peerSignalFrom(ps network.PeerSignal, seenOn []string) rtc.Signal {
	s := rtc.Signal{
		Op:     ps.Op,
		From:   ps.From,
		To:     append([]string(nil), ps.Recipients...),
		Handle: ps.Handle,
		SDP:    ps.SDP,
		Reason: ps.Reason,
		SeenOn: append([]string(nil), seenOn...),
	}
	s.Ice = candidateFrom(ps.Candidate)
	return s
}

// peerSignalTo is the outbound direction: what the pumps sign and fan out.
//
// The op vocabulary is not checked here. PeerSignal.SignedNote refuses an op
// outside {offer, answer, ice, end} — including the blob plane's who-has/have/
// choose — and it is the one writer of this kind's wire form, so a check here
// would be a second copy of a rule that is already enforced where the tags are
// built and the signature is minted.
func peerSignalTo(s rtc.Signal) network.PeerSignal {
	ps := network.PeerSignal{
		Op:         s.Op,
		Handle:     s.Handle,
		SDP:        s.SDP,
		Reason:     s.Reason,
		Recipients: append([]string(nil), s.To...),
	}
	ps.Candidate = candidateTo(s.Ice)
	return ps
}

// peerFallbackRelays decides where one outbound peer signal may be published.
//
// A signal with provenance rides the relays it was asked on, unchanged — the same
// anti-reflection rule the blob plane applies. What differs is what an EMPTY
// provenance means, and it differs because the planes are scoped differently:
//
//   - On the blob plane an un-sourced non-who-has is a bug, so fallbackRelays
//     drops it: those signals are broadcast to a candidate set, so publishing one
//     somewhere speculative means handing a stranger's SDP to a crowd.
//   - On the peer plane every signal is p-tagged to exactly one pubkey before it
//     leaves this package, so "somewhere speculative" cannot reach a crowd — the
//     p tag is the scope, and the relay set only decides which few listeners are
//     offered it. And the case is not a bug but the normal shape of our own side
//     of a dial: PeerService stamps no SeenOn on a dialer's offer OR on its
//     trickle candidates, because nothing was seen. Dropping those would not
//     refuse a fetch, it would silently prevent the session from ever connecting,
//     since the candidates are what makes a pair across NAT possible.
//
// So: provenance if there is any, our own subscription relays otherwise, and no
// third case. An emission with neither has nowhere honest to go and is dropped
// with a line, exactly as the blob plane drops it.
func peerFallbackRelays(sig rtc.Signal, subRelays []string) []string {
	if len(sig.SeenOn) > 0 {
		return sig.SeenOn
	}
	return subRelays
}
