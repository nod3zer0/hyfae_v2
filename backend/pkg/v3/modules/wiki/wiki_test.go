package wiki_test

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
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user bundles one identity's engine and store, mirroring the other
// modules' own test setup.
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
		"wiki": (&wiki.Wiki{}).HyfaeModule(),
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
	out, err := u.engine.Handle(context.Background(), "wiki", op, payload)
	if err != nil {
		t.Fatalf("Handle(%s): %v", op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

func TestWiki_PublishThenGetRoundTrips(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var published wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{
		Title: "Golang Basics", Content: "intro content", Tags: []string{"golang"},
	}, &published)

	if published.Revision.ID == "" {
		t.Fatal("published revision has no ID")
	}
	if published.Revision.DTag != "golang-basics" {
		t.Fatalf("DTag = %q, want %q (derived from title)", published.Revision.DTag, "golang-basics")
	}

	var got wiki.GetResponse
	alice.handle(t, "get", wiki.GetRequest{RevisionID: published.Revision.ID}, &got)
	if got.Revision.ID != published.Revision.ID || got.Revision.Content != "intro content" {
		t.Fatalf("Get = %+v, want the published revision", got.Revision)
	}
}

func TestWiki_PublishedRevisionCarriesTheOriginalSignedEventBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var published wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "hi"}, &published)

	if len(published.Revision.RawEvent) == 0 {
		t.Fatal("published revision has no RawEvent — it could never be served to a peer verbatim")
	}
	var evt nostr.Event
	if err := json.Unmarshal(published.Revision.RawEvent, &evt); err != nil {
		t.Fatalf("RawEvent is not a valid event: %v", err)
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		t.Fatalf("RawEvent's signature does not verify: ok=%v err=%v", ok, err)
	}
	if evt.ID != published.Revision.ID {
		t.Fatalf("RawEvent's id = %q, want %q", evt.ID, published.Revision.ID)
	}
}

func TestWiki_IngestedRevisionCarriesTheOriginalSignedEventBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var published wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "hi"}, &published)

	// fakeNetwork.Publish delivers synchronously, so bob's own subscription
	// has already ingested alice's revision by the time Handle returns.
	var got wiki.GetResponse
	bob.handle(t, "get", wiki.GetRequest{RevisionID: published.Revision.ID}, &got)

	var evt nostr.Event
	if err := json.Unmarshal(got.Revision.RawEvent, &evt); err != nil {
		t.Fatalf("ingested RawEvent is not a valid event: %v", err)
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		t.Fatalf("ingested RawEvent's signature does not verify: ok=%v err=%v", ok, err)
	}
}

func TestWiki_PublishRequiresATitleOrExplicitDTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	payload, _ := json.Marshal(wiki.PublishRequest{Content: "no title, no dTag"})
	if _, err := alice.engine.Handle(context.Background(), "wiki", "publish", payload); err == nil {
		t.Fatal("expected publish to fail with neither a dTag nor a title to derive one from")
	}
}

func TestWiki_PublishingASecondRevisionUnderTheSameDTagDoesNotDestroyTheFirst(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var v1 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{DTag: "golang-basics", Title: "Golang Basics", Content: "v1"}, &v1)
	var v2 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{DTag: "golang-basics", Title: "Golang Basics", Content: "v2"}, &v2)

	if v1.Revision.ID == v2.Revision.ID {
		t.Fatal("expected two distinct revision IDs, not one slot overwritten")
	}

	// The old revision must remain fully readable — nothing destroyed it.
	var oldStill wiki.GetResponse
	alice.handle(t, "get", wiki.GetRequest{RevisionID: v1.Revision.ID}, &oldStill)
	if oldStill.Revision.Content != "v1" {
		t.Fatalf("old revision content = %q, want it unchanged after a newer revision was published", oldStill.Revision.Content)
	}

	var list wiki.ListRevisionsResponse
	alice.handle(t, "listRevisions", wiki.ListRevisionsRequest{AuthorPubkey: alice.pubkey(), DTag: "golang-basics"}, &list)
	if len(list.Revisions) != 2 || list.Revisions[0].ID != v1.Revision.ID || list.Revisions[1].ID != v2.Revision.ID {
		t.Fatalf("listRevisions = %+v, want [v1 v2] oldest first — the client computes 'current' itself", list.Revisions)
	}
}

func TestWiki_FeedFindsAnArticleByTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var published wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "hi", Tags: []string{"golang", "nostr"}}, &published)

	var feed wiki.FeedResponse
	alice.handle(t, "feed", wiki.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Revisions) != 1 || feed.Revisions[0].ID != published.Revision.ID {
		t.Fatalf("feed(golang) = %+v, want exactly the published revision", feed.Revisions)
	}

	alice.handle(t, "feed", wiki.FeedRequest{Tag: "nostr"}, &feed)
	if len(feed.Revisions) != 1 || feed.Revisions[0].ID != published.Revision.ID {
		t.Fatalf("feed(nostr) = %+v, want the same revision discoverable via its other tag", feed.Revisions)
	}
}

func TestWiki_AnotherUsersArticleIsDiscoverableViaTheTagFeed(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "hi", Tags: []string{"golang"}}, nil)

	// fakeNetwork.Publish delivers synchronously, so bob's own subscription
	// has already ingested and indexed alice's revision by the time Handle
	// returns — this is a real feed query against ingested storage.
	var feed wiki.FeedResponse
	bob.handle(t, "feed", wiki.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Revisions) != 1 || feed.Revisions[0].AuthorPubkey != alice.pubkey() {
		t.Fatalf("bob's feed(golang) = %+v, want alice's revision", feed.Revisions)
	}
}

func TestWiki_ForkCreatesANewArticleReferencingTheSourceRevision(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var source wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "alice's version", Tags: []string{"golang"}}, &source)

	var forked wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{
		SourceRevisionID: source.Revision.ID, DTag: "bobs-golang-basics", Title: "Golang Basics (Bob's Fork)", Content: "bob's improved version",
	}, &forked)

	if forked.Revision.ID == source.Revision.ID {
		t.Fatal("fork produced the same revision ID as the source")
	}
	if forked.Revision.ForkOf != source.Revision.ID {
		t.Fatalf("forked.ForkOf = %q, want %q", forked.Revision.ForkOf, source.Revision.ID)
	}
	if forked.Revision.AuthorPubkey != bob.pubkey() {
		t.Fatalf("forked.AuthorPubkey = %q, want bob's own pubkey", forked.Revision.AuthorPubkey)
	}
	if forked.Revision.DTag != "bobs-golang-basics" {
		t.Fatalf("forked.DTag = %q, want bob's explicitly chosen DTag", forked.Revision.DTag)
	}
	if forked.Revision.Content != "bob's improved version" {
		t.Fatalf("forked.Content = %q, want bob's override", forked.Revision.Content)
	}
	if forked.Revision.Title != "Golang Basics (Bob's Fork)" {
		t.Fatalf("forked.Title = %q, want bob's explicitly chosen title", forked.Revision.Title)
	}

	// The source article, under alice's own authorship, is untouched.
	var sourceStill wiki.GetResponse
	alice.handle(t, "get", wiki.GetRequest{RevisionID: source.Revision.ID}, &sourceStill)
	if sourceStill.Revision.Content != "alice's version" {
		t.Fatalf("source content = %q, want unaffected by bob's fork", sourceStill.Revision.Content)
	}
}

func TestWiki_ForkOfAnUnknownRevisionFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net)

	payload, _ := json.Marshal(wiki.ForkRequest{SourceRevisionID: "does-not-exist", DTag: "d", Title: "t", Content: "c"})
	if _, err := bob.engine.Handle(context.Background(), "wiki", "fork", payload); err == nil {
		t.Fatal("expected fork to fail when the source revision doesn't exist locally")
	}
}

func TestWiki_ForkRequiresDTagTitleAndContentExplicitly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var source wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "alice's version"}, &source)

	for name, req := range map[string]wiki.ForkRequest{
		"missing dTag":    {SourceRevisionID: source.Revision.ID, Title: "t", Content: "c"},
		"missing title":   {SourceRevisionID: source.Revision.ID, DTag: "d", Content: "c"},
		"missing content": {SourceRevisionID: source.Revision.ID, DTag: "d", Title: "t"},
	} {
		payload, _ := json.Marshal(req)
		if _, err := bob.engine.Handle(context.Background(), "wiki", "fork", payload); err == nil {
			t.Fatalf("%s: expected fork to fail without an explicit dTag/title/content, want no inheriting from the source", name)
		}
	}
}

func TestWiki_ProposeMergeThenListFindsIt(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var source wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "alice's version"}, &source)

	var forked wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{
		SourceRevisionID: source.Revision.ID, DTag: "bobs-golang-basics", Title: "Golang Basics", Content: "bob's improvement",
	}, &forked)

	var proposed wiki.ProposeMergeResponse
	bob.handle(t, "proposeMerge", wiki.ProposeMergeRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: source.Revision.DTag,
		BaseRevisionID: source.Revision.ID, ProposedRevisionID: forked.Revision.ID, Message: "please merge",
	}, &proposed)

	if proposed.MergeRequest.ID == "" {
		t.Fatal("proposed merge request has no ID")
	}

	// fakeNetwork.Publish delivers synchronously, so alice's own
	// subscription has already ingested bob's merge request.
	var list wiki.ListMergeRequestsResponse
	alice.handle(t, "listMergeRequests", wiki.ListMergeRequestsRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: source.Revision.DTag,
	}, &list)
	if len(list.MergeRequests) != 1 || list.MergeRequests[0].ProposedRevisionID != forked.Revision.ID {
		t.Fatalf("alice's view of merge requests = %+v, want bob's proposal", list.MergeRequests)
	}
}

func TestWiki_ProposeMergeRejectsAProposedRevisionThatIsNotTheProposersOwn(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var source wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "alice's version"}, &source)

	// bob tries to propose alice's own revision back to her as if it were
	// his own contribution.
	payload, _ := json.Marshal(wiki.ProposeMergeRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: source.Revision.DTag,
		BaseRevisionID: source.Revision.ID, ProposedRevisionID: source.Revision.ID, Message: "please merge",
	})
	if _, err := bob.engine.Handle(context.Background(), "wiki", "proposeMerge", payload); err == nil {
		t.Fatal("expected proposeMerge to fail when proposedRevisionId isn't one of the proposer's own revisions")
	}
}

func TestWiki_ProposeMergeRejectsAnUnknownBaseRevision(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var mine wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{Title: "Bob's Own Article", Content: "hi"}, &mine)

	payload, _ := json.Marshal(wiki.ProposeMergeRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: "golang-basics",
		BaseRevisionID: "does-not-exist", ProposedRevisionID: mine.Revision.ID, Message: "please merge",
	})
	if _, err := bob.engine.Handle(context.Background(), "wiki", "proposeMerge", payload); err == nil {
		t.Fatal("expected proposeMerge to fail when the base revision doesn't exist locally")
	}
}

func TestWiki_ProposeMergeRejectsABaseRevisionNotBelongingToTheTargetArticle(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var aliceArticle wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Alice's Article", Content: "hi"}, &aliceArticle)
	var carolArticle wiki.PublishResponse
	carol.handle(t, "publish", wiki.PublishRequest{Title: "Carol's Unrelated Article", Content: "hi"}, &carolArticle)

	var forked wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{
		SourceRevisionID: aliceArticle.Revision.ID, DTag: "bobs-fork", Title: "Bob's Fork", Content: "bob's version",
	}, &forked)

	// bob claims his fork targets alice's article, but names carol's
	// completely unrelated revision as the base.
	payload, _ := json.Marshal(wiki.ProposeMergeRequest{
		TargetAuthorPubkey: aliceArticle.Revision.AuthorPubkey, TargetDTag: aliceArticle.Revision.DTag,
		BaseRevisionID: carolArticle.Revision.ID, ProposedRevisionID: forked.Revision.ID, Message: "please merge",
	})
	if _, err := bob.engine.Handle(context.Background(), "wiki", "proposeMerge", payload); err == nil {
		t.Fatal("expected proposeMerge to fail when baseRevisionId doesn't belong to the target article")
	}
}

func TestWiki_ProposeMergeRejectsAProposedRevisionNotDescendedFromBase(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var aliceArticle wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Alice's Article", Content: "hi"}, &aliceArticle)

	// bob's own article was never forked from anything — it has no
	// ancestry connecting it to alice's article at all.
	var bobsOwn wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{Title: "Bob's Own Unrelated Article", Content: "hi"}, &bobsOwn)

	payload, _ := json.Marshal(wiki.ProposeMergeRequest{
		TargetAuthorPubkey: aliceArticle.Revision.AuthorPubkey, TargetDTag: aliceArticle.Revision.DTag,
		BaseRevisionID: aliceArticle.Revision.ID, ProposedRevisionID: bobsOwn.Revision.ID, Message: "please merge",
	})
	if _, err := bob.engine.Handle(context.Background(), "wiki", "proposeMerge", payload); err == nil {
		t.Fatal("expected proposeMerge to fail when proposedRevisionId's own article never descended from baseRevisionId")
	}
}

func TestWiki_IngestDropsAMergeRequestWhoseProposedRevisionIsNotTheSignersOwn(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var aliceArticle wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Alice's Article", Content: "hi"}, &aliceArticle)
	var bobsArticle wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{Title: "Bob's Article", Content: "hi"}, &bobsArticle)

	// A forged merge request: signed by "attacker", but naming bob's
	// article as the (not actually theirs) proposed contribution.
	evt := &nostr.Event{
		ID: "forged-mr", PubKey: "attacker", Kind: wiki.KindMergeRequest, Content: "please merge",
		Tags: nostr.Tags{
			{"p", alice.pubkey()},
			{"d", aliceArticle.Revision.DTag},
			{"e", aliceArticle.Revision.ID, "", "base"},
			{"e", bobsArticle.Revision.ID, "", "proposed"},
		},
	}
	alice.engine.DeliverEvent(evt)

	var list wiki.ListMergeRequestsResponse
	alice.handle(t, "listMergeRequests", wiki.ListMergeRequestsRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: aliceArticle.Revision.DTag,
	}, &list)
	if len(list.MergeRequests) != 0 {
		t.Fatalf("listMergeRequests = %+v, want the forged merge request dropped (proposed revision isn't the signer's own)", list.MergeRequests)
	}
}

func TestWiki_ValidateFailsWithoutStore(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"wiki": (&wiki.Wiki{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no store configured")
	}
}

func TestWiki_ValidateFailsWithoutIdentity(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"wiki": (&wiki.Wiki{}).HyfaeModule(),
	}, engine.WithPublisher(net), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no identity configured")
	}
}

func TestWiki_ValidateFailsWithoutPublisher(t *testing.T) {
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
		"wiki": (&wiki.Wiki{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no publisher configured")
	}
}

func TestWiki_IngestDropsARevisionWithNoDTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	evt := &nostr.Event{ID: "no-dtag", PubKey: "someone", Kind: wiki.KindRevision, Content: "hi"}
	alice.engine.DeliverEvent(evt)

	if _, err := alice.store.Wiki().GetRevision(context.Background(), "no-dtag"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("GetRevision(no-dtag) error = %v, want it dropped as unusable without a d-tag", err)
	}
}

func TestWiki_IngestDropsAMalformedMergeRequest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	evt := &nostr.Event{ID: "malformed-mr", PubKey: "someone", Kind: wiki.KindMergeRequest, Content: "hi"}
	alice.engine.DeliverEvent(evt)

	var list wiki.ListMergeRequestsResponse
	alice.handle(t, "listMergeRequests", wiki.ListMergeRequestsRequest{TargetAuthorPubkey: "someone", TargetDTag: ""}, &list)
	if len(list.MergeRequests) != 0 {
		t.Fatalf("listMergeRequests = %+v, want the malformed merge request dropped", list.MergeRequests)
	}
}
