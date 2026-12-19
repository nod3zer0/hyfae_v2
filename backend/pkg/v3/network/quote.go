package network

import (
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

// QuoteIDFromEvent reads NIP-18's `q` marker: an ordinary kind-1 post
// quoting another event. It is NOT a thread relationship. The q tag is
// deliberately not mapped to ReplyTo, which remains NIP-10 e/root/parent
// semantics, so a quote appears in feeds without joining the original's
// comment thread. Additional q tags are ignored after the first, matching
// the one-embedded-source v1 rendering contract.
func QuoteIDFromEvent(evt *nostr.Event) string {
	if evt == nil || evt.Kind != 1 {
		return ""
	}
	for _, tag := range evt.Tags {
		if len(tag) < 2 || tag[0] != "q" {
			continue
		}
		id := strings.TrimSpace(tag[1])
		if strings.HasPrefix(id, "31923:") {
			parts := strings.SplitN(id, ":", 3)
			if len(parts) != 3 || parts[2] == "" {
				return ""
			}
			decoded, err := hex.DecodeString(parts[1])
			if err != nil || len(decoded) != 32 {
				return ""
			}
			return id
		}
		decoded, err := hex.DecodeString(id)
		if err != nil || len(decoded) != 32 {
			return ""
		}
		return id
	}
	return ""
}

// QuoteIDFromNoteRaw preserves the original event's reference across
// repository reads. No column is needed: raw signed bytes remain the
// authoritative source, exactly the imeta/anchor/lang reconstruction rule.
func QuoteIDFromNoteRaw(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return ""
	}
	return QuoteIDFromEvent(&evt)
}
