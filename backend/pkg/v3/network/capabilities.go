package network

import (
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Universal capabilities publish (network-pooling ticket 10, grilled
// 2026-11-16): kind 11004, plain replaceable — the fourth person-document
// (profile / relay list / follow list / capabilities). It answers the one
// question planners cannot measure remotely: is this pubkey a hyfae node,
// and which optional protocols does it speak?
//
// The claim boundary is ADR 0046's doctrine, held: support flags only.
// What a peer holds, how much it serves, whether it can be trusted —
// those are measured (PeerRanker) or decided (serve policy); a doc that
// asserted them would be a reputation system smuggled into a discovery
// packet. The boundary is also what makes ingesting a stranger's event
// safe with no trust gate beyond the signature: a forged capabilities
// event can only make its signer LOOK capable, and every claim is
// falsifiable by trying it (a device that lies is handled by the
// existing trust axes, as future work).

// KindCapabilities is the capabilities document's kind — plain
// replaceable (one live edition per node, no d-tag: there is exactly one
// such document per author), in ADR 0046's range one number above the
// retired 11003 (which is deliberately not reused, per ADR 0023).
const KindCapabilities = 11004

// The v1 protocol keys. Keys are names, not kinds: a future capability
// costs one map entry, never a wire change.
const (
	// CapWantlist: the node serves the NIP-HR want-list family —
	// discovery (phase A) and capped verbatim fetch (phase B).
	CapWantlist = "wantlist-v1"
	// CapNegentropy: the node reconciles author-shaped sets (ticket 09)
	// — kind-21009 frames, O(difference) instead of O(matching-set).
	CapNegentropy = "negentropy-v1"
	// CapWebRTCMedia: the node participates in direct WebRTC blob
	// transfers (the media plane's signaling family).
	CapWebRTCMedia = "webrtc-media"
	// CapTrustShares: the node publishes public trust shares (ADR 0050).
	CapTrustShares = "trust-shares"
)

// NodeCapabilities is the wire payload: a shape version and the map of
// optional protocol support. Absent key = unsupported; there is no
// explicit false.
type NodeCapabilities struct {
	From      string          `json:"from"`
	V         int             `json:"v"`
	Protocols map[string]bool `json:"protocols"`
}

// ToNote renders the document as a plain-replaceable event.
func (c NodeCapabilities) ToNote(author social.Contact) Note {
	c.From = author.Node.Pubkey
	return eventNote(author, KindCapabilities, c)
}

func (c *NodeCapabilities) stampFrom(pubkey string) { c.From = pubkey }

// ParseNodeCapabilities decodes a capabilities document. ok is false for
// a wrong kind, malformed JSON, or a shape version we do not understand —
// an unknown future version is not guessed into today's map.
func ParseNodeCapabilities(note Note) (NodeCapabilities, bool) {
	return parseEvent[NodeCapabilities](note, KindCapabilities, func(c NodeCapabilities) bool {
		return c.V == 1 && c.Protocols != nil
	})
}

// SetPeerCapabilities records a peer's published protocols, replacing any
// previous edition wholesale (replaceable semantics: the stored row is a
// read of the author's current word, never an accumulation of history).
func (v *NetworkView) SetPeerCapabilities(pubkey string, protocols map[string]bool) {
	if pubkey == "" {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.peerCapabilities[pubkey] = protocols
	// A capability document is recent activity from a capable peer. Seed
	// the recency index even when the peer has not posted tagged content;
	// the current relay list is resolved when the plan is built.
	v.touchCapableActiveLocked(pubkey)
}

// PeerHasCapability reports whether pubkey published support for the
// protocol. Missing document = unsupported (the owner's ruling: a pubkey
// we have never seen a capabilities event from is treated as a stock
// nostr client — no timers, no probes).
func (v *NetworkView) PeerHasCapability(pubkey, protocol string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.peerCapabilities[pubkey][protocol]
}

// PeerCapabilities returns the peer's whole published set (nil when none
// published) — the readout and the people surfaces render it.
func (v *NetworkView) PeerCapabilities(pubkey string) map[string]bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.peerCapabilities[pubkey]
}

// PeerCapabilitiesSnapshot copies the whole map — the map readout's peer
// axis (ticket 05's surface grows peers on top of this).
func (v *NetworkView) PeerCapabilitiesSnapshot() map[string]map[string]bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make(map[string]map[string]bool, len(v.peerCapabilities))
	for pubkey, protocols := range v.peerCapabilities {
		copied := make(map[string]bool, len(protocols))
		for k, on := range protocols {
			copied[k] = on
		}
		out[pubkey] = copied
	}
	return out
}

// PeerPubkeysWithCapability names every peer whose current capabilities
// document claims the protocol, sorted. This is the media candidate
// discovery fallback after the graph-shaped list: two live Hyfae clients
// that share a relay but not a follow edge can still complete one
// content-addressed blob transfer.
func (v *NetworkView) PeerPubkeysWithCapability(protocol string) []string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	out := make([]string, 0, len(v.peerCapabilities))
	for pubkey, protocols := range v.peerCapabilities {
		if pubkey != "" && protocols[protocol] {
			out = append(out, pubkey)
		}
	}
	sort.Strings(out)
	return out
}

// NodeProtocolsFor builds this node's own protocol set from the modules
// the engine actually constructed: the network-layer protocols are always
// compiled in, and the optional planes key on their sibling modules
// resolving. mediaID and ratingID name those siblings (the composition
// root passes the literal IDs; a host without them claims less, which is
// the honest answer for its profile).
func NodeProtocolsFor(mediaPresent, ratingPresent bool) map[string]bool {
	protocols := map[string]bool{
		CapWantlist:   true,
		CapNegentropy: true,
	}
	if mediaPresent {
		protocols[CapWebRTCMedia] = true
	}
	if ratingPresent {
		protocols[CapTrustShares] = true
	}
	return protocols
}

// SortedProtocolNames renders a protocol set deterministically (the
// people-surface marker and the map readout order).
func SortedProtocolNames(protocols map[string]bool) []string {
	out := make([]string, 0, len(protocols))
	for name, on := range protocols {
		if on {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// capableActive tracks the recently-active capable peers the want planner
// composes with their relay lists (network-pooling ticket 10, consumer 4):
// peer → when last seen active. Written by the peer-activity recorders when
// the peer has a published capabilities document, LRU-bounded.
const capableActiveMax = 32

// touchCapableActive records that a capable peer was just seen active.
// Caller holds v.mu.
func (v *NetworkView) touchCapableActiveLocked(peer string) {
	if _, capable := v.peerCapabilities[peer]; !capable {
		return
	}
	if v.capableActive == nil {
		v.capableActive = map[string]time.Time{}
	}
	v.capableActive[peer] = time.Now()
	if len(v.capableActive) > capableActiveMax {
		var oldestKey string
		var oldest time.Time
		for k, ts := range v.capableActive {
			if oldest.IsZero() || ts.Before(oldest) {
				oldestKey, oldest = k, ts
			}
		}
		delete(v.capableActive, oldestKey)
	}
}

// CapablePeerRelays answers the want planner's "where are the peers who
// can actually answer listening": the outbox relays of the
// most-recently-active capable peers, at most max relays, most recent
// first. Additive-only by construction — the plan's coverage, tags, and
// pins always precede what this adds.
func (v *NetworkView) CapablePeerRelays(max int) []Relay {
	v.mu.RLock()
	// Own lock discipline: touchCapableActive writes under the full lock;
	// this read snapshots under RLock like every planner read.
	type row struct {
		peer string
		at   time.Time
	}
	rows := make([]row, 0, len(v.capableActive))
	for peer, at := range v.capableActive {
		rows = append(rows, row{peer: peer, at: at})
	}
	v.mu.RUnlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].at != rows[j].at {
			return rows[i].at.After(rows[j].at)
		}
		return rows[i].peer < rows[j].peer
	})

	out := make([]Relay, 0, max)
	seen := map[string]struct{}{}
	for _, r := range rows {
		v.mu.RLock()
		relays := v.relayLists[r.peer]
		v.mu.RUnlock()
		for _, relay := range relays {
			if relay.Type != RelayOutbox {
				continue
			}
			// A relay list that arrived over the wire names URLs, not
			// transports — its rows are address-less, and a plan's own
			// rank step drops address-less relays. The registry is the
			// thing that knows the address (a pin or a dial recorded
			// it); fold the row through it, the same rule the plan
			// assembly's foldedLocked applies. Without this the want
			// planner's candidates die in the rank, and an ask never
			// leaves the sender's own outbox — a peer on another hub
			// never hears it.
			v.mu.RLock()
			folded, known := v.registry[relay.ID]
			v.mu.RUnlock()
			if known && len(folded.Addresses) > 0 {
				relay.Addresses = folded.Addresses
			}
			if _, dup := seen[relay.ID]; dup {
				continue
			}
			seen[relay.ID] = struct{}{}
			out = append(out, relay)
			if max > 0 && len(out) >= max {
				return out
			}
		}
	}
	return out
}
