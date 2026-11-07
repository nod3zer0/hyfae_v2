package post_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

const detachRevisionID = "detachment-revision"

func attachForDetachTest(t *testing.T, u *user, postID string) {
	t.Helper()
	if err := u.store.Wiki().SaveRevision(context.Background(), repository.WikiRevision{
		ID: detachRevisionID, DTag: "context-evidence", Title: "Evidence",
		Content: "the referenced revision", AuthorPubkey: u.pubkey(), CreatedAt: 1000,
	}); err != nil {
		t.Fatalf("save revision: %v", err)
	}
	var attached post.AttachContextResponse
	u.handle(t, "attachContext", post.AttachContextRequest{
		PostID: postID, AuthorPubkey: u.pubkey(), DTag: "context-evidence", RevisionID: detachRevisionID,
	}, &attached)
	if !attached.Attached {
		t.Fatalf("attachContext = %+v, want attached locally", attached)
	}
}

func createForDetachTest(t *testing.T, u *user) string {
	t.Helper()
	var created post.CreateResponse
	u.handle(t, "create", post.CreateRequest{Content: "a claim to check", Tags: []string{"evidence"}}, &created)
	return created.Note.ID
}

func storedDetachContexts(t *testing.T, u *user, postID string) []repository.PostWikiContext {
	t.Helper()
	contexts, err := u.store.Notes().ListPostContext(context.Background(), postID)
	if err != nil {
		t.Fatalf("list stored contexts: %v", err)
	}
	return contexts
}

func TestPost_DetachContextRemovesOnlyOwnAttachment(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	postID := createForDetachTest(t, alice)
	attachForDetachTest(t, alice, postID)
	if err := bob.store.Wiki().SaveRevision(context.Background(), repository.WikiRevision{
		ID: detachRevisionID, DTag: "context-evidence", Title: "Evidence",
		Content: "the referenced revision", AuthorPubkey: alice.pubkey(), CreatedAt: 1000,
	}); err != nil {
		t.Fatalf("save bob's revision: %v", err)
	}
	var bobAttached post.AttachContextResponse
	bob.handle(t, "attachContext", post.AttachContextRequest{
		PostID: postID, AuthorPubkey: alice.pubkey(), DTag: "context-evidence", RevisionID: detachRevisionID,
	}, &bobAttached)
	if !bobAttached.Attached {
		t.Fatal("bob's attachment was not stored")
	}
	// Bob's more-trusted recommendation represents the collapsed card,
	// while alice still owns one of the two underlying attachments.
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "", bob.pubkey(), wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("trust bob: %v", err)
	}
	var before post.GetContextResponse
	alice.handle(t, "getContext", post.GetContextRequest{PostID: postID}, &before)
	if len(before.Contexts) != 1 || before.Contexts[0].Context.AttacherPubkey != bob.pubkey() {
		t.Fatalf("collapsed card = %+v, want bob's recommendation", before.Contexts)
	}
	if !before.Contexts[0].AttachedByViewer {
		t.Fatal("collapsed card must retain that the viewer also attached this article")
	}

	var detached post.DetachContextResponse
	alice.handle(t, "detachContext", post.DetachContextRequest{PostID: postID}, &detached)
	if !detached.Detached || !detached.Published {
		t.Fatalf("detachContext = %+v, want detached and published", detached)
	}
	deletions := net.OfKind(nostr.KindDeletion)
	if len(deletions) != 1 {
		t.Fatalf("kind:5 events = %d, want one", len(deletions))
	}
	deletion := deletions[0]
	if deletion.PubKey != alice.pubkey() {
		t.Fatalf("deletion author = %s, want the attacher", deletion.PubKey)
	}
	address := fmt.Sprintf("%d:%s:%s", post.KindContextAttach, alice.pubkey(), postID)
	if got := deletion.Tags.Find("a"); len(got) != 2 || got[1] != address {
		t.Fatalf("deletion a tag = %v, want %q", got, address)
	}
	if got := deletion.Tags.Find("k"); len(got) != 2 || got[1] != fmt.Sprint(post.KindContextAttach) {
		t.Fatalf("deletion k tag = %v, want the attachment kind", got)
	}
	if got := deletion.Tags.Find("e"); len(got) != 0 {
		t.Fatalf("context deletion has unexpected post e tag %v: it must not delete the post", got)
	}
	if ok, err := deletion.CheckSignature(); err != nil || !ok {
		t.Fatalf("deletion signature valid = %v, err = %v", ok, err)
	}
	if _, err := alice.store.Notes().Get(context.Background(), postID); err != nil {
		t.Fatalf("detaching context deleted the underlying post: %v", err)
	}
	// The deletion request reached both subscribers, but neither node may
	// discard bob's attachment to the same article as a side effect.
	for _, u := range []*user{alice, bob} {
		rows := storedDetachContexts(t, u, postID)
		if len(rows) != 1 || rows[0].AttacherPubkey != bob.pubkey() {
			t.Fatalf("%s stored contexts = %+v, want only bob's attachment", u.pubkey(), rows)
		}
	}
}

func TestPost_DetachContextRequiresAnOwnHeldAttachment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	postID := createForDetachTest(t, alice)
	attachForDetachTest(t, alice, postID)
	payload, _ := json.Marshal(post.DetachContextRequest{PostID: postID})
	if _, err := bob.engine.Handle(context.Background(), "post", "detachContext", payload); err == nil {
		t.Fatal("a node holding only someone else's attachment must not remove it")
	}
	payload, _ = json.Marshal(post.DetachContextRequest{PostID: "unknown-post"})
	if _, err := alice.engine.Handle(context.Background(), "post", "detachContext", payload); err == nil {
		t.Fatal("an unknown attachment must not produce a deletion request")
	}
	if rows := storedDetachContexts(t, alice, postID); len(rows) != 1 {
		t.Fatalf("contexts after refused detach = %+v, want the held attachment", rows)
	}
}

func TestPost_DetachContextRemovesLocallyWhenPublishingFails(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()
	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(failPublisher{}), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer e.Shutdown(context.Background())
	u := &user{id: id, store: store, engine: e}
	postID := createForDetachTest(t, u)
	attachForDetachTest(t, u, postID)
	if len(storedDetachContexts(t, u, postID)) != 1 {
		t.Fatal("unpublished attachment did not remain local before detach")
	}

	var response post.DetachContextResponse
	u.handle(t, "detachContext", post.DetachContextRequest{PostID: postID}, &response)
	if !response.Detached || response.Published {
		t.Fatalf("detachContext = %+v, want locally detached and unpublished", response)
	}
	if rows := storedDetachContexts(t, u, postID); len(rows) != 0 {
		t.Fatalf("contexts after failed publication = %+v, want local removal", rows)
	}
}

func TestPost_ContextDeletionChecksAuthorAndTimestamp(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	postID := createForDetachTest(t, alice)
	attachForDetachTest(t, alice, postID)
	before := storedDetachContexts(t, bob, postID)
	if len(before) != 1 {
		t.Fatalf("bob's federated contexts = %+v, want alice's row", before)
	}
	address := fmt.Sprintf("%d:%s:%s", post.KindContextAttach, alice.pubkey(), postID)
	publishDeletion := func(u *user, at nostr.Timestamp, target string) {
		t.Helper()
		evt := nostr.Event{
			PubKey: u.pubkey(), Kind: nostr.KindDeletion, CreatedAt: at,
			Tags: nostr.Tags{{"a", target}, {"k", fmt.Sprint(post.KindContextAttach)}},
		}
		if err := u.id.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign deletion: %v", err)
		}
		if err := net.Publish(context.Background(), evt); err != nil {
			t.Fatalf("publish deletion: %v", err)
		}
	}
	publishDeletion(bob, nostr.Timestamp(before[0].AttachedAt+1), address)
	if rows := storedDetachContexts(t, bob, postID); len(rows) != 1 {
		t.Fatalf("foreign deletion removed alice's attachment: %+v", rows)
	}
	publishDeletion(alice, nostr.Timestamp(before[0].AttachedAt-1), address)
	if rows := storedDetachContexts(t, bob, postID); len(rows) != 1 {
		t.Fatalf("older deletion removed the newer attachment: %+v", rows)
	}

	// An address for an attachment this node never held is best-effort,
	// just like the existing kind:1 deletion path: ignore it, not fail.
	publishDeletion(alice, nostr.Now(), fmt.Sprintf("%d:%s:unheld-post", post.KindContextAttach, alice.pubkey()))
	publishDeletion(alice, nostr.Timestamp(before[0].AttachedAt+1), address)
	for _, u := range []*user{alice, bob} {
		if rows := storedDetachContexts(t, u, postID); len(rows) != 0 {
			t.Fatalf("authorized newer deletion left contexts = %+v", rows)
		}
	}
}
