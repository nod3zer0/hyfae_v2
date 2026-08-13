package rendezvous

import (
	"context"
	"os"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

func setupFulfillTestDB(t *testing.T) *store.DB {
	t.Helper()
	_ = os.Chdir("../..")
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	// respondWithRefs signs its response with the active user's key — a real
	// identity must exist for those fulfillment paths to succeed.
	if _, err := identity.NewService(db).Handle("generate", []byte(`{}`)); err != nil {
		t.Fatalf("generate identity: %v", err)
	}
	return db
}

// noopManager is a *relay.Manager with zero connected relays, so PublishToAll/
// PublishToURLs safely no-op (Manager.GetAllRelayURLs returns nil, and both publish
// methods early-return on an empty url list) without needing a real nostr.SimplePool.
func noopManager() *relay.Manager {
	return relay.NewManager(context.Background(), nil, nil)
}

func insertTestPost(t *testing.T, db *store.DB, eventID, authorPub, tag string, createdAt int64, rawEvent string) {
	t.Helper()
	ctx := context.Background()
	if err := db.Q.InsertNode(ctx, authorPub); err != nil {
		t.Fatalf("InsertNode: %v", err)
	}
	if _, err := db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   eventID,
		AuthorPub: authorPub,
		CreatedAt: createdAt,
		RawEvent:  rawEvent,
	}); err != nil {
		t.Fatalf("InsertPost: %v", err)
	}
	if tag != "" {
		if err := db.Q.InsertTag(ctx, dbgen.InsertTagParams{Name: tag}); err != nil {
			t.Fatalf("InsertTag: %v", err)
		}
		if err := db.Q.InsertPostTag(ctx, dbgen.InsertPostTagParams{
			PostEventID: eventID,
			TagName:     tag,
			Source:      "content",
		}); err != nil {
			t.Fatalf("InsertPostTag: %v", err)
		}
	}
}

func insertTestWikiArticle(t *testing.T, db *store.DB, eventID, authorPub, dTag string, createdAt int64, rawEvent string) {
	t.Helper()
	ctx := context.Background()
	if err := db.Q.InsertNode(ctx, authorPub); err != nil {
		t.Fatalf("InsertNode: %v", err)
	}
	if err := db.Q.InsertWikiArticle(ctx, dbgen.InsertWikiArticleParams{
		EventID:   eventID,
		DTag:      dTag,
		AuthorPub: authorPub,
		CreatedAt: createdAt,
		RawEvent:  rawEvent,
	}); err != nil {
		t.Fatalf("InsertWikiArticle: %v", err)
	}
	if err := db.Q.UpsertWikiArticleHead(ctx, dbgen.UpsertWikiArticleHeadParams{
		DTag:      dTag,
		AuthorPub: authorPub,
		EventID:   eventID,
		CreatedAt: createdAt,
	}); err != nil {
		t.Fatalf("UpsertWikiArticleHead: %v", err)
	}
}

func TestCanAnswerInFull(t *testing.T) {
	cases := []struct {
		name string
		q    WantQuery
		want bool
	}{
		{"explicit refs mode always refs", WantQuery{Mode: "refs", Since: 0, Until: 100}, false},
		{"open-ended (until=0) forced to refs", WantQuery{Mode: "full", Since: 100, Until: 0}, false},
		{"narrow full-mode range allowed", WantQuery{Mode: "full", Since: 0, Until: 3600}, true},
		{"range wider than threshold forced to refs", WantQuery{Mode: "full", Since: 0, Until: int64(fullModeMaxWidth.Seconds()) + 3600}, false},
		{"range exactly at threshold allowed", WantQuery{Mode: "full", Since: 0, Until: int64(fullModeMaxWidth.Seconds())}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canAnswerInFull(&tc.q); got != tc.want {
				t.Errorf("canAnswerInFull(%+v) = %v, want %v", tc.q, got, tc.want)
			}
		})
	}
}

func TestFulfiller_FulfillEvent_Found(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	evt := nostr.Event{ID: "evt1", PubKey: "author1", Kind: 1, Content: "hello"}
	insertTestPost(t, db, "evt1", "author1", "", 100, evt.String())

	ok := f.fulfillEvent(context.Background(), noopManager(), &WantQuery{Type: WantTypeEvent, EventID: "evt1"})
	if !ok {
		t.Fatal("expected fulfillEvent to succeed for a stored post with a non-empty raw_event")
	}
}

func TestFulfiller_FulfillEvent_NotFound(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	ok := f.fulfillEvent(context.Background(), noopManager(), &WantQuery{Type: WantTypeEvent, EventID: "missing"})
	if ok {
		t.Fatal("expected fulfillEvent to fail for an event not stored locally")
	}
}

func TestFulfiller_FulfillEvent_EmptyRawEvent(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	// Simulates a row from before the raw_event column existed.
	insertTestPost(t, db, "evt1", "author1", "", 100, "")

	ok := f.fulfillEvent(context.Background(), noopManager(), &WantQuery{Type: WantTypeEvent, EventID: "evt1"})
	if ok {
		t.Fatal("expected fulfillEvent to fail when raw_event is empty (can't republish without it)")
	}
}

func TestFulfiller_AlreadyFulfilled_RecordAndCheck(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)
	ctx := context.Background()

	if f.alreadyFulfilled(ctx, "event:evt1") {
		t.Fatal("should not be marked fulfilled before recording")
	}
	f.recordFulfilled(ctx, "event:evt1")
	if !f.alreadyFulfilled(ctx, "event:evt1") {
		t.Fatal("should be marked fulfilled after recording")
	}
}

func TestFulfiller_FulfillAuthorRange_RefsMode(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	evt := nostr.Event{ID: "evt1", PubKey: "author1", Kind: 1}
	insertTestPost(t, db, "evt1", "author1", "", 500, evt.String())

	q := &WantQuery{Type: WantTypeAuthorRange, Author: "author1", Since: 0, Until: 1000, Mode: "refs"}
	ok := f.fulfillAuthorRange(context.Background(), noopManager(), q)
	if !ok {
		t.Fatal("expected fulfillAuthorRange to succeed in refs mode with a matching post")
	}
}

func TestFulfiller_FulfillAuthorRange_NoMatches(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	q := &WantQuery{Type: WantTypeAuthorRange, Author: "nobody", Since: 0, Until: 1000, Mode: "full"}
	ok := f.fulfillAuthorRange(context.Background(), noopManager(), q)
	if ok {
		t.Fatal("expected fulfillAuthorRange to report no fulfillment when nothing matches")
	}
}

func TestFulfiller_FulfillTagRange(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	evt := nostr.Event{ID: "evt1", PubKey: "author1", Kind: 1}
	insertTestPost(t, db, "evt1", "author1", "bitcoin", 500, evt.String())

	q := &WantQuery{Type: WantTypeTagRange, Tag: "bitcoin", Since: 0, Until: 1000}
	ok := f.fulfillTagRange(context.Background(), noopManager(), q)
	if !ok {
		t.Fatal("expected fulfillTagRange to succeed with a matching tagged post")
	}
}

func TestFulfiller_FulfillDTag_Broadcast(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	evt := nostr.Event{ID: "wiki-evt1", PubKey: "author1", Kind: wiki.KindWikiArticle, Tags: nostr.Tags{{"d", "bitcoin"}}}
	insertTestWikiArticle(t, db, "wiki-evt1", "author1", "bitcoin", 100, evt.String())

	q := &WantQuery{Type: WantTypeDTag, DTag: "bitcoin", Kind: wiki.KindWikiArticle}
	ok := f.fulfillDTag(context.Background(), noopManager(), q)
	if !ok {
		t.Fatal("expected fulfillDTag to succeed with a matching wiki article head")
	}
}

func TestFulfiller_FulfillDTag_AuthorScoped(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	evtA := nostr.Event{ID: "wiki-evtA", PubKey: "author-a", Kind: wiki.KindWikiArticle, Tags: nostr.Tags{{"d", "bitcoin"}}}
	insertTestWikiArticle(t, db, "wiki-evtA", "author-a", "bitcoin", 100, evtA.String())
	evtB := nostr.Event{ID: "wiki-evtB", PubKey: "author-b", Kind: wiki.KindWikiArticle, Tags: nostr.Tags{{"d", "bitcoin"}}}
	insertTestWikiArticle(t, db, "wiki-evtB", "author-b", "bitcoin", 100, evtB.String())

	q := &WantQuery{Type: WantTypeDTag, DTag: "bitcoin", Kind: wiki.KindWikiArticle, Author: "author-b"}
	ok := f.fulfillDTag(context.Background(), noopManager(), q)
	if !ok {
		t.Fatal("expected fulfillDTag to succeed for the requested author's head")
	}
}

func TestFulfiller_FulfillDTag_NoMatches(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	q := &WantQuery{Type: WantTypeDTag, DTag: "nonexistent", Kind: wiki.KindWikiArticle}
	ok := f.fulfillDTag(context.Background(), noopManager(), q)
	if ok {
		t.Fatal("expected fulfillDTag to report no fulfillment when nothing matches")
	}
}

func TestFulfiller_FulfillDTag_WrongKindRejected(t *testing.T) {
	db := setupFulfillTestDB(t)
	f := newFulfiller(db)

	evt := nostr.Event{ID: "wiki-evt1", PubKey: "author1", Kind: wiki.KindWikiArticle, Tags: nostr.Tags{{"d", "bitcoin"}}}
	insertTestWikiArticle(t, db, "wiki-evt1", "author1", "bitcoin", 100, evt.String())

	// A d-tag want for some other, unsupported kind must not fall through to wiki data.
	q := &WantQuery{Type: WantTypeDTag, DTag: "bitcoin", Kind: 1}
	ok := f.fulfillDTag(context.Background(), noopManager(), q)
	if ok {
		t.Fatal("expected fulfillDTag to reject a want for a kind other than KindWikiArticle")
	}
}
