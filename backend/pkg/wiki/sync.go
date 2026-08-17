package wiki

import (
	"context"
	"encoding/json"
	"log"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// RegisterSync registers Nostr subscriptions for wiki article revisions (kind 30818)
// and endorsement labels (kind 1985, scoped to WikiEndorsementNamespace), mirroring
// pkg/swarm/sync.go's RegisterSync shape. onUiEvent pushes a lightweight
// "wiki_article.new"/"wiki_endorsement.new" notification to the Flutter side whenever
// a revision/endorsement arrives via relay sync — without this, a peer connected to
// the very same relay as the author would still never see the update unless they
// happened to re-open the article/DAG screen (article.get/get_wiki_versions/
// wiki.get_dag are pull-only; nothing was ever pushing to an already-open screen).
func RegisterSync(ctx context.Context, db *store.DB, registry *relay.Registry, onUiEvent func(typ, mod, op string, payload []byte)) {
	registry.Register(relay.Subscription{
		Name:    "wiki/article",
		Filters: nostr.Filters{{Kinds: []int{KindWikiArticle}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeWikiArticle(ctx, db, ev, onUiEvent)
		},
	})

	registry.Register(relay.Subscription{
		Name:    "wiki/endorsement",
		Filters: nostr.Filters{{Kinds: []int{KindWikiEndorsement}, Tags: nostr.TagMap{"L": []string{WikiEndorsementNamespace}}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeWikiEndorsement(ctx, db, ev, onUiEvent)
		},
	})

	// Merge requests are stored for every d-tag we see, not just ones targeting us —
	// same "multiverse" philosophy as wiki/article: we keep everything, filtering to
	// incoming/outgoing happens at query time (see wikiListMergeRequests).
	registry.Register(relay.Subscription{
		Name:    "wiki/merge-request",
		Filters: nostr.Filters{{Kinds: []int{KindWikiMergeRequest}}},
		Handler: func(ctx context.Context, ev *nostr.Event) {
			storeWikiMergeRequest(ctx, db, ev, onUiEvent)
		},
	})

	// Merge-request responses (NIP-25 kind-7 reactions) can't be scoped by a
	// merge-request-specific tag the way endorsements can by namespace — instead we
	// scope the subscription to "reactions directed at me" (mirrors pkg/chat/sync.go's
	// #p-filtered DM subscription) and filter for actual merge-request targets on the
	// read side in storeWikiMergeResponse, since a kind-7 event p-tagged to us could
	// just as easily be an ordinary post like.
	if me, err := db.Q.GetUser(ctx); err == nil && me.NostrPub != "" {
		registry.Register(relay.Subscription{
			Name:    "wiki/merge-response",
			Filters: nostr.Filters{{Kinds: []int{KindReaction}, Tags: nostr.TagMap{"p": []string{me.NostrPub}}}},
			Handler: func(ctx context.Context, ev *nostr.Event) {
				storeWikiMergeResponse(ctx, db, ev, onUiEvent)
			},
		})
	}

	log.Println("[wiki] Registered subscriptions (kind 30818/1985/818/7).")
}

func storeWikiArticle(ctx context.Context, db *store.DB, ev *nostr.Event, onUiEvent func(typ, mod, op string, payload []byte)) {
	a, err := ParseWikiArticle(ev)
	if err != nil {
		log.Printf("[wiki] Failed to parse wiki article: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[wiki] Failed to insert author node: %v", err)
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		log.Printf("[wiki] Failed to marshal raw event: %v", err)
		return
	}

	params := dbgen.InsertWikiArticleParams{
		EventID:      a.EventID,
		DTag:         a.DTag,
		AuthorPub:    a.AuthorPub,
		Title:        a.Title,
		Content:      a.Content,
		SourcePostID: a.SourcePostID,
		CreatedAt:    a.CreatedAt,
		RawEvent:     string(raw),
	}
	if a.ForkOf != nil {
		params.ForkOfEventID = a.ForkOf.EventID
		params.ForkOfCoordinate = a.ForkOf.String()
	}
	if a.DeferOf != nil {
		params.DeferOfEventID = a.DeferOf.EventID
		params.DeferOfCoordinate = a.DeferOf.String()
	}

	if err := db.Q.InsertWikiArticle(ctx, params); err != nil {
		log.Printf("[wiki] Failed to store wiki article: %v", err)
		return
	}

	if err := db.Q.UpsertWikiArticleHead(ctx, dbgen.UpsertWikiArticleHeadParams{
		DTag:      a.DTag,
		AuthorPub: a.AuthorPub,
		EventID:   a.EventID,
		CreatedAt: a.CreatedAt,
	}); err != nil {
		log.Printf("[wiki] Failed to upsert wiki article head: %v", err)
		return
	}

	log.Printf("[wiki] Stored article revision d=%q author=%s event=%s", a.DTag, a.AuthorPub[:8], a.EventID[:8])

	if onUiEvent != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"dTag":      a.DTag,
			"eventId":   a.EventID,
			"authorPub": a.AuthorPub,
		})
		onUiEvent("event", "wiki", "wiki_article.new", payload)
	}
}

func storeWikiEndorsement(ctx context.Context, db *store.DB, ev *nostr.Event, onUiEvent func(typ, mod, op string, payload []byte)) {
	e, err := ParseWikiEndorsement(ev)
	if err != nil {
		// Expected for any kind-1985 event outside our namespace (e.g.
		// postTagRepair's "hyfae/tag-repair" labels) — not an error worth logging.
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[wiki] Failed to insert labeler node: %v", err)
	}

	if err := db.Q.InsertWikiEndorsement(ctx, dbgen.InsertWikiEndorsementParams{
		EventID:          e.EventID,
		TargetEventID:    e.TargetEventID,
		TargetCoordinate: e.TargetCoordinate,
		LabelerPub:       e.LabelerPub,
		LabelValue:       string(e.Value),
		Reason:           e.Reason,
		CreatedAt:        e.CreatedAt,
	}); err != nil {
		log.Printf("[wiki] Failed to store wiki endorsement: %v", err)
		return
	}

	if err := db.Q.UpsertWikiEndorsementHead(ctx, dbgen.UpsertWikiEndorsementHeadParams{
		TargetEventID: e.TargetEventID,
		LabelerPub:    e.LabelerPub,
		LabelValue:    string(e.Value),
		CreatedAt:     e.CreatedAt,
	}); err != nil {
		log.Printf("[wiki] Failed to upsert wiki endorsement head: %v", err)
		return
	}

	log.Printf("[wiki] Stored endorsement %s target=%s labeler=%s", e.Value, e.TargetEventID[:8], e.LabelerPub[:8])

	if onUiEvent != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"targetEventId": e.TargetEventID,
			"labelerPub":    e.LabelerPub,
			"value":         string(e.Value),
		})
		onUiEvent("event", "wiki", "wiki_endorsement.new", payload)
	}
}

func storeWikiMergeRequest(ctx context.Context, db *store.DB, ev *nostr.Event, onUiEvent func(typ, mod, op string, payload []byte)) {
	m, err := ParseWikiMergeRequest(ev)
	if err != nil {
		log.Printf("[wiki] Failed to parse wiki merge request: %v", err)
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[wiki] Failed to insert proposer node: %v", err)
	}
	if err := db.Q.InsertNode(ctx, m.TargetCoordinate.AuthorPub); err != nil {
		log.Printf("[wiki] Failed to insert target author node: %v", err)
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		log.Printf("[wiki] Failed to marshal raw event: %v", err)
		return
	}

	if err := db.Q.InsertWikiMergeRequest(ctx, dbgen.InsertWikiMergeRequestParams{
		EventID:         m.EventID,
		TargetDTag:      m.TargetCoordinate.DTag,
		TargetAuthorPub: m.TargetCoordinate.AuthorPub,
		BaseEventID:     m.BaseEventID,
		ProposedEventID: m.ProposedEventID,
		ProposerPub:     m.ProposerPub,
		Message:         m.Message,
		CreatedAt:       m.CreatedAt,
		RawEvent:        string(raw),
	}); err != nil {
		log.Printf("[wiki] Failed to store wiki merge request: %v", err)
		return
	}

	log.Printf("[wiki] Stored merge request d=%q proposer=%s event=%s", m.TargetCoordinate.DTag, m.ProposerPub[:8], m.EventID[:8])

	if onUiEvent != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"eventId":         m.EventID,
			"targetDTag":      m.TargetCoordinate.DTag,
			"targetAuthorPub": m.TargetCoordinate.AuthorPub,
			"proposerPub":     m.ProposerPub,
		})
		onUiEvent("event", "wiki", "wiki_merge_request.new", payload)
	}
}

func storeWikiMergeResponse(ctx context.Context, db *store.DB, ev *nostr.Event, onUiEvent func(typ, mod, op string, payload []byte)) {
	r, err := ParseWikiMergeResponse(ev)
	if err != nil {
		// Expected for any kind-7 event that isn't shaped like a merge-request
		// response — not an error worth logging.
		return
	}

	// A kind-7 event p-tagged to us and shaped like a response (e-tag + "+"/"-"
	// content) is only actually a merge-request response if the e-tagged event is one
	// of our own tracked merge requests — otherwise it's an ordinary post like
	// (pkg/twitter's postLike uses the identical shape).
	if _, err := db.Q.GetWikiMergeRequest(ctx, r.MrEventID); err != nil {
		return
	}

	if err := db.Q.InsertNode(ctx, ev.PubKey); err != nil {
		log.Printf("[wiki] Failed to insert responder node: %v", err)
	}

	if err := db.Q.UpsertWikiMergeRequestResponse(ctx, dbgen.UpsertWikiMergeRequestResponseParams{
		MrEventID:    r.MrEventID,
		ResponderPub: r.ResponderPub,
		Verdict:      r.Verdict,
		EventID:      r.EventID,
		CreatedAt:    r.CreatedAt,
	}); err != nil {
		log.Printf("[wiki] Failed to store wiki merge response: %v", err)
		return
	}

	log.Printf("[wiki] Stored merge response %s mr=%s responder=%s", r.Verdict, r.MrEventID[:8], r.ResponderPub[:8])

	if onUiEvent != nil {
		payload, _ := json.Marshal(map[string]interface{}{
			"mrEventId": r.MrEventID,
			"verdict":   r.Verdict,
		})
		onUiEvent("event", "wiki", "wiki_merge_response.new", payload)
	}
}
