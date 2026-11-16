package comment_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	comment "nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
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

// fakeWikiRepoGetErr reports ErrNotFound from GetRevision and
// GetMergeRequest — the ingest fallback's wiki-bridge legs, so a
// genuinely-unknown root still drops silently rather than panicking on
// a nil wiki repository.
type fakeWikiRepoGetErr struct {
	repository.WikiRepository
}

func (fakeWikiRepoGetErr) GetRevision(context.Context, string) (repository.WikiRevision, error) {
	return repository.WikiRevision{}, repository.ErrNotFound
}

func (fakeWikiRepoGetErr) GetMergeRequest(context.Context, string) (repository.WikiMergeRequest, error) {
	return repository.WikiMergeRequest{}, repository.ErrNotFound
}

func (f fakeStoreNotes) Wiki() repository.WikiRepository {
	return fakeWikiRepoGetErr{}
}

// user bundles one identity's engine — post, comment, and rating modules
// all registered, since commenting needs a root to exist and rating a
// comment exercises the existing rating mechanism unchanged.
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
		"post":    (&post.Post{}).HyfaeModule(),
		"comment": (&comment.Comment{}).HyfaeModule(),
		"rating":  (&rating.Rating{}).HyfaeModule(),
		"wiki":    (&wiki.Wiki{}).HyfaeModule(),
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

func TestComment_RequiresCompassBeforePosting(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "needs discussion", Tags: []string{"golang"}}, &root)

	payload, err := json.Marshal(comment.CreateRequest{RootID: root.Note.ID, Content: "no stance supplied"})
	require.NoError(t, err)
	_, err = bob.engine.Handle(context.Background(), "comment", "create", payload)
	require.Error(t, err, "a social comment without an explicit compass rating must be rejected")
	comments, listErr := bob.store.Notes().ListByRoot(context.Background(), root.Note.ID)
	require.NoError(t, listErr)
	require.Empty(t, comments, "rejection must not store an unsigned comment")
}

func TestComment_CanCommentOnAPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "nice post"}, &commented)

	if commented.Comment.ID == "" {
		t.Fatal("created comment has no ID")
	}
	if commented.Comment.ReplyTo == nil || commented.Comment.ReplyTo.Root != created.Note.ID || commented.Comment.ReplyTo.ID != created.Note.ID {
		t.Fatalf("comment.ReplyTo = %+v, want root and parent both = the post's ID (top-level comment)", commented.Comment.ReplyTo)
	}
}

func TestComment_ListCarriesDirectParentAgreementsAndMeans(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "discuss", Tags: []string{"golang"}}, &root)

	var first comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "against", Agreement: new(-0.8), Quality: new(0.5),
	}, &first)
	var second comment.CreateResponse
	carol.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "for", Agreement: new(0.8), Quality: new(0.5),
	}, &second)
	var nested comment.CreateResponse
	carol.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, ParentID: first.Comment.ID, Content: "partly agree with the reply",
		Agreement: new(0.5), Quality: new(0.5),
	}, &nested)

	var list comment.ListResponse
	bob.handle(t, "comment", "list", comment.ListRequest{RootID: root.Note.ID}, &list)
	require.Equal(t, -0.8, list.Agreements[first.Comment.ID])
	require.Equal(t, 0.8, list.Agreements[second.Comment.ID])
	require.Equal(t, 0.5, list.Agreements[nested.Comment.ID])
	meanAtRoot, exists := list.AgreementMeans[root.Note.ID]
	require.True(t, exists, "explicit zero is a real mean, distinct from no known votes")
	require.Zero(t, meanAtRoot, "the two top-level votes cancel; the nested vote belongs to its own parent")
	require.Equal(t, 0.5, list.AgreementMeans[first.Comment.ID])
}

func TestComment_CreatedCommentCarriesTheOriginalSignedEventBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "nice post"}, &commented)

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

func TestComment_PersonMentionsBeforeImmediateParent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	observer := newUser(t, net)
	var root post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "root", Tags: []string{"golang"}}, &root)
	var first comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, Content: "parent", Agreement: new(0.8), Quality: new(0.5),
	}, &first)

	var nested comment.CreateResponse
	carol.handle(t, "comment", "create", comment.CreateRequest{
		RootID: root.Note.ID, ParentID: first.Comment.ID, Content: "nested with people",
		Agreement: new(0.5), Quality: new(0.5),
		MentionPubkeys: []string{bob.pubkey(), alice.pubkey(), observer.pubkey()},
	}, &nested)
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(nested.Comment.Raw, &evt))
	var people []string
	for _, tag := range evt.Tags {
		if tag[0] == "p" {
			people = append(people, tag[1])
		}
		if tag[0] == "P" {
			require.Equal(t, alice.pubkey(), tag[1], "root author stays in the NIP-22 root recipient position")
		}
	}
	require.Equal(t, []string{observer.pubkey(), bob.pubkey()}, people,
		"the observer is additional; the existing root and parent authors are not duplicated")
	require.Equal(t, nostr.Tag{"p", bob.pubkey()}, evt.Tags[len(evt.Tags)-1],
		"the immediate-parent author remains the final context p tag")
}

func TestComment_CanReplyToAnotherComment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var topLevel comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "first"}, &topLevel)

	var reply comment.CreateResponse
	carol.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), ParentID: topLevel.Comment.ID, Content: "replying to bob"}, &reply)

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
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: post2.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "on post two"}, &commentOnPost2)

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

func TestComment_CanCommentOnAWikiRevisionWithASpanAnchor(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// A wiki revision is a valid comment root even though it lives in the
	// wiki store, not the notes store — the ui-rework context-note bridge.
	var published wiki.PublishResponse
	alice.handle(t, "wiki", "publish", wiki.PublishRequest{
		DTag: "anchoring", Title: "Anchoring", Content: "the quoted span sits here", Tags: []string{"testing"},
	}, &published)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{
		RootID:  published.Revision.ID,
		Content: "this specific claim is disputed",
		Quote:   "quoted span",
		Prefix:  "the ",
		Suffix:  " sits here",
	}, &commented)

	if commented.Comment.ReplyTo == nil || commented.Comment.ReplyTo.Root != published.Revision.ID {
		t.Fatalf("ReplyTo = %+v, want the revision as root", commented.Comment.ReplyTo)
	}
	if commented.Comment.Anchor == nil || commented.Comment.Anchor.Quote != "quoted span" {
		t.Fatalf("Anchor = %+v, want the quote to round-trip on create", commented.Comment.Anchor)
	}

	// The anchor survives the repository round-trip: list re-derives it
	// from the stored raw event, so the reader can re-anchor against
	// whatever revision it is rendering.
	var list comment.ListResponse
	bob.handle(t, "comment", "list", comment.ListRequest{RootID: published.Revision.ID}, &list)
	if len(list.Comments) != 1 {
		t.Fatalf("list = %+v, want the one revision-rooted comment", list)
	}
	if list.Comments[0].Anchor == nil || list.Comments[0].Anchor.Quote != "quoted span" ||
		list.Comments[0].Anchor.Prefix != "the " || list.Comments[0].Anchor.Suffix != " sits here" {
		t.Fatalf("Anchor = %+v, want quote/prefix/suffix re-derived from the raw event", list.Comments[0].Anchor)
	}
}

func TestComment_AnAnchorlessCommentCarriesNoAnchor(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var commented comment.CreateResponse
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "nice post"}, &commented)
	if commented.Comment.Anchor != nil {
		t.Fatalf("Anchor = %+v, want nil on an ordinary freeform comment", commented.Comment.Anchor)
	}

	var list comment.ListResponse
	bob.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if list.Comments[0].Anchor != nil {
		t.Fatalf("Anchor = %+v, want nil through the repository round-trip too", list.Comments[0].Anchor)
	}
}

func TestComment_ListReturnsTheWholeThread(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "one"}, nil)
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "two"}, nil)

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
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "nice"}, nil)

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
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "great point"}, &commented)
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
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "insightful"}, &commented)

	var rated rating.RateResponse
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: commented.Comment.ID, Quality: 0.9}, &rated)
	// One rating of quality 0.9 → {r: 0.8, w: 0}; P = 1.8/2.8 = 9/14.
	const want = 9.0 / 14.0
	if math.Abs(rated.UpdatedTrust["golang"]-want) > 1e-9 {
		t.Fatalf("UpdatedTrust = %+v, want bob (the commenter) credited P=9/14 under golang, the root's own tag", rated.UpdatedTrust)
	}

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	if !trust.Found || math.Abs(trust.Score-want) > 1e-9 {
		t.Fatalf("carol's trust in bob = %+v, want found=true score≈9/14", trust)
	}
}

func TestComment_IngestNotifiesTheRootAuthorButNotTheCommenter(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	notifier := &module.MemoryNotifier{}
	ctx := module.Context{
		Context: context.Background(),
		Store:   fakeStoreNotes{notes: aliceNotesRepo(t, alice)},
		Notify:  notifier,
	}
	evt := &nostr.Event{
		ID:      "comment-from-bob",
		PubKey:  "bob",
		Kind:    comment.Kind,
		Content: "nice post",
		Tags: nostr.Tags{
			{"E", created.Note.ID},
			{"e", created.Note.ID},
			{"p", alice.pubkey()},
		},
	}
	handle := (&comment.Comment{}).Subscriptions()[0].Handle
	if err := handle(ctx, evt); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	notifs := notifier.All()
	if len(notifs) != 1 {
		t.Fatalf("notifications = %d, want exactly one (bob's comment on alice's post)", len(notifs))
	}
	n := notifs[0]
	// Module is filled in by the host's pre-bound notifier at dispatch
	// time, so a direct Handle call can't assert it — Type and For are
	// what this module owns.
	if n.Type != "post.commented" || n.For != alice.pubkey() {
		t.Fatalf("notification = %+v, want post.commented for alice", n)
	}
	var payload struct {
		CommentID string `json:"commentId"`
		RootID    string `json:"rootId"`
		Author    string `json:"author"`
		Excerpt   string `json:"excerpt"`
	}
	if err := json.Unmarshal(mustJSON(t, n.Payload), &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.Author != "bob" || payload.RootID != created.Note.ID || payload.Excerpt != "nice post" {
		t.Fatalf("payload = %+v, want bob's comment on the post with its excerpt", payload)
	}

	// The same comment authored by alice herself — the root's own author
	// — must not notify: ADR 0024's skip-when-signer-is-the-interested-
	// party rule.
	notifier2 := &module.MemoryNotifier{}
	ctx2 := module.Context{
		Context: context.Background(),
		Store:   fakeStoreNotes{notes: aliceNotesRepo(t, alice)},
		Notify:  notifier2,
	}
	selfEvt := &nostr.Event{
		ID:      "comment-from-alice",
		PubKey:  alice.pubkey(),
		Kind:    comment.Kind,
		Content: "replying to myself",
		Tags:    evt.Tags,
	}
	if err := handle(ctx2, selfEvt); err != nil {
		t.Fatalf("Handle self: %v", err)
	}
	if got := len(notifier2.All()); got != 0 {
		t.Fatalf("self-authored comment produced %d notifications, want 0", got)
	}
}

// aliceNotesRepo returns the note repo behind alice's engine's store, so
// the ingest handler sees the same posts the engine does.
func aliceNotesRepo(t *testing.T, u *user) repository.NoteRepository {
	t.Helper()
	return u.store.Notes()
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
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

// TestComment_ListCarriesAuthorNameAndAvatar pins the kind-0 enrichment
// of the thread list (user report: "when I click comment on something it
// does not load name and profile picture"): a commenter whose kind-0
// this node holds renders with name and avatar; one without keeps the
// bare pubkey — never a failed thread.
func TestComment_ListCarriesAuthorNameAndAvatar(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// A stored kind-0 for bob only: the post module's feed path does
	// this through ingest; here the row is written directly so the test
	// observes only the comment list's fill.
	require.NoError(t, alice.store.Nodes().Save(context.Background(), social.Node{
		Pubkey:    bob.pubkey(),
		Name:      "bob",
		AvatarURL: "https://example.com/bob.png",
	}))

	// Carol joins BEFORE the root is published: her comment needs the
	// root in her own store, and that arrives through her kind:1
	// subscription ingesting alice's published post over the FakeNetwork.
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "nice"}, nil)

	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if len(list.Comments) != 1 {
		t.Fatalf("list = %+v, want exactly 1 comment", list.Comments)
	}
	got := list.Comments[0]
	if got.Author.Node.Name != "bob" || got.Author.Node.AvatarURL != "https://example.com/bob.png" {
		t.Fatalf("commenter's kind-0 = %q / %q, want bob / the avatar URL", got.Author.Node.Name, got.Author.Node.AvatarURL)
	}

	// The anonymous commenter (no stored kind-0) keeps the bare pubkey.
	carol.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "me too"}, nil)
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if len(list.Comments) != 2 {
		t.Fatalf("list = %+v, want exactly 2 comments", list.Comments)
	}
	for _, c := range list.Comments {
		if c.Author.Node.Pubkey == carol.pubkey() &&
			(c.Author.Node.Name != "" || c.Author.Node.AvatarURL != "") {
			t.Fatalf("carol has no stored kind-0 but rendered %q / %q", c.Author.Node.Name, c.Author.Node.AvatarURL)
		}
	}
}

// A merge request (kind 8819) is a discussable event like any other:
// the merge-request screen's thread roots at the event itself, and the
// comment bridge has to reach it in the wiki store's merge-request
// half — the same bridge revisions get. Before the bridge covered it,
// every reply on the merge-request screen errored ("root not found").
func TestComment_CanCommentOnAMergeRequest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var source wiki.PublishResponse
	alice.handle(t, "wiki", "publish", wiki.PublishRequest{DTag: "merged", Title: "Merged", Content: "alice's version"}, &source)

	var forked wiki.ForkResponse
	bob.handle(t, "wiki", "fork", wiki.ForkRequest{
		SourceRevisionID: source.Revision.ID, DTag: "merged", Title: "Merged", Content: "bob's improvement",
	}, &forked)

	var proposed wiki.ProposeMergeResponse
	bob.handle(t, "wiki", "proposeMerge", wiki.ProposeMergeRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: source.Revision.DTag,
		BaseRevisionID: source.Revision.ID, ProposedRevisionID: forked.Revision.ID, Message: "please merge",
	}, &proposed)

	// The target author discusses the merge request on its own event.
	var commented comment.CreateResponse
	alice.handle(t, "comment", "create", comment.CreateRequest{
		RootID:  proposed.MergeRequest.ID,
		Content: "proposed revision looks good, merging next week",
	}, &commented)

	if commented.Comment.ReplyTo == nil || commented.Comment.ReplyTo.Root != proposed.MergeRequest.ID {
		t.Fatalf("ReplyTo = %+v, want the merge request as root", commented.Comment.ReplyTo)
	}

	// The thread lists like any root's: one comment on the merge
	// request itself.
	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: proposed.MergeRequest.ID}, &list)
	if len(list.Comments) != 1 {
		t.Fatalf("list = %+v, want the one merge-request-rooted comment", list.Comments)
	}
}

// TestComment_IngestAcceptsMergeRequestRoots pins the federation leg of
// the merge-request bridge: a peer's comment on a kind-8819 root must
// ingest and notify, exactly like a comment on a post or revision does.
// ingestComment used to resolve the root only through Notes().Get and
// Wiki().GetRevision — merge requests live in neither, so the other
// participant of a merge-request discussion never saw the comment, and
// no post.commented fired for it. resolveRoot (the local create path)
// has had the GetMergeRequest leg since live-testing-fixes ticket 03;
// this test pins the ingest twin.
func TestComment_IngestAcceptsMergeRequestRoots(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var source wiki.PublishResponse
	alice.handle(t, "wiki", "publish", wiki.PublishRequest{DTag: "merged", Title: "Merged", Content: "alice's version"}, &source)

	var forked wiki.ForkResponse
	bob.handle(t, "wiki", "fork", wiki.ForkRequest{
		SourceRevisionID: source.Revision.ID, DTag: "merged", Title: "Merged", Content: "bob's improvement",
	}, &forked)

	var proposed wiki.ProposeMergeResponse
	bob.handle(t, "wiki", "proposeMerge", wiki.ProposeMergeRequest{
		TargetAuthorPubkey: alice.pubkey(), TargetDTag: source.Revision.DTag,
		BaseRevisionID: source.Revision.ID, ProposedRevisionID: forked.Revision.ID, Message: "please merge",
	}, &proposed)

	// Bob's comment travels the wire to ALICE's node: the subscription
	// handler is what a peer's kind-1111 comment runs on arrival, with
	// alice's store and notifier as the module context.
	notifier := &module.MemoryNotifier{}
	ctx := module.Context{
		Context: context.Background(),
		Store:   alice.store,
		Notify:  notifier,
	}
	// ALICE comments on bob's merge request: the root author (bob) is
	// a different party than the commenter, which is exactly the
	// post.commented condition.
	evt := &nostr.Event{
		ID:      "comment-on-mr",
		PubKey:  alice.pubkey(),
		Kind:    comment.Kind,
		Content: "merging next week",
		Tags: nostr.Tags{
			{"E", proposed.MergeRequest.ID},
			{"e", proposed.MergeRequest.ID},
			{"p", bob.pubkey()},
		},
	}
	handle := (&comment.Comment{}).Subscriptions()[0].Handle
	if err := handle(ctx, evt); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	// The comment lands where the merge-request thread lists from.
	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: proposed.MergeRequest.ID}, &list)
	if len(list.Comments) != 1 || list.Comments[0].ID != "comment-on-mr" {
		t.Fatalf("list = %+v, want bob's comment on the merge request", list.Comments)
	}

	// And the merge request's PROPOSER (its root author) is notified.
	notifs := notifier.All()
	if len(notifs) != 1 {
		t.Fatalf("notifications = %d, want exactly one (bob's comment on bob's merge request)", len(notifs))
	}
	if notifs[0].Type != "post.commented" || notifs[0].For != bob.pubkey() {
		t.Fatalf("notification = %+v, want post.commented for bob (the MR's root author)", notifs[0])
	}
}

// ─── on-demand reply backfill (relays-as-trackers ticket 21) ───────────────

// backfillOnlyHost is the relayhost pseudo-module shape comment.go's own
// backfillHost widening needs: just Backfill(), the narrowest host that
// satisfies it without also claiming to be a relay.Host.
type backfillOnlyHost struct {
	backfill *network.Backfill
}

func (h *backfillOnlyHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}
func (h *backfillOnlyHost) Backfill() *network.Backfill { return h.backfill }

// newUserWithBackfill is newUser plus a relayhost pseudo-module carrying
// a real *network.Backfill, wired to a scripted no-remote-content dialer
// — the fixture ticket 21's AskNetwork tests build on.
func newUserWithBackfill(t *testing.T, net *enginetest.FakeNetwork) (*user, *network.Backfill, <-chan network.Note) {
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
	noteStore := network.NewNoteStore(8)
	published := make(chan network.Note, 3)
	queue := network.NewDeliveryQueueFunc(func(note network.Note) error {
		published <- note
		return nil
	})
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	backfill := network.NewBackfill(mgr, noteStore, noteStore, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue)
	t.Cleanup(func() { _ = backfill.Stop() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&backfillOnlyHost{backfill: backfill}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
		"comment":   (&comment.Comment{}).HyfaeModule(),
		"rating":    (&rating.Rating{}).HyfaeModule(),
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

	return &user{id: id, store: store, engine: e}, backfill, published
}

// TestComment_AskNetworkFiresRequestRepliesAndTracksPending is the public
// comment.list seam for explicit trailing retrieval. Both held comments remain
// visible while the root-reference want is in flight, and an immediate repeat
// reuses the query ID instead of claiming that another want was issued.
func TestComment_AskNetworkFiresRequestRepliesAndTracksPending(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, backfill, published := newUserWithBackfill(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	for _, content := range []string{"first held reply", "second held reply"} {
		var reply comment.CreateResponse
		alice.handle(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: content}, &reply)
	}

	var list comment.ListResponse
	alice.handle(t, "comment", "list", comment.ListRequest{RootID: created.Note.ID}, &list)
	if list.Pending || len(list.Comments) != 2 {
		t.Fatalf("ordinary thread = pending %v, comments %d; want false and two", list.Pending, len(list.Comments))
	}
	if backfill.IsRepliesPending(created.Note.ID) {
		t.Fatal("an ordinary list read must never fire RequestReplies")
	}

	req := comment.ListRequest{RootID: created.Note.ID, AskNetwork: true}
	alice.handle(t, "comment", "list", req, &list)
	if !list.Pending || !list.AskIssued || list.QueryID == "" || len(list.Comments) != 2 {
		t.Fatalf("explicit thread = %+v; the queue must accept the ask without truncating the held thread", list)
	}
	firstQuery := list.QueryID
	select {
	case note := <-published:
		want, ok := network.ParseWantList(note)
		if !ok || want.Handle != firstQuery || len(want.RefEvents) != 1 || want.RefEvents[0] != created.Note.ID {
			t.Fatalf("trailing want = %+v; its handle and thread root must match comment.list", want)
		}
	case <-time.After(time.Second):
		t.Fatal("trailing thread ask must publish a want")
	}

	alice.handle(t, "comment", "list", req, &list)
	if !list.Pending || list.AskIssued || list.QueryID != firstQuery || len(list.Comments) != 2 {
		t.Fatalf("duplicate thread = %+v; it must retain both the original query and its full held thread", list)
	}
	select {
	case note := <-published:
		t.Fatalf("duplicate thread ask emitted another want: %s", note.ID)
	default:
	}
}
