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
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// user bundles one identity's engine and store, mirroring the other
// modules' own test setup.
type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
	view   *network.NetworkView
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
		Kind: 1, Tags: nil,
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
func (c *scriptedConn) Close() error              { return nil }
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
