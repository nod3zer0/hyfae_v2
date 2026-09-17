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
// asking an already-connected peer for content by id directly, instead
// of a relay round trip. Any connected peer may answer, not only the
// content's original author (ticket 16) — SourceSelector.Candidates
// already returns every connected peer, ranked, with no notion of
// "the author" at all. A peer that doesn't hold the content may name
// another peer to try instead (NotHeldError.Suggest), so one Fetch call
// can hop through a short chain of connected friends before giving up.
type DirectFetcher struct {
	peers    *PeerManager
	selector *SourceSelector
	// MaxHops bounds how many peers (including suggested ones) one Fetch
	// call will try before giving up — a sane retry bound, not an
	// anti-amplification budget (nothing here gates who may ask or
	// throttles a requester; ticket 16 explicitly excludes that).
	MaxHops int
}

// NewDirectFetcher creates a fetcher trying peers selector ranks, over
// sessions peers already holds.
func NewDirectFetcher(peers *PeerManager, selector *SourceSelector) *DirectFetcher {
	return &DirectFetcher{peers: peers, selector: selector, MaxHops: 3}
}

// Fetch asks connected peers, most-preferred first (per SourceSelector),
// for id, verifying each response is actually a validly-signed event
// with that id before accepting it — the serving peer need not be
// trusted for integrity, only for availability (PeerConn.Fetch's own
// contract; a Nostr event's id is itself a content hash of its
// structured fields, so this is content-addressed verification, just
// event-shaped rather than a raw byte hash). Returns ErrNoDirectSource
// if nobody reachable held it.
func (d *DirectFetcher) Fetch(id string) (Note, error) {
	tried := make(map[PeerID]bool)
	queue := d.selector.Candidates()
	hops := 0
	for len(queue) > 0 && hops < d.MaxHops {
		peer := queue[0]
		queue = queue[1:]
		if tried[peer] {
			continue
		}
		tried[peer] = true

		conn, ok := d.peers.Connected(peer)
		if !ok {
			// Not actually reachable — e.g. a suggested peer this
			// fetcher has no session to at all, since NotHeldError only
			// ever names a bare PeerID, not an address to dial. No real
			// fetch attempt was made, so this costs nothing against the
			// hop budget; otherwise a single unreachable suggestion
			// could burn a hop that a genuinely-connected candidate
			// further down the queue needed.
			continue
		}
		hops++
		note, suggested, ok := tryPeer(conn, id)
		if ok {
			return note, nil
		}
		if suggested != "" && !tried[suggested] {
			// A suggestion jumps the queue rather than joining the back
			// of it: the declining peer has specific, current knowledge
			// ("I recall carol has this") that outranks this fetcher's
			// own generic Score-based ordering, so it's worth trying
			// next even ahead of an already-queued, unscored candidate.
			//
			// AnswerFetch (the usual source of a suggestion) has no way
			// to know whether its own suggestion actually holds the
			// content either — "may optionally point to someone else
			// who might have it" (ADR 0017) is inherently best-effort,
			// not a verified lead. A chain of uninformed suggestions can
			// therefore still spend real hops on peers no more likely to
			// hold the content than the fetcher's own next-ranked
			// candidate would have been; MaxHops bounds the damage, and
			// building a way to verify a suggestion before following it
			// would need a network-wide holdings oracle this ticket does
			// not (and, per ADR 0017/criterion 5, should not) build.
			queue = append([]PeerID{suggested}, queue...)
		}
	}
	return Note{}, ErrNoDirectSource
}

// tryPeer calls conn.Fetch(id) exactly once, returning either the
// parsed-and-verified note (ok=true) or, on a decline, whatever peer it
// suggested trying instead (suggested may be "" either way).
func tryPeer(conn PeerConn, id string) (note Note, suggested PeerID, ok bool) {
	body, err := conn.Fetch(id)
	if err != nil {
		var notHeld *NotHeldError
		if errors.As(err, &notHeld) {
			suggested = notHeld.Suggest
		}
		return Note{}, suggested, false
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		return Note{}, "", false
	}
	evt, verified := parseAndVerifyEvent(id, data)
	if !verified {
		return Note{}, "", false
	}
	return noteFromEvent(&evt), "", true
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
