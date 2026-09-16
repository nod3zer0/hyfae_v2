package post_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// user bundles one identity's engine and store — mirroring the friendship
// module's own test setup.
type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

func newUser(t *testing.T, net *enginetest.FakeNetwork) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, engine: e}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), "post", op, payload)
	if err != nil {
		t.Fatalf("Handle(%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

func TestPost_CreateThenFeedFindsItByTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "hello world",
		Tags:    []string{"golang", "nostr"},
	}, &created)

	if created.Note.ID == "" {
		t.Fatal("created note has no ID")
	}
	if len(created.Note.Tags) != 2 {
		t.Fatalf("created note tags = %v, want [golang nostr]", created.Note.Tags)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Notes) != 1 || feed.Notes[0].ID != created.Note.ID {
		t.Fatalf("feed(golang) = %+v, want exactly the created note", feed.Notes)
	}

	alice.handle(t, "feed", post.FeedRequest{Tag: "nostr"}, &feed)
	if len(feed.Notes) != 1 || feed.Notes[0].ID != created.Note.ID {
		t.Fatalf("feed(nostr) = %+v, want the same note discoverable via its other tag", feed.Notes)
	}
}

func TestPost_CreatedNoteCarriesTheOriginalSignedEventBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	// fakeNetwork.Publish delivers synchronously, so bob's own subscription
	// has already ingested alice's post by the time Handle returns.
	var feed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Notes) != 1 {
		t.Fatalf("feed = %+v, want exactly one note", feed.Notes)
	}

	for _, n := range []network.Note{created.Note, feed.Notes[0]} {
		var evt nostr.Event
		if err := json.Unmarshal(n.Raw, &evt); err != nil {
			t.Fatalf("Raw is not a valid event: %v", err)
		}
		if ok, err := evt.CheckSignature(); err != nil || !ok {
			t.Fatalf("Raw's signature does not verify: ok=%v err=%v", ok, err)
		}
	}
}

func TestPost_FeedIsScopedToItsOwnTagOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	alice.handle(t, "create", post.CreateRequest{Content: "a", Tags: []string{"golang"}}, nil)
	alice.handle(t, "create", post.CreateRequest{Content: "b", Tags: []string{"rust"}}, nil)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Notes) != 1 || feed.Notes[0].Content != "a" {
		t.Fatalf("feed(golang) = %+v, want exactly the golang-tagged post", feed.Notes)
	}
}

func TestPost_FeedExcludesCommentsEvenWhenTheyCarryTheSameTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a", Tags: []string{"golang"}}, &created)

	// A comment (ticket 11) inherits its root's tags so the rating
	// mechanism can credit it — seeded directly here (kind 1111, NIP-22)
	// rather than via the comment module, to test the post module's own
	// filtering in isolation.
	const kindComment = 1111
	comment := network.Note{
		ID:      "a-comment",
		Content: "nice post",
		Author:  social.Contact{Node: social.NewNode("commenter", "")},
		Kind:    kindComment,
		Tags:    []string{"golang"},
		ReplyTo: &network.NoteRef{ID: created.Note.ID, Root: created.Note.ID, Author: alice.pubkey()},
	}
	if err := alice.store.Notes().Save(context.Background(), comment); err != nil {
		t.Fatalf("seed comment: %v", err)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Notes) != 1 || feed.Notes[0].ID != created.Note.ID {
		t.Fatalf("feed(golang) = %+v, want only the post, not the comment sharing its tag", feed.Notes)
	}
}

func TestPost_TagsAreNormalizedByCaseAndWhitespaceOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "hi", Tags: []string{"  GoLang  ", "GOLANG"}}, &created)

	if len(created.Note.Tags) != 1 || created.Note.Tags[0] != "golang" {
		t.Fatalf("created note tags = %v, want exactly [golang] (normalized + deduped)", created.Note.Tags)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: " GoLang "}, &feed)
	if len(feed.Notes) != 1 {
		t.Fatalf("feed(\" GoLang \") = %+v, want the post found via a differently-cased/spaced query", feed.Notes)
	}
}

func TestPost_AnotherUsersPostIsDiscoverableViaTheTagFeed(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "create", post.CreateRequest{Content: "alice's post", Tags: []string{"golang"}}, nil)

	// fakeNetwork.Publish delivers synchronously, so bob's own subscription
	// has already ingested and indexed alice's post by the time Handle
	// returns — this is a real feed query against ingested storage, not a
	// client-side filter over an already-loaded general timeline.
	var feed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Notes) != 1 || feed.Notes[0].Author.Node.Pubkey != alice.pubkey() {
		t.Fatalf("bob's feed(golang) = %+v, want alice's post", feed.Notes)
	}
}

// failPublisher always fails to send, for proving local state survives a
// send failure rather than being lost or reported as an outright failure.
type failPublisher struct{}

func (failPublisher) Publish(context.Context, nostr.Event) error {
	return errors.New("send failed")
}

func TestPost_CreateSucceedsAsUnpublishedWhenTheSendFails(t *testing.T) {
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

	payload, _ := json.Marshal(post.CreateRequest{Content: "hi", Tags: []string{"golang"}})
	out, err := e.Handle(context.Background(), "post", "create", payload)
	if err != nil {
		t.Fatalf("Handle(create): %v, want a successful (if unpublished) create", err)
	}
	var resp post.CreateResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Note.ID == "" {
		t.Fatal("expected the response to carry the persisted note despite the publish failure")
	}
	if resp.Published {
		t.Fatal("expected Published=false when the send failed")
	}

	feedPayload, _ := json.Marshal(post.FeedRequest{Tag: "golang"})
	feedOut, err := e.Handle(context.Background(), "post", "feed", feedPayload)
	if err != nil {
		t.Fatalf("Handle(feed): %v", err)
	}
	var feed post.FeedResponse
	if err := json.Unmarshal(feedOut, &feed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(feed.Notes) != 1 || feed.Notes[0].ID != resp.Note.ID {
		t.Fatalf("feed after a failed publish = %+v, want the persisted post still findable", feed.Notes)
	}
}

func TestPost_SubscriberDropsUntaggedPostsFromOthersButKeepsOwnUntaggedPosts(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "no tags here"}, &created)
	if created.Note.ID == "" {
		t.Fatal("created note has no ID")
	}

	if _, err := bob.store.Notes().Get(context.Background(), created.Note.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("bob stored an untagged post from alice (err=%v), want it dropped as pure noise — it can never surface in any tag feed", err)
	}
	if _, err := alice.store.Notes().Get(context.Background(), created.Note.ID); err != nil {
		t.Fatalf("alice's own untagged post should still be saved locally (her own authored record, not the broad-ingestion path): %v", err)
	}
}

func TestPost_ValidateFailsWithoutStore(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no store configured")
	}
}

func TestPost_ValidateFailsWithoutIdentity(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	}, engine.WithPublisher(net), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no identity configured")
	}
}

func TestPost_ValidateFailsWithoutPublisher(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	_, err = engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no publisher configured")
	}
}
