package rtc

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/chunking"
)

// hyfae-media/1 frame types: one leading byte, then JSON for the control
// frames and raw bytes for DATA (NIP-webrtc-signaling, "Data-channel
// frames"). Unknown type is fatal for the session — the receiver ends it
// "failed" rather than guessing a peer speaks a newer dialect compatibly.
const (
	FrameOpen    byte = 0
	FrameOK      byte = 1
	FrameData    byte = 2
	FrameEnd     byte = 3
	FrameErr     byte = 4
	FrameRequest byte = 5 // request one independently identified UnixFS leaf
	FrameChunk   byte = 6 // JSON length + leaf metadata + complete raw leaf
)

// ErrUnknownFrame marks a frame whose type byte is not in the table.
// Distinguishing it lets the session end "failed" (protocol violation)
// rather than "cancelled" (a local give-up).
var ErrUnknownFrame = errors.New("rtc: unknown frame type")

type openPayload struct {
	SHA256 string `json:"sha256"`
	CID    string `json:"cid,omitempty"`
	Swarm  bool   `json:"swarm,omitempty"`
}
type okPayload struct {
	Size int64 `json:"size"`
}
type endPayload struct {
	SHA256 string `json:"sha256"`
}
type errPayload struct {
	Reason string `json:"reason"`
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

func EncodeSwarmOpen(sha256, cid string) []byte {
	return encodeJSON(FrameOpen, openPayload{SHA256: sha256, CID: cid, Swarm: true})
}

func EncodeRequest(piece chunking.Piece) []byte {
	return encodeJSON(FrameRequest, piece)
}

// EncodeChunk keeps the leaf identity with its bytes. The receiver must match
// the metadata to an outstanding request before accepting even a valid CID.
func EncodeChunk(piece chunking.Piece, data []byte) []byte {
	header, err := json.Marshal(piece)
	if err != nil {
		panic("rtc: chunk marshal: " + err.Error())
	}
	out := make([]byte, 5+len(header)+len(data))
	out[0] = FrameChunk
	binary.BigEndian.PutUint32(out[1:5], uint32(len(header)))
	copy(out[5:], header)
	copy(out[5+len(header):], data)
	return out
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

// EncodeErr ends this media attempt terminally; the ladder walks on.
func EncodeErr(reason string) []byte { return encodeJSON(FrameErr, errPayload{Reason: reason}) }

// Frame is a decoded data-channel message.
type Frame struct {
	Type   byte
	SHA256 string         // FrameOpen, FrameEnd
	CID    string         // FrameOpen
	Size   int64          // FrameOK
	Reason string         // FrameErr
	Swarm  bool           // FrameOpen, chunk-request dialect
	Piece  chunking.Piece // FrameRequest, FrameChunk
	Data   []byte         // FrameData (zero-copy view onto the input buffer)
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
		return Frame{Type: FrameOpen, SHA256: p.SHA256, CID: p.CID, Swarm: p.Swarm}, nil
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
	case FrameRequest:
		var p chunking.Piece
		if err := json.Unmarshal(body, &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: chunk request: %w", err)
		}
		if p.Index < 0 || p.Offset < 0 || p.Size < 0 || p.Size > maxFetchBytes || p.CID == "" {
			return Frame{}, errors.New("rtc: invalid chunk request")
		}
		return Frame{Type: FrameRequest, Piece: p}, nil
	case FrameChunk:
		if len(body) < 4 {
			return Frame{}, errors.New("rtc: chunk without metadata length")
		}
		n := int(binary.BigEndian.Uint32(body[:4]))
		if n <= 0 || n > 16<<10 || n > len(body)-4 {
			return Frame{}, errors.New("rtc: invalid chunk metadata length")
		}
		var p chunking.Piece
		if err := json.Unmarshal(body[4:4+n], &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: chunk metadata: %w", err)
		}
		if int64(len(body)-4-n) != p.Size || p.Size < 0 || p.Size > maxFetchBytes {
			return Frame{}, errors.New("rtc: chunk size does not match its payload")
		}
		return Frame{Type: FrameChunk, Piece: p, Data: body[4+n:]}, nil
	case FrameErr:
		var p errPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return Frame{}, fmt.Errorf("rtc: ERR frame: %w", err)
		}
		return Frame{Type: FrameErr, Reason: p.Reason}, nil
	default:
		return Frame{}, fmt.Errorf("%w: %d", ErrUnknownFrame, typ)
	}
}
