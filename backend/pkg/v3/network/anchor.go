package network

import (
	"encoding/json"

	"github.com/nbd-wtf/go-nostr"
)

// Anchor is a comment's text-span anchor (the ui-rework context-note
// model, ticket 07's answer): the quote/prefix/suffix tag triple a
// comment event carries when it discusses a span of its root's text
// rather than the whole root. W3C Web Annotation style — offsets cannot
// survive ADR 0016's whole-string immutable revisions, so any client
// re-anchors by searching quote (disambiguated by prefix/suffix) against
// whatever revision it is rendering, and parks the note as stale when no
// match survives. Nil on ordinary freeform comments.
type Anchor struct {
	Quote  string `json:"quote"`
	Prefix string `json:"prefix"`
	Suffix string `json:"suffix"`
}

// AnchorFromEvent extracts the quote/prefix/suffix triple from a comment
// event's tags. Used by the comment module's own noteFromCommentEvent on
// both the authored and the ingested path, exactly the way MediaFromEvent
// feeds Media — the two directions can never drift because they share
// this one conversion.
func AnchorFromEvent(evt *nostr.Event) *Anchor {
	var a *Anchor
	for _, tag := range evt.Tags {
		if len(tag) != 2 {
			continue
		}
		switch tag[0] {
		case "quote":
			if a == nil {
				a = &Anchor{}
			}
			a.Quote = tag[1]
		case "prefix":
			if a == nil {
				a = &Anchor{}
			}
			a.Prefix = tag[1]
		case "suffix":
			if a == nil {
				a = &Anchor{}
			}
			a.Suffix = tag[1]
		}
	}
	if a != nil && a.Quote == "" {
		return nil // prefix/suffix without a quote anchor nothing
	}
	return a
}

// AnchorFromNoteRaw re-derives the anchor from the stored raw event, the
// same rule MediaFromNoteRaw applies to Media: the anchor lives only in
// the note's wire form, so reading an anchored comment through the
// repository must re-derive it from Raw or it would be lost on every
// round-trip. A note saved before anchors existed simply returns nil.
func AnchorFromNoteRaw(raw []byte) *Anchor {
	if len(raw) == 0 {
		return nil
	}
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		return nil
	}
	return AnchorFromEvent(&evt)
}
