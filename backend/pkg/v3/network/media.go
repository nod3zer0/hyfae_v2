package network

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

// NIP-92 imeta field names plus the Hyfae P2P extensions carried on the
// same tag: cid (Bitswap) and fallback (a Yggdrasil-served mirror) are how
// a swarm-enabled Hyfae client finds the blob off-relay, and are silently
// ignored by any client that only understands NIP-92 proper.
const (
	imetagFieldURL      = "url"
	imetagFieldMime     = "m"
	imetagFieldSHA256   = "x"
	imetagFieldDim      = "dim"
	imetagFieldBlurhash = "blurhash"
	imetagFieldCID      = "cid"
	imetagFieldFallback = "fallback"
)

// MediaToImetaTag builds a NIP-92 imeta tag from an attachment. Field
// order matches the declaration above purely for test stability — the
// tag's inner strings are positional "key value" pairs, unordered per
// the NIP.
func MediaToImetaTag(m MediaAttachment) nostr.Tag {
	tag := nostr.Tag{"imeta"}
	if m.URL != "" {
		tag = append(tag, imetagFieldURL+" "+m.URL)
	}
	if m.MIMEType != "" {
		tag = append(tag, imetagFieldMime+" "+m.MIMEType)
	}
	if m.SHA256 != "" {
		tag = append(tag, imetagFieldSHA256+" "+m.SHA256)
	}
	if m.Width > 0 || m.Height > 0 {
		tag = append(tag, imetagFieldDim+" "+strconv.Itoa(m.Width)+"x"+strconv.Itoa(m.Height))
	}
	if m.Blurhash != "" {
		tag = append(tag, imetagFieldBlurhash+" "+m.Blurhash)
	}
	if m.CID != "" {
		tag = append(tag, imetagFieldCID+" "+m.CID)
	}
	for _, fallback := range NormalizeMediaFallbacks(m.FallbackURLs) {
		tag = append(tag, imetagFieldFallback+" "+fallback)
	}
	return tag
}

// ImetaTagToMedia decodes one imeta tag into an attachment. ok=false when
// the tag doesn't carry any fetchable address (URL or CID) — without one
// of those the attachment is unusable, and the caller treats it as absent.
func ImetaTagToMedia(tag nostr.Tag) (MediaAttachment, bool) {
	if len(tag) < 2 || tag[0] != "imeta" {
		return MediaAttachment{}, false
	}
	var m MediaAttachment
	for _, field := range tag[1:] {
		key, value, ok := strings.Cut(field, " ")
		if !ok {
			continue
		}
		switch key {
		case imetagFieldURL:
			m.URL = value
		case imetagFieldMime:
			m.MIMEType = value
		case imetagFieldSHA256:
			m.SHA256 = value
		case imetagFieldDim:
			if w, h, ok := parseImetaDimensions(value); ok {
				m.Width, m.Height = w, h
			}
		case imetagFieldBlurhash:
			m.Blurhash = value
		case imetagFieldCID:
			m.CID = value
		case imetagFieldFallback:
			m.FallbackURLs = append(m.FallbackURLs, value)
		}
	}
	m.FallbackURLs = NormalizeMediaFallbacks(m.FallbackURLs)
	if m.URL == "" && m.CID == "" {
		return MediaAttachment{}, false
	}
	return m, true
}

const maxMediaFallbacks = 4

// NormalizeMediaFallbacks bounds and deduplicates direct-file mirror hints.
// These URLs are attacker-authored until the fetched bytes pass the sha256
// gate, so the list cannot become an unbounded download plan.
func NormalizeMediaFallbacks(urls []string) []string {
	out := make([]string, 0, min(len(urls), maxMediaFallbacks))
	seen := make(map[string]struct{}, len(urls))
	for _, candidate := range urls {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || len(candidate) > 2048 {
			continue
		}
		if _, duplicate := seen[candidate]; duplicate {
			continue
		}
		seen[candidate] = struct{}{}
		out = append(out, candidate)
		if len(out) == maxMediaFallbacks {
			break
		}
	}
	return out
}

// MediaFromNoteRaw re-derives the Media list from a note's Raw wire form —
// the storage layer's read path (repository.sql.noteFromRow) reconstructs
// a Note from persisted columns but Raw is the only place imeta tags
// still live, so this is what lets a media-carrying post round-trip
// through the repository and out the feed.
//
// Malformed or absent Raw is not an error: a note saved before ticket 13
// introduced Raw simply has no media to derive. Callers get the empty
// list back, not a failure.
func MediaFromNoteRaw(raw []byte) []MediaAttachment {
	if len(raw) == 0 {
		return nil
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return nil
	}
	return MediaFromEvent(&evt)
}

// MediaFromEvent extracts every valid imeta attachment from an event's
// tags. Used by the post module's own noteFromEvent as well as by
// MediaFromNoteRaw above.
func MediaFromEvent(evt *nostr.Event) []MediaAttachment {
	var out []MediaAttachment
	for _, tag := range evt.Tags {
		if m, ok := ImetaTagToMedia(tag); ok {
			out = append(out, m)
		}
	}
	return out
}

func parseImetaDimensions(s string) (w, h int, ok bool) {
	l, r, found := strings.Cut(s, "x")
	if !found {
		return 0, 0, false
	}
	wi, err := strconv.Atoi(l)
	if err != nil {
		return 0, 0, false
	}
	hi, err := strconv.Atoi(r)
	if err != nil {
		return 0, 0, false
	}
	return wi, hi, true
}
