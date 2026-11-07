package network

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// KindMediaSignal (21006) is the sixth member of the 2100x coordination
// family and the only blob-plane one: every message of a relay-signaled
// WebRTC transfer — who-has, have, choose, offer, answer, ice, end — is
// one ephemeral event of this kind. Spec: docs/nips/webrtc-signaling.md;
// posture: ADR 0038.
//
// Two structural rules carry over from NIP-HR verbatim because they are
// the anti-reflection core: every op is p-tagged to named recipients
// (there is NO broadcast op — who-has addresses its candidate set, not
// the world), and answers flow only to the relays the responder saw the
// request on (SeenOn), never to a destination a payload names. What a
// named relay observes beyond the recipients is metadata only:
// {p, x = sha256, h = handle} plus a NIP-40 expiration of sixty seconds
// — SDP and ICE candidates travel exclusively to peers whose live
// subscription names them, and they are garbage within seconds.
const KindMediaSignal = 21006

// signalOps is the closed op vocabulary; an event naming anything else
// is not a signaling event, full stop (relays cannot be configured for
// this kind, so parse-time strictness is the only gate).
var signalOps = []string{"who-has", "have", "choose", "offer", "answer", "ice", "end"}

// SignalCandidate is one trickle ICE candidate in wire shape — the
// JSON the ice op embeds. It mirrors what an RTCPeerConnection
// exchanges (candidate line + sdpMid + sdpMLineIndex); the NIP orders
// ice events after the offer/answer they belong to, and the rtc layer
// enforces that ordering against the engine's silent-drop behavior.
type SignalCandidate struct {
	Candidate     string  `json:"candidate"`
	SDPMid        *string `json:"sdpMid,omitempty"`
	SDPMLineIndex *uint16 `json:"sdpMLineIndex,omitempty"`
}

// MediaSignal is one 21006 message. From is display-only: parse stamps
// it from the event author, and no consumer may trust the payload value
// (the NIP-HR identity rule). Recipients mirrors the p tags — the
// fetcher's candidate set on a who-has, a single peer on every other op.
type MediaSignal struct {
	Op        string           `json:"op"`
	From      string           `json:"from,omitempty"`
	Handle    string           `json:"handle"`
	SHA256    string           `json:"sha256"`
	CID       string           `json:"cid,omitempty"`
	Size      int64            `json:"size,omitempty"`
	SDP       string           `json:"sdp,omitempty"`
	Candidate *SignalCandidate `json:"candidate,omitempty"`
	Reason    string           `json:"reason,omitempty"`
	Chunks    []chunking.Piece `json:"chunks,omitempty"`

	Recipients []string `json:"-"`
}

// SignalExpirationTTL is the NIP-40 expiration every signaling event
// carries: sixty seconds. Past that, a stale SDP offer or candidate is
// not worth relaying — a still-live handshake re-issues.
const SignalExpirationTTL = 60 * time.Second

// SignedNote builds the wire event for one signaling message: p tags
// from Recipients, x = sha256, h = handle, expiration = at+60, content
// JSON per the NIP. It is the blob-plane member of the signed-emit
// seam — wssConn.Publish carries Raw and never signs (ADR 0002), and
// ephemeral kinds get no second chance, so the signature is minted
// here, at the top, exactly once.
func (s MediaSignal) SignedNote(signer SignerOfEvents, author social.Contact, at time.Time) (Note, error) {
	if signer == nil {
		return Note{}, fmt.Errorf("network: media signal needs a signer")
	}
	if !slices.Contains(signalOps, s.Op) {
		return Note{}, fmt.Errorf("network: media signal unknown op %q", s.Op)
	}
	if s.Handle == "" || !isHex64(s.SHA256) {
		return Note{}, fmt.Errorf("network: media signal %s lacks handle or sha256", s.Op)
	}
	if len(s.Recipients) == 0 {
		return Note{}, fmt.Errorf("network: media signal %s has no recipients (there is no broadcast op)", s.Op)
	}
	if s.Op != "who-has" && len(s.Recipients) != 1 {
		return Note{}, fmt.Errorf("network: media signal %s must name exactly one recipient", s.Op)
	}
	if len(s.Chunks) > 0 && s.Op != "have" {
		return Note{}, fmt.Errorf("network: media signal %s carries a chunk manifest", s.Op)
	}
	if len(s.Chunks) > chunking.MaxPieces {
		return Note{}, fmt.Errorf("network: chunk manifest exceeds %d pieces", chunking.MaxPieces)
	}
	if len(s.Chunks) > 0 {
		body, _ := json.Marshal(s.Chunks) // Pieces contain only JSON scalar fields.
		if len(body) > chunking.MaxManifestBytes {
			return Note{}, fmt.Errorf("network: chunk manifest exceeds %d encoded bytes", chunking.MaxManifestBytes)
		}
	}
	s.From = author.Node.Pubkey // stamped, same value the signature will certify

	tags := nostr.Tags{}
	for _, r := range s.Recipients {
		tags = append(tags, nostr.Tag{"p", r})
	}
	tags = append(tags,
		nostr.Tag{"x", s.SHA256},
		nostr.Tag{"h", s.Handle},
		nostr.Tag{"expiration", fmt.Sprintf("%d", at.Add(SignalExpirationTTL).Unix())},
	)
	evt := nostr.Event{
		PubKey:    author.Node.Pubkey,
		Kind:      KindMediaSignal,
		Content:   string(mustJSON(s)),
		CreatedAt: nostr.Timestamp(at.Unix()),
		Tags:      tags,
	}
	if err := signer.Sign(&evt); err != nil {
		return Note{}, fmt.Errorf("network: sign media signal: %w", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		return Note{}, fmt.Errorf("network: marshal media signal: %w", err)
	}
	return Note{
		ID:        evt.ID,
		Author:    author,
		Kind:      KindMediaSignal,
		Content:   evt.Content,
		Mentions:  append([]string(nil), s.Recipients...),
		Timestamp: at,
		Raw:       raw,
	}, nil
}

// ParseMediaSignal decodes a 21006 note, rejecting anything off the op
// vocabulary, without a sha256/handle, or whose payload From disagrees
// with nothing — rather: From is IGNORED in the payload and stamped
// from the author (NIP-HR's rule; a payload claiming another sender is
// accepted as a display lie, never as an identity). Recipients are read
// back from the note's p tags, not the payload.
func ParseMediaSignal(note Note) (MediaSignal, bool) {
	ms, ok := parseEvent[MediaSignal](note, KindMediaSignal, func(ms MediaSignal) bool {
		if !slices.Contains(signalOps, ms.Op) || ms.Handle == "" || !isHex64(ms.SHA256) ||
			len(ms.Chunks) > chunking.MaxPieces || len(ms.Chunks) > 0 && ms.Op != "have" {
			return false
		}
		body, _ := json.Marshal(ms.Chunks)
		return len(body) <= chunking.MaxManifestBytes
	})
	if !ok {
		return MediaSignal{}, false
	}
	ms.Recipients = note.Mentions
	return ms, true
}

// isHex64 guards the x-tag/payload sha256 shape: 64 hex chars, the same
// check the wantlist family applies to event ids.
func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

func (s *MediaSignal) stampFrom(pubkey string) { s.From = pubkey }
