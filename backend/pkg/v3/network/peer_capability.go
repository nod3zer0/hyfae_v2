package network

// peer_capability.go is the discovery half of the direct-fetch plane
// (relays-as-trackers ticket 04d): the one event by which a pubkey says it
// runs hyfae and answers direct event asks, and the one parser of that claim.
//
// The kind exists because of a gap the peer plane cannot work around. A WebRTC
// session opens by publishing signaling addressed to a pubkey over relays BOTH
// sides already listen on, so dialling needs the far side to be listening
// somewhere we publish — and nothing on the wire says whether it is. Kind
// 21008 itself is p-tagged and ephemeral, so a node cannot overhear it: the
// privacy scoping that makes an offer unable to reach a bystander also makes
// peer-plane silence indistinguishable from absence of interest. The result is
// that a fetcher deciding "shall I dial her" is guessing, and a wrong guess
// costs a hop and up to Config.FetchCap of waiting. This event turns the guess
// into knowledge, and it is stored rather than ephemeral for the same reason it
// can be read cheaply: one replaceable event per author, whatever the traffic.
//
// The claim is deliberately minimal — a version and where to reach the author.
// Everything a peer might want to know instead (what it holds, how much it
// serves, whether it is trustworthy) is either measured by the requester
// (PeerRanker, ticket 03) or decided by the responder's own gate (ticket 05),
// and neither is the advertiser's to assert. An announcement that claimed more
// than its author could be held to would be a reputation system smuggled into
// a discovery packet.

import (
	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// PeerCapabilityVersion is the payload shape this client writes, and the floor
// of what it will act on. Accepting a HIGHER version is deliberate: the fields
// are additive and each is consumed on its own, so a v2 publisher that added a
// field is still correctly diallable for everything v1 knows how to use. The
// alternative — rejecting the unknown — is a compatibility cliff where shipping
// a new field turns every older node blind, which is the opposite of what a
// discovery mechanism is for.
const PeerCapabilityVersion = 1

// PeerCapability is a pubkey's own statement that it participates in hyfae's
// coordination plane and answers direct asks for events, plus where to reach it.
type PeerCapability struct {
	// From is the announcing pubkey, stamped from the note's verified signer on
	// parse and never read from the payload — the From invariant every
	// coordination event applies, and the reason this kind is safe to accept
	// from a stranger: nobody can announce on another key's behalf.
	From string `json:"from"`

	// Version is this payload's shape version (PeerCapabilityVersion).
	Version int `json:"v"`

	// Listen names the relays the author is listening on for kind 21008, so a
	// dialler knows where to publish an offer that the addressee will actually
	// read. It is the datum the 04c stage named as missing — the peer plane's
	// rendezvous is a pubkey, and a pubkey is only a rendezvous where both sides
	// are already standing.
	//
	// Empty is a valid answer, not a malformed one: it says "reach me wherever
	// you already talk to me", which is true of every node sharing a hub with
	// us, and is what a node whose plan is entirely pinned-and-bootstrap has to
	// say anyway. Rejecting it would drop a real hyfae peer over an absent
	// optional field — the exact way a discovery mechanism fails quietly.
	Listen []string `json:"listen,omitempty"`
}

// NormalizeListen turns a caller's relay claims into what this node will
// remember and act on: valid relay URLs, normalized, de-duplicated, order
// preserved, cut at BudgetCapabilityRelays.
//
// Both the publisher and the parser run it, so one rule decides both what we
// say about ourselves and how much of a stranger's self-description we keep.
// The cap is the point of that symmetry (BudgetReferralsPerWant states the same
// reasoning): a responder never names more relays than a requester will ever
// consume, so a peer that wants to push a relay list at us cannot do it in one
// event — and if we published more than we are willing to read from others, our
// own announcement would be asking for a patience we do not extend.
//
// What is accepted is a URL NIP-01 spells correctly. The repair layer for the
// shapes real input takes ("wss:/host", a doubled scheme) is
// relay.canonicalRelayURL, which nostr.NormalizeURL cannot be trusted with — this
// package may not import a module to reach it, and a mangled listen URL costs
// exactly one failed offer rather than a wrong peer, so the mangle is left to the
// publisher's side rather than duplicated here.
func NormalizeListen(urls []string) []string {
	out := make([]string, 0, len(urls))
	seen := make(map[string]bool, len(urls))
	for _, raw := range urls {
		if !nostr.IsValidRelayURL(raw) {
			continue
		}
		id := nostr.NormalizeURL(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
		if len(out) >= BudgetCapabilityRelays {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ToNote encodes the announcement as an unsigned, publishable Note. As for every
// coordination kind, From is filled from the author so the payload is
// self-consistent with its signer, and the ingest side re-stamps it from the
// signature regardless of what is written here.
func (c PeerCapability) ToNote(author social.Contact) Note {
	c.From = author.Node.Pubkey
	c.Listen = NormalizeListen(c.Listen)
	return eventNote(author, KindPeerCapability, c)
}

// ParsePeerCapability decodes an announcement, returning false when the note is
// not one or is malformed. From comes from the verified author, never the
// payload, and Listen comes back normalized — truncated at the budget rather
// than rejected, because an over-long list is a peer being generous, not a peer
// being wrong, and the peer's identity is the part we came for.
func ParsePeerCapability(note Note) (PeerCapability, bool) {
	c, ok := parseEvent[PeerCapability](note, KindPeerCapability, func(c PeerCapability) bool {
		return c.Version >= PeerCapabilityVersion
	})
	if !ok {
		return PeerCapability{}, false
	}
	c.Listen = NormalizeListen(c.Listen)
	return c, true
}

// PeerID is the announcing key in the form the peer plane keys sessions by —
// the same string the accept hook registers a session under, so a peer learned
// from this event and a peer who dialled us are the same candidate rather than
// two spellings of one person that a de-duplicating selector would miss.
func (c PeerCapability) PeerID() PeerID { return PeerID(c.From) }

// DialAddrs is this announcement as the address book wants it: one PeerAddr per
// advertised relay, over the transport this plane speaks.
//
// The transport is written out rather than left implied. The zero value of
// Transport is TransportWSS — the blob plane's transport, which no peer dialer
// registers — so an address built without one is dropped by PeerManager.CanDial's
// table lookup in both SourceSelector.Known and DirectFetcher's addressOf, with no
// hop, no error and no log: it reads as a direct tier that never engages, on a
// node where every announcement parsed. The same lookup is why spelling it cannot
// be relaxed later either — the day something registers a WSS peer dialer, an
// inferred transport would start meaning "dial this pubkey over websockets".
// An empty announcement still yields one address with an empty Addr, because on
// this transport the pubkey IS the rendezvous (PeerAddr.Addr's contract).
func (c PeerCapability) DialAddrs() []PeerAddr {
	if len(c.Listen) == 0 {
		return []PeerAddr{{Peer: c.PeerID(), Transport: TransportWebRTC}}
	}
	out := make([]PeerAddr, 0, len(c.Listen))
	for _, r := range c.Listen {
		out = append(out, PeerAddr{Peer: c.PeerID(), Transport: TransportWebRTC, Addr: r})
	}
	return out
}

func (c *PeerCapability) stampFrom(pubkey string) { c.From = pubkey }
