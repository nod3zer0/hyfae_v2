package network

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// KindPeerSignal (21008) is the peer plane's signaling kind: the four
// messages that establish one direct session between two peers — offer,
// answer, ice, end — as ephemeral events. It is the peer-plane twin of
// KindMediaSignal (21006) and shares that kind's rules deliberately; it
// is a separate kind because it must be: signalOps is a closed vocabulary
// enforced at parse time, so peer ops on 21006 are rejected by every node
// already deployed, and MediaSignal requires a hex64 sha256 on every op,
// which a dial cannot honestly supply (an offer names a session handle and
// nothing else — no blob is implied, and inventing a hash to satisfy a
// parser would be a wire lie).
//
// The anti-reflection core is copied, not shared: every op is p-tagged to
// exactly one recipient (there is no broadcast op on this plane at all —
// 21006 permits a candidate set on who-has because a blob has no known
// holder, whereas a dial addresses the peer it wants), answers flow only to
// the relays that carried the request (SeenOn, enforced by the leg that
// relays these, not by the payload), and what a named relay observes beyond
// the recipients is {p, h, expiration} plus a NIP-40 expiry of sixty
// seconds. SDP and ICE candidates reach only peers whose live subscription
// names them, and go stale within a minute.
//
// Like 21006, this kind is deliberately absent from IsCoordinationKind and
// CoordinationKinds: those two lists drive the responder leg's subscription
// and the Mirror's no-re-broadcast rule, and the rtc leg stands its own
// p-tagged subscription over both kinds instead of riding the responder
// leg. Adding 21008 there would subscribe the same events twice to two
// different consumers.
const KindPeerSignal = 21008

// peerSignalOps is this kind's closed op vocabulary — the dial path and
// nothing more. Discovery ops (who-has/have/choose) belong to the blob
// plane: a peer session is dial-triggered, so the requester already knows
// who it wants and the ranker (ticket 03) already said in what order.
// Anything naming another op is not a peer signaling event, and since
// relays cannot be configured for this kind, parse-time strictness is the
// only gate there is.
var peerSignalOps = []string{"offer", "answer", "ice", "end"}

// PeerSignal is one 21008 message. From is display-only: parse stamps it
// from the event author and no consumer may trust the payload value (the
// NIP-HR identity rule, the same one MediaSignal applies). Recipients
// mirrors the p tags — always exactly one peer.
type PeerSignal struct {
	Op        string           `json:"op"`
	From      string           `json:"from,omitempty"`
	Handle    string           `json:"handle"`
	SDP       string           `json:"sdp,omitempty"`
	Candidate *SignalCandidate `json:"candidate,omitempty"`
	Reason    string           `json:"reason,omitempty"`

	Recipients []string `json:"-"`
}

// SignedNote builds the wire event for one peer-plane message: one p tag,
// h = handle, expiration = at + SignalExpirationTTL, content JSON. There is
// no x tag, because there is no blob — see the kind's doc. Like
// MediaSignal.SignedNote it is the peer-plane member of the signed-emit
// seam: wssConn.Publish carries Raw and never signs (ADR 0002), ephemeral
// kinds get no second chance, so the signature is minted here once.
func (s PeerSignal) SignedNote(signer SignerOfEvents, author social.Contact, at time.Time) (Note, error) {
	if signer == nil {
		return Note{}, fmt.Errorf("network: peer signal needs a signer")
	}
	if !slices.Contains(peerSignalOps, s.Op) {
		return Note{}, fmt.Errorf("network: peer signal unknown op %q", s.Op)
	}
	if s.Handle == "" {
		return Note{}, fmt.Errorf("network: peer signal %s lacks a handle", s.Op)
	}
	if len(s.Recipients) != 1 {
		return Note{}, fmt.Errorf("network: peer signal %s must name exactly one recipient, got %d", s.Op, len(s.Recipients))
	}
	s.From = author.Node.Pubkey // stamped, same value the signature will certify

	tags := nostr.Tags{
		{"p", s.Recipients[0]},
		{"h", s.Handle},
		{"expiration", fmt.Sprintf("%d", at.Add(SignalExpirationTTL).Unix())},
	}
	evt := nostr.Event{
		PubKey:    author.Node.Pubkey,
		Kind:      KindPeerSignal,
		Content:   string(mustJSON(s)),
		CreatedAt: nostr.Timestamp(at.Unix()),
		Tags:      tags,
	}
	if err := signer.Sign(&evt); err != nil {
		return Note{}, fmt.Errorf("network: sign peer signal: %w", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return Note{}, fmt.Errorf("network: marshal peer signal: %w", err)
	}
	return Note{
		ID:        evt.ID,
		Author:    author,
		Kind:      KindPeerSignal,
		Content:   evt.Content,
		Mentions:  append([]string(nil), s.Recipients...),
		Timestamp: at,
		Raw:       raw,
	}, nil
}

// ParsePeerSignal decodes a 21008 note, rejecting any other kind, an op off
// the vocabulary, or a payload with no handle. A payload claiming another
// sender is a display lie, never an identity: parseEvent overwrites From
// with the authenticated author. Recipients come from the p tags, not the
// payload.
//
// The validity predicate deliberately does NOT re-check the recipient count.
// The sender enforces it; a receiver that dropped a correctly signed offer
// because a relay had mangled its tags would lose a session over metadata
// nobody's safety depends on — the p tag is what made the event reach this
// peer in the first place, so by the time it is in hand, "exactly one
// recipient" has already been paid for. MediaSignal applies the same
// asymmetry to its own recipient rule.
func ParsePeerSignal(note Note) (PeerSignal, bool) {
	ps, ok := parseEvent[PeerSignal](note, KindPeerSignal, func(ps PeerSignal) bool {
		return slices.Contains(peerSignalOps, ps.Op) && ps.Handle != ""
	})
	if !ok {
		return PeerSignal{}, false
	}
	ps.Recipients = note.Mentions
	return ps, true
}

func (s *PeerSignal) stampFrom(pubkey string) { s.From = pubkey }
