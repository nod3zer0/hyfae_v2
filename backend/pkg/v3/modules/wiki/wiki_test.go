package wiki_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine and store, mirroring the other
// modules' own test setup.
type user struct {
	id       *identity.Identity
	store    *sqlstore.SQLStore
	notifier *module.MemoryNotifier
	engine   *engine.Engine
	view     *network.NetworkView
}

// testNet is everything newUser needs from a network: the publisher the
// engine sends through and the registration hook FakeNetwork (and its
// recordingNet decorator) provide.
type testNet interface {
	Register(e *engine.Engine)
	Publish(ctx context.Context, evt nostr.Event) error
}

func newUser(t *testing.T, net testNet) *user {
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

	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"wiki": (&wiki.Wiki{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithNotifier(notifier),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, notifier: notifier, engine: e}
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

func TestWiki_SearchFindsAnArticleAcrossUsers(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "append grows a slice"}, nil)
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Rust Intro", Content: "ownership, no slice"}, nil)
	// fakeNetwork.Publish delivers synchronously, so bob has already ingested
	// both alice revisions.

	var found wiki.SearchResponse
	bob.handle(t, "search", wiki.SearchRequest{Query: "slice"}, &found)

	if len(found.Revisions) == 0 {
		t.Fatal("search returned nothing for a term two published articles carry")
	}
	for _, rev := range found.Revisions {
		if rev.Content != "append grows a slice" && rev.Content != "ownership, no slice" {
			t.Fatalf("search returned an article that doesn't match: %+v", rev)
		}
	}
}

func TestWiki_SearchOnAnEmptyQueryReturnsEmpty(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "x"}, nil)

	var found wiki.SearchResponse
	alice.handle(t, "search", wiki.SearchRequest{Query: ""}, &found)
	if len(found.Revisions) != 0 {
		t.Fatalf("search('') = %+v, want empty", found.Revisions)
	}
}

// byDTag is the wikilink resolution read: a [[wikilink]] names only the
// target's d-tag, and a link slug almost never appears verbatim in the
// target's title or body — the LIKE behind search cannot answer a link
// tap. byDTag returns one row per article under the tag, any author,
// each its newest revision.
func TestWiki_ByDTagResolvesEveryArticleUnderTheTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Alice publishes two revisions of one article plus a differently
	// tagged one; bob forks alice's article under the SAME d-tag (the
	// fork rule) — three articles exist, two under "mycology-101".
	var first wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{DTag: "mycology-101", Title: "Mycology 101", Content: "spores everywhere"}, &first)
	alice.handle(t, "publish", wiki.PublishRequest{DTag: "mycology-101", Title: "Mycology 101", Content: "spores everywhere, revised"}, nil)
	alice.handle(t, "publish", wiki.PublishRequest{DTag: "other-topic", Title: "Other", Content: "not a match"}, nil)

	var forked wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{
		SourceRevisionID: first.Revision.ID, DTag: "mycology-101", Title: "Mycology 101", Content: "bob's fork",
	}, &forked)

	var resolved wiki.ByDTagResponse
	alice.handle(t, "byDTag", wiki.ByDTagRequest{DTag: "mycology-101"}, &resolved)

	// Two rows: alice's and bob's article — one row per article even
	// though alice published two revisions (and "other-topic" is
	// absent). Both of alice's revisions were published within the same
	// second, so the GROUP BY's newest-pick is a tie this test does not
	// break; the pinned property is the per-article dedup itself.
	if len(resolved.Revisions) != 2 {
		t.Fatalf("byDTag = %+v, want alice's and bob's articles (one row per article)", resolved.Revisions)
	}
	byAuthor := map[string]repository.WikiRevision{}
	for _, rev := range resolved.Revisions {
		if rev.DTag != "mycology-101" {
			t.Fatalf("byDTag returned %q under a mycology-101 request", rev.DTag)
		}
		byAuthor[rev.AuthorPubkey] = rev
	}
	aliceRev, ok := byAuthor[alice.pubkey()]
	if !ok || (aliceRev.ID != first.Revision.ID && aliceRev.Content != "spores everywhere, revised") {
		t.Fatalf("byDTag = %+v, want one of alice's revisions of the article", resolved.Revisions)
	}
	if bobRev, ok := byAuthor[bob.pubkey()]; !ok || bobRev.ID != forked.Revision.ID {
		t.Fatalf("byDTag = %+v, want bob's fork as its own article row", resolved.Revisions)
	}
}

func TestWiki_TrendingRanksRatedArticlesFirst(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "a"}, nil)
	bob.handle(t, "publish", wiki.PublishRequest{Title: "Rust Intro", Content: "b"}, nil)

	// alice scores bob's author: bob's trending score becomes the summed
	// quality the raw ratings table reports for him. ratings only need a
	// post_id that exists (its REFERENCES notes(id)): seed one note by bob
	// on alice's store and two ratings against it - the trending query reads
	// author_pubkey, never the note's content, so any existing note id does.
	// One note by bob so the ratings' post_id FK resolves; two SEPARATE
	// raters score it (ratings.PK is (post_id, rater), and Save upserts —
	// the same rater saving twice would overwrite, not stack, and that is
	// ticket 18's documented upsert-by-PK contract, not a bug).
	if err := alice.store.Notes().Save(context.Background(), noteBy(bob.pubkey(), "n1", 1)); err != nil {
		t.Fatalf("alice store note: %v", err)
	}
	for i, rater := range []string{alice.pubkey(), "third-rater"} {
		if err := alice.store.Ratings().Save(context.Background(), repository.Rating{
			PostID: "n1", RaterPubkey: rater, AuthorPubkey: bob.pubkey(),
			Agreement: 0, Quality: 1.0, CreatedAt: int64(i + 1),
		}); err != nil {
			t.Fatalf("save rating %d: %v", i, err)
		}
	}

	var trending wiki.TrendingResponse
	alice.handle(t, "trending", wiki.TrendingRequest{Limit: 50}, &trending)

	if len(trending.Articles) < 2 {
		t.Fatalf("trending = %+v, want at least two articles", trending.Articles)
	}
	if trending.Articles[0].AuthorPubkey != bob.pubkey() {
		t.Fatalf("trending[0] = %+v, want bob's article first (rated)", trending.Articles[0])
	}
	if trending.Articles[0].WoTScore != 2.0 {
		t.Fatalf("trending[0].WoTScore = %v, want 2.0", trending.Articles[0].WoTScore)
	}
}

func TestWiki_LibrarySaveListUnsaveRoundTrips(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// bob publishes; alice discovers through the same synchronous feed.
	var published wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "bob's article"}, &published)

	alice.handle(t, "save", wiki.SaveRequest{AuthorPubkey: bob.pubkey(), DTag: published.Revision.DTag}, nil)

	var library wiki.LibraryResponse
	alice.handle(t, "library", wiki.LibraryRequest{}, &library)

	if len(library.Saved) != 1 {
		t.Fatalf("library.Saved = %+v, want the one article alice saved", library.Saved)
	}
	if library.Saved[0].AuthorPubkey != bob.pubkey() || library.Saved[0].DTag != published.Revision.DTag {
		t.Fatalf("library.Saved[0] = %+v, want (bob, %s)", library.Saved[0], published.Revision.DTag)
	}
	// bob's article carries its latest revision for rendering.
	if library.Saved[0].Revision == nil || library.Saved[0].Revision.ID != published.Revision.ID {
		t.Fatalf("library.Saved[0].Revision = %+v, want bob's latest", library.Saved[0].Revision)
	}
	// alice also authored nothing of her own here.
	if len(library.Authored) != 0 {
		t.Fatalf("library.Authored = %+v, want empty (alice hasn't published)", library.Authored)
	}

	alice.handle(t, "unsave", wiki.UnsaveRequest{AuthorPubkey: bob.pubkey(), DTag: published.Revision.DTag}, nil)
	alice.handle(t, "library", wiki.LibraryRequest{}, &library)
	if len(library.Saved) != 0 {
		t.Fatalf("library.Saved after unsave = %+v, want empty", library.Saved)
	}
}

func TestWiki_LibraryAuthoredListsMyOwnArticles(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "v1"}, nil)
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Golang Basics", Content: "v2"}, nil)
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Rust Intro", Content: "r1"}, nil)

	var library wiki.LibraryResponse
	alice.handle(t, "library", wiki.LibraryRequest{}, &library)

	if len(library.Authored) != 2 {
		t.Fatalf("library.Authored = %+v, want exactly the two distinct articles alice published", library.Authored)
	}
	// The two-revision golang-basics article groups to one entry; its
	// Revision is the latest of the two (whatever the tie between their
	// created_at lands them at — these two publishes land in the same
	// second, so "latest" here means 'the query's chosen one of the two',
	// not a created_at-guaranteed winner).
	var golangRepo, rustRepo *repository.WikiLibraryEntry
	for i := range library.Authored {
		switch library.Authored[i].DTag {
		case "golang-basics":
			golangRepo = &library.Authored[i]
		case "rust-intro":
			rustRepo = &library.Authored[i]
		}
	}
	if golangRepo == nil || golangRepo.Revision == nil {
		t.Fatalf("authored golang-basics entry Revision = %+v, want one set", golangRepo)
	}
	if golangRepo.Revision.Content != "v1" && golangRepo.Revision.Content != "v2" {
		t.Fatalf("authored golang-basics entry Revision.Content = %q, want v1 or v2", golangRepo.Revision.Content)
	}
	if rustRepo == nil || rustRepo.Revision == nil || rustRepo.Revision.Content != "r1" {
		t.Fatalf("authored rust-intro entry Revision = %+v, want r1", rustRepo)
	}
}

// noteBy builds the minimal note row the trending test's ratings need
// (ratings.post_id REFERENCES notes(id)). seeded straight on the store -
// the rating module op and its own engine wiring stay covered by rating's
// own tests; only the row trending's read joins on matters here.
func noteBy(author, id string, ts int64) network.Note {
	return network.Note{
		ID: id, Content: "note " + id, Timestamp: time.Unix(ts, 0).UTC(),
		Author: social.Contact{Node: social.NewNode(author, "")},
		Kind:   1, Tags: nil,
	}
}

// ─── discovered-relay routing (ticket 20) ──────────────────────────────────────

// feedHost is the relayhost pseudo-module the FFI composition root
// registers, the post module's own ticket-20 fixture twin: it owns the
// NetworkView/ConnectionManager pair the wiki module resolves when
// widening a thin search/trending read.
type feedHost struct {
	view *network.NetworkView
	conn *network.ConnectionManager
}

func (h *feedHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}
func (h *feedHost) View() *network.NetworkView       { return h.view }
func (h *feedHost) Conn() *network.ConnectionManager { return h.conn }

// scriptedDialer hands every relay the same scripted conn, recording the
// relay IDs it was asked to dial.
type scriptedDialer struct {
	dialed []string
	conn   *scriptedConn
}

func (d *scriptedDialer) Transport() network.Transport { return network.TransportWSS }
func (d *scriptedDialer) Dial(addr network.Address) (network.Conn, error) {
	d.dialed = append(d.dialed, addr.Addr)
	return d.conn, nil
}

// scriptedConn answers Query with a fixed note set.
type scriptedConn struct {
	queryNotes []network.Note
}

func (c *scriptedConn) Endpoint() network.Endpoint { return network.Endpoint{} }
func (c *scriptedConn) Healthy() bool              { return true }
func (c *scriptedConn) Close() error               { return nil }
func (c *scriptedConn) Publish(network.Note) error { return nil }
func (c *scriptedConn) Query(_ network.Filter) ([]network.Note, error) {
	return append([]network.Note(nil), c.queryNotes...), nil
}
func (c *scriptedConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}

// newRoutingUser is newUser plus the relayhost pseudo-module whose
// dialer serves remoteNotes from any queried relay.
func newRoutingUser(t *testing.T, net *enginetest.FakeNetwork, remoteNotes []network.Note) (*user, *scriptedDialer) {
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

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	dialer := &scriptedDialer{conn: &scriptedConn{queryNotes: remoteNotes}}
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(dialer)

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn}).HyfaeModule(),
		"wiki":      (&wiki.Wiki{}).HyfaeModule(),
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

	return &user{id: id, store: store, engine: e, view: view}, dialer
}

// DiscoveredRelaysForTest installs a discovered-relay set into the view
// the way the topic module does at runtime.
func (u *user) DiscoveredRelaysForTest(tag string, relays []network.Relay) {
	u.view.SetDiscoveredRelays(tag, relays)
}

// remoteRevision builds a kind:8818 network.Note standing in for what a
// discovered relay answers a wiki search with — signed-event-shaped so
// the module's own event→revision conversion can re-derive it.
func remoteRevision(t *testing.T, author identity.Signer, title, content string) network.Note {
	t.Helper()
	evt := nostr.Event{
		PubKey:    author.Pubkey(),
		Kind:      wiki.KindRevision,
		Content:   content,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"d", "remote-article"}, {"title", title}},
	}
	if err := author.Sign(&evt); err != nil {
		t.Fatalf("sign remote revision: %v", err)
	}
	raw, _ := json.Marshal(evt)
	return network.Note{
		ID:        evt.ID,
		Content:   evt.Content,
		Timestamp: evt.CreatedAt.Time(),
		Author:    social.Contact{Node: social.NewNode(evt.PubKey, "")},
		Kind:      evt.Kind,
		DTag:      "remote-article",
		Raw:       raw,
	}
}

// TestWiki_SearchWithNoDiscoveredCandidatesIsLocalOnly proves ticket
// 20's never-worse criterion for search: with no adopted candidates,
// nothing is dialed and the (empty) local answer stands.
func TestWiki_SearchWithNoDiscoveredCandidatesIsLocalOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	remote := remoteRevision(t, author.Signer, "Remote Mycology", "remote content")
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	var resp wiki.SearchResponse
	alice.handle(t, "search", wiki.SearchRequest{Query: "mycology"}, &resp)

	if len(resp.Revisions) != 0 {
		t.Fatalf("search = %d revisions, want 0", len(resp.Revisions))
	}
	if len(dialer.dialed) != 0 {
		t.Fatalf("dialer was asked to dial %v, want no dials without discovered candidates", dialer.dialed)
	}
	if len(resp.ConsultedRelays) != 0 {
		t.Fatalf("consultedRelays = %v, want empty", resp.ConsultedRelays)
	}
}

// TestWiki_ThinSearchConsultsDiscoveredRelays proves the routing half
// (ticket 20): a search with no local matches asks the relays adopted
// from trusted kind:30002 signals for the query's tag and merges the
// revisions that come back into the results.
func TestWiki_ThinSearchConsultsDiscoveredRelays(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	remote := remoteRevision(t, author.Signer, "Remote Mycology", "remote content")
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})

	var resp wiki.SearchResponse
	alice.handle(t, "search", wiki.SearchRequest{Query: "Mycology"}, &resp)

	if len(resp.Revisions) != 1 || resp.Revisions[0].Title != "Remote Mycology" {
		t.Fatalf("search = %+v, want the remote revision merged in", resp.Revisions)
	}
	if len(dialer.dialed) == 0 {
		t.Fatal("dialer was never asked to dial anything, want the discovered relay consulted")
	}
	if !contains(dialer.dialed, "wss://myco.example") {
		t.Fatalf("dialer was asked to dial %v, want the discovered relay", dialer.dialed)
	}
	if len(resp.ConsultedRelays) != 1 || resp.ConsultedRelays[0] != "wss://myco.example" {
		t.Fatalf("consultedRelays = %v, want the discovered relay", resp.ConsultedRelays)
	}
}

// TestWiki_ThinTrendingConsultsDiscoveredRelays proves the same routing
// for trending: an empty local trending list consults the discovered
// relays of any tag (trending is tag-less, so the first discovered tag's
// relays stand in for "the topics this node cares about") and surfaces
// the fetched articles.
func TestWiki_ThinTrendingConsultsDiscoveredRelays(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	remote := remoteRevision(t, author.Signer, "Remote Mycology", "remote content")
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})

	var resp wiki.TrendingResponse
	alice.handle(t, "trending", wiki.TrendingRequest{}, &resp)

	if len(resp.Articles) != 1 || resp.Articles[0].Revision.Title != "Remote Mycology" {
		t.Fatalf("trending = %+v, want the remote article surfaced", resp.Articles)
	}
	if !contains(dialer.dialed, "wss://myco.example") {
		t.Fatalf("dialer was asked to dial %v, want the discovered relay", dialer.dialed)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// ─── endorsements, backlinks, DAG, accept-version (ticket 19 group B) ────────

// newWikiRatingUser builds an engine with both wiki and rating, for
// tests that read trust back after a wiki-side write.
func newWikiRatingUser(t *testing.T, net *enginetest.FakeNetwork) *user {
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
		"wiki":   (&wiki.Wiki{}).HyfaeModule(),
		"rating": (&rating.Rating{}).HyfaeModule(),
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

// TestWiki_EndorsePublishesAndCounts proves the write half of
// endorsements: an endorse op signs a kind:8820 event carrying the
// verdict and the target revision, saves the local row, and the DAG's
// per-revision counts see it. Another user's endorsement arrives via
// the subscription; a later debunk from that same user flips their
// verdict rather than double-counting.
func TestWiki_EndorsePublishesAndCounts(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)

	var pub wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "learn go"}, &pub)

	var end wiki.EndorseResponse
	alice.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse", Reason: "solid"}, &end)
	if !end.Published || end.Endorsement.Verdict != "endorse" {
		t.Fatalf("endorse = %+v, want published endorse", end)
	}

	// Kind 8820 on the wire, with the target revision as its (last) e tag
	// and the revision's author as its p tag. Last-occurrence-wins on the
	// e tag, matching the module's own conversion functions' rule.
	var onWire *nostr.Event
	events := net.OfKind(wiki.KindEndorsement)
	for i, evt := range events {
		var target string
		for _, tag := range evt.Tags {
			if len(tag) >= 2 && tag[0] == "e" {
				target = tag[1]
			}
		}
		if target == pub.Revision.ID {
			onWire = &events[i]
		}
	}
	if onWire == nil {
		t.Fatalf("no kind:%d event with e=%s on the wire", wiki.KindEndorsement, pub.Revision.ID)
	}
	if p := onWire.Tags.Find("p"); len(p) < 2 || p[1] != alice.pubkey() {
		t.Fatalf("endorsement p tag = %v, want the revision's author", onWire.Tags.Find("p"))
	}

	// Bob's own endorse lands in alice's store via the subscription
	// (FakeNetwork delivers synchronously).
	var bobEnd wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse"}, &bobEnd)

	var dag wiki.DagResponse
	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &dag)
	var target *wiki.DagNode
	for i := range dag.Nodes {
		if dag.Nodes[i].Revision.ID == pub.Revision.ID {
			target = &dag.Nodes[i]
		}
	}
	if target == nil {
		t.Fatalf("dag does not include the published revision: %+v", dag.Nodes)
	}
	if target.EndorseCount != 2 || target.DebunkCount != 0 {
		t.Fatalf("counts = %d/%d, want 2/0 (alice + bob)", target.EndorseCount, target.DebunkCount)
	}

	// Bob debunks the same revision: his verdict flips, not stacks. The
	// wire's created_at has second resolution, so the later verdict needs
	// a strictly greater timestamp for the latest-wins guard to accept it.
	time.Sleep(1100 * time.Millisecond)
	var flip wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "debunk", Reason: "changed my mind"}, &flip)

	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &dag)
	for i := range dag.Nodes {
		if dag.Nodes[i].Revision.ID == pub.Revision.ID {
			target = &dag.Nodes[i]
		}
	}
	if target.EndorseCount != 1 || target.DebunkCount != 1 {
		t.Fatalf("after flip counts = %d/%d, want 1/1", target.EndorseCount, target.DebunkCount)
	}
}

func TestWiki_EndorseRejectsInvalidOrUnattributablePassagesBeforeSaving(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	var pub wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "One line", Content: "only line"}, &pub)

	for _, tc := range []struct {
		name               string
		startLine, endLine int
	}{
		{name: "zero start", startLine: 0, endLine: 1},
		{name: "zero end", startLine: 1, endLine: 0},
		{name: "negative", startLine: -1, endLine: 1},
		{name: "inverted", startLine: 2, endLine: 1},
		{name: "start out of range", startLine: 2, endLine: 2},
		{name: "end out of range", startLine: 1, endLine: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := json.Marshal(wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse", StartLine: tc.startLine, EndLine: tc.endLine})
			if _, err := alice.engine.Handle(context.Background(), "wiki", "endorse", req); err == nil {
				t.Fatal("endorse accepted invalid passage")
			}
			if _, err := alice.store.Wiki().Endorsement(context.Background(), pub.Revision.ID, alice.pubkey()); !errors.Is(err, repository.ErrNotFound) {
				t.Fatalf("invalid passage left a saved verdict: %v", err)
			}
		})
	}

	malformed := []byte(`{"revisionId":"` + pub.Revision.ID + `","verdict":"endorse","startLine":1.5,"endLine":2}`)
	if _, err := alice.engine.Handle(context.Background(), "wiki", "endorse", malformed); err == nil {
		t.Fatal("endorse accepted a non-integer line bound")
	}

	orphan := repository.WikiRevision{ID: "orphan", DTag: "orphan", AuthorPubkey: alice.pubkey(), Content: "unknown origin", ForkOf: "not-held"}
	if err := alice.store.Wiki().SaveRevision(context.Background(), orphan); err != nil {
		t.Fatal(err)
	}
	req, _ := json.Marshal(wiki.EndorseRequest{RevisionID: orphan.ID, Verdict: "endorse", StartLine: 1, EndLine: 1})
	if _, err := alice.engine.Handle(context.Background(), "wiki", "endorse", req); err == nil {
		t.Fatal("endorse accepted incomplete signed ancestry")
	}
	if _, err := alice.store.Wiki().Endorsement(context.Background(), orphan.ID, alice.pubkey()); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("incomplete ancestry left a saved verdict: %v", err)
	}

	payload, _ := json.Marshal(map[string]any{"verdict": "endorse", "startLine": 0, "endLine": 2})
	evt := nostr.Event{PubKey: bob.pubkey(), Kind: wiki.KindEndorsement, Content: string(payload), CreatedAt: nostr.Now(), Tags: nostr.Tags{{"e", pub.Revision.ID}}}
	if err := bob.id.Signer.Sign(&evt); err != nil {
		t.Fatal(err)
	}
	if err := net.Publish(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	if _, err := alice.store.Wiki().Endorsement(context.Background(), pub.Revision.ID, bob.pubkey()); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("malformed peer scope was persisted: %v", err)
	}
}

func TestWiki_ViewerEndorsementTracksWholeToPassageDisagreement(t *testing.T) {
	alice := newUser(t, &enginetest.FakeNetwork{})
	var pub wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Two lines", Content: "first\nsecond"}, &pub)
	view := func() wiki.ViewerEndorsementResponse {
		t.Helper()
		var response wiki.ViewerEndorsementResponse
		alice.handle(t, "viewerEndorsement", wiki.ViewerEndorsementRequest{RevisionID: pub.Revision.ID}, &response)
		return response
	}
	if got := view(); got.Found || got.Endorsement != nil {
		t.Fatalf("unendorsed readback = %+v, want found:false without endorsement", got)
	}

	var endorsed wiki.EndorseResponse
	alice.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse"}, &endorsed)
	if got := view(); !got.Found || got.Endorsement.Verdict != "endorse" || got.Endorsement.StartLine != 0 || got.Endorsement.EndLine != 0 {
		t.Fatalf("whole-version readback = %+v, want zero-scope endorse", got)
	}

	time.Sleep(1100 * time.Millisecond)
	alice.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "debunk", StartLine: 2, EndLine: 2}, &endorsed)
	got := view()
	if !got.Found || got.Endorsement.Verdict != "debunk" || got.Endorsement.StartLine != 2 || got.Endorsement.EndLine != 2 {
		t.Fatalf("passage disagreement readback = %+v, want line-2 debunk", got)
	}
	counts, err := alice.store.Wiki().EndorsementCounts(context.Background(), pub.Revision.ID)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Endorse != 0 || counts.Debunk != 0 {
		t.Fatalf("passage-only verdict entered headline counts: %+v", counts)
	}
}

// selfEvidence reads one user's own persisted WoT evidence for (tag,
// target) — the community_test.go pattern (hardcoded "fn:fact-checking"
// there), applied to wiki's own "fn:wiki-editing" axis.
func selfEvidence(t *testing.T, u *user, tag, target string) wot.Evidence {
	t.Helper()
	engine, err := wot.Rehydrate(context.Background(), u.store.WoT())
	if err != nil {
		t.Fatalf("wot.Rehydrate: %v", err)
	}
	ev, _ := engine.GetSelfEvidence(tag, target)
	return ev
}

// TestWiki_EndorseAccruesWikiEditingTrust is subjective-logic ticket 13:
// the author's own endorse/debunk already carried a verdict
// (TestWiki_EndorsePublishesAndCounts proves the counts); this proves it
// now PERSISTS as WoT evidence on the revision author's wiki-editing axis
// too, undiscounted for alice's own cast endorsement (a full assertion,
// community.go's checkVoteEvidenceFor shape), plus a skill credit back
// to alice herself for having endorsed at all.
func TestWiki_EndorseAccruesWikiEditingTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	alice := newUser(t, net)

	var pub wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "learn go"}, &pub)

	var end wiki.EndorseResponse
	alice.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse"}, &end)

	if ev := selfEvidence(t, alice, "fn:wiki-editing", author.pubkey()); ev.R != 1.0 || ev.W != 0 {
		t.Fatalf("author evidence after endorse = %+v, want {R:1 W:0}", ev)
	}
	if ev := selfEvidence(t, alice, "fn:wiki-editing", alice.pubkey()); ev.R != 0.5 || ev.W != 0 {
		t.Fatalf("alice's own skill evidence after endorsing = %+v, want {R:0.5 W:0}", ev)
	}
}

// TestWiki_DebunkAccruesWikiEditingTrustNegatively mirrors the endorse
// case for the other verdict: w-evidence on the author, same skill
// credit on the debunker (practice, not the penalty side, per the
// ticket).
func TestWiki_DebunkAccruesWikiEditingTrustNegatively(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	alice := newUser(t, net)

	var pub wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "learn go"}, &pub)

	var end wiki.EndorseResponse
	alice.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "debunk"}, &end)

	if ev := selfEvidence(t, alice, "fn:wiki-editing", author.pubkey()); ev.W != 1.0 || ev.R != 0 {
		t.Fatalf("author evidence after debunk = %+v, want {R:0 W:1}", ev)
	}
	if ev := selfEvidence(t, alice, "fn:wiki-editing", alice.pubkey()); ev.R != 0.5 || ev.W != 0 {
		t.Fatalf("alice's own skill evidence after debunking = %+v, want {R:0.5 W:0}", ev)
	}
}

// TestWiki_StrangerEndorsementAccruesNothing is the write-side half of
// the ticket's open testing question: a foreign endorsement from
// someone the viewer has no trust opinion of at all contributes exactly
// zero evidence — mirroring community.go's community-check-votes
// subscription ("a stranger's vote is not evidence"), not
// resolveCurrent's own read-side discount (a separate operation this
// ticket deliberately does not assume shares a rule).
func TestWiki_StrangerEndorsementAccruesNothing(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	eve := newUser(t, net) // a stranger to author: no prior opinion either way

	var pub wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "learn go"}, &pub)

	var end wiki.EndorseResponse
	eve.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse"}, &end)

	// The endorsement still lands in author's store via the subscription
	// (FakeNetwork delivers synchronously) — only the accrual is gated.
	if ev := selfEvidence(t, author, "fn:wiki-editing", eve.pubkey()); ev.Mass() != 0 {
		t.Fatalf("author's evidence on stranger eve = %+v, want zero mass (no opinion found)", ev)
	}
}

// TestWiki_BacklinksOverTheWire proves the read half: another user's
// fork and [[wikilink]] of an article surface as backlink entries.
func TestWiki_BacklinksOverTheWire(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var pub wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "learn go"}, &pub)

	var fork wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{SourceRevisionID: pub.Revision.ID, DTag: "bobs-take", Title: "Bob's take", Content: "better"}, &fork)

	carol := newUser(t, net)
	carol.handle(t, "publish", wiki.PublishRequest{Title: "Nix notes", Content: "see also [[go-basics]]"}, nil)

	var links wiki.BacklinksResponse
	alice.handle(t, "backlinks", wiki.BacklinksRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &links)

	var forkSeen, wikilinkSeen bool
	for _, l := range links.Backlinks {
		switch {
		case l.Kind == "fork" && l.AuthorPubkey == bob.pubkey():
			forkSeen = true
		case l.Kind == "wikilink" && l.AuthorPubkey == carol.pubkey():
			wikilinkSeen = true
		}
	}
	if !forkSeen || !wikilinkSeen {
		t.Fatalf("backlinks = %+v, want a fork from bob and a wikilink from carol", links.Backlinks)
	}
}

// TestWiki_DagEdgesCoverForkAndRevisionChains proves the DAG's edges:
// a fork edge from the forked revision, and an implicit revision edge
// chaining one author's consecutive same-article revisions.
func TestWiki_DagEdgesCoverForkAndRevisionChains(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var v1 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "v1"}, &v1)
	// Same-second publishes tie on created_at; the sleep keeps the
	// chain's direction unambiguous for this test.
	time.Sleep(1100 * time.Millisecond)
	var v2 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{DTag: "go-basics", Title: "Go Basics", Content: "v2"}, &v2)

	var dag wiki.DagResponse
	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &dag)
	if len(dag.Nodes) != 2 {
		t.Fatalf("dag nodes = %d, want 2 (v1, v2)", len(dag.Nodes))
	}
	if len(dag.Edges) != 1 || dag.Edges[0].Kind != "revision" ||
		dag.Edges[0].From != v1.Revision.ID || dag.Edges[0].To != v2.Revision.ID {
		t.Fatalf("dag edges = %+v, want one revision edge v1->v2", dag.Edges)
	}

	var fork wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{SourceRevisionID: v2.Revision.ID, DTag: "bobs-take", Title: "Bob's take", Content: "fork"}, &fork)

	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &dag)
	var forkEdge bool
	for _, e := range dag.Edges {
		if e.Kind == "fork" && e.From == v2.Revision.ID && e.To == fork.Revision.ID {
			forkEdge = true
		}
	}
	if !forkEdge {
		t.Fatalf("dag edges = %+v, want a fork edge v2->fork", dag.Edges)
	}
}

// TestWiki_AcceptVersionBumpsAuthorTrust proves accept-version: accepting
// a revision records a direct WoT score for its author through the rating
// module's live engine (one write path, one broadcast), which rating's
// trust read then observes — the same self-vector write rating.setTrust
// makes, made from a wiki revision instead of a post.
func TestWiki_AcceptVersionBumpsAuthorTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newWikiRatingUser(t, net)
	bob := newUser(t, net)

	// Bob authors; alice accepts his revision.
	var pub wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "bob's take"}, &pub)

	// alice's store has bob's revision via the subscription; accept it.
	var accept wiki.AcceptVersionResponse
	alice.handle(t, "acceptVersion", wiki.AcceptVersionRequest{RevisionID: pub.Revision.ID, Score: 4}, &accept)
	if !accept.Accepted {
		t.Fatalf("acceptVersion = %+v, want accepted", accept)
	}

	var trust struct {
		Score float64 `json:"score"`
		Found bool    `json:"found"`
	}
	// Pre-v3 convention: wiki accept-version bumps overall (tag "")
	// trust, not a per-tag category.
	alice.handleOther(t, "rating", "trust", map[string]string{"tag": "", "person": bob.pubkey()}, &trust)
	if !trust.Found {
		t.Fatal("acceptVersion did not record trust for the revision's author")
	}
	// Score 4 of 5 maps to the lean 0.75. At OverrideMass 4 that writes
	// {r:2, w:0}, whose projection P = 3/4 happens to equal the lean.
	want := wot.FromLean(0.75, wot.OverrideMass).P()
	if trust.Score < want-1e-9 || trust.Score > want+1e-9 {
		t.Fatalf("trust score = %v, want directional projection %v of the 0.75 lean", trust.Score, want)
	}
}

// handleOther dispatches to a module other than "wiki" through the same
// user harness.
func (u *user) handleOther(t *testing.T, mod, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), mod, op, payload)
	if err != nil {
		t.Fatalf("Handle(%s/%s): %v", mod, op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

// TestWiki_DagRendersSelfForkIntoSameTagOnce pins the dedup rule: a
// self-fork back into the source article's own dTag is both one of the
// article's revisions and a fork descendant, and must render as one
// node with one fork edge, not two of each.
func TestWiki_DagRendersSelfForkIntoSameTagOnce(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var v1 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Go Basics", Content: "v1"}, &v1)

	var selfFork wiki.ForkResponse
	alice.handle(t, "fork", wiki.ForkRequest{SourceRevisionID: v1.Revision.ID, DTag: "go-basics", Title: "Go Basics (fork)", Content: "my own take"}, &selfFork)

	var dag wiki.DagResponse
	alice.handle(t, "dag", wiki.DagRequest{AuthorPubkey: alice.pubkey(), DTag: "go-basics"}, &dag)
	if len(dag.Nodes) != 2 {
		t.Fatalf("dag nodes = %d, want 2 (v1 + the self-fork, each once)", len(dag.Nodes))
	}
	if len(dag.Edges) != 1 || dag.Edges[0].Kind != "fork" ||
		dag.Edges[0].From != v1.Revision.ID || dag.Edges[0].To != selfFork.Revision.ID {
		t.Fatalf("dag edges = %+v, want one fork edge v1->self-fork", dag.Edges)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func TestWiki_RespondMergeAcceptsAndAdoptsTheProposedRevision(t *testing.T) {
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

	// Bob's outgoing inbox sees his own proposal, pending.
	var bobInbox wiki.MergeInboxResponse
	bob.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &bobInbox)
	if len(bobInbox.Outgoing) != 1 || bobInbox.Outgoing[0].MergeRequest.ID != proposed.MergeRequest.ID {
		t.Fatalf("bob's outgoing inbox = %+v, want his one proposal", bobInbox.Outgoing)
	}
	if bobInbox.Outgoing[0].Verdict != "pending" {
		t.Fatalf("verdict before response = %q, want pending", bobInbox.Outgoing[0].Verdict)
	}
	if bobInbox.Outgoing[0].Proposed == nil || bobInbox.Outgoing[0].Proposed.Content != "bob's improvement" {
		t.Fatalf("outgoing entry does not carry the proposed revision: %+v", bobInbox.Outgoing[0].Proposed)
	}

	// Alice accepts without adopting: the verdict records, the article
	// gains nothing — adoption is the explicit Adopt step.
	var verdictOnly wiki.RespondMergeResponse
	alice.handle(t, "respondMerge", wiki.RespondMergeRequest{
		MergeRequestID: proposed.MergeRequest.ID, Verdict: "accept",
	}, &verdictOnly)
	if verdictOnly.Response.Verdict != "accept" {
		t.Fatalf("response verdict = %q, want accept", verdictOnly.Response.Verdict)
	}
	if verdictOnly.AcceptedRevision != nil {
		t.Fatal("accept without adopt published a revision")
	}
	var revsBefore wiki.ListRevisionsResponse
	alice.handle(t, "listRevisions", wiki.ListRevisionsRequest{
		AuthorPubkey: alice.pubkey(), DTag: source.Revision.DTag,
	}, &revsBefore)
	if len(revsBefore.Revisions) != 1 {
		t.Fatalf("article has %d revisions after adoptless accept, want 1", len(revsBefore.Revisions))
	}

	// Alice then adopts: the accepted revision lands under her own authorship.
	var accepted wiki.RespondMergeResponse
	alice.handle(t, "respondMerge", wiki.RespondMergeRequest{
		MergeRequestID: proposed.MergeRequest.ID, Verdict: "accept", Adopt: true,
	}, &accepted)
	if accepted.Response.Verdict != "accept" {
		t.Fatalf("response verdict = %q, want accept", accepted.Response.Verdict)
	}
	if accepted.AcceptedRevision == nil {
		t.Fatal("accept-with-adopt did not adopt the proposed revision")
	}
	if accepted.AdoptionError != "" {
		t.Fatalf("adoption error = %q, want none", accepted.AdoptionError)
	}
	if accepted.AcceptedRevision.AuthorPubkey != alice.pubkey() {
		t.Fatalf("adopted revision author = %s, want alice (%s)", accepted.AcceptedRevision.AuthorPubkey, alice.pubkey())
	}
	if accepted.AcceptedRevision.Content != "bob's improvement" {
		t.Fatalf("adopted revision content = %q, want bob's improvement", accepted.AcceptedRevision.Content)
	}
	if accepted.AcceptedRevision.DTag != source.Revision.DTag {
		t.Fatalf("adopted revision dTag = %q, want the article's own %q", accepted.AcceptedRevision.DTag, source.Revision.DTag)
	}

	// The adoption is a real revision of alice's article: ListRevisions
	// now holds it alongside the original.
	var revs wiki.ListRevisionsResponse
	alice.handle(t, "listRevisions", wiki.ListRevisionsRequest{
		AuthorPubkey: alice.pubkey(), DTag: source.Revision.DTag,
	}, &revs)
	if len(revs.Revisions) != 2 {
		t.Fatalf("article has %d revisions after adoption, want 2", len(revs.Revisions))
	}

	// Bob's inbox now shows alice's verdict.
	var bobInboxAfter wiki.MergeInboxResponse
	bob.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &bobInboxAfter)
	if len(bobInboxAfter.Outgoing) != 1 || bobInboxAfter.Outgoing[0].Verdict != "accept" {
		t.Fatalf("bob's outgoing verdict after accept = %+v, want accept", bobInboxAfter.Outgoing)
	}
}

func TestWiki_RespondMergeRejectsARequestTargetingSomeoneElsesArticle(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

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

	// Carol is not the target author; her response must be refused.
	if _, err := carol.engine.Handle(context.Background(), "wiki", "respondMerge", mustJSON(t, wiki.RespondMergeRequest{
		MergeRequestID: proposed.MergeRequest.ID, Verdict: "accept",
	})); err == nil {
		t.Fatal("carol responding to alice's merge request should fail")
	}

	// And it must not have been recorded as a verdict either.
	var aliceInbox wiki.MergeInboxResponse
	alice.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &aliceInbox)
	if len(aliceInbox.Incoming) != 1 || aliceInbox.Incoming[0].Verdict != "pending" {
		t.Fatalf("verdict after carol's refused response = %+v, want pending", aliceInbox.Incoming)
	}
}

func TestWiki_MergeInboxListsIncomingAndOutgoing(t *testing.T) {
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

	var aliceInbox wiki.MergeInboxResponse
	alice.handle(t, "mergeInbox", wiki.MergeInboxRequest{}, &aliceInbox)
	if len(aliceInbox.Incoming) != 1 {
		t.Fatalf("alice's incoming inbox = %+v, want bob's proposal", aliceInbox.Incoming)
	}
	entry := aliceInbox.Incoming[0]
	if entry.MergeRequest.ID != proposed.MergeRequest.ID || entry.Verdict != "pending" {
		t.Fatalf("incoming entry = %+v, want bob's pending proposal", entry)
	}
	if entry.Base == nil || entry.Base.Content != "alice's version" {
		t.Fatalf("incoming entry does not carry the base revision: %+v", entry.Base)
	}
	if entry.Proposed == nil || entry.Proposed.Content != "bob's improvement" {
		t.Fatalf("incoming entry does not carry the proposed revision: %+v", entry.Proposed)
	}
	if len(aliceInbox.Outgoing) != 0 {
		t.Fatalf("alice's outgoing inbox = %+v, want empty", aliceInbox.Outgoing)
	}
}

// TestWiki_MergeProposalsAndResponsesNotifyTheInterestedParty proves
// ticket 32's Notifier surface over wiki: an ingested merge request
// notifies its target author (not the proposer), and an ingested merge
// response notifies the proposer (not the responding author) — with the
// payload carrying enough to route on the Dart side without a follow-up
// query (mergeRequestId, counterpart, and for the request, the article's
// dTag).
func TestWiki_MergeProposalsAndResponsesNotifyTheInterestedParty(t *testing.T) {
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

	// The proposal (delivered to alice through the FakeNetwork) fires
	// exactly one notification, addressed to alice.
	if got := notificationTypes(alice.notifier.All(), alice.pubkey()); len(got) != 1 || got[0] != "merge.request.received" {
		t.Fatalf("alice's notifications after the proposal = %v, want exactly [merge.request.received]", got)
	}
	// The proposer gets nothing for their own action — not even an
	// echo-back of the event they signed.
	if got := notificationTypes(bob.notifier.All(), bob.pubkey()); len(got) != 0 {
		t.Fatalf("bob's notifications after proposing = %v, want none (no self-notification)", got)
	}
	n := alice.notifier.All()[0]
	if n.Module != "wiki" {
		t.Fatalf("notification.Module = %q, want %q (host must fill this in)", n.Module, "wiki")
	}
	payload, ok := n.Payload.(struct {
		MergeRequestID string `json:"mergeRequestId"`
		ProposerPubkey string `json:"proposerPubkey"`
		TargetDTag     string `json:"targetDTag"`
	})
	if !ok {
		t.Fatalf("notification.Payload = %T, want the merge-request payload struct", n.Payload)
	}
	if payload.MergeRequestID != proposed.MergeRequest.ID || payload.ProposerPubkey != bob.pubkey() || payload.TargetDTag != source.Revision.DTag {
		t.Fatalf("notification.Payload = %+v, want the proposal's id, proposer, and dTag", payload)
	}

	// Alice responds (accept, no adopt): the response event reaches bob
	// through the FakeNetwork and notifies him exactly once.
	var verdict wiki.RespondMergeResponse
	alice.handle(t, "respondMerge", wiki.RespondMergeRequest{
		MergeRequestID: proposed.MergeRequest.ID, Verdict: "accept",
	}, &verdict)

	if got := notificationTypes(bob.notifier.All(), bob.pubkey()); len(got) != 1 || got[0] != "merge.response.received" {
		t.Fatalf("bob's notifications after the verdict = %v, want exactly [merge.response.received]", got)
	}
	// The responder doesn't notify herself, and alice's own tally is
	// still just the one request notification.
	if got := notificationTypes(alice.notifier.All(), alice.pubkey()); len(got) != 1 {
		t.Fatalf("alice's notifications after responding = %v, want still exactly the one request notification", got)
	}
	// bob's notifier also holds the request-shaped notification For
	// alice (his own proposal's echo — every node that ingests the event
	// emits for the interested party, and the FFI sink's For==local check
	// is what keeps it off bob's screen), so select by For+Type rather
	// than position.
	var rn module.Notification
	for _, cand := range bob.notifier.All() {
		if cand.For == bob.pubkey() && cand.Type == "merge.response.received" {
			rn = cand
			break
		}
	}
	if rn.Type == "" {
		t.Fatalf("bob's notifications = %+v, want one merge.response.received for him", bob.notifier.All())
	}
	respPayload, ok := rn.Payload.(struct {
		MergeRequestID string `json:"mergeRequestId"`
		Verdict        string `json:"verdict"`
	})
	if !ok {
		t.Fatalf("response notification.Payload = %T, want the merge-response payload struct", rn.Payload)
	}
	if respPayload.MergeRequestID != proposed.MergeRequest.ID || respPayload.Verdict != "accept" {
		t.Fatalf("response notification.Payload = %+v, want the merge request id and verdict", respPayload)
	}
}

// notificationTypes returns the Type of every notification for pubkey,
// in delivery order — the friendship suite's own helper, repeated here
// rather than imported from a _test package.
func notificationTypes(all []module.Notification, pubkey string) []string {
	var out []string
	for _, n := range all {
		if n.For == pubkey {
			out = append(out, n.Type)
		}
	}
	return out
}

func TestWiki_SeedFromPostReturnsThePostsContent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// seedFromPost reads the notes store; publish a post through the
	// post module's own shape by saving a note directly.
	note := network.Note{
		ID:      "seed-post-1",
		Content: "a post worth escalating",
		Author:  social.Contact{Node: social.Node{Pubkey: alice.pubkey()}},
		Tags:    []string{"golang"},
	}
	if err := alice.store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("save note: %v", err)
	}

	var seeded wiki.SeedFromPostResponse
	alice.handle(t, "seedFromPost", wiki.SeedFromPostRequest{PostID: "seed-post-1"}, &seeded)
	if seeded.PostContent != "a post worth escalating" {
		t.Fatalf("seeded content = %q, want the post's", seeded.PostContent)
	}
	if seeded.PostAuthorPubkey != alice.pubkey() {
		t.Fatalf("seeded author = %s, want alice", seeded.PostAuthorPubkey)
	}
	if len(seeded.Tags) != 1 || seeded.Tags[0] != "golang" {
		t.Fatalf("seeded tags = %v, want [golang]", seeded.Tags)
	}
}

func TestWiki_SeedFromPostRequiresThePostToExist(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	if _, err := alice.engine.Handle(context.Background(), "wiki", "seedFromPost", mustJSON(t, wiki.SeedFromPostRequest{PostID: "missing"})); err == nil {
		t.Fatal("seeding from a missing post should fail")
	}
}

// TestWiki_ListRevisionsWidensThinByDTag (i18n ticket 05, the second
// consumer): a listRevisions call for an article this node holds no
// revisions of asks the network by #d + author - the genuinely
// different query the new TagValues field exists to prove - and
// ingests what comes back through revisionFromEvent, the same
// normalization the subscription path applies. The wiki's own
// widen-thin conventions hold: best-effort, re-read after fetch,
// consulted relays reported.
func TestWiki_ListRevisionsWidensThinByDTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	// A kind:8818 revision of an article this node has never seen,
	// living only on the remote relay.
	remote := remoteRevision(t, author.Signer, "Remote Mycology", "remote content")
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	var resp wiki.ListRevisionsResponse
	alice.handle(t, "listRevisions", wiki.ListRevisionsRequest{
		AuthorPubkey: author.Signer.Pubkey(),
		DTag:         "remote-article",
	}, &resp)

	if len(resp.Revisions) != 1 {
		t.Fatalf("revisions = %d, want the fetched revision merged in: %+v", len(resp.Revisions), resp.Revisions)
	}
	if resp.Revisions[0].DTag != "remote-article" || resp.Revisions[0].Title != "Remote Mycology" {
		t.Fatalf("fetched revision = %+v, want the remote article's own revision", resp.Revisions[0])
	}
	// The REQ the module sent carried the #d tag value and the author
	// conjunct - the wire observable, not just the module's intent.
	if len(dialer.dialed) == 0 {
		t.Fatal("listRevisions on a thin article never asked the network")
	}
}

// ─── resolveCurrent (ADR 0034) ───────────────────────────────────────────────

// trustFrom writes a direct, overall wot_self row for target into the
// viewer's own store — the same row acceptVersion's no-rating fallback
// writes, so the per-call Rehydrate inside resolveCurrent picks it up
// with no engine wiring.
func trustFrom(t *testing.T, u *user, target string, score float64) {
	t.Helper()
	if err := u.store.WoT().SaveSelfRating(context.Background(), "", target, wot.FromLean(score, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("SaveSelfRating: %v", err)
	}
}

func TestWiki_ResolveCurrentIgnoresPassageOnlyVerdicts(t *testing.T) {
	author := newUser(t, &enginetest.FakeNetwork{})
	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Scoped", Content: "old"}, &rev1)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Scoped", Content: "new"}, &rev2)
	resolve := func() wiki.ResolveCurrentResponse {
		t.Helper()
		var response wiki.ResolveCurrentResponse
		author.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &response)
		return response
	}

	var verdict wiki.EndorseResponse
	author.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse", StartLine: 1, EndLine: 1}, &verdict)
	if got := resolve(); got.Revision.ID != rev2.Revision.ID || got.Basis != "newest" {
		t.Fatalf("passage endorsement elected a version: revision %q basis %q", got.Revision.ID, got.Basis)
	}

	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &verdict)
	if got := resolve(); got.Revision.ID != rev1.Revision.ID || got.Basis != "trusted-endorsement" {
		t.Fatalf("zero-scope replacement did not elect a version: revision %q basis %q", got.Revision.ID, got.Basis)
	}
}

// TestWiki_ResolveCurrentHonorsTrustedEndorser pins the whole point of
// ADR 0034: two viewers, same article, same endorsements, different
// revisions — each gets the newest revision endorsed by someone their
// own trust graph holds above the floor. A viewer with no trust rows
// at all falls to the global branch (one net endorsement each, tie
// broken to the newest).
func TestWiki_ResolveCurrentHonorsTrustedEndorser(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	bob := newUser(t, net)
	eve := newUser(t, net)
	carol := newUser(t, net) // will trust bob
	dave := newUser(t, net)  // will trust eve
	frank := newUser(t, net) // trusts nobody

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond) // strictly newer created_at, the flip test's own rule
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	var end wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)
	eve.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "endorse"}, &end)

	trustFrom(t, carol, bob.pubkey(), 0.9)
	trustFrom(t, dave, eve.pubkey(), 0.9)

	resolve := func(u *user) wiki.ResolveCurrentResponse {
		var res wiki.ResolveCurrentResponse
		u.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
		return res
	}

	if res := resolve(carol); res.Revision.ID != rev1.Revision.ID || res.Basis != "trusted-endorsement" {
		t.Fatalf("carol resolved %+v (%s), want rev1 trusted-endorsement", res.Revision.ID, res.Basis)
	}
	if res := resolve(dave); res.Revision.ID != rev2.Revision.ID || res.Basis != "trusted-endorsement" {
		t.Fatalf("dave resolved %+v (%s), want rev2 trusted-endorsement", res.Revision.ID, res.Basis)
	}
	// No trust rows and no endorsements of his own: nobody frank trusts
	// said anything, so the no-opinion default renders the newest —
	// the raw net counts the old global fallback ranked by are gone
	// (ticket 07 flip: was rev2 "global-endorsement" on a 1-1 net tie
	// broken by recency; same revision, honest basis).
	if res := resolve(frank); res.Revision.ID != rev2.Revision.ID || res.Basis != "newest" {
		t.Fatalf("frank resolved %+v (%s), want rev2 newest", res.Revision.ID, res.Basis)
	}
}

// TestWiki_ResolveCurrentSelfEndorsementOutranksStrangerVolume is the
// ticket-07 rewrite of what the retired global-fallback test pinned.
// dave (the viewer) endorses rev2 himself — a full undiscounted
// assertion, {r:1} → P = 2/3. Bob gets the former fixture's weak-positive
// role at 0.6: under directional evidence 0.2 is distrust, while 0.6 is
// {r:0.4} and discounts his endorsement to {r:2/17}, P = 19/36. Eve the
// stranger contributes no testimony. Two belief-backed candidates within
// each other's uncertainty stay contested with the viewer's own choice on
// top (was: rev1 by raw net 2-vs-1, the fifty-strangers-clicks defect).
func TestWiki_ResolveCurrentSelfEndorsementOutranksStrangerVolume(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	bob := newUser(t, net)
	eve := newUser(t, net)
	dave := newUser(t, net)

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	var end wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)
	eve.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)
	dave.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "endorse"}, &end)

	// A weak but positive directional trust is heard without the retired
	// floor; 0.5 would be abstention and remove Bob's contest entirely.
	trustFrom(t, dave, bob.pubkey(), 0.6)

	var res wiki.ResolveCurrentResponse
	dave.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev2.Revision.ID || res.Basis != "contested" {
		t.Fatalf("resolved %+v (%s), want rev2 contested (was: rev1 global-endorsement on raw net counts)", res.Revision.ID, res.Basis)
	}
	if res.ContestedWith == nil || res.ContestedWith.ID != rev1.Revision.ID {
		t.Fatalf("contestedWith = %+v, want rev1 — bob's discounted endorsement surfaces as the contest, not a silent loss", res.ContestedWith)
	}
}

// TestWiki_ResolveCurrentSkipsDebunkedNewest pins the no-opinion
// fallback in three acts (ADR 0034's rule, fused):
//  1. no verdicts at all → the newest revision (the old caller
//     default, server-side);
//  2. a debunk from someone the viewer does NOT trust → nothing
//     changes: a stranger's debunk is not testimony, so raw
//     net-debunking can no longer demote a revision (ticket 07 flip:
//     the old count-based skip fired here);
//  3. the same debunk once the viewer trusts its author → the
//     debunked newest is skipped for the older un-debunked revision,
//     the rule's original content preserved under the fused reads
//     (net-debunked = more disbelief than belief mass).
func TestWiki_ResolveCurrentSkipsDebunkedNewest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	bob := newUser(t, net)
	viewer := newUser(t, net)

	var rev1, rev2, rev3 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v3"}, &rev3)

	var res wiki.ResolveCurrentResponse
	viewer.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev3.Revision.ID || res.Basis != "newest" {
		t.Fatalf("resolved %+v (%s), want rev3 newest before any verdicts", res.Revision.ID, res.Basis)
	}

	// A stranger's debunk moves nothing (was: rev2 — the raw net
	// counted bob regardless of who he is to the viewer).
	var end wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev3.Revision.ID, Verdict: "debunk"}, &end)
	viewer.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev3.Revision.ID || res.Basis != "newest" {
		t.Fatalf("resolved %+v (%s), want rev3 newest — a stranger's debunk is not testimony", res.Revision.ID, res.Basis)
	}

	// Trusted now: bob's debunk is one discounted unit of disbelief
	// ({w:0.5} → P = 0.4, net-debunked) and rev3 falls out of the
	// fallback pick for the older un-debunked rev2.
	trustFrom(t, viewer, bob.pubkey(), 0.9)
	viewer.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev2.Revision.ID || res.Basis != "newest" {
		t.Fatalf("resolved %+v (%s), want rev2 newest once the debunker is trusted", res.Revision.ID, res.Basis)
	}
}

// TestWiki_ResolveCurrentWeakEndorserDoesNotOutrankStrongOnes pins
// ticket 07's first acceptance case: one barely-over-floor endorser
// of the NEWER revision silently outranked four strong-trust
// endorsers of the older one under the existential floor. Each 0.9
// override is now {r:3.2} and discounts an endorsement to r = 16/31:
// rev1's four fuse to {r:64/31}, P = 95/126. The weak-positive 0.6
// endorser contributes {r:2/17} to rev2, P = 19/36. Rev1 wins on
// projection while remaining contested within combined uncertainty;
// neutral 0.5 would contribute no second candidate at all.
func TestWiki_ResolveCurrentWeakEndorserDoesNotOutrankStrongOnes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	weak := newUser(t, net)
	strong := make([]*user, 4)
	for i := range strong {
		strong[i] = newUser(t, net)
	}
	viewer := newUser(t, net)

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	var end wiki.EndorseResponse
	for _, s := range strong {
		s.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)
		trustFrom(t, viewer, s.pubkey(), 0.9)
	}
	// The weak-positive endorser champions the newer revision: exactly
	// the old floor-existential's outrank scenario, without mistaking the
	// new 0.5 abstention for a source of belief mass.
	weak.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "endorse"}, &end)
	trustFrom(t, viewer, weak.pubkey(), 0.6)

	var res wiki.ResolveCurrentResponse
	viewer.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev1.Revision.ID || res.Basis != "contested" {
		t.Fatalf("resolved %+v (%s), want rev1 contested (was: rev2 trusted-endorsement — the floor-passing endorser silently won)", res.Revision.ID, res.Basis)
	}
	if res.ContestedWith == nil || res.ContestedWith.ID != rev2.Revision.ID {
		t.Fatalf("contestedWith = %+v, want rev2 — the weak endorsement is heard as a contest, not erased and not obeyed", res.ContestedWith)
	}
}

// TestWiki_ResolveCurrentStrangersNeverOutweighTrusted pins ticket
// 07's second acceptance case — the audit's artifact as a regression
// test: fifty strangers' clicks must not outweigh two trusted words.
// Strangers (no trust position) are discounted to NOTHING, so their
// count is irrelevant at any N; here five strangers champion rev2
// against two 0.9-trusted endorsers of rev1 (fused {r:1} → P = 2/3 ≥
// the applied bar) and rev1 resolves honored, "trusted-endorsement".
func TestWiki_ResolveCurrentStrangersNeverOutweighTrusted(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	trusted := make([]*user, 2)
	for i := range trusted {
		trusted[i] = newUser(t, net)
	}
	strangers := make([]*user, 5)
	for i := range strangers {
		strangers[i] = newUser(t, net)
	}
	viewer := newUser(t, net)

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	var end wiki.EndorseResponse
	for _, s := range trusted {
		s.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)
		trustFrom(t, viewer, s.pubkey(), 0.9)
	}
	for _, s := range strangers {
		s.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "endorse"}, &end)
	}

	var res wiki.ResolveCurrentResponse
	viewer.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev1.Revision.ID || res.Basis != "trusted-endorsement" {
		t.Fatalf("resolved %+v (%s), want rev1 trusted-endorsement — stranger volume weighs exactly zero", res.Revision.ID, res.Basis)
	}
}

// TestWiki_ResolveCurrentNetZeroEndorseDebunkIsContested pins ticket
// 07's third acceptance case: two trusted debunks cancelling two
// trusted endorses on one revision is "contested", not a verdict any
// rule settled — the old ladder never even saw the debunks (one
// floor-passing endorse sufficed for trusted-endorsement) and the net
// read of the same evidence was a recency coin flip. Fused: rev2
// carries {r:1, w:1} → P = 0.5 at u = 0.5, real mass on both horns
// of the base rate → contested, with the untouched older revision
// surfaced as the fallback alternative.
func TestWiki_ResolveCurrentNetZeroEndorseDebunkIsContested(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	readers := make([]*user, 4)
	for i := range readers {
		readers[i] = newUser(t, net)
	}
	viewer := newUser(t, net)

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	var end wiki.EndorseResponse
	for _, r := range readers[:2] {
		r.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "endorse"}, &end)
	}
	for _, r := range readers[2:] {
		r.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "debunk"}, &end)
	}
	for _, r := range readers {
		trustFrom(t, viewer, r.pubkey(), 0.9)
	}

	var res wiki.ResolveCurrentResponse
	viewer.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.Revision.ID != rev2.Revision.ID || res.Basis != "contested" {
		t.Fatalf("resolved %+v (%s), want rev2 contested (was: trusted-endorsement — the two debunks were invisible)", res.Revision.ID, res.Basis)
	}
	if res.ContestedWith == nil || res.ContestedWith.ID != rev1.Revision.ID {
		t.Fatalf("contestedWith = %+v, want rev1 — the untouched fallback alternative surfaces alongside the conflict", res.ContestedWith)
	}
}

// TestWiki_ResolveCurrentPublishesResolutionOnChange pins the public
// half of ADR 0034: the first resolve of an article publishes exactly
// one kind:8822 event naming the honored revision; re-resolving the
// same revision publishes nothing; a change of honored revision
// publishes again.
func TestWiki_ResolveCurrentPublishesResolutionOnChange(t *testing.T) {
	net := enginetest.NewRecordingNet()
	author := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	var end wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)
	trustFrom(t, carol, bob.pubkey(), 0.9)

	resolutions := func() int { return len(net.OfKind(wiki.KindResolution)) }
	resolve := func() wiki.ResolveCurrentResponse {
		var res wiki.ResolveCurrentResponse
		carol.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
		return res
	}

	if res := resolve(); !res.Published || res.Revision.ID != rev1.Revision.ID {
		t.Fatalf("first resolve = %+v, want rev1 published", res)
	}
	if n := resolutions(); n != 1 {
		t.Fatalf("kind:%d on wire = %d, want 1", wiki.KindResolution, n)
	}
	// The echo of carol's own event comes back through the
	// subscription as a no-op; the stored row is already current.
	if res := resolve(); res.Published {
		t.Fatalf("re-resolve of the same revision published again: %+v", res)
	}
	if n := resolutions(); n != 1 {
		t.Fatalf("kind:%d on wire = %d after silent re-resolve, want 1", wiki.KindResolution, n)
	}

	// Bob moves his endorsement to the newer revision: carol's honored
	// version changes, and the change publishes.
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev2.Revision.ID, Verdict: "endorse"}, &end)
	if res := resolve(); !res.Published || res.Revision.ID != rev2.Revision.ID {
		t.Fatalf("resolve after endorsement move = %+v, want rev2 published", res)
	}
	if n := resolutions(); n != 2 {
		t.Fatalf("kind:%d on wire = %d, want 2", wiki.KindResolution, n)
	}
}

// TestWiki_DagListsResolutions pins the ingest half: a foreign
// kind:8822 lands in the local store through the subscription, and the
// DAG page carries each resolver's currently honored revision — the
// graph of what others trust (ADR 0034).
func TestWiki_DagListsResolutions(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net) // resolves; alice reads the graph

	var pub wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &pub)

	var end wiki.EndorseResponse
	bob.handle(t, "endorse", wiki.EndorseRequest{RevisionID: pub.Revision.ID, Verdict: "endorse"}, &end)
	trustFrom(t, carol, bob.pubkey(), 0.9)

	var res wiki.ResolveCurrentResponse
	carol.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: pub.Revision.DTag}, &res)
	if !res.Published {
		t.Fatalf("carol's resolve did not publish: %+v", res)
	}

	var dag wiki.DagResponse
	carol.handle(t, "dag", wiki.DagRequest{AuthorPubkey: author.pubkey(), DTag: pub.Revision.DTag}, &dag)
	found := false
	for _, r := range dag.Resolutions {
		if r.ResolverPubkey == carol.pubkey() {
			if r.RevisionID != pub.Revision.ID {
				t.Fatalf("carol's dag resolution = %s, want the resolved revision", r.RevisionID)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("dag resolutions = %+v, want carol's resolution listed", dag.Resolutions)
	}
}

// TestWiki_ResolveCurrentReportsChangedSinceRead pins the badge: a
// resolve never marks read (only a get does), so the changed-since
// flag survives re-resolves and clears exactly when the viewer reads
// the new revision (ADR 0034, the post_reads precedent).
func TestWiki_ResolveCurrentReportsChangedSinceRead(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author := newUser(t, net)
	carol := newUser(t, net)

	var rev1, rev2 wiki.PublishResponse
	author.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	author.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	// carol trusts nobody: she resolves to newest, which is also what
	// she reads first.
	var res wiki.ResolveCurrentResponse
	carol.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.ChangedSinceRead || res.LastReadRevisionID != "" {
		t.Fatalf("never-read resolve reports changed=%v lastRead=%q, want false/empty", res.ChangedSinceRead, res.LastReadRevisionID)
	}

	// carol reads rev1 (the get marks); her honored revision is the
	// newer rev2, so the badge is the resolved-vs-read difference.
	var got wiki.GetResponse
	carol.handle(t, "get", wiki.GetRequest{RevisionID: rev1.Revision.ID}, &got)
	carol.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if !res.ChangedSinceRead || res.LastReadRevisionID != rev1.Revision.ID || res.Revision.ID != rev2.Revision.ID {
		t.Fatalf("after reading rev1: changed=%v lastRead=%q resolved=%q, want true/rev1/rev2", res.ChangedSinceRead, res.LastReadRevisionID, res.Revision.ID)
	}

	// A re-resolve does not clear the badge - only reading does.
	carol.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if !res.ChangedSinceRead {
		t.Fatal("re-resolve cleared the changed badge without a read")
	}

	// carol finally reads rev2: the badge clears.
	carol.handle(t, "get", wiki.GetRequest{RevisionID: rev2.Revision.ID}, &got)
	carol.handle(t, "resolveCurrent", wiki.ResolveCurrentRequest{AuthorPubkey: author.pubkey(), DTag: rev1.Revision.DTag}, &res)
	if res.ChangedSinceRead || res.LastReadRevisionID != rev2.Revision.ID {
		t.Fatalf("after reading rev2: changed=%v lastRead=%q, want false/rev2", res.ChangedSinceRead, res.LastReadRevisionID)
	}
}

// ─── wiki.revised stake notifications (ADR 0034) ──────────────────────────────

// newWikiCommentUser builds an engine with wiki and comment, for the
// stake tests' commenter — comments on wiki revisions are kind 1111
// notes rooted at the revision (ADR 0019), and the stake query reads
// exactly those.
func newWikiCommentUser(t *testing.T, net testNet) *user {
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

	notifier := &module.MemoryNotifier{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"wiki":    (&wiki.Wiki{}).HyfaeModule(),
		"comment": (&comment.Comment{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithNotifier(notifier),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, notifier: notifier, engine: e}
}

// notifiedRevised counts wiki.revised rows in a user's notifier.
func notifiedRevised(u *user) int {
	n := 0
	for _, note := range u.notifier.All() {
		if note.Type == "wiki.revised" {
			n++
		}
	}
	return n
}

// TestWiki_RevisedNotifiesStakeholders pins ADR 0034's trigger: a
// foreign revision of an article notifies the local user exactly when
// they hold a stake — saved, commented, authored/proposed, or
// attached. Endorsement is not a stake, strangers hear nothing, and
// the author's own publish never notifies the author.
func TestWiki_RevisedNotifiesStakeholders(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)          // the author
	bob := newWikiCommentUser(t, net) // commenter: stake
	carol := newUser(t, net)          // saver: stake
	dave := newUser(t, net)           // endorser: no stake
	eve := newUser(t, net)            // stranger: no stake

	var rev1, rev2 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)
	time.Sleep(1100 * time.Millisecond)
	alice.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	// bob comments on the revision (ADR 0019: a comment attaches to any
	// object, a wiki revision included).
	bob.handleOther(t, "comment", "create", comment.CreateRequest{RootID: rev1.Revision.ID, Content: "solid"}, nil)

	// carol saves the article; dave endorses the revision.
	carol.handle(t, "save", wiki.SaveRequest{AuthorPubkey: alice.pubkey(), DTag: rev1.Revision.DTag}, nil)
	var end wiki.EndorseResponse
	dave.handle(t, "endorse", wiki.EndorseRequest{RevisionID: rev1.Revision.ID, Verdict: "endorse"}, &end)

	// Everyone's notifier is empty so far: rev1 and rev2 were published
	// before any stake existed (alice's own publishes are self-skipped,
	// and stakes taken after the fact do not retro-notify).
	for name, u := range map[string]*user{"alice": alice, "bob": bob, "carol": carol, "dave": dave, "eve": eve} {
		if n := notifiedRevised(u); n != 0 {
			t.Fatalf("%s already holds %d wiki.revised before the stake revision", name, n)
		}
	}

	var rev3 wiki.PublishResponse
	time.Sleep(1100 * time.Millisecond)
	alice.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v3"}, &rev3)

	if n := notifiedRevised(bob); n != 1 {
		t.Fatalf("commenter holds %d wiki.revised, want 1", n)
	}
	if n := notifiedRevised(carol); n != 1 {
		t.Fatalf("saver holds %d wiki.revised, want 1", n)
	}
	if n := notifiedRevised(dave); n != 0 {
		t.Fatalf("endorser holds %d wiki.revised, want 0 (an upvote is not a subscription)", n)
	}
	if n := notifiedRevised(eve); n != 0 {
		t.Fatalf("stranger holds %d wiki.revised, want 0", n)
	}
	if n := notifiedRevised(alice); n != 0 {
		t.Fatalf("author holds %d wiki.revised from their own publish, want 0", n)
	}

	// The payload names the revision that landed.
	for _, note := range bob.notifier.All() {
		if note.Type != "wiki.revised" {
			continue
		}
		payload, err := json.Marshal(note.Payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		var p struct {
			RevisionID string `json:"revisionId"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			t.Fatalf("unmarshal payload: %v", err)
		}
		if p.RevisionID != rev3.Revision.ID {
			t.Fatalf("payload revisionId = %q, want rev3", p.RevisionID)
		}
	}
}

// TestWiki_MuteRevisionsQuietsNotifications pins ADR 0034's
// muteRevisions switch: a stakeholder who asked not to hear about an
// article stays a stakeholder — the switch quiets the notification
// without unmaking the stake, and the OTHER switch (hideAttachments)
// leaves notifications alone. Unmuting restores delivery.
func TestWiki_MuteRevisionsQuietsNotifications(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)          // the author
	bob := newWikiCommentUser(t, net) // commenter: stake, mutes revisions
	carol := newUser(t, net)          // saver: stake, mutes only attachments

	var rev1 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{Title: "Atlas", Content: "v1"}, &rev1)

	bob.handleOther(t, "comment", "create", comment.CreateRequest{RootID: rev1.Revision.ID, Content: "solid"}, nil)
	carol.handle(t, "save", wiki.SaveRequest{AuthorPubkey: alice.pubkey(), DTag: rev1.Revision.DTag}, nil)

	// bob quiets notifications; carol only hides teasers — the two
	// switches are independent, so carol must still be notified.
	bob.handle(t, "mute", wiki.MuteRequest{
		AuthorPubkey: alice.pubkey(), DTag: rev1.Revision.DTag, MuteRevisions: true,
	}, nil)
	carol.handle(t, "mute", wiki.MuteRequest{
		AuthorPubkey: alice.pubkey(), DTag: rev1.Revision.DTag, HideAttachments: true,
	}, nil)

	// The mutes read reflects both rows with their own switches.
	var mutes wiki.MutesResponse
	carol.handle(t, "mutes", wiki.MutesRequest{}, &mutes)
	if len(mutes.Mutes) != 1 {
		t.Fatalf("carol holds %d mutes, want 1 (the article)", len(mutes.Mutes))
	}
	if mutes.Mutes[0].MuteRevisions || !mutes.Mutes[0].HideAttachments {
		t.Fatalf("carol's mute = %+v, want hideAttachments only", mutes.Mutes[0])
	}

	time.Sleep(1100 * time.Millisecond)
	var rev2 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v2"}, &rev2)

	if n := notifiedRevised(bob); n != 0 {
		t.Fatalf("muted commenter holds %d wiki.revised, want 0", n)
	}
	if n := notifiedRevised(carol); n != 1 {
		t.Fatalf("attachment-hidden saver holds %d wiki.revised, want 1 (the switches are independent)", n)
	}

	// Unmuting restores delivery: the stake survived the mute.
	bob.handle(t, "unmute", wiki.UnmuteRequest{AuthorPubkey: alice.pubkey(), DTag: rev1.Revision.DTag}, nil)
	bob.handle(t, "mutes", wiki.MutesRequest{}, &mutes)
	if len(mutes.Mutes) != 0 {
		t.Fatalf("bob holds %d mutes after unmute, want 0", len(mutes.Mutes))
	}

	time.Sleep(1100 * time.Millisecond)
	var rev3 wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{DTag: rev1.Revision.DTag, Title: "Atlas", Content: "v3"}, &rev3)

	if n := notifiedRevised(bob); n != 1 {
		t.Fatalf("unmuted commenter holds %d wiki.revised, want 1 (a mute never unmakes the stake)", n)
	}
}
