package rendezvous

// Own capability publication (relays-as-trackers ticket 04d): the kind-11003
// edition this node puts out to say it runs hyfae and answers direct event asks,
// and the reason a peer can decide "shall I dial her" from a read instead of a
// guess (ADR 0041).
//
// The file is deliberately small, because the interesting parts of publishing a
// replaceable event already exist next door: relaylist_publish.go worked out the
// three layers that keep a public announcement from becoming a storm — a debounce
// window that coalesces a burst, a reconcile pass that catches the changes no host
// signal reports, and a dedupe on the queued *content* rather than on delivery —
// and this kind needs the same three for the same reasons. So it borrows the leg:
// runRelayListLeg's deadline and its ticker drive both publications, and there is
// no second timer, second channel or second cadence constant in this module. What
// a peer's relay set and our capability have in common is exactly the trigger —
// pins, and the graph the coverage pick reads — so a separate signal would be a
// second way to learn the same fact and a second way to be late about it.
//
// Two differences from the relay list are load-bearing enough to say here rather
// than in the code alone.
//
// An empty listen set is a real announcement. The relay list publishes nothing
// when the user has no pins, because "which relays are yours" has no honest empty
// answer; a capability with no relays named still says the one thing the kind
// exists to say — this pubkey runs hyfae, and on this transport the pubkey is the
// rendezvous — so it goes out with `listen` absent.
//
// And nothing is published at all unless the composition root says the peer plane
// stands (SetPeerPlaneEnabled). That is not defensive coding: the announcement is a
// public, linkable disclosure, and a node that promises to answer a dial and does
// not is worse than a node that says nothing, because it spends the other side's
// hop budget on our silence.

import (
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// ownPeerCapability builds the claim this node can currently make about itself.
//
// The listen set is `StandRelays` for the peer leg's own filter — the same call
// the socket layer would use to dial that subscription — so what gets published is
// this node's behaviour, not a description of it. Two consequences come free from
// that: a relay with no known address is not named (we could not read it either),
// and the order is the plan's, which is the ranking — so when the listen budget
// cuts the list, what survives is the best three rather than whichever three a map
// enumerated.
//
// Reports false when there is nothing honest to say: no identity, or a peer plane
// that is not stood.
func (r *Rendezvous) ownPeerCapability() (network.PeerCapability, bool) {
	if r.self == "" || !r.peerPlaneOn() {
		return network.PeerCapability{}, false
	}
	// The both-kinds filter, not the media-only one: the announcement is only
	// made by a node standing the peer plane, so the subscription it describes
	// reads both signaling kinds. A node with the plane off never gets here, so
	// there is no branch to keep in step — which is the same reason the
	// announcement cannot drift from the subscription relayleg stands.
	listen := r.conn.StandRelays(network.SignalFilter(r.self, network.KindMediaSignal, network.KindPeerSignal))
	return network.PeerCapability{
		From:    r.self,
		Version: network.PeerCapabilityVersion,
		// Normalized here, once, so the dedupe body and the signed payload
		// cannot disagree about which list this edition carries.
		Listen: network.NormalizeListen(listen),
	}, true
}

// peerCapabilityBody is the canonical string of a claim — what the dedupe
// compares. Version is in it because a client that starts publishing a new shape
// is a change peers must learn even when every relay URL stayed put.
func peerCapabilityBody(claim network.PeerCapability) string {
	return fmt.Sprintf("%d|%s", claim.Version, strings.Join(claim.Listen, ";"))
}

// buildOwnPeerCapability signs the current edition. Shared by the leg, the
// redelivery hook and nothing else: there is no op for this kind, because a user
// does not publish a capability — the node does, as a consequence of standing the
// plane.
func (r *Rendezvous) buildOwnPeerCapability() (network.PeerCapability, network.Note, error) {
	if r.signer == nil {
		return network.PeerCapability{}, network.Note{}, fmt.Errorf("rendezvous: no signer configured")
	}
	claim, ok := r.ownPeerCapability()
	if !ok {
		return network.PeerCapability{}, network.Note{}, fmt.Errorf("rendezvous: peer plane not stood, nothing to announce")
	}
	author := social.Contact{Node: social.NewNode(r.self, "")}
	note, err := network.SignNote(r.signer, claim.ToNote(author))
	if err != nil {
		return claim, network.Note{}, err
	}
	return claim, note, nil
}

// stagePeerCapability is the leg's local decision — build, dedupe against the
// edition already queued, record — and it touches no socket, which is what lets
// the relay leg's goroutine block on the queue's delivery attempt while a request
// path never does. The false-with-no-error return is the dedupe firing.
//
// The dedupe record is process memory for the same reasons the relay list's is
// (stageRelayList states them at length): every boot republishes, which is what
// repairs an edition a relay forgot, and a record that survived restarts would
// suppress exactly that repair.
func (r *Rendezvous) stagePeerCapability() (network.Note, bool, error) {
	if r.queue == nil {
		return network.Note{}, false, fmt.Errorf("rendezvous: no delivery queue configured")
	}
	claim, note, err := r.buildOwnPeerCapability()
	if err != nil {
		return network.Note{}, false, err
	}
	if !r.markPeerCapQueued(peerCapabilityBody(claim)) {
		return network.Note{}, false, nil
	}
	// Counted at the enqueue, like the relay list's: the queue owns delivery
	// and this module has no send callback to count, so the figure is "editions
	// this node produced", which is what an amplification budget spends.
	r.recorder().RecordEmitted("peerCapability")
	return note, true, nil
}

// markPeerCapQueued records body as in flight, reporting whether it was a change.
func (r *Rendezvous) markPeerCapQueued(body string) bool {
	r.peerCapMu.Lock()
	defer r.peerCapMu.Unlock()
	if body == r.peerCapQueued {
		return false
	}
	r.peerCapQueued = body
	r.peerCapQueuedAt = time.Now()
	return true
}

// peerCapabilityChangedSinceQueue is the reconcile leg's question for this kind:
// would publishing now produce an edition different from the one already queued?
// Unlike the relay list there is no revocation case to distinguish — an empty
// listen set is publishable, so "nothing to say" here means only "no identity or
// no peer plane", and that is silence on both sides of the comparison.
func (r *Rendezvous) peerCapabilityChangedSinceQueue() bool {
	claim, ok := r.ownPeerCapability()
	if !ok {
		return false
	}
	r.peerCapMu.Lock()
	defer r.peerCapMu.Unlock()
	return peerCapabilityBody(claim) != r.peerCapQueued
}

// CurrentPeerCapability is the redelivery hook's shape (CurrentRelayList's
// convention, bool not error): a wiped relay loses the one row that says this node
// can be asked directly, and the builder signs the current edition, so a re-push
// can never resurrect a listen set the plan has since replaced.
func (r *Rendezvous) CurrentPeerCapability() (network.Note, bool) {
	_, note, err := r.buildOwnPeerCapability()
	if err != nil {
		return network.Note{}, false
	}
	return note, true
}

// OwnCapabilityState is the diagnostics read: the listen set we would advertise
// now, whether one is out there this session, and when it went into the queue
// (zero ⇒ never). Errors degrade to empty — the panel's rule that a number it
// cannot read shows as unknown rather than zero.
func (r *Rendezvous) OwnCapabilityState() (listen []string, published bool, at time.Time) {
	claim, ok := r.ownPeerCapability()
	if !ok {
		return nil, false, time.Time{}
	}
	r.peerCapMu.Lock()
	defer r.peerCapMu.Unlock()
	return claim.Listen, r.peerCapQueued != "", r.peerCapQueuedAt
}
