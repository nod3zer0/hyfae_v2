package comment_test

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
	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// fakeNoteRepoGetErr embeds a nil repository.NoteRepository and overrides
// only Get, so it can inject an arbitrary storage error without a full
// fake implementation of every other method.
type fakeNoteRepoGetErr struct {
	repository.NoteRepository
	err error
}

func (f fakeNoteRepoGetErr) Get(context.Context, string) (network.Note, error) {
	return network.Note{}, f.err
}

type fakeStoreNotes struct {
	repository.Store
	notes repository.NoteRepository
}

func (f fakeStoreNotes) Notes() repository.NoteRepository { return f.notes }

// user bundles one identity's engine — post, comment, and rating modules
// all registered, since commenting needs a root to exist and rating a
// comment exercises the existing rating mechanism unchanged.
type user struct {
	id     *identity.Identity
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
		"post":    (&post.Post{}).HyfaeModule(),
		"comment": (&comment.Comment{}).HyfaeModule(),
		"rating":  (&rating.Rating{}).HyfaeModule(),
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

	return &user{id: id, engine: e}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, mod, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), mod, op, payload)
	if err != nil {
		t.Fatalf("Handle(%s.%s): %v", mod, op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

func TestComment_CanCommentOnAPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "nice post"}, &commented)

	if commented.Comment.ID == "" {
		t.Fatal("created comment has no ID")
	}
	if commented.Comment.ReplyTo == nil || commented.Comment.ReplyTo.Root != created.Note.ID || commented.Comment.ReplyTo.ID != created.Note.ID {
		t.Fatalf("comment.ReplyTo = %+v, want root and parent both = the post's ID (top-level comment)", commented.Comment.ReplyTo)
	}
}

func TestComment_CreatedCommentCarriesTheOriginalSignedEventBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "nice post"}, &commented)

	// fakeNetwork.Publish delivers synchronously, so alice's own
	// subscription has already ingested bob's comment.
	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if len(list.Comments) != 1 {
		t.Fatalf("list = %+v, want exactly one comment", list.Comments)
	}

	for _, n := range []network.Note{commented.Comment, list.Comments[0]} {
		var evt nostr.Event
		if err := json.Unmarshal(n.Raw, &evt); err != nil {
			t.Fatalf("Raw is not a valid event: %v", err)
		}
		if ok, err := evt.CheckSignature(); err != nil || !ok {
			t.Fatalf("Raw's signature does not verify: ok=%v err=%v", ok, err)
		}
	}
}

func TestComment_CanReplyToAnotherComment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var topLevel comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "first"}, &topLevel)

	var reply comment.CreateResponse
	carol.handle(t, "comment", "create", comment.CreateRequest{
		RootID: created.Note.ID, ParentID: topLevel.Comment.ID, Content: "replying to bob",
	}, &reply)

	if reply.Comment.ReplyTo == nil {
		t.Fatal("nested reply has no ReplyTo")
	}
	if reply.Comment.ReplyTo.Root != created.Note.ID {
		t.Fatalf("nested reply's Root = %q, want the original post's ID", reply.Comment.ReplyTo.Root)
	}
	if reply.Comment.ReplyTo.ID != topLevel.Comment.ID {
		t.Fatalf("nested reply's parent = %q, want bob's comment specifically, not the root", reply.Comment.ReplyTo.ID)
	}
	if reply.Comment.ReplyTo.Author != bob.pubkey() {
		t.Fatalf("nested reply's parent author = %q, want bob (the comment's own author)", reply.Comment.ReplyTo.Author)
	}
}

func TestComment_ReplyingWithAParentFromADifferentThreadFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var post1 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post one", Tags: []string{"golang"}}, &post1)
	var post2 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post two", Tags: []string{"rust"}}, &post2)

	var commentOnPost2 comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: post2.Note.ID, Content: "on post two"}, &commentOnPost2)

	// RootID names post1's thread but ParentID names a comment that
	// actually belongs to post2's thread — must be rejected, not silently
	// stitched into post1's thread with a misattributed parent.
	payload, _ := json.Marshal(comment.CreateRequest{
		RootID: post1.Note.ID, ParentID: commentOnPost2.Comment.ID, Content: "cross-thread reply",
	})
	if _, err := bob.engine.Handle(context.Background(), "comment", "create", payload); err == nil {
		t.Fatal("expected create to fail when ParentID belongs to a different thread than RootID")
	}
}

func TestComment_ListReturnsTheWholeThread(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "one"}, nil)
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "two"}, nil)

	var list comment.ListResponse
	bob.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if len(list.Comments) != 2 {
		t.Fatalf("list = %+v, want exactly 2 comments", list.Comments)
	}
}

func TestComment_CreatingOnAnUnknownRootFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net)

	payload, _ := json.Marshal(comment.CreateRequest{RootID: "does-not-exist", Content: "hi"})
	_, err := bob.engine.Handle(context.Background(), "comment", "create", payload)
	if err == nil {
		t.Fatal("expected create to fail when the root doesn't exist locally")
	}
}

func TestComment_IsDiscoverableViaTheOtherUsersCommentSubscription(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "nice"}, nil)

	// fakeNetwork.Publish delivers synchronously, so alice's own comment
	// subscription has already ingested bob's comment by the time Handle
	// returns.
	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if len(list.Comments) != 1 || list.Comments[0].Author.Node.Pubkey != bob.pubkey() {
		t.Fatalf("alice's view of the thread = %+v, want bob's comment", list.Comments)
	}
}

func TestComment_InheritsTheRootsTagsForRatingCredit(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang", "nostr"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "great point"}, &commented)
	if len(commented.Comment.Tags) != 2 {
		t.Fatalf("comment.Tags = %v, want the root's own tags copied over", commented.Comment.Tags)
	}
}

func TestComment_CanBeRatedExactlyLikeAPostWithNoChangesToRating(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Content: "insightful"}, &commented)

	var rated rating.RateResponse
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: commented.Comment.ID, Quality: 0.9}, &rated)
	if rated.UpdatedTrust["golang"] != 0.9 {
		t.Fatalf("UpdatedTrust = %+v, want bob (the commenter) credited 0.9 under golang, the root's own tag", rated.UpdatedTrust)
	}

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	if !trust.Found || trust.Score != 0.9 {
		t.Fatalf("carol's trust in bob = %+v, want found=true score=0.9", trust)
	}
}

func TestComment_IngestPrefersTheLastOccurrenceOfADuplicatedContextTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	// NIP-22 permits more than one context tag; a third-party client (or an
	// adversarial event) could emit duplicates. The real root/parent/author
	// are deliberately placed last, matching the pre-v3 pkg/comment's own
	// last-match-wins ParseComment loop.
	evt := &nostr.Event{
		ID:      "dup-tag-comment",
		PubKey:  "commenter",
		Kind:    comment.Kind,
		Content: "which one wins?",
		Tags: nostr.Tags{
			{"E", "bogus-root"},
			{"E", created.Note.ID},
			{"e", "bogus-parent"},
			{"e", created.Note.ID},
			{"p", "bogus-author"},
			{"p", alice.pubkey()},
		},
	}
	alice.engine.DeliverEvent(evt)

	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if len(list.Comments) != 1 || list.Comments[0].ID != "dup-tag-comment" {
		t.Fatalf("list = %+v, want the ingested comment resolved against the real (last-occurring) root", list.Comments)
	}
	got := list.Comments[0]
	if got.ReplyTo == nil || got.ReplyTo.Root != created.Note.ID || got.ReplyTo.ID != created.Note.ID || got.ReplyTo.Author != alice.pubkey() {
		t.Fatalf("ReplyTo = %+v, want the real root/parent/author (the last-occurring tags), not the bogus first ones", got.ReplyTo)
	}
}

func TestComment_IngestPropagatesANonNotFoundStorageErrorRatherThanSwallowingIt(t *testing.T) {
	sentinel := errors.New("disk on fire")
	ctx := module.Context{
		Context: context.Background(),
		Store:   fakeStoreNotes{notes: fakeNoteRepoGetErr{err: sentinel}},
	}
	evt := &nostr.Event{
		Kind: comment.Kind,
		Tags: nostr.Tags{{"E", "root"}, {"e", "root"}, {"p", "author"}},
	}
	handle := (&comment.Comment{}).Subscriptions()[0].Handle
	if err := handle(ctx, evt); !errors.Is(err, sentinel) {
		t.Fatalf("Handle error = %v, want the underlying storage error propagated, not swallowed", err)
	}
}

func TestComment_IngestDropsSilentlyWhenTheRootIsGenuinelyNotFound(t *testing.T) {
	ctx := module.Context{
		Context: context.Background(),
		Store:   fakeStoreNotes{notes: fakeNoteRepoGetErr{err: repository.ErrNotFound}},
	}
	evt := &nostr.Event{
		Kind: comment.Kind,
		Tags: nostr.Tags{{"E", "root"}, {"e", "root"}, {"p", "author"}},
	}
	handle := (&comment.Comment{}).Subscriptions()[0].Handle
	if err := handle(ctx, evt); err != nil {
		t.Fatalf("Handle error = %v, want nil (root not found is a legitimate drop, not a failure)", err)
	}
}

func TestComment_ValidateFailsWithoutStore(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"comment": (&comment.Comment{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no store configured")
	}
}

func TestComment_ValidateFailsWithoutIdentity(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"comment": (&comment.Comment{}).HyfaeModule(),
	}, engine.WithPublisher(net), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no identity configured")
	}
}

func TestComment_ValidateFailsWithoutPublisher(t *testing.T) {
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
		"comment": (&comment.Comment{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no publisher configured")
	}
}
