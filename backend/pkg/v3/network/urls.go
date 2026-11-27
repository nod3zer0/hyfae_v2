package network

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

// Objects (the objects feature, .scratch/objects/spec.md): a post's link
// references ride the note as ordinary "r" tags, extracted from the body
// at compose time and light-normalized so two spellings of one resource
// count as one object. The media half of the object space needs no new
// vocabulary — NIP-92 imeta already carries each attachment's SHA256.

// urlPattern matches an absolute http(s) URL inside free prose. The body
// is unstructured text, so the scan is deliberately permissive on the
// inside and strict at the ends: anything that is not a URL character
// (whitespace, quote brackets) ends the match, and trailing sentence
// punctuation is trimmed before normalization.
var urlPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

// trailingURLPunctuation is the sentence punctuation a URL can pick up
// when prose ends around it ("see https://example.com/a.") without being
// part of the resource. Trimmed right-to-left before normalization.
const trailingURLPunctuation = ".,;:!?)'\"»›]}"

// ExtractURLs scans free prose for absolute http(s) URLs and returns them
// light-normalized, deduplicated, first-occurrence order preserved.
// Non-URL text is never guessed into a link: bare domains do not match
// (grilling Q16 — a wrong object is worse than a missed one, because
// subscribe and block state attach to it).
func ExtractURLs(content string) []string {
	matches := urlPattern.FindAllString(content, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, len(matches))
	for _, raw := range matches {
		normalized := NormalizeURL(strings.TrimRight(raw, trailingURLPunctuation))
		if normalized == "" {
			continue
		}
		if _, dup := seen[normalized]; dup {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

// NormalizeURL applies the objects spec's light normalization: lowercase
// scheme and host, strip the scheme's default port, drop the fragment
// (display-only, never part of the resource's identity), and strip a
// trailing slash that only closes an empty path. Path and query are
// otherwise untouched — no tracker-parameter stripping, no canonical
// chase. Returns the empty string for anything that is not an absolute
// http(s) URL.
func NormalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	if parsed.Host == "" {
		return ""
	}
	// Lowercase scheme and host only: URL paths are case-sensitive and
	// the normalization must never rewrite what the author linked.
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Host)
	if h, port, ok := strings.Cut(host, ":"); ok {
		if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
			host = h
		}
	}
	parsed.Host = host
	parsed.Fragment = ""
	parsed.RawFragment = ""
	if parsed.Path == "/" {
		parsed.Path = ""
	}
	return parsed.String()
}

// URLsFromEvent returns the normalized URL objects an event's r tags
// declare. Re-normalized on read so a stamp written by any build
// converges to the one identity (the same defensive read Media does for
// imeta); junk r tags (never written by this codebase) resolve to the
// empty string and drop out.
func URLsFromEvent(evt *nostr.Event) []string {
	var out []string
	for tag := range evt.Tags.FindAll("r") {
		normalized := NormalizeURL(tag[1])
		if normalized == "" {
			continue
		}
		out = append(out, normalized)
	}
	return dedupeURLs(out)
}

// URLsFromNoteRaw re-derives the URL objects from a note's raw signed
// form — the same rule Media/Anchor/Lang follow: tag-carried fields have
// no storage column of their own, so repository reads re-derive them
// from Raw or lose them on every round-trip.
func URLsFromNoteRaw(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return nil
	}
	return URLsFromEvent(&evt)
}

func dedupeURLs(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, u := range in {
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}
