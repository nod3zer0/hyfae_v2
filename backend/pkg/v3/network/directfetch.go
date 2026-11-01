package network

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/nbd-wtf/go-nostr"
)

// ErrNoDirectSource is returned by DirectFetcher.Fetch when no connected
// (or suggested) peer could serve the requested content — the caller
// should fall back to relay-based backfill.
var ErrNoDirectSource = errors.New("network: no connected peer could serve this content directly")

// DirectFetcher is the requester side of direct-mode fetch (ADR 0017):
// asking a peer for content by id directly, instead of a relay round trip.
// Any reachable peer may answer, not only the content's original author
// (ticket 16) — SourceSelector ranks every peer it knows about with no
// notion of "the author" at all. A peer that doesn't hold the content may
// name another peer to try instead (NotHeldError.Suggest), so one Fetch
// call can hop through a short chain before giving up.
type DirectFetcher struct {
	peers    *PeerManager
	selector *SourceSelector
	// MaxHops bounds how many attempts (connected, dialled or suggested) one
	// Fetch call will make before giving up. It is the amplification bound on
	// this plane: a fetch cannot trigger more than MaxHops handshakes-plus-asks,
	// however large the address book behind SourceSelector.Dialables is. Nothing
	// here gates who may ask or throttles a requester (ticket 16 explicitly
	// excludes that); the bound is on what one of our own fetches may cause.
	MaxHops int
}

// NewDirectFetcher creates a fetcher trying peers selector ranks, over
// sessions peers already holds and, when selector.Dialables is set, the
// addresses in it too.
func NewDirectFetcher(peers *PeerManager, selector *SourceSelector) *DirectFetcher {
	// The default is the ratchet's BudgetSignalingOffersPerFetch, never a
	// constructor literal: a protocol change moving this rate must edit
	// budgets.go and the tests reading the symbol, not call sites.
	return &DirectFetcher{peers: peers, selector: selector, MaxHops: BudgetSignalingOffersPerFetch}
}

// Fetch asks peers, most-preferred first (per SourceSelector), for id,
// verifying each response is actually a validly-signed event with that id
// before accepting it — the serving peer need not be trusted for integrity,
// only for availability (PeerConn.Fetch's own contract; a Nostr event's id is
// itself a content hash of its structured fields, so this is content-addressed
// verification, just event-shaped rather than a raw byte hash). Returns
// ErrNoDirectSource if nobody reachable held it.
//
// Two legs, in this order: the sessions that already exist, then — only if
// those ran out with hops still unspent — the peers the host has addresses for,
// dialled on demand. The order is not a preference for warm sockets: a dial is
// the expensive thing (a signalling round trip plus ICE before any byte
// moves), so a fetch that something standing can answer must never pay for one
// first. Demand-dialling is what makes this plane reachable at all — ticket 04
// found the inertness twice in a row: SourceSelector returned only connected
// peers, so with nothing dialled direct mode stayed off no matter how well the
// fetch path worked. It is bounded by the same MaxHops budget the first leg
// draws on, so one Fetch causes at most MaxHops attempts in total, dialling
// included — never a fan-out over the address book.
func (d *DirectFetcher) Fetch(id string) (Note, error) {
	a := &fetchAttempt{d: d, id: id, tried: make(map[PeerID]bool)}
	if note, ok := a.run(d.selector.Candidates()); ok {
		return note, nil
	}
	if note, ok := a.run(d.selector.Known()); ok {
		return note, nil
	}
	return Note{}, ErrNoDirectSource
}

// fetchAttempt is one Fetch call's mutable state, held in a type rather than
// threaded through parameters so the two legs share the hop budget, the tried
// set and the verification path by construction instead of by each caller
// remembering to pass all three.
type fetchAttempt struct {
	d     *DirectFetcher
	id    string
	tried map[PeerID]bool
	hops  int
}

// run walks one candidate queue while the hop budget allows, returning the
// note as soon as a peer hands over something that verifies.
func (a *fetchAttempt) run(queue []PeerID) (Note, bool) {
	for len(queue) > 0 && a.hops < a.d.MaxHops {
		peer := queue[0]
		queue = queue[1:]
		if a.tried[peer] {
			continue
		}
		a.tried[peer] = true

		note, suggested, ok := a.visit(peer)
		if ok {
			return note, true
		}
		if suggested != "" && !a.tried[suggested] {
			// A suggestion jumps the queue rather than joining the back of it, and
			// what it outranks is staleness rather than knowledge: the ranking beside
			// it is historical and global, while this names a peer the responding node
			// has a live session with right now — which is also why following it costs
			// no handshake.
			//
			// AnswerFetch (the usual source of a suggestion) has no way to
			// know whether its own suggestion actually holds the content
			// either — "may optionally point to someone else who might have
			// it" (ADR 0017) is inherently best-effort, not a verified lead. A
			// chain of uninformed suggestions can therefore still spend real
			// hops on peers no more likely to hold the content than the
			// fetcher's own next-ranked candidate would have been; MaxHops
			// bounds the damage, and building a way to verify a suggestion
			// before following it would need a network-wide holdings oracle
			// this package does not (and, per ADR 0017/criterion 5, should
			// not) build.
			queue = append([]PeerID{suggested}, queue...)
		}
	}
	return Note{}, false
}

// visit puts one fetch in front of one peer, opening a session first if the
// host has an address for it and no session. It reports whether the peer
// handed over a note that verified and, on a decline, whom that peer suggested
// instead ("" when nobody was named).
//
// The hop budget is spent on work, not on knowledge: a peer we have neither a
// session for nor an address to dial is skipped free (that is the bare-PeerID
// suggestion case — the declining peer told us a name, not a way to reach it),
// while a dial that fails still costs a hop because the signalling it sent was
// real. Charging the first would let one unreachable suggestion starve the
// candidates behind it; not charging the second would let a fetch trigger
// unbounded dialling under the name of a bound.
func (a *fetchAttempt) visit(peer PeerID) (Note, PeerID, bool) {
	conn, ok := a.d.peers.Connected(peer)
	if !ok {
		addr, known := a.d.addressOf(peer)
		if !known {
			return Note{}, "", false
		}
		dialed, err := a.d.peers.Connect(addr)
		if err != nil {
			a.hops++ // the attempt happened; only the answer failed
			return Note{}, "", false
		}
		conn = dialed
	}
	a.hops++

	body, err := conn.Fetch(a.id)
	if err != nil {
		if errors.Is(err, ErrSessionGone) {
			// Evict, so the next fetch re-dials instead of rediscovering the
			// dead session one wasted hop at a time. Deliberately keyed on the
			// stated reason and nothing looser — see ErrSessionGone for why a
			// refusal must not be read as a death.
			_ = a.d.peers.Disconnect(peer)
			return Note{}, "", false
		}
		var notHeld *NotHeldError
		if errors.As(err, &notHeld) {
			return Note{}, notHeld.Suggest, false
		}
		return Note{}, "", false
	}
	defer body.Close()

	data, err := io.ReadAll(body)
	if err != nil {
		// The body started and did not finish: whatever this peer's transport
		// was, it is not carrying a transfer now. The session leaves the pool —
		// a mid-stream failure is not a policy answer.
		_ = a.d.peers.Disconnect(peer)
		return Note{}, "", false
	}
	evt, verified := parseAndVerifyEvent(a.id, data)
	if !verified {
		// Bytes that do not verify are a content failure, not a transport one,
		// and the session is the healthy half of that story. Tearing it down
		// would punish the association for what its store contained, and the
		// next candidate on this very fetch may be reached over it.
		return Note{}, "", false
	}
	return NoteFromEvent(evt), "", true
}

// addressOf is the host's answer to "could we reach this peer at all", under
// the same rule Known applies: an address over a path no dialer was registered
// for is not a way to reach anyone, so it reads as no address rather than as
// one that costs a hop to fail.
func (d *DirectFetcher) addressOf(peer PeerID) (PeerAddr, bool) {
	if d.selector.Dialables == nil {
		return PeerAddr{}, false
	}
	for _, addr := range d.selector.Dialables() {
		if addr.Peer == peer && d.peers.CanDial(addr.Transport) {
			return addr, true
		}
	}
	return PeerAddr{}, false
}

// parseAndVerifyEvent parses data as a nostr event and checks three
// things: its id matches the one requested, that id is genuinely the
// hash of this event's own content (CheckID), and the signature
// verifies. All three are required: CheckSignature's own doc comment is
// explicit that it "won't look at the ID field, instead it will
// recompute the id from the entire event body" — it validates that the
// signature matches the event's content, never that evt.ID is honest.
// Without CheckID, a malicious connected peer could take any other
// validly-signed event it has ever observed, overwrite only its id
// field to whatever was requested, and have it pass evt.ID == id and
// CheckSignature() both, poisoning the local store under a false id.
func parseAndVerifyEvent(id string, data []byte) (nostr.Event, bool) {
	var evt nostr.Event
	if err := json.Unmarshal(data, &evt); err != nil {
		return nostr.Event{}, false
	}
	if evt.ID != id || !evt.CheckID() {
		return nostr.Event{}, false
	}
	ok, err := evt.CheckSignature()
	return evt, err == nil && ok
}
