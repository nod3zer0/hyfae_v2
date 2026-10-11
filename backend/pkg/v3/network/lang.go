package network

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/nbd-wtf/go-nostr"
)

// LangLabelNamespace is the NIP-32 label namespace this codebase writes
// for a note's self-reported language (PR#2451's spelling; the merged
// NIP-32 text still shows ISO-639-1, so both are READ, only this one
// is written — spec decision 4 of the i18n spec).
const LangLabelNamespace = "lang"

// legacyLangNamespace is the merged NIP-32's own example namespace for
// language labels. Pre-PR data carries this mark; reading it costs one
// extra string comparison per tag and buys interop.
const legacyLangNamespace = "ISO-639-1"

// LangFromEvent extracts a note's self-reported language from its
// NIP-32 label tags. The merged spec's ISO-639-1 namespace and
// PR#2451's lang namespace are both honored; unknown marks are
// ignored; an absent label — or the explicit "und" — is the empty
// string: *unspecified*, deliberately never "English". An unknown
// value is carried verbatim: an author who writes "la" gets "la"
// back, we do not rewrite someone's assertion. Several l tags may be
// present when the content really is multilingual; the first wins.
// The result is lowercased whole (normalize-on-read: the frontend
// never sees two spellings of the same fact).
func LangFromEvent(evt *nostr.Event) string {
	for _, tag := range evt.Tags {
		if len(tag) < 3 || tag[0] != "l" {
			continue
		}
		if tag[2] != LangLabelNamespace && tag[2] != legacyLangNamespace {
			continue
		}
		v := strings.ToLower(strings.TrimSpace(tag[1]))
		if v == "und" {
			return "" // the author does not know; v1 reads it as no tag
		}
		return v
	}
	return ""
}

// LangFromNoteRaw re-derives the language from the stored raw event,
// the same rule AnchorFromNoteRaw applies to Anchor: the label lives
// only in the note's wire form, so a repository read must re-derive
// it from Raw or it would be lost on every round-trip. A note saved
// before languages existed, or whose raw form is unparseable, simply
// reports empty.
func LangFromNoteRaw(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return ""
	}
	return LangFromEvent(&evt)
}

// LangTagsFor renders the authoring-side label pair for a language
// code, or nil when the code is empty (unspecified emits NO tag —
// PR#2451: "An absent lang label means the language is unspecified").
func LangTagsFor(lang string) nostr.Tags {
	if lang == "" {
		return nil
	}
	return nostr.Tags{
		{"L", LangLabelNamespace},
		{"l", lang, LangLabelNamespace},
	}
}

// langSubtagPattern accepts a syntactically plausible BCP-47 tag:
// 2-8 letter primary subtag, then dashed alphanumeric subtags of 2-8
// runes (case-normalized to lowercase — language tags are by
// convention lowercase, script subtags uppercase, but lowercasing
// the whole tag is what normalize-on-read already does and keeps the
// two directions symmetrical). Not a full BCP-47 parser, by decision
// (i18n ticket 03 scope 1): the honesty rule prefers rejecting junk
// over validating against the registry.
var langSubtagPattern = regexp.MustCompile(`^[a-z]{2,8}(-[a-z0-9]{2,8})*$`)

// NormalizeLang validates and normalizes an author-supplied language
// code. Empty/whitespace means "no language" (the caller emits no
// tag); junk that cannot be a BCP-47 tag is rejected as empty too —
// the composer treats it as unspecified rather than writing garbage
// onto the wire. The canonical form lowercases the whole tag: the
// read path (LangFromEvent) lowercases too, so one representation
// exists everywhere and the frontend never sees two spellings of the
// same fact.
func NormalizeLang(in string) string {
	t := strings.ToLower(strings.TrimSpace(in))
	if t == "" {
		return ""
	}
	if !langSubtagPattern.MatchString(t) {
		return ""
	}
	return t
}

// I18nMarker is the e-tag marker value that distinguishes a language
// edition link from every other e tag a kind:1 note may carry (the
// reply and mention shapes). An edition is an ordinary note whose
// e tag reads ["e", original-id, "", marker] — the marker sits at
// index 2 bare, or index 3 once a relay hint (NIP-10's optional
// form) lands between the id and the marker.
const I18nMarker = "i18n"

// IsEditionTag reports whether tag is an edition link: the e-tag
// shape carrying the i18n marker in either slot. Every reader of the
// marker (ingest, the on-demand fetch, tests) goes through this one
// predicate — a hand-copied comparison drifting in one of them would
// silently drop edition links on exactly that path.
func IsEditionTag(tag nostr.Tag) bool {
	if len(tag) < 3 || tag[0] != "e" {
		return false
	}
	return tag[2] == I18nMarker || (len(tag) >= 4 && tag[3] == I18nMarker)
}

// DTagFromNoteRaw re-derives the parameterized-replaceable d tag from
// the stored raw event - the same no-column rule LangFromNoteRaw
// applies to the language label (i18n ticket 05's local #d parity
// reads it; NoteFromEvent has always derived DTag, but repository
// reads re-derive from Raw, and DTag had no such helper). A note
// saved without Raw, or whose raw form is unparseable, reports empty.
func DTagFromNoteRaw(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return ""
	}
	return evt.Tags.GetD()
}
