package comment

import (
	"context"
	"encoding/json"
	"log"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// RegisterSync registers the Nostr subscription for kind-1111 comments, mirroring
// pkg/wiki/sync.go's RegisterSync shape. Deliberately unfiltered by root kind (unlike,
// say, wiki endorsement's namespace filter) so this stays a genuinely generic
// subscription usable by any future root kind, not just today's merge-request
// discussions - if comment volume ever becomes a problem, a "#K" tag filter scoped to
// the root kinds this client actually cares about is the place to add it.
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry, onUiEvent func(typ, mod, op string, payload []byte)) {
	registry.Register(relay.Subscription{
		Name:    "comment",
		Filters: nostr.Filters{{Kinds: []int{KindComment}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeComment(ctx, db, ev, onUiEvent)
		},
	})

	log.Println("[comment] Registered subscription (kind 1111).")
}

func storeComment(ctx context.Context, db *store.DB, ev *nostr.Event, onUiEvent func(typ, mod, op string, payload []byte)) {
	c, err := ParseComment(ev)
	if err != nil {
		log.Printf("[comment] Failed to parse comment: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[comment] Failed to insert author node: %v", err)
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		log.Printf("[comment] Failed to marshal raw event: %v", err)
		return
	}

	if err := db.Q.InsertComment(ctx, dbgen.InsertCommentParams{
		EventID:         c.EventID,
		RootEventID:     c.RootEventID,
		RootKind:        int64(c.RootKind),
		RootAuthorPub:   c.RootAuthorPub,
		ParentEventID:   c.ParentEventID,
		ParentAuthorPub: c.ParentAuthorPub,
		AuthorPub:       c.AuthorPub,
		Content:         c.Content,
		CreatedAt:       c.CreatedAt,
		RawEvent:        string(raw),
	}); err != nil {
		log.Printf("[comment] Failed to store comment: %v", err)
		return
	}

	log.Printf("[comment] Stored comment root=%s author=%s event=%s", c.RootEventID[:8], c.AuthorPub[:8], c.EventID[:8])

	if onUiEvent != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"rootEventId": c.RootEventID,
			"eventId":     c.EventID,
			"authorPub":   c.AuthorPub,
		})
		onUiEvent("event", "comment", "comment.new", payload)
	}
}
