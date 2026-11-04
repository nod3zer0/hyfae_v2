package retention_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	retention "nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine and store — post and rating
// registered because the protections are about posts self has engaged
// with (created, rated), which needs those modules to have run first.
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
		"post":      (&post.Post{}).HyfaeModule(),
		"rating":    (&rating.Rating{}).HyfaeModule(),
		"comment":   (&comment.Comment{}).HyfaeModule(),
		"retention": (&retention.Retention{}).HyfaeModule(),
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

// follow seeds a one-way follow edge, bypassing the follow module's
// protocol — irrelevant to what these tests prove.
func follow(t *testing.T, follower *user, target *user) {
	t.Helper()
	if err := follower.store.Follows().ReplaceAll(context.Background(), follower.pubkey(), []string{target.pubkey()}, 1); err != nil {
		t.Fatalf("seed follow: %v", err)
	}
}

// publishPost creates a post through the post module on u's engine and
// returns its ID. FakeNetwork delivers it to every registered engine,
// so the post exists in asOf's store too when they differ (self's
// store is where eviction runs). ageSec backdates the copy in asOf's
// store via the upsert — posts created in the same second share a
// timestamp, which would make the newest-first eviction order
// ambiguous.
func publishPost(t *testing.T, u, asOf *user, content string, ageSec int64) string {
	t.Helper()
	var created post.CreateResponse
	u.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &created)
	if ageSec > 0 && u != asOf {
		n, err := asOf.store.Notes().Get(context.Background(), created.Note.ID)
		if err != nil {
			t.Fatalf("fetch created note: %v", err)
		}
		n.Timestamp = n.Timestamp.Add(-time.Duration(ageSec) * time.Second)
		if err := asOf.store.Notes().Save(context.Background(), n); err != nil {
			t.Fatalf("backdate note: %v", err)
		}
	}
	return created.Note.ID
}

// noteExists checks the store directly — eviction's whole point is
// absence from storage, not absence from a feed response.
func noteExists(t *testing.T, u *user, id string) bool {
	t.Helper()
	_, err := u.store.Notes().Get(context.Background(), id)
	return err == nil
}

// runRetention runs one eviction pass on u's engine.
func runRetention(t *testing.T, u *user, tags []string) retention.RunResponse {
	t.Helper()
	var resp retention.RunResponse
	u.handle(t, "retention", "run", retention.RunRequest{SubscribedTags: tags}, &resp)
	return resp
}

// TestRetention_OverBudgetAuthorEvictsOldestUnprotected proves the
// budget walk: an author over budget loses their oldest post first,
// the newest survive, and the budget is met.
func TestRetention_OverBudgetAuthorEvictsOldestUnprotected(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	author := newUser(t, net)
	follow(t, self, author)

	// Five posts, one per "hour" so ordering is unambiguous.
	ids := make([]string, 5)
	for i := range ids {
		ids[i] = publishPost(t, author, self, fmt.Sprintf("post %d", i), int64(5-i)*60)
	}

	// Budget 3 via the defaults key.
	self.handle(t, "retention", "set", retention.SetRequest{Config: &retention.RetentionConfig{PerFriend: 3, PerTag: 3}}, nil)

	resp := runRetention(t, self, []string{"golang"})
	if resp.Evicted != 2 {
		t.Fatalf("evicted = %d, want 2 (5 posts over a budget of 3)", resp.Evicted)
	}
	if noteExists(t, self, ids[0]) || noteExists(t, self, ids[1]) {
		t.Fatal("oldest two posts must be evicted (oldest first, Q18)")
	}
	for _, id := range ids[2:] {
		if !noteExists(t, self, id) {
			t.Fatal("newest three posts must survive")
		}
	}
}

// TestRetention_RatingProtectsPost proves Q15's engagement
// protection: a post self rated survives an eviction pass that would
// otherwise delete it.
func TestRetention_RatingProtectsPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	author := newUser(t, net)
	follow(t, self, author)

	ids := make([]string, 3)
	for i := range ids {
		ids[i] = publishPost(t, author, self, fmt.Sprintf("post %d", i), int64(3-i)*60)
	}
	// Self rates the OLDEST post: it must now survive budget 2.
	self.handle(t, "rating", "rate", rating.RateRequest{PostID: ids[0], Quality: 0.8}, nil)

	self.handle(t, "retention", "set", retention.SetRequest{Config: &retention.RetentionConfig{PerFriend: 2, PerTag: 2}}, nil)

	resp := runRetention(t, self, []string{"golang"})
	if !noteExists(t, self, ids[0]) {
		t.Fatal("self-rated post must survive eviction (Q15)")
	}
	// Budget 2, 3 posts, one protected: the middle post is the oldest
	// unprotected one, so it goes.
	if noteExists(t, self, ids[1]) {
		t.Fatal("oldest unprotected post must be evicted")
	}
	if !noteExists(t, self, ids[2]) {
		t.Fatal("newest post must survive")
	}
	if resp.Evicted != 1 {
		t.Fatalf("evicted = %d, want 1 (protected posts count toward the budget)", resp.Evicted)
	}
}

// TestRetention_OwnPostsNeverEvicted proves Q15's first protection:
// self's own posts stay even when they would otherwise be evicted.
func TestRetention_OwnPostsNeverEvicted(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	author := newUser(t, net)
	follow(t, self, author)

	// Three of self's own posts plus one of the author's.
	ownIDs := make([]string, 3)
	for i := range ownIDs {
		ownIDs[i] = publishPost(t, self, self, "mine", 0)
	}
	authorID := publishPost(t, author, self, "theirs", 0)

	// Zero-valued defaults fall back to 100/200, so write a
	// friend-scoped override of 0 instead: "cache nothing from this
	// author" — the tuning knob's limit case.
	self.handle(t, "retention", "set", retention.SetRequest{
		Scope: "friend:" + author.pubkey(), Count: 0,
	}, nil)

	resp := runRetention(t, self, []string{"golang"})
	_ = resp
	for _, id := range ownIDs {
		if !noteExists(t, self, id) {
			t.Fatal("self's own posts must never be evicted (Q15)")
		}
	}
	if noteExists(t, self, authorID) {
		t.Fatal("friend's post, over a 1-post budget of one post total, must be evicted")
	}
}

// TestRetention_SweepRemovesOrphanedComments proves the orphan half of
// Q15: comments whose root post was evicted get swept.
func TestRetention_SweepRemovesOrphanedComments(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	author := newUser(t, net)
	follow(t, self, author)

	// Author's post, then a third party's comment on it — FakeNetwork
	// delivers both to self's engine, and the comment module's own
	// subscription stores it once its root is held. The commenter must
	// be registered before the post is published, or its engine never
	// receives the post event to root the comment in.
	commenter := newUser(t, net)
	postID := publishPost(t, author, self, "post", 0)
	var commentResp comment.CreateResponse
	commenter.handle(t, "comment", "create", comment.CreateRequest{RootID: postID, Content: "nice"}, &commentResp)

	// Budget 0 for the author: post goes, comment becomes an orphan,
	// sweep deletes it.
	self.handle(t, "retention", "set", retention.SetRequest{
		Scope: "friend:" + author.pubkey(), Count: 0,
	}, nil)
	runRetention(t, self, nil)

	if noteExists(t, self, postID) {
		t.Fatal("author's post must be evicted at budget 0")
	}
	if noteExists(t, self, commentResp.Comment.ID) {
		t.Fatal("orphaned comment must be swept (Q15)")
	}
}

// TestRetention_CommentsCountTowardAuthorsBudget proves Q15's
// "others' comments" evictable leg: a followed author's comments are
// budgeted together with their posts, so a prolific commenter cannot
// grow the cache unboundedly (the orphan sweep only ever removes
// comments whose root is already gone).
func TestRetention_CommentsCountTowardAuthorsBudget(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	author := newUser(t, net)
	follow(t, self, author)

	// The author posts, then comments on their own post three times —
	// the comments are the author's notes too.
	postID := publishPost(t, author, self, "post", 0)
	for i := 0; i < 3; i++ {
		author.handle(t, "comment", "create", comment.CreateRequest{
			RootID:  postID,
			Content: fmt.Sprintf("self comment %d", i),
		}, nil)
	}

	// Budget 0: everything the author said goes.
	self.handle(t, "retention", "set", retention.SetRequest{
		Scope: "friend:" + author.pubkey(), Count: 0,
	}, nil)
	runRetention(t, self, nil)

	if noteExists(t, self, postID) {
		t.Fatal("author's post must be evicted at budget 0")
	}
	comments, err := self.store.Notes().ListByRoot(context.Background(), postID)
	if err != nil {
		t.Fatalf("list thread: %v", err)
	}
	if len(comments) != 0 {
		t.Fatalf("%d of the author's comments survived a budget-0 pass; comments must count toward the author's budget", len(comments))
	}
}

// TestRetention_OrphanWithNoConnectionEvicted proves ticket 15's new pass:
// a note from an author self neither follows nor has any WoT opinion of,
// carrying no subscribed tag, old enough to judge, and with no reply from
// a followed author — the slice the budget loops above never look at —
// is evicted.
func TestRetention_OrphanWithNoConnectionEvicted(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	stranger := newUser(t, net)
	// No follow(), no rating, no reply, no subscribed tag: stranger is
	// unconnected to self by every signal this pass checks.

	postID := publishPost(t, stranger, self, "orphan", int64(retention.OrphanMinimumAge.Seconds())+60)

	runRetention(t, self, nil) // no subscribed tags: "golang" doesn't cover it either

	if noteExists(t, self, postID) {
		t.Fatal("an old, unconnected orphan note must be evicted")
	}
}

// TestRetention_OrphanTooYoungSurvives proves the age floor: the same
// disconnected orphan, but fresh, survives — it hasn't had a chance to
// accrue a connection yet.
func TestRetention_OrphanTooYoungSurvives(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	stranger := newUser(t, net)

	postID := publishPost(t, stranger, self, "fresh orphan", 0)

	runRetention(t, self, nil)

	if !noteExists(t, self, postID) {
		t.Fatal("a fresh orphan note must survive until it's had a chance to connect")
	}
}

// TestRetention_OrphanWithFollowedReplySurvives proves the reply-relevance
// leg: a stranger's old, tagless, unrated post survives if a followed
// author replied to it — the thread connects even though the judged note
// itself doesn't.
func TestRetention_OrphanWithFollowedReplySurvives(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	stranger := newUser(t, net)
	friend := newUser(t, net)
	follow(t, self, friend)

	postID := publishPost(t, stranger, self, "orphan root", int64(retention.OrphanMinimumAge.Seconds())+60)
	friend.handle(t, "comment", "create", comment.CreateRequest{
		RootID:  postID,
		Content: "a followed author replied",
	}, nil)

	runRetention(t, self, nil)

	if !noteExists(t, self, postID) {
		t.Fatal("an orphan root with a reply from a followed author must survive")
	}
}

// TestRetention_OrphanWithPositiveTrustOpinionSurvives proves the
// WoT-opinion leg: a stranger self has never followed but has a
// neutral-to-positive opinion of (from any prior evidence) keeps their
// old, tagless post.
func TestRetention_OrphanWithPositiveTrustOpinionSurvives(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	trusted := newUser(t, net)
	// No follow() — the opinion, not the follow edge, is what's tested.
	if err := self.store.WoT().SaveSelfRating(context.Background(), "", trusted.pubkey(), wot.Evidence{R: 1}, time.Now()); err != nil {
		t.Fatalf("seed WoT opinion: %v", err)
	}

	postID := publishPost(t, trusted, self, "trusted stranger", int64(retention.OrphanMinimumAge.Seconds())+60)

	runRetention(t, self, nil)

	if !noteExists(t, self, postID) {
		t.Fatal("an orphan from an author with a positive WoT opinion must survive")
	}
}
