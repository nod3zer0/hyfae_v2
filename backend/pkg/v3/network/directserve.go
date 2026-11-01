package network

import (
	"bytes"
	"io"
	"sync"
)

// DirectServer is the responder side of the peer plane: the same gate
// ticket 05 put in front of the relay plane, applied to a direct session.
//
// It exists because the two planes could not share a serve path by
// construction. Before this type, AnswerFetch read the ContentSource with no
// policy and no meter, so a stranger we accepted a session from got
// unbounded bytes while the same stranger got a welcome window's worth over
// the relay plane — the identical bytes, to the identical pubkey, with the
// identical cost, and no reason for the difference. Since the peer plane is
// what makes a direct session reachable by anyone who can dial us, the gate
// had to move in with it rather than stay behind on the other rung.
//
// Composition over a new mechanism is the point: Policy and Meter are the
// *same* values the host hands the Fulfiller, so one requester's window is
// one window, spent by both rungs together. A second meter would let a
// stranger take 4 MiB/hour twice, which is not a rate limit with extra
// steps — and the ask/charge/refund arithmetic here is deliberately the
// fulfiller's shape (Decide, then Reserve at the last moment, then Release
// what never went out) so a reader who knows one recognises the other.
//
// Every field is optional and each nil says something specific, in the same
// direction the rest of this package reads nil:
//
//   - Policy nil — the pre-gate posture (legacyServing): serve, cap nothing.
//     This is what AnswerFetch actually did before this type existed — it
//     read the source with no judgement at all — so a host that has wired no
//     gate keeps the behaviour it shipped with rather than acquiring a
//     silent refusal, and the composition root opts into the gate by passing
//     the policy it already gave its fulfiller.
//   - Meter nil — no window to spend. Only meaningful alongside a Policy that
//     grants nothing capped; the fulfiller reasons the same way
//     (ReasonNoMeter).
//   - Source nil — we hold nothing, which is stated as a decline rather than
//     a nil-pointer panic in a path a stranger drives.
//   - Peers nil — no session pool, so a decline cannot suggest anyone.
type DirectServer struct {
	Policy ServePolicy
	Meter  ContentMeter
	Source ContentSource
	Peers  *PeerManager
}

// ServeDeclined is the gate's own refusal: not "we don't hold it" but "we
// hold it and you are not getting it on this ask". Reason is the policy's own
// Reason string, carried verbatim for the same reason the fulfiller carries it
// — ticket 08 renders these in the Diagnostics panel, and a label invented
// here would be a second vocabulary for one decision.
//
// The distinction is not cosmetic. A caller that treats every refusal as
// "not held" cannot tell a peer that needs a welcome window to expire from
// one that needs to earn trust, and a peer that cannot tell has no way to
// stop retrying the un-winnable ask.
type ServeDeclined struct {
	Reason  string
	Verdict Verdict
}

func (e *ServeDeclined) Error() string {
	return "network: serving refused (" + e.Verdict.String() + "): " + e.Reason
}

// ServeFetch answers one direct ask for hash from requester, returning the
// verbatim signed event and its exact byte count — the count is what a
// framed transport (rtc's peer plane) puts in its OK frame before a byte
// moves, so it is returned rather than left to be measured off the reader.
//
// The order is the fulfiller's and for the same reasons: look up first, so a
// peer that is refused is refused over content we actually hold; Decide next
// (a pure read, so a refusal costs its requester nothing); Reserve last, at
// the moment bytes are committed, so a request refused by the source or the
// policy never books anything against the requester's window.
//
// What is served is metered against what *leaves*: the returned ReadCloser
// books the reservation and, on Close, hands back the part nobody read. That
// is the difference from the relay path, where delivery is a synchronous
// send the fulfiller can refund the instant it fails. Here the puller is
// rtc, and it may stop early — a peer that hangs up after 200 KiB of a 2 MiB
// event must not have paid 2 MiB, and we must not have given it away.
func (s *DirectServer) ServeFetch(requester PeerID, hash string) (io.ReadCloser, int64, error) {
	var note Note
	if s.Source != nil {
		note, _ = s.Source.Get(hash)
	}
	if len(note.Raw) == 0 {
		return nil, 0, declineFetch(s.Peers, requester)
	}
	size := int64(len(note.Raw)) // served verbatim, so the wire cost is exactly this
	dec := s.ask(requester)

	// One item, whole or not at all: an event is the smallest unit this plane
	// speaks, and half a signed event is not content, it is a parse error.
	// Fit owns that arithmetic (see Allowance.Fit's fail-closed contract) —
	// handed a one-element ask it either returns it or returns nil, which is
	// the same answer as "does it fit" without a second copy of the rule.
	//
	// The policy's cap is honoured here rather than merely consulted: its
	// contract is that Content is the most this requester may receive on this
	// ask, and an implementation that read a nonzero cap as "yes" and then let
	// the meter's (larger) window decide would serve past the number the policy
	// wrote down.
	held := []Note{note}
	if len(dec.Content.Fit(held)) == 0 {
		return nil, 0, &ServeDeclined{Reason: dec.Reason, Verdict: dec.Verdict}
	}
	if s.Meter == nil || dec.Content.Uncapped() {
		return io.NopCloser(bytes.NewReader(note.Raw)), size, nil
	}

	granted := s.Meter.Reserve(string(requester), 1, size)
	if len(granted.Fit(held)) == 0 {
		// Decide granted something and the window did not: the requester spent
		// it between the two calls, which is a race, not a policy change.
		return nil, 0, &ServeDeclined{Reason: ReasonExhausted, Verdict: dec.Verdict}
	}
	return &meteredBody{
		Reader: bytes.NewReader(note.Raw),
		meter:  s.Meter,
		peer:   requester,
		booked: granted.Bytes,
		items:  granted.Items,
	}, size, nil
}

// ask is this server's serving question for one requester. With a policy
// installed it is that policy's answer, unchanged — Reason included, since
// that string is what a screen shows; with none it is the pre-gate posture
// spelled once in legacyServing, shared with fulfiller.go so the two serve
// paths cannot drift on what "this host never installed a gate" means.
func (s *DirectServer) ask(requester PeerID) Decision {
	if s.Policy != nil {
		return s.Policy.Decide(string(requester), AskContent)
	}
	return legacyServing(AskContent)
}

// meteredBody is the reservation as an io.ReadCloser: bytes are counted as
// they are read and Close returns the remainder, so a window records the
// transfer this node actually made.
//
// The item charge follows delivery rather than the byte count: nothing read
// means the item never left and comes back, anything read means it did and
// stays spent. Partial bytes refund partially. Close is idempotent because a
// framing layer that closes on both its error and its success path is a
// normal thing for one to do, and double-refunding would hand a requester
// back more window than it ever spent.
type meteredBody struct {
	Reader *bytes.Reader
	meter  ContentMeter
	peer   PeerID
	booked int64
	items  int

	mu    sync.Mutex
	read  int64
	spent bool
}

func (m *meteredBody) Read(p []byte) (int, error) {
	n, err := m.Reader.Read(p)
	if n > 0 {
		m.mu.Lock()
		m.read += int64(n)
		m.mu.Unlock()
	}
	return n, err
}

func (m *meteredBody) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.spent {
		return nil
	}
	m.spent = true
	items := 0
	if m.read == 0 {
		items = m.items
	}
	// booked minus delivered is at most what was booked, so this can never
	// credit a window beyond its own reservation even if the reader is
	// driven twice.
	m.meter.Release(string(m.peer), items, m.booked-m.read)
	return nil
}
