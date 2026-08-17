// Package comment implements NIP-22 (kind 1111) generic comments: a single, reusable
// "discuss any event" primitive rather than a feature-specific table. This is the third
// place this codebase has needed a lightweight annotation-on-an-event pattern (after
// pkg/wiki's endorse/debunk labels and pkg/twitter's tag-repair labels both
// independently reinventing kind-1985 tagging) — comments are built once, generically,
// here instead of being hand-rolled a third time. Callers (pkg/wiki's merge-request
// discussion today, potentially wiki articles or posts later) supply the root event's
// id/kind/author; this package doesn't know or care what kind of event it is.
package comment

import (
	"fmt"
	"strconv"

	"github.com/nbd-wtf/go-nostr"
)

const KindComment = 1111 // NIP-22 generic comment

// Comment is the parsed/build form of a kind-1111 event, scoped to a "root" (the thing
// ultimately being discussed) and a "parent" (the immediate item being replied to —
// equal to the root for a top-level comment, or another comment for a threaded reply).
//
// Only non-addressable (regular, non-parameterized-replaceable) roots are supported —
// NIP-22 also defines uppercase "A"/lowercase "a" tags for addressable roots, but
// nothing in this codebase needs that yet (a kind:818 merge request, the first caller,
// is a regular event), so it's left out rather than built speculatively.
type Comment struct {
	RootEventID   string
	RootKind      int
	RootAuthorPub string

	ParentEventID   string
	ParentAuthorPub string

	Content string

	AuthorPub string
	EventID   string
	CreatedAt int64
}

// BuildComment creates an unsigned kind-1111 event. Callers are responsible for signing
// (evt.Sign) before publishing. Leave ParentEventID/ParentAuthorPub empty for a
// top-level comment — they default to the root.
func BuildComment(c Comment) nostr.Event {
	parentEventID := c.ParentEventID
	if parentEventID == "" {
		parentEventID = c.RootEventID
	}
	parentAuthorPub := c.ParentAuthorPub
	if parentAuthorPub == "" {
		parentAuthorPub = c.RootAuthorPub
	}

	tags := nostr.Tags{
		{"E", c.RootEventID},
		{"K", strconv.Itoa(c.RootKind)},
		{"P", c.RootAuthorPub},
		{"e", parentEventID},
		{"k", strconv.Itoa(c.RootKind)},
		{"p", parentAuthorPub},
	}
	return nostr.Event{
		Kind:      KindComment,
		CreatedAt: nostr.Now(),
		Tags:      tags,
		Content:   c.Content,
	}
}

// ParseComment extracts a Comment from a kind-1111 event.
func ParseComment(ev *nostr.Event) (*Comment, error) {
	if ev.Kind != KindComment {
		return nil, fmt.Errorf("expected kind %d, got %d", KindComment, ev.Kind)
	}

	c := &Comment{
		Content:   ev.Content,
		AuthorPub: ev.PubKey,
		EventID:   ev.ID,
		CreatedAt: int64(ev.CreatedAt),
	}

	for _, tag := range ev.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "E":
			c.RootEventID = tag[1]
		case "K":
			if k, err := strconv.Atoi(tag[1]); err == nil {
				c.RootKind = k
			}
		case "P":
			c.RootAuthorPub = tag[1]
		case "e":
			c.ParentEventID = tag[1]
		case "p":
			c.ParentAuthorPub = tag[1]
		}
	}

	if c.RootEventID == "" {
		return nil, fmt.Errorf("comment missing E (root event) tag")
	}

	return c, nil
}
