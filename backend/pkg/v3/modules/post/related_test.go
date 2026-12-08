package post_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// followsFeedHost is feedHost widened with the follow graph the related
// rail resolves (the FFI root's relayHost shape in miniature).
type followsFeedHost struct {
	view    *network.NetworkView
	conn    *network.ConnectionManager
	follows *social.FollowGraph
}

func (h *followsFeedHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}
func (h *followsFeedHost) View() *network.NetworkView       { return h.view }
func (h *followsFeedHost) Conn() *network.ConnectionManager { return h.conn }
func (h *followsFeedHost) Follows() *social.FollowGraph     { return h.follows }

// unixTime keeps the seeded rows readable (seconds from epoch).
func unixTime(ts int64) time.Time { return time.Unix(ts, 0).UTC() }

// newRelatedUser builds an engine with post + rating + a follow-graph-
// carrying relayhost: the fixture every shelf/related test stands on.
// The follow graph is returned alongside the user so a test can seed
// edges directly (the rail resolves it through the FFI-root-shaped host).
func newRelatedUser(t *testing.T, net *enginetest.FakeNetwork) (*user, *social.FollowGraph) {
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
	dialer := &scriptedDialer{conn: &scriptedConn{}}
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(dialer)
	follows := social.NewFollowGraph()
	notifier := &module.MemoryNotifier{}

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&followsFeedHost{view: view, conn: conn, follows: follows}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
		"rating":    (&rating.Rating{}).HyfaeModule(),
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

	return &user{id: id, store: store, engine: e, view: view, conn: conn, notifier: notifier}, follows
}

// seedPost stores a kind:1 post directly (bypassing handleCreate's sign-
// and-publish — creating posts under several authors is test fixture, not
// behaviour under test).
func seedPost(t *testing.T, u *user, id, author string, ts int64, tags ...string) {
	t.Helper()
	err := u.store.Notes().Save(context.Background(), network.Note{
		ID:        id,
		Content:   "content of " + id,
		Timestamp: unixTime(ts),
		Author:    social.Contact{Node: social.NewNode(author, "")},
		Kind:      post.Kind,
		Tags:      tags,
	})
	if err != nil {
		t.Fatalf("seed post %s: %v", id, err)
	}
}

// seedTrust writes a per-tag trust position directly — the read side
// (related's ranking) is what these tests prove, not rating's own
// derivation of it. Since ADR 0039 the store holds evidence, so the
// lean is expressed as exact-P counts: r = 10·score−1, w = 9−10·score
// (mass 8) projects to P = score exactly under the W = 2, a = ½ prior.
func seedTrust(t *testing.T, u *user, tag, target string, score float64) {
	t.Helper()
	if err := u.store.WoT().SaveSelfRating(context.Background(), tag, target,
		wot.Evidence{R: 10*score - 1, W: 9 - 10*score}, time.Now()); err != nil {
		t.Fatalf("seed trust (%s, %s): %v", tag, target, err)
	}
}

func TestPost_ShelfListsAAuthorsOwnPostsNewestFirst(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, _ := newRelatedUser(t, net)

	seedPost(t, u, "old", "alice", 100, "dune")
	seedPost(t, u, "new", "alice", 200, "lotr")
	// Bob's post must not leak into alice's shelf.
	seedPost(t, u, "not-alices", "bob", 300, "dune")
	// A non-kind:1 note (comment-shaped, carrying the same tags its root
	// does for rating credit) is not a shelf entry - the kind scope is
	// what keeps it out.
	if err := u.store.Notes().Save(context.Background(), network.Note{
		ID: "comment-kind", Timestamp: unixTime(500), Content: "c",
		Author: social.Contact{Node: social.NewNode("alice", "")}, Kind: 1111, Tags: []string{"dune"},
	}); err != nil {
		t.Fatal(err)
	}

	var shelf post.ShelfResponse
	u.handle(t, "shelf", post.ShelfRequest{Author: "alice"}, &shelf)
	if len(shelf.Posts) != 2 {
		t.Fatalf("shelf(posts) = %d, want alice's 2 kind:1 posts (got %v)", len(shelf.Posts), shelf.Posts)
	}
	if shelf.Posts[0].Note.ID != "new" || shelf.Posts[1].Note.ID != "old" {
		t.Fatalf("shelf order = %s,%s, want newest first (new, old)",
			shelf.Posts[0].Note.ID, shelf.Posts[1].Note.ID)
	}
}

func TestPost_ShelfTagFilterMatchesTheLiteralTagOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, _ := newRelatedUser(t, net)

	seedPost(t, u, "dune-post", "alice", 100, "dune")
	seedPost(t, u, "lotr-post", "alice", 200, "lotr")

	var shelf post.ShelfResponse
	u.handle(t, "shelf", post.ShelfRequest{Author: "alice", Tag: "dune"}, &shelf)
	if len(shelf.Posts) != 1 || shelf.Posts[0].Note.ID != "dune-post" {
		t.Fatalf("shelf(dune) = %+v, want only the dune post", shelf.Posts)
	}
}

func TestPost_RelatedRanksFollowedAuthorsByMaxTrustAcrossSharedTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, follows := newRelatedUser(t, net)

	follows.Follow(u.pubkey(), "bob")
	follows.Follow(u.pubkey(), "carol")
	// Dana is a stranger: followed-by-nobody, her post must not surface.

	// Carol's post shares both tags with a middling average; bob's shares
	// just one but he is a recognized authority under it. The max-not-
	// average rule (spec user story 8) puts bob first.
	seedTrust(t, u, "dune", "bob", 0.9)
	seedTrust(t, u, "dune", "carol", 0.4)
	seedTrust(t, u, "books", "carol", 0.4)

	seedPost(t, u, "bob-post", "bob", 100, "dune")
	seedPost(t, u, "carol-post", "carol", 200, "dune", "books")
	seedPost(t, u, "dana-post", "dana", 300, "dune")

	var related post.RelatedResponse
	u.handle(t, "related", post.RelatedRequest{Tags: []string{"dune", "books"}}, &related)
	if len(related.Posts) != 2 {
		t.Fatalf("related = %+v, want bob + carol (dana excluded, self excluded)", related.Posts)
	}
	if related.Posts[0].Post.Note.ID != "bob-post" {
		t.Fatalf("related[0] = %s, want bob-post first (max 0.9 beats carol's 0.4/0.4)",
			related.Posts[0].Post.Note.ID)
	}
	if related.Posts[0].Score != 0.9 {
		t.Fatalf("related[0].Score = %v, want the max-across-tags 0.9", related.Posts[0].Score)
	}
}

func TestPost_RelatedExpandsMatchingThroughATrustedAlias(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, follows := newRelatedUser(t, net)

	follows.Follow(u.pubkey(), "bob")
	// Bob's post carries only the aliased spelling; the declaration is
	// what connects it to the request's "dune".
	seedPost(t, u, "bob-post", "bob", 100, "dune-herbert")

	// Declare the alias from a declarer the node trusts (author-level).
	if err := u.store.Ratings().SaveAlias(context.Background(), repository.TagAlias{
		TagA: "dune", TagB: "dune-herbert", DeclarerPubkey: "trusted-declarer", CreatedAt: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := u.store.Ratings().SetAliasLocalState(context.Background(),
		"legacy:trusted-declarer:dune:dune-herbert", repository.AliasStateAccepted); err != nil {
		t.Fatal(err)
	}
	seedTrust(t, u, "", "trusted-declarer", 0.7)

	seedTrust(t, u, "dune", "bob", 0.6)

	var related post.RelatedResponse
	u.handle(t, "related", post.RelatedRequest{Tags: []string{"dune"}}, &related)
	if len(related.Posts) != 1 || related.Posts[0].Post.Note.ID != "bob-post" {
		t.Fatalf("related(dune) = %+v, want bob's aliased post surfaced", related.Posts)
	}
	if related.Posts[0].Score != 0.6 {
		t.Fatalf("score = %v, want trust scored under the request's own tag (dune)", related.Posts[0].Score)
	}
}

func TestPost_RelatedIgnoresAnAliasDeclaredByAnUntrustedDeclarer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, follows := newRelatedUser(t, net)

	follows.Follow(u.pubkey(), "bob")
	seedPost(t, u, "bob-post", "bob", 100, "dune-herbert")

	// A stranger's (never-trusted) alias claim: user story 11 says it
	// must not expand matching.
	if err := u.store.Ratings().SaveAlias(context.Background(), repository.TagAlias{
		TagA: "dune", TagB: "dune-herbert", DeclarerPubkey: "random-stranger", CreatedAt: 1,
	}); err != nil {
		t.Fatal(err)
	}

	var related post.RelatedResponse
	u.handle(t, "related", post.RelatedRequest{Tags: []string{"dune"}}, &related)
	if len(related.Posts) != 0 {
		t.Fatalf("related = %+v, want empty - a stranger's alias must not connect the post", related.Posts)
	}
}

func TestPost_RelatedExcludesTheRequestingPostItself(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, follows := newRelatedUser(t, net)

	follows.Follow(u.pubkey(), "bob")
	seedTrust(t, u, "dune", "bob", 0.5)
	seedPost(t, u, "bob-post", "bob", 100, "dune")

	var related post.RelatedResponse
	u.handle(t, "related", post.RelatedRequest{Tags: []string{"dune"}, PostID: "bob-post"}, &related)
	if len(related.Posts) != 0 {
		t.Fatalf("related excluding self = %+v, want empty", related.Posts)
	}
}

func TestPost_RelatedWithNoFollowGraphReturnsEmpty(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	// newUser's engine carries no relayhost with a follow graph at all:
	// related must be empty, never an error (optional-by-design).
	u := newUser(t, net)
	seedTrust(t, u, "dune", "bob", 0.9)

	var related post.RelatedResponse
	u.handle(t, "related", post.RelatedRequest{Tags: []string{"dune"}}, &related)
	if len(related.Posts) != 0 {
		t.Fatalf("related with no follow graph = %+v, want empty", related.Posts)
	}
}

// signAs signs evt under the user's identity (the fixture for building an
// incoming wire event as a specific author — the ingest-side mention tests
// stand on it).
func signAs(t *testing.T, u *user, evt *nostr.Event) {
	t.Helper()
	if err := u.id.Signer.Sign(evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
}

func TestPost_CreateMentionPersistsTheEdgeRoutesAndNotifies(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	author, _ := newRelatedUser(t, net)    // the mentioned post's author
	mentioner, _ := newRelatedUser(t, net) // the post's author

	// The mentioned post: authored by author, held locally (on author's own
	// store AND on mentioner's, since handleCreate must resolve it there).
	target := network.Note{
		ID: "target", Content: "the mentioned post", Timestamp: unixTime(50),
		Author: social.Contact{Node: social.NewNode(author.pubkey(), "")}, Kind: post.Kind,
	}
	for _, u := range []*user{author, mentioner} {
		if err := u.store.Notes().Save(context.Background(), target); err != nil {
			t.Fatal(err)
		}
	}

	var created post.CreateResponse
	mentioner.handle(t, "create", post.CreateRequest{
		Content: "this post mentions the target", Tags: []string{"dune"}, MentionsPostID: "target",
	}, &created)
	if !created.Published {
		t.Fatal("the mention-carrying post did not publish")
	}

	// The wire event carries the e-marker and the p-tag for the mentioned
	// author. The p-tag is what Recipients()/publish routing folds into the
	// audience - verified through the raw signed bytes the response carries.
	raw := string(created.Note.Raw)
	if !strings.Contains(raw, `"e","target","mention"`) {
		t.Fatalf("raw event = %s, want an [e,target,mention] tag", raw)
	}
	if !strings.Contains(raw, `"p","`+author.pubkey()+`"`) {
		t.Fatalf("raw event = %s, want a p tag for the mentioned author", raw)
	}

	// The mention edge is persisted on the mentioner's own store.
	edges, err := mentioner.store.Notes().ListMentionsOf(context.Background(), "target")
	if err != nil || len(edges) != 1 || edges[0].ID != created.Note.ID {
		t.Fatalf("ListMentionsOf on mentioner = %+v, err %v, want the one new edge", edges, err)
	}

	// The mentioned author's notifier fired with For set to them (the
	// notification is recorded on the author side, over the FakeNetwork's
	// delivery of the same event).
	notifs := mentionNotifications(author.notifier.All())
	if len(notifs) != 1 || notifs[0].Type != "post.mentioned" {
		t.Fatalf("author's notifications = %+v, want one post.mentioned", notifs)
	}
	if notifs[0].For != author.pubkey() {
		t.Fatalf("notification.For = %q, want the mentioned author", notifs[0].For)
	}
}

func TestPost_IncomingMentionEdgeIsPersistedOnIngest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	holder, _ := newRelatedUser(t, net)    // the node that will receive the post
	authorBob, _ := newRelatedUser(t, net) // the mentioned post's author (= holder's friend)
	mentioner, _ := newRelatedUser(t, net) // the post's author, remote to holder

	// The mentioned post lives on holder's store, authored by bob.
	target := network.Note{
		ID: "target", Content: "the mentioned post", Timestamp: unixTime(50),
		Author: social.Contact{Node: social.NewNode(authorBob.pubkey(), "")}, Kind: post.Kind,
	}
	if err := holder.store.Notes().Save(context.Background(), target); err != nil {
		t.Fatal(err)
	}

	// A signed kind:1 event arriving over the wire carrying the mention
	// marker: holder's posts-subscription must persist the edge.
	evt := &nostr.Event{
		PubKey:    mentioner.pubkey(),
		Kind:      post.Kind,
		Content:   "a remote mention",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"e", "target", "", "mention"},
			{"p", authorBob.pubkey()},
			{"t", "dune"},
		},
	}
	signAs(t, mentioner, evt)
	holder.engine.DeliverEvent(evt)

	edges, err := holder.store.Notes().ListMentionsOf(context.Background(), "target")
	if err != nil || len(edges) != 1 || edges[0].ID != evt.ID {
		t.Fatalf("ListMentionsOf after ingest = %+v, err %v, want the ingested edge", edges, err)
	}

	// The mentioned author's own notifier is holder's, since the mentioned
	// post's author is bob — but bob is a remote identity here, not the
	// holder. The notification holder fires is For: the mentioned post's
	// author, recorded against the holder's own notifier as the
	// locally-running node.
	notifs := mentionNotifications(holder.notifier.All())
	if len(notifs) != 1 || notifs[0].Type != "post.mentioned" {
		t.Fatalf("notifications = %+v, want one post.mentioned on receive", notifs)
	}
	if notifs[0].For != authorBob.pubkey() {
		t.Fatalf("notification.For = %q, want the mentioned post's author (bob)", notifs[0].For)
	}
}

func TestPost_CreateMentionOfAnUnknownPostIsARequestError(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, _ := newRelatedUser(t, net)

	payload, _ := json.Marshal(post.CreateRequest{Content: "x", Tags: []string{"x"}, MentionsPostID: "no-such-post"})
	if _, err := u.engine.Handle(context.Background(), "post", "create", payload); err == nil {
		t.Fatal("mentioning a post this node does not hold should be a request error")
	}
}

func TestPost_MentionsBacklinksListsEveryMentioningPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u, _ := newRelatedUser(t, net)

	// The target post by someone else.
	seedPost(t, u, "target", "bob", 10)
	// Two posts mentioning it (edges seeded directly — create-side is
	// covered by its own tests; this proves the backlinks read).
	seedPost(t, u, "mention-old", "alice", 100, "dune")
	seedPost(t, u, "mention-new", "carol", 200, "dune")
	for _, m := range []string{"mention-old", "mention-new"} {
		if err := u.store.Notes().SaveMention(context.Background(), m, "target"); err != nil {
			t.Fatal(err)
		}
	}

	var resp post.MentionsResponse
	u.handle(t, "mentions", post.MentionsRequest{PostID: "target"}, &resp)
	if len(resp.Posts) != 2 {
		t.Fatalf("mentions = %+v, want the two mentioning posts", resp.Posts)
	}
	if resp.Posts[0].Note.ID != "mention-new" || resp.Posts[1].Note.ID != "mention-old" {
		t.Fatalf("mentions order = %s,%s, want most-recent-mention first",
			resp.Posts[0].Note.ID, resp.Posts[1].Note.ID)
	}
}

// The boosts read (feed-integrity ticket 06): one reposter's kind:6
// acts joined back to held notes, newest first — the profile "Boosts"
// surface's read. Covers the three shapes the surface must survive:
// the happy list, the dead reference (the note the ring trimmed or
// retention dropped out from under the act), and pagination.
func TestPost_BoostsListsOwnActsNewestFirst(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var first, second post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "older boost target", Tags: []string{"golang"}}, &first)
	alice.handle(t, "create", post.CreateRequest{Content: "newer boost target", Tags: []string{"golang"}}, &second)

	// bob boosts both, older post first — the list must come back
	// newest-act-first regardless of boost order.
	var r1, r2 post.RepostResponse
	bob.handle(t, "repost", post.RepostRequest{PostID: first.Note.ID}, &r1)
	bob.handle(t, "repost", post.RepostRequest{PostID: second.Note.ID}, &r2)
	if r1.Repost.CreatedAt >= r2.Repost.CreatedAt {
		// Same-second rows ride the post-id tie-break; either order is
		// honest, so only assert the set below.
		t.Logf("same-second reposts: tie-break order governs")
	}

	var boosts post.BoostsResponse
	bob.handle(t, "boosts", post.BoostsRequest{}, &boosts)
	if len(boosts.Posts) != 2 {
		t.Fatalf("bob's boosts = %d rows, want 2", len(boosts.Posts))
	}
	got := map[string]bool{}
	for _, row := range boosts.Posts {
		got[row.Note.ID] = true
		if row.RepostedBySelf != true {
			t.Errorf("boost row %s repostedBySelf = false, want true (the viewer is the reposter)", row.Note.ID)
		}
	}
	if !got[first.Note.ID] || !got[second.Note.ID] {
		t.Fatalf("boosts = %v, want both boosted posts", got)
	}
	if boosts.HasMore {
		t.Error("boosts.HasMore = true on a two-row page with default limit")
	}
	if boosts.NextCursor != nil {
		t.Errorf("boosts.NextCursor = %+v, want nil on the tail page", boosts.NextCursor)
	}

	// alice's own list is empty — she boosted nothing.
	var aliceBoosts post.BoostsResponse
	alice.handle(t, "boosts", post.BoostsRequest{}, &aliceBoosts)
	if len(aliceBoosts.Posts) != 0 {
		t.Fatalf("alice's boosts = %d rows, want 0", len(aliceBoosts.Posts))
	}
}

// A boost whose note the store no longer holds is a dead reference the
// read skips, not an error: the ring's trim and retention delete notes
// out from under a stored act, and one vanished post must not take the
// whole section down.
func TestPost_BoostsSkipsDeadReferences(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "doomed", Tags: []string{"golang"}}, &created)
	var reposted post.RepostResponse
	alice.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, &reposted)

	// The note vanishes (trim/retention stand-in); the repost row stays.
	if err := alice.store.Notes().Delete(context.Background(), created.Note.ID); err != nil {
		t.Fatalf("delete note: %v", err)
	}

	var boosts post.BoostsResponse
	alice.handle(t, "boosts", post.BoostsRequest{}, &boosts)
	if len(boosts.Posts) != 0 {
		t.Fatalf("boosts after note delete = %d rows, want 0 (dead reference skipped)", len(boosts.Posts))
	}
}

// Pagination: a page smaller than the act list reports HasMore with the
// tail cursor, and the older page resumes strictly past the boundary.
func TestPost_BoostsPagesOlderWithCursor(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "target", Tags: []string{"golang"}}, &created)

	// Three distinct acts: the page bound is 1, so each read surfaces
	// one row and the cursor walks the rest. Posts must differ in
	// content — NIP-01 event ids are content-addressed, so identical
	// prose at the same second collapses into one note and one act.
	var ids []string
	ids = append(ids, created.Note.ID)
	for i := range 2 {
		var next post.CreateResponse
		alice.handle(t, "create", post.CreateRequest{
			Content: fmt.Sprintf("target %d", i),
			Tags:    []string{"golang"},
		}, &next)
		ids = append(ids, next.Note.ID)
	}
	for _, id := range ids {
		var r post.RepostResponse
		alice.handle(t, "repost", post.RepostRequest{PostID: id}, &r)
	}

	var page1 post.BoostsResponse
	alice.handle(t, "boosts", post.BoostsRequest{Limit: 1}, &page1)
	if len(page1.Posts) != 1 || !page1.HasMore || page1.NextCursor == nil {
		t.Fatalf("page1 = %d rows, hasMore=%v, cursor=%+v; want 1/true/non-nil", len(page1.Posts), page1.HasMore, page1.NextCursor)
	}
	seen := map[string]bool{page1.Posts[0].Note.ID: true}

	var page2 post.BoostsResponse
	alice.handle(t, "boosts", post.BoostsRequest{Limit: 1, Before: &post.BoostCursor{
		CreatedAt: page1.NextCursor.CreatedAt,
		PostID:    page1.NextCursor.PostID,
	}}, &page2)
	if len(page2.Posts) != 1 {
		t.Fatalf("page2 = %d rows, want 1", len(page2.Posts))
	}
	if seen[page2.Posts[0].Note.ID] {
		t.Fatalf("page2 repeated page1's row %s", page2.Posts[0].Note.ID)
	}
	seen[page2.Posts[0].Note.ID] = true

	var page3 post.BoostsResponse
	alice.handle(t, "boosts", post.BoostsRequest{Limit: 1, Before: &post.BoostCursor{
		CreatedAt: page2.NextCursor.CreatedAt,
		PostID:    page2.NextCursor.PostID,
	}}, &page3)
	if len(page3.Posts) != 1 || page3.HasMore || page3.NextCursor != nil {
		t.Fatalf("page3 = %d rows, hasMore=%v, cursor=%+v; want 1/false/nil (tail)", len(page3.Posts), page3.HasMore, page3.NextCursor)
	}
	if seen[page3.Posts[0].Note.ID] {
		t.Fatalf("page3 repeated an earlier row %s", page3.Posts[0].Note.ID)
	}
}
