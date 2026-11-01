package rtc

import (
	"encoding/json"
	"errors"
	"fmt"
)

// hyfae-media/1 frame types: one leading byte, then JSON for the control
// frames and raw bytes for DATA (NIP-webrtc-signaling, "Data-channel
// frames"). Unknown type is fatal for the session — the receiver ends it
// "failed" rather than guessing a peer speaks a newer dialect compatibly.
const (
	FrameOpen byte = 0
	FrameOK   byte = 1
	FrameData byte = 2
	FrameEnd  byte = 3
	FrameErr  byte = 4
)

// ErrUnknownFrame marks a frame whose type byte is not in the table.
// Distinguishing it lets the session end "failed" (protocol violation)
// rather than "cancelled" (a local give-up).
var ErrUnknownFrame = errors.New("rtc: unknown frame type")

type openPayload struct {
	SHA256 string `json:"sha256"`
	CID    string `json:"cid,omitempty"`
}
type okPayload struct {
	Size int64 `json:"size"`
}
type endPayload struct {
	SHA256 string `json:"sha256"`
}
type errPayload struct {
	Reason string `json:"reason"`
	// Code is the refusal's kind, one of the Refusal* constants, empty when the
	// refuser is not asked to classify (the blob plane never is — its ladder
	// walks on whatever an ERR says). omitempty so a pre-code peer's frame is
	// byte-identical to what it was, and a post-code peer reads "" and knows the
	// sender predates the field rather than guessing a kind.
	Code string `json:"code,omitempty"`
	// Suggest optionally names another peer who MIGHT hold the event, as a
	// pubkey hex. Empty means nobody was named.
	//
	// This is a stranger-written string that a fetcher will act on by dialling it,
	// which is why DecodeFrame drops it unless it is shaped like a pubkey (see
	// validSuggest): without that gate a peer could put arbitrary bytes into
	// another node's peer-id slots, and every place that later reads a PeerID
	// would have to remember to re-check one field of one frame type.
	Suggest string `json:"suggest,omitempty"`
}

func encodeJSON(typ byte, v any) []byte {
	body, err := json.Marshal(v)
	if err != nil {
		// Every payload here is a plain struct of strings/ints —
		// unreachable by construction; surface rather than swallow if a
		// future field ever breaks that.
		panic("rtc: frame marshal: " + err.Error())
	}
	out := make([]byte, 0, 1+len(body))
	out = append(out, typ)
	return append(out, body...)
}

// EncodeOpen opens a transfer: the fetcher names the blob it expects, so
// a server that lost possession between who-has and OPEN says so with ERR
// instead of streaming silence.
func EncodeOpen(sha256, cid string) []byte {
	return encodeJSON(FrameOpen, openPayload{SHA256: sha256, CID: cid})
}

// EncodeOK confirms possession (re-checked at OPEN time) and states the
// size the fetcher should see before END.
func EncodeOK(size int64) []byte { return encodeJSON(FrameOK, okPayload{Size: size}) }

// EncodeData wraps one blob segment. The chunk is copied — pion may
// recycle the returned buffer into a write pool.
func EncodeData(chunk []byte) []byte {
	out := make([]byte, 1+len(chunk))
	out[0] = FrameData
	copy(out[1:], chunk)
	return out
}

// EncodeEnd echoes the hash the fetcher asked for: an END naming a
// different sha256 is a protocol error even before the byte-level hash
// check runs.
func EncodeEnd(sha256 string) []byte { return encodeJSON(FrameEnd, endPayload{SHA256: sha256}) }

// The codes an ERR frame may name. Three, each produced by a different branch of
// the peer plane's serve path, and no more: a vocabulary with a code nobody emits
// is a claim about a state the machine cannot reach.
//
// The kind is machine-readable while the reason stays free text on purpose. The
// reason is for a screen — ticket 05's own vocabulary ("trust-gate", "exhausted")
// carried verbatim, so a label is not invented twice — and the code is for the
// asker's branch, which must not turn on substring matching over a string whose
// job is to be read. Before the code existed the two were one string, which meant
// a peer could not tell "she does not have it" from "she will not give it to me"
// without parsing prose.
const (
	// RefusalNotHeld: the responder does not hold this event at all.
	RefusalNotHeld = "not_held"
	// RefusalDeclined: the responder holds it and will not serve it to this
	// requester on this ask (a trust verdict, or a spent welcome window). The
	// distinction from NotHeld is the asker's whole reason for reading the code:
	// one is a miss to route around, the other is a rate limit to back off from.
	RefusalDeclined = "declined"
	// RefusalUnavailable: this node cannot serve this at all — it runs no serve
	// hook, or the content is past this plane's ceiling. A "cannot", not a "will
	// not", and retrying it against the same node will not change.
	RefusalUnavailable = "unavailable"
)

// EncodeErr ends this attempt terminally; the fetcher treats it as a
// failed source and the ladder walks on. It states no code and names no peer,
// which is the honest encoding for the blob plane: its caller's next move is the
// same for every refusal (walk the ladder), so a code there would be a field
// asserting a distinction nobody draws.
func EncodeErr(reason string) []byte { return EncodeRefusal("", "", reason) }

// EncodeRefusal is EncodeErr with the kind of refusal named, and optionally
// another peer to ask instead, for the peer plane where the asker has a real
// choice to make (see the Refusal* constants). suggest is a pubkey hex, or "" for
// nobody named; anything else is dropped rather than encoded, because a half-shaped
// suggestion is the one value a receiver cannot act on and cannot tell apart from a
// withheld one.
func EncodeRefusal(code, suggest, reason string) []byte {
	if !validSuggest(suggest) {
		suggest = ""
	}
	return encodeJSON(FrameErr, errPayload{Reason: reason, Code: code, Suggest: suggest})
}

// validSuggest reports whether s is shaped like a pubkey: 64 lowercase hex
// characters. Lowercase-only is not a typo over the network package's hex64 check —
// a suggestion is consumed by comparing it, byte for byte, against the peer ids this
// node already holds, and every one of those is lowercase, so an uppercase
// suggestion would be accepted here and then match nothing forever. Rejecting it is
// the honest answer: the field is either actionable or absent.
func validSuggest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}

// Frame is a decoded data-channel message.
type Frame struct {
	Type    byte
	SHA256  string // FrameOpen, FrameEnd
	CID     string // FrameOpen
	Size    int64  // FrameOK
	Reason  string // FrameErr
	Code    string // FrameErr, one of the Refusal* constants or "" (see those)
	Suggest string // FrameErr, a pubkey this peer named as worth asking instead, or ""
	Data    []byte // FrameData (zero-copy view onto the input buffer)
}

// DecodeFrame parses one wire frame. Control payloads are JSON, so a
// truncated or malformed body is an error even when the type byte is
// legal — both end the session "failed".
func DecodeFrame(b []byte) (Frame, error) {
	if len(b) == 0 {
		return Frame{}, errors.New("rtc: empty frame")
	}
	typ, body := b[0], b[1:]
	switch typ {
	case FrameData:
		return Frame{Type: FrameData, Data: body}, nil
	case FrameOpen:
		var p openPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: OPEN frame: %w", err)
		}
		if p.SHA256 == "" {
			return Frame{}, errors.New("rtc: OPEN frame without sha256")
		}
		return Frame{Type: FrameOpen, SHA256: p.SHA256, CID: p.CID}, nil
	case FrameOK:
		var p okPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: OK frame: %w", err)
		}
		if p.Size < 0 {
			return Frame{}, errors.New("rtc: OK frame with negative size")
		}
		return Frame{Type: FrameOK, Size: p.Size}, nil
	case FrameEnd:
		var p endPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: END frame: %w", err)
		}
		return Frame{Type: FrameEnd, SHA256: p.SHA256}, nil
	case FrameErr:
		var p errPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: ERR frame: %w", err)
		}
		// No code table is enforced here on purpose. A code this build does not
		// know is a peer stating a kind from a newer vocabulary, and killing the
		// session over an unread label would trade a forward-compatibility problem
		// for an availability one — the asker's rule is "recognised or not, it is a
		// refusal", and the reason string still says what the peer said.
		//
		// The suggestion, by contrast, IS shape-checked, and it is the only inbound
		// field in this protocol that gets dialled: a pubkey this build would go on
		// to hand a session to. Not shaped like one means nobody was named, which is
		// the same answer a peer would give by omitting the key.
		suggest := p.Suggest
		if !validSuggest(suggest) {
			suggest = ""
		}
		return Frame{Type: FrameErr, Reason: p.Reason, Code: p.Code, Suggest: suggest}, nil
	default:
		return Frame{}, fmt.Errorf("%w: %d", ErrUnknownFrame, typ)
	}
}
