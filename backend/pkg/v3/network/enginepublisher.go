package network

import (
	"context"
	"encoding/json"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// EnginePublisher adapts a *ConnectionManager to satisfy
// messaging.Publisher — structurally; this package does not import
// pkg/v3/messaging for one method signature — so a module.Context.Publish
// backed by real relay connectivity can be built directly from this
// package's own existing, already-tested Publish path (ticket 17: the
// module system had never been wired to a real network before).
type EnginePublisher struct {
	Conn *ConnectionManager
}

// Publish converts evt — already signed by the caller — into a Note
// (Raw carries the exact signed bytes, which wssConn.Publish requires)
// and sends it via Conn.Publish, which resolves the right relays
// (outbox, recipients, thread hints) the same way every other Note this
// node originates does. Populating Note.Tags from "t" tags is what
// makes GetPublishRelays' own topic-relay routing (RelaysByTagActivity)
// actually fire for tagged content (posts, comments, wiki revisions);
// without it, publishing would silently fall back to author-outbox/
// audience-coverage relays only.
//
// ReplyTo is deliberately left unset: which tags mean "this replies to
// X" varies by kind across this codebase's own modules (comment.go's
// kind:1111 uses NIP-22's uppercase/lowercase E/e convention; post.go's
// kind:1 has no reply concept at all today) — the same limitation
// dialer_wss.go's own noteFromEvent (the established precedent for this
// exact "nostr.Event -> Note" conversion) already accepts, rather than
// this generic network-layer adapter guessing a kind-specific
// convention that really belongs to the originating module.
func (p EnginePublisher) Publish(_ context.Context, evt nostr.Event) error {
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	note := Note{
		ID:        evt.ID,
		Content:   evt.Content,
		Timestamp: evt.CreatedAt.Time(),
		Author:    social.Contact{Node: social.NewNode(evt.PubKey, "")},
		Kind:      evt.Kind,
		Raw:       raw,
	}
	for _, tag := range evt.Tags {
		if len(tag) < 2 {
			continue
		}
		switch tag[0] {
		case "t":
			note.Tags = append(note.Tags, tag[1])
		case "p":
			note.Mentions = append(note.Mentions, tag[1])
		}
	}
	return p.Conn.Publish(note)
}
