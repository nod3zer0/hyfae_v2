package wiki

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/store"
)

func setupSyncTestDB(t *testing.T) *store.DB {
	t.Helper()
	_ = os.Chdir("../..")
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// TestStoreWikiArticle_EmitsPushEvent verifies that a wiki article arriving via relay
// sync notifies the UI (wiki_article.new) rather than only writing silently to the
// DB — without this, a peer connected to the very same relay as the author never
// finds out a new revision landed unless they happen to re-open the article/DAG
// screen (article.get/get_wiki_versions/wiki.get_dag are pull-only).
func TestStoreWikiArticle_EmitsPushEvent(t *testing.T) {
	db := setupSyncTestDB(t)

	var gotType, gotMod, gotOp string
	var gotPayload []byte
	emit := func(typ, mod, op string, payload []byte) {
		gotType, gotMod, gotOp, gotPayload = typ, mod, op, payload
	}

	evt := BuildWikiArticle(WikiArticle{DTag: "bitcoin", Content: "# hi"})
	evt.PubKey = "author-pub"
	evt.ID = "event-id"

	storeWikiArticle(context.Background(), db, &evt, emit)

	if gotType != "event" || gotMod != "wiki" || gotOp != "wiki_article.new" {
		t.Fatalf("emit called with (%q, %q, %q), want (event, wiki, wiki_article.new)", gotType, gotMod, gotOp)
	}

	var payload struct {
		DTag      string `json:"dTag"`
		EventID   string `json:"eventId"`
		AuthorPub string `json:"authorPub"`
	}
	if err := json.Unmarshal(gotPayload, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.DTag != "bitcoin" || payload.EventID != "event-id" || payload.AuthorPub != "author-pub" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestStoreWikiArticle_NilEmitDoesNotPanic(t *testing.T) {
	db := setupSyncTestDB(t)
	evt := BuildWikiArticle(WikiArticle{DTag: "bitcoin", Content: "# hi"})
	evt.PubKey = "author-pub"
	evt.ID = "event-id"

	storeWikiArticle(context.Background(), db, &evt, nil)
}

func TestStoreWikiEndorsement_EmitsPushEvent(t *testing.T) {
	db := setupSyncTestDB(t)

	var gotOp string
	var gotPayload []byte
	emit := func(typ, mod, op string, payload []byte) {
		gotOp = op
		gotPayload = payload
	}

	evt := BuildWikiEndorsement(WikiEndorsement{TargetEventID: "target-event", Value: WikiEndorse})
	evt.PubKey = "labeler-pub"
	evt.ID = "endorsement-id"

	storeWikiEndorsement(context.Background(), db, &evt, emit)

	if gotOp != "wiki_endorsement.new" {
		t.Fatalf("op = %q, want wiki_endorsement.new", gotOp)
	}

	var payload struct {
		TargetEventID string `json:"targetEventId"`
		LabelerPub    string `json:"labelerPub"`
		Value         string `json:"value"`
	}
	if err := json.Unmarshal(gotPayload, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.TargetEventID != "target-event" || payload.LabelerPub != "labeler-pub" || payload.Value != "endorse" {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

// TestStoreWikiEndorsement_ForeignNamespaceNeverEmits ensures a kind-1985 event
// outside our namespace (e.g. postTagRepair's) is silently ignored, not just skipped
// from storage but also never firing a spurious wiki_endorsement.new push.
func TestStoreWikiEndorsement_ForeignNamespaceNeverEmits(t *testing.T) {
	db := setupSyncTestDB(t)

	called := false
	emit := func(typ, mod, op string, payload []byte) { called = true }

	evt := nostr.Event{
		Kind: KindWikiEndorsement,
		Tags: nostr.Tags{
			{"e", "some-post-id"},
			{"L", "hyfae/tag-repair"},
			{"l", "bitcoin", "hyfae/tag-repair"},
		},
	}
	storeWikiEndorsement(context.Background(), db, &evt, emit)

	if called {
		t.Fatal("expected no emit for a foreign-namespace kind-1985 event")
	}
}
