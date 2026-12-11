package post_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine and store — mirroring the friendship
// module's own test setup.
type user struct {
	id       *identity.Identity
	store    *sqlstore.SQLStore
	engine   *engine.Engine
	view     *network.NetworkView
	conn     *network.ConnectionManager
	notifier *module.MemoryNotifier
	net      testNet
	post     *post.Post
}

// testNet is everything newUser needs from a network: the publisher
// the engine sends through and the registration hook both FakeNetwork
// and RecordingNet provide.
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
	// WithLocalPubkey like every real composition root (FFI engine,
	// demoseed): the materialized feed pools' own-rating consequence
	// (ADR 0033's own-sign pool rule) keys on the store knowing the
	// local pubkey. A test store without it silently computes
	// viewer-agnostic rows, and viewer-personal pins flake.
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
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

	return &user{id: id, store: store, engine: e, net: net}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, op string, req, resp any) {
	u.handleModule(t, "post", op, req, resp)
}

func (u *user) handleModule(t *testing.T, module, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), module, op, payload)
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
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != created.Note.ID {
		t.Fatalf("feed(golang) = %+v, want exactly the created note", feed.Posts)
	}

	alice.handle(t, "feed", post.FeedRequest{Tag: "nostr"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != created.Note.ID {
		t.Fatalf("feed(nostr) = %+v, want the same note discoverable via its other tag", feed.Posts)
	}
}

// TestPost_CreateRequiresAtLeastOneTag pins ADR 0029: an untagged post
// is invisible to the tag feed, the moderation tallies and community
// tagging while still consuming follow-feed slots, so the create must
// fail — and fail on the post-normalization tag set, because a tag that
// normalizes away was never a tag.
func TestPost_EmitsPersonMentionTagsWithoutDuplicatingContextAuthors(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	var root post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "the referenced post", Tags: []string{"golang"}}, &root)

	var created post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{
		Content: "a post with person mentions", Tags: []string{"golang"},
		MentionsPostID: root.Note.ID,
		MentionPubkeys: []string{alice.pubkey(), strings.ToUpper(alice.pubkey()), bob.pubkey()},
	}, &created)
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(created.Note.Raw, &evt))
	var people []string
	for _, tag := range evt.Tags {
		if tag[0] == "p" {
			people = append(people, tag[1])
		}
	}
	require.Equal(t, []string{alice.pubkey(), bob.pubkey()}, people)

	payload, err := json.Marshal(post.CreateRequest{
		Content: "invalid identity", Tags: []string{"golang"}, MentionPubkeys: []string{"not-a-pubkey"},
	})
	require.NoError(t, err)
	_, err = bob.engine.Handle(context.Background(), "post", "create", payload)
	require.Error(t, err, "invalid person references must not be published")
}

// A p tag is a direct person mention: the mentioned reader gets an inbox
// row, but reply participants do not — NIP-10 reuses p tags for thread
// participants, and treating every reply as a mention would flood the bell.
func TestPost_PersonMentionNotifiesButReplyParticipantsDoNot(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob, _ := newRelatedUser(t, net)   // mentioned reader
	alice, _ := newRelatedUser(t, net) // mentioning author

	// A plain kind-1 post with a p tag is a person mention.
	evt := &nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      post.Kind,
		Content:   "hello @bob",
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", bob.pubkey()}, {"t", "golang"}},
	}
	signAs(t, alice, evt)
	bob.engine.DeliverEvent(evt)

	notifs := mentionNotifications(bob.notifier.All())
	if len(notifs) != 1 || notifs[0].Type != "post.personMentioned" {
		t.Fatalf("person mention notifications = %+v, want one post.personMentioned", notifs)
	}
	if notifs[0].For != bob.pubkey() {
		t.Fatalf("notification.For = %q, want the mentioned reader", notifs[0].For)
	}

	// A reply's p tag names a thread participant, not a fresh mention.
	reply := &nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      post.Kind,
		Content:   "replying to bob",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"e", "root", "", "root"},
			{"e", "parent", "", "reply"},
			{"p", bob.pubkey()},
			{"t", "golang"},
		},
	}
	signAs(t, alice, reply)
	bob.engine.DeliverEvent(reply)

	notifs = mentionNotifications(bob.notifier.All())
	if len(notifs) != 1 || notifs[0].Type != "post.personMentioned" {
		t.Fatalf("reply participant notifications = %+v, want still exactly the one mention row", notifs)
	}
}

// mentionNotifications keeps only the mention-class rows: the
// live-ingest signal (post.ingested) rides the same notifier and is
// presentation traffic, not an alert — the assertions here are about
// who got told WHAT, and a bare "bytes landed" is neither.
func mentionNotifications(all []module.Notification) []module.Notification {
	out := make([]module.Notification, 0, len(all))
	for _, n := range all {
		if n.Type == "post.ingested" {
			continue
		}
		out = append(out, n)
	}
	return out
}

func TestPost_CreateRequiresAtLeastOneTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	for _, tags := range [][]string{
		nil,           // absent
		{},            // present but empty
		{"   ", "\t"}, // normalize away to empties
		{""},          // explicit empty
	} {
		payload, _ := json.Marshal(post.CreateRequest{Content: "tagless take", Tags: tags})
		if _, err := alice.engine.Handle(context.Background(), "post", "create", payload); err == nil {
			t.Errorf("create with tags %#v: succeeded, want rejection", tags)
		}
	}

	// One surviving tag is enough, and normalization still applies —
	// the check gates, it does not pre-empt the normalizer.
	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "tagged take",
		Tags:    []string{"  Golang ", "golang", "   "},
	}, &created)
	if len(created.Note.Tags) != 1 || created.Note.Tags[0] != "golang" {
		t.Fatalf("created note tags = %v, want the one normalized tag [golang]", created.Note.Tags)
	}
}

func TestPost_CreatedNoteCarriesTheOriginalSignedEventBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	// fakeNetwork.Publish delivers synchronously, so bob's own subscription
	// has already ingested alice's post by the time Handle returns.
	var feed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("feed = %+v, want exactly one note", feed.Posts)
	}

	for _, n := range []network.Note{created.Note, feed.Posts[0].Note} {
		var evt nostr.Event
		if err := json.Unmarshal(n.Raw, &evt); err != nil {
			t.Fatalf("Raw is not a valid event: %v", err)
		}
		if ok, err := evt.CheckSignature(); err != nil || !ok {
			t.Fatalf("Raw's signature does not verify: ok=%v err=%v", ok, err)
		}
	}
}

// TestPost_FilterlessFeedListsAllPosts: a feed request with neither a
// tag nor an authors filter lists every held kind:1 post, whatever its
// tags. (Since ADR 0029 a locally-created post always carries at least
// one tag — the no-tag fixture this test used to prove with can no
// longer be created; the point was always the request shape, not the
// absence.)
func TestPost_FilterlessFeedListsAllPosts(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Two posts on two topics, one comment (a different kind): the
	// no-authors-no-tag feed must list the posts and not the comment.
	alice.handle(t, "create", post.CreateRequest{Content: "tagged", Tags: []string{"golang"}}, nil)
	alice.handle(t, "create", post.CreateRequest{Content: "second post", Tags: []string{"golang"}}, nil)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "root", Tags: []string{"golang"}}, &created)
	alice.handleModule(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "a comment"}, nil)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 3 {
		t.Fatalf("feed(golang) = %d posts, want exactly the three kind-1 posts", len(feed.Posts))
	}
	for _, entry := range feed.Posts {
		if entry.Note.Content == "a comment" {
			t.Fatalf("feed(no filter) included a comment: %+v", feed.Posts)
		}
	}

	// The same untagged feed on another node that ingested the posts
	// over the fake wire: ingestion alone (no follows, no filter on the
	// request) must be
	// enough to see them.
	var bobFeed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &bobFeed)
	if len(bobFeed.Posts) != 3 {
		t.Fatalf("bob feed(golang) = %d posts, want all three kind-1 posts", len(bobFeed.Posts))
	}
}

// TestPost_FeedOmittedLimitIsOneDefaultPage proves the ceiling's
// omitted-limit leg (implicit-endorsement spec Q13): a request with no
// limit at all answers with one default page, never every stored
// note — an absent limit is a caller that never thought about paging,
// and the freeze payload is exactly what it must not get back.
func TestPost_FeedOmittedLimitIsOneDefaultPage(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	for i := 0; i < post.DefaultFeedLimit+10; i++ {
		alice.handle(t, "create", post.CreateRequest{Content: fmt.Sprintf("post %d", i), Tags: []string{"golang"}}, nil)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != post.DefaultFeedLimit {
		t.Fatalf("feed(no limit) = %d posts, want exactly the default page %d", len(feed.Posts), post.DefaultFeedLimit)
	}
	// (No order assertion: every post here was created in the same
	// second, so the repository's timestamp-DESC ordering is arbitrary
	// among ties. The count is what proves the omitted-limit leg.)
}

func TestPost_FeedIsScopedToItsOwnTagOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	alice.handle(t, "create", post.CreateRequest{Content: "a", Tags: []string{"golang"}}, nil)
	alice.handle(t, "create", post.CreateRequest{Content: "b", Tags: []string{"rust"}}, nil)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.Content != "a" {
		t.Fatalf("feed(golang) = %+v, want exactly the golang-tagged post", feed.Posts)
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
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != created.Note.ID {
		t.Fatalf("feed(golang) = %+v, want only the post, not the comment sharing its tag", feed.Posts)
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
	if len(feed.Posts) != 1 {
		t.Fatalf("feed(\" GoLang \") = %+v, want the post found via a differently-cased/spaced query", feed.Posts)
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
	if len(feed.Posts) != 1 || feed.Posts[0].Note.Author.Node.Pubkey != alice.pubkey() {
		t.Fatalf("bob's feed(golang) = %+v, want alice's post", feed.Posts)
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
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != resp.Note.ID {
		t.Fatalf("feed after a failed publish = %+v, want the persisted post still findable", feed.Posts)
	}
}

// TestPost_SubscriberIngestsUntaggedPosts: ADR 0029 gates what this
// node publishes, not what it receives — remote nodes are free to
// publish untagged kind:1, and ticket 25's flip of the old
// drop-untagged rule stands: the follow feed's authors filter surfaces
// untagged posts, so ingesting them is no longer pure waste. Injected
// over the wire (a locally-created untagged post is now impossible).
func TestPost_SubscriberIngestsUntaggedPosts(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	evt := nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      post.Kind,
		Content:   "no tags out there",
		CreatedAt: nostr.Now(),
	}
	if err := alice.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	if err := net.Publish(context.Background(), evt); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if _, err := bob.store.Notes().Get(context.Background(), evt.ID); err != nil {
		t.Fatalf("bob should have ingested the remote untagged post (the follow feed needs it): %v", err)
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

// ─── ticket 18: media, repost, compass engagement ─────────────────────

// Media on create is emitted as NIP-92 imeta tags, and round-trips
// through the feed — so a card can render the attachment from a single
// feed response rather than re-fetching anything.
func TestPost_CreateWithMediaEmitsImetaAndFeedsBack(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	m := network.MediaAttachment{
		URL:      "https://cdn.example/img.jpg",
		MIMEType: "image/jpeg",
		SHA256:   "abc123",
		CID:      "bafyimg",
		Width:    800,
		Height:   600,
	}
	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "pic", Tags: []string{"photo"}, Media: []network.MediaAttachment{m}}, &created)
	if len(created.Note.Media) != 1 || created.Note.Media[0].CID != "bafyimg" {
		t.Fatalf("created note media = %+v, want the input attachment", created.Note.Media)
	}

	// The imeta tag is on the signed event itself, not just on the
	// in-memory note — any non-Hyfae Nostr client can render the
	// attachment via NIP-92.
	var evt nostr.Event
	if err := json.Unmarshal(created.Note.Raw, &evt); err != nil {
		t.Fatalf("created.Raw is not an event: %v", err)
	}
	found := false
	for _, tag := range evt.Tags {
		if len(tag) >= 1 && tag[0] == "imeta" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("signed event has no imeta tag: tags = %v", evt.Tags)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "photo"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("feed = %+v, want exactly the created post", feed.Posts)
	}
	got := feed.Posts[0].Note.Media
	if len(got) != 1 {
		t.Fatalf("feed media len = %d, want 1", len(got))
	}
	if got[0].URL != m.URL || got[0].MIMEType != m.MIMEType || got[0].SHA256 != m.SHA256 || got[0].CID != m.CID ||
		got[0].Width != m.Width || got[0].Height != m.Height {
		t.Errorf("feed media = %+v, want %+v", got[0], m)
	}
}

// A post announced without media keeps an empty Media list end-to-end;
// no phantom attachments appear.
func TestPost_CreateWithoutMediaKeepsMediaEmpty(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "plain", Tags: []string{"t"}}, &created)
	if len(created.Note.Media) != 0 {
		t.Fatalf("no-media create produced media: %v", created.Note.Media)
	}
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "t"}, &feed)
	if len(feed.Posts) != 1 || len(feed.Posts[0].Note.Media) != 0 {
		t.Fatalf("feed media = %+v, want empty", feed.Posts)
	}
}

// A repost emits a NIP-18 kind:6 whose content embeds the target's Raw.
func TestPost_RepostPublishesWrappedKind6AndUpdatesCount(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "boost me", Tags: []string{"golang"}}, &created)

	// bob's node already ingested alice's post via the synchronous
	// fakeNetwork publish. He reposts it.
	var reposted post.RepostResponse
	bob.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, &reposted)
	if !reposted.Published {
		t.Fatal("repost did not publish")
	}
	if reposted.Repost.PostID != created.Note.ID || reposted.Repost.ReposterPubkey != bob.pubkey() {
		t.Errorf("repost row = %+v, want (post, bob)", reposted.Repost)
	}

	// The repost event itself is on the wire: kind 6, content is the
	// original's Raw, tags carry e and p back to alice's post.
	raw, err := bob.store.Reposts().Get(context.Background(), created.Note.ID, bob.pubkey())
	if err != nil {
		t.Fatalf("reposts.Get: %v", err)
	}
	if raw.RepostEventID == "" {
		t.Error("repost row has no RepostEventID")
	}

	// Both bob and alice should now see repostCount=1, repostedBySelf
	// true for bob and false for alice.
	var bobFeed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &bobFeed)
	if len(bobFeed.Posts) != 1 {
		t.Fatalf("bob's feed = %+v, want the post", bobFeed.Posts)
	}
	if bobFeed.Posts[0].RepostCount != 1 {
		t.Errorf("bob's repost count = %d, want 1", bobFeed.Posts[0].RepostCount)
	}
	if !bobFeed.Posts[0].RepostedBySelf {
		t.Error("bob's repostedBySelf = false, want true")
	}

	var aliceFeed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &aliceFeed)
	if aliceFeed.Posts[0].RepostCount != 1 {
		t.Errorf("alice's repost count = %d, want 1 (bob's repost arrived via the network)", aliceFeed.Posts[0].RepostCount)
	}
	if aliceFeed.Posts[0].RepostedBySelf {
		t.Error("alice's repostedBySelf = true, want false (she didn't repost her own post)")
	}
}

// Reposting a post you already reposted is a no-op that returns the
// previously-persisted repost, never a second count.
func TestPost_RepostIsIdempotentPerPostActorPair(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "boost me", Tags: []string{"golang"}}, &created)

	var first, second post.RepostResponse
	bob.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, &first)
	bob.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, &second)
	if first.Repost.RepostEventID != second.Repost.RepostEventID {
		t.Errorf("second repost minted a new event id (first=%s second=%s) — reposting twice must not double-count",
			first.Repost.RepostEventID, second.Repost.RepostEventID)
	}

	var feed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if feed.Posts[0].RepostCount != 1 {
		t.Errorf("repost count = %d, want 1 after two reposts from the same reposter", feed.Posts[0].RepostCount)
	}
}

// Two different reposters of the same post each count once.
func TestPost_DistinctRepostersEachCountOnce(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "boost me", Tags: []string{"golang"}}, &created)

	bob.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, nil)
	carol.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, nil)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if feed.Posts[0].RepostCount != 2 {
		t.Errorf("repost count = %d, want 2", feed.Posts[0].RepostCount)
	}
}

// A repost for a post this node has never seen is dropped on ingest:
// the counter is bookkeeping for posts we already track, not a standalone
// index.
func TestPost_RepostForAnUnknownPostIsDropped(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Alice reposts something bob never ingested (no shared tag feed
	// would ever have carried it to him). Simulate by signing a kind:6
	// event against an arbitrary unknown target.
	unknownID := strings.Repeat("ab", 32)
	evt := nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      post.KindRepost,
		Content:   `{"id":"` + unknownID + `"}`,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", unknownID}},
	}
	if err := alice.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	if err := net.Publish(context.Background(), evt); err != nil {
		t.Fatalf("publish: %v", err)
	}

	counts, err := bob.store.Reposts().CountForPosts(context.Background(), []string{unknownID})
	if err != nil {
		t.Fatalf("CountForPosts: %v", err)
	}
	if _, present := counts[unknownID]; present {
		t.Errorf("bob ingested a repost for a post he never saw: %v", counts)
	}
}

// Compass engagement: raters change the summary the feed shows.
func TestPost_FeedCarriesCompassAggregatesFromRatings(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "rate me", Tags: []string{"golang"}}, &created)

	mustRate := func(rater string, quality, agreement float64) {
		if err := alice.store.Ratings().Save(context.Background(), repository.Rating{
			PostID: created.Note.ID, RaterPubkey: rater, AuthorPubkey: alice.pubkey(),
			Quality: quality, Agreement: agreement, CreatedAt: 100,
		}); err != nil {
			t.Fatalf("save rating: %v", err)
		}
	}
	mustRate("r1", 1.0, 1.0)
	mustRate("r2", 0.5, -0.5)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	got := feed.Posts[0]
	if got.NumRaters != 2 {
		t.Errorf("NumRaters = %d, want 2", got.NumRaters)
	}
	if got.AvgQuality != 0.75 {
		t.Errorf("AvgQuality = %v, want 0.75", got.AvgQuality)
	}
	if got.AvgAgreement != 0.25 {
		t.Errorf("AvgAgreement = %v, want 0.25", got.AvgAgreement)
	}
}

// A post nobody rated has NumRaters == 0 across the board — "no ratings
// yet" is never confused with "avg quality 0".
func TestPost_FeedDistinguishesZeroRatersFromZeroAverage(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "empty", Tags: []string{"golang"}}, &created)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	got := feed.Posts[0]
	if got.NumRaters != 0 || got.AvgQuality != 0 || got.AvgAgreement != 0 {
		t.Errorf("unrated post = %+v, want all zeros", got)
	}
	if got.RepostCount != 0 || got.RepostedBySelf {
		t.Errorf("unrated post shows repost engagement: %+v", got)
	}
}

// Get returns a single post with its engagement state — refresh-cost is
// the point.
func TestPost_GetReturnsThePostWithEngagement(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "fetch me", Tags: []string{"golang"}}, &created)
	bob.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, nil)

	var got post.GetResponse
	alice.handle(t, "get", post.GetRequest{PostID: created.Note.ID}, &got)
	if got.Post.Note.ID != created.Note.ID {
		t.Errorf("get returned Note.ID = %q, want %q", got.Post.Note.ID, created.Note.ID)
	}
	if got.Post.RepostCount != 1 {
		t.Errorf("get.RepostCount = %d, want 1 (bob's repost)", got.Post.RepostCount)
	}
	if got.Post.RepostedBySelf {
		t.Error("get on alice's post: RepostedBySelf = true, want false")
	}
}

func TestPost_GetOnAnUnknownPostReturnsAnError(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	payload, _ := json.Marshal(post.GetRequest{PostID: strings.Repeat("ff", 32)})
	_, err := alice.engine.Handle(context.Background(), "post", "get", payload)
	if err == nil {
		t.Fatal("Handle(get) on an unknown post id = nil error, want a lookup failure")
	}
}

// A repost target must be a kind:1 post. Anything else — e.g. trying to
// repost a comment — is a request error, matching NIP-18's own
// restriction rather than emitting a wrapper other clients won't
// recognise.
func TestPost_RepostRejectsANonKindOneTarget(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Seed a comment-shaped note directly (kind 1111, NIP-22) so repost
	// can resolve the id without the comment module being involved.
	comment := network.Note{
		ID:      "a-comment",
		Content: "nice post",
		Author:  social.Contact{Node: social.NewNode("someone", "")},
		Kind:    1111,
	}
	if err := alice.store.Notes().Save(context.Background(), comment); err != nil {
		t.Fatalf("seed comment: %v", err)
	}

	payload, _ := json.Marshal(post.RepostRequest{PostID: "a-comment"})
	_, err := alice.engine.Handle(context.Background(), "post", "repost", payload)
	if err == nil {
		t.Fatal("Handle(repost) of a kind:1111 comment = nil error, want a kind restriction failure")
	}
}

// A repost target must have its Raw persisted — a note saved without
// wire bytes can never be embedded in a kind:6 verifiably, and the
// operation must refuse rather than publish an unsigned shell.
func TestPost_RepostRefusesATargetWithoutSignedWireBytes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Seed a note directly with no Raw, simulating a pre-ticket-13 row.
	note := network.Note{
		ID:      "unsigned",
		Content: "old post",
		Author:  social.Contact{Node: social.NewNode("someone", "")},
		Kind:    post.Kind,
	}
	if err := alice.store.Notes().Save(context.Background(), note); err != nil {
		t.Fatalf("seed unsigned note: %v", err)
	}
	payload, _ := json.Marshal(post.RepostRequest{PostID: "unsigned"})
	_, err := alice.engine.Handle(context.Background(), "post", "repost", payload)
	if err == nil {
		t.Fatal("Handle(repost) of a note with no Raw = nil error, want a refusal — the repost would otherwise carry no verifiable original")
	}
}

// ─── discovered-relay feed routing (ticket 20) ─────────────────────────────────

// feedHost is the relayhost pseudo-module the FFI composition root
// registers: it owns the NetworkView/ConnectionManager pair the post
// module resolves when routing a thin tag feed to discovered relays.
type feedHost struct {
	view *network.NetworkView
	conn *network.ConnectionManager
	// backfill is relays-as-trackers ticket 21's on-demand seam: nil in
	// every pre-ticket-21 fixture (every existing caller of feedHost
	// leaves it unset), so Backfill() returning nil and post.go's own
	// nil check is exactly the pre-ticket degrade, unchanged.
	backfill *network.Backfill
}

func (h *feedHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}
func (h *feedHost) View() *network.NetworkView       { return h.view }
func (h *feedHost) Conn() *network.ConnectionManager { return h.conn }
func (h *feedHost) Backfill() *network.Backfill      { return h.backfill }

// scriptedDialer hands every relay the same scripted conn, recording the
// relay IDs it was asked to dial. The recording is mutex-guarded because
// ConnectionManager dials its endpoints concurrently (fanOutEndpoints):
// a bare append from parallel goroutines loses dials to slice races,
// which surfaced as TestPost_ColdTagFallsBackToBootstrapRelays
// intermittently seeing only two of the three bootstrap seeds.
type scriptedDialer struct {
	mu     sync.Mutex
	dialed []string
	conn   *scriptedConn
}

func (d *scriptedDialer) Transport() network.Transport { return network.TransportWSS }
func (d *scriptedDialer) Dial(addr network.Address) (network.Conn, error) {
	d.mu.Lock()
	d.dialed = append(d.dialed, addr.Addr)
	d.mu.Unlock()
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

// newRoutingUser is newUser plus the relayhost pseudo-module wired to a
// fresh view/conn pair whose dialer serves remoteNotes from any queried
// relay — the fixture every ticket-20 routing test builds on.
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

	// The instance the engine provisions: widen-queue flushes must
	// target the SAME object the handlers run on.
	postMod := &post.Post{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn}).HyfaeModule(),
		"post":      postMod.HyfaeModule(),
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

	return &user{id: id, store: store, engine: e, view: view, conn: conn, net: net, post: postMod}, dialer
}

// DiscoveredRelaysForTest installs a discovered-relay set into the view
// the way the topic module does at runtime — the surface ticket 20's
// routing reads.
func (u *user) DiscoveredRelaysForTest(tag string, relays []network.Relay) {
	u.view.SetDiscoveredRelays(tag, relays)
}

// TestPost_FeedWithNoDiscoveredCandidatesIsLocalOnly pins the never-worse
// boundary as it survives the day-zero fallback: when the planner already
// has a relay for the tag (observed tag activity), a feed query consults
// exactly that relay — the bootstrap seeds do not pile on top of a
// non-empty plan.
//
// The pre-fallback assertion (zero dials on a cold tag) encoded ticket
// 20's "exactly as today" stance, which the user's live report overruled: a
// freshly pinned tag must search the network even with no peer signals
// ("unknown users should have benefit of the doubt"). That case moved to
// TestPost_ColdTagFallsBackToBootstrapRelays below.
func TestPost_FeedWithNoDiscoveredCandidatesIsLocalOnly(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "from the relay", Tags: []string{"golang"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// A tag-activity relay exists but no discovered candidate does: the
	// feed consults the observed relay and nothing else.
	alice.view.RecordTagActivity("golang", "wss://active.example")
	alice.view.SetRelayList("someone", []network.Relay{{
		ID:        "wss://active.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://active.example"}},
		Type:      network.RelayOutbox,
	}})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)

	// The widen is a background task now (reads never network): flush
	// the queue, then re-read — the fetched post is in storage by the
	// second read, and the consulted report rides it.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)

	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != "remote-1" {
		t.Fatalf("feed = %+v, want the tag-activity relay's post merged in", feed.Posts)
	}
	for _, dialed := range dialer.dialed {
		if dialed != "wss://active.example" {
			t.Fatalf("dialer was asked to dial %v, want no relay beyond the tag-activity one", dialer.dialed)
		}
	}
	if len(feed.ConsultedRelays) != 1 || feed.ConsultedRelays[0] != "wss://active.example" {
		t.Fatalf("consultedRelays = %v, want exactly the tag-activity relay", feed.ConsultedRelays)
	}
}

// TestPost_ColdTagFallsBackToBootstrapRelays proves the day-zero half of
// the user's report ("when I pin a new tag it's always empty unless me or
// my friends posted something… unknown users should have benefit of the
// doubt"): a tag with no observed activity and no trusted signal still
// asks the network — the empty plan falls back to the bootstrap seeds,
// exactly the treatment Publish already gives an empty plan, and what
// comes back lands in the feed.
func TestPost_ColdTagFallsBackToBootstrapRelays(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "from a bootstrap relay", Tags: []string{"mycology"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// No tag activity, no discovered relay, no followed author: a truly
	// cold tag, the exact shape of a freshly pinned one.
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	// The widen runs as a background task now: flush, then re-read.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != "remote-1" {
		t.Fatalf("feed = %+v, want the bootstrap-relay post merged in", feed.Posts)
	}
	// The expected set is the seed list itself, not a copy of it written down
	// here: membership is measured (cmd/relayprobe, see bootstrap.go) and moves
	// when a host stops answering, and a host name pasted into a feed test turns
	// every re-measurement into a false alarm about the feed. This test broke
	// exactly that way when relay.nostr.band was dropped for not handshaking.
	seeds := make(map[string]bool, len(network.DefaultBootstrapRelays))
	for _, seed := range network.DefaultBootstrapRelays {
		seeds[seed.ID] = true
		if !contains(dialer.dialed, seed.ID) {
			t.Fatalf("dialer was asked to dial %v, want the bootstrap seed %s consulted", dialer.dialed, seed.ID)
		}
	}
	if len(feed.ConsultedRelays) == 0 {
		t.Fatalf("consultedRelays = %v, want the bootstrap seeds reported", feed.ConsultedRelays)
	}
	for _, got := range feed.ConsultedRelays {
		if !seeds[got] {
			t.Fatalf("consultedRelays = %v names %s, and a cold tag has nothing to consult but the seeds", feed.ConsultedRelays, got)
		}
	}
}

// TestPost_ThinTagFeedConsultsDiscoveredRelays proves the routing half of
// topic discovery (ticket 20): a tag feed with nothing locally asks the
// relays adopted from trusted kind:30002 signals (ticket 10's discovered
// surface) — not just the bootstrap seed — and merges what comes back into
// the feed.
func TestPost_ThinTagFeedConsultsDiscoveredRelays(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "from a discovered relay", Tags: []string{"mycology"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// A trusted signal adopted wss://myco.example for the tag — the surface
	// ticket 10's topic module owns and ticket 20's routing reads.
	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	// The widen runs as a background task now: flush, then re-read.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != "remote-1" {
		t.Fatalf("feed = %+v, want the remote post merged in", feed.Posts)
	}
	if !contains(dialer.dialed, "wss://myco.example") {
		t.Fatalf("dialer was asked to dial %v, want the discovered relay", dialer.dialed)
	}
	if len(feed.ConsultedRelays) != 1 || feed.ConsultedRelays[0] != "wss://myco.example" {
		t.Fatalf("consultedRelays = %v, want the discovered relay", feed.ConsultedRelays)
	}
}

// TestPost_ThickLocalFeedSkipsTheNetwork proves the thin gate: when local
// storage already answers the tag feed, no relay is consulted at all —
// discovery routing is a fallback for thin results, not a second opinion
// on every read.
func TestPost_ThickLocalFeedSkipsTheNetwork(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "from a discovered relay", Tags: []string{"mycology"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	alice.handle(t, "create", post.CreateRequest{Content: "local post", Tags: []string{"mycology"}}, nil)
	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	if len(feed.Posts) != 1 || feed.Posts[0].Note.Content != "local post" {
		t.Fatalf("feed = %+v, want the local post only", feed.Posts)
	}
	if len(dialer.dialed) != 0 {
		t.Fatalf("dialer was asked to dial %v, want no dials when local answers", dialer.dialed)
	}
	if len(feed.ConsultedRelays) != 0 {
		t.Fatalf("consultedRelays = %v, want empty", feed.ConsultedRelays)
	}
}

// TestPost_EmptyTagSetWidensEveryMember (code-review fix, round 1):
// an empty multitab set consults the network for EVERY member, not
// just the first — the set's routing decision is the union of its
// members' consulted relays, so a set whose first member is locally
// cold but whose others have content elsewhere still reaches it. The
// pre-fix code consulted tagSet[0] only, the spillover-in-reverse the
// detach rule guards against.
func TestPost_EmptyTagSetWidensEveryMember(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "from go relay", Tags: []string{"golang"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, _ := newRoutingUser(t, net, []network.Note{remote})

	// Two cold members with DIFFERENT discovered relays: mycology
	// reaches wss://myco.example, golang reaches wss://go.example. The
	// union must report both — a first-member-only widen consults
	// wss://myco.example alone and never learns remote-1 exists.
	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})
	alice.DiscoveredRelaysForTest("golang", []network.Relay{{
		ID:        "wss://go.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://go.example"}},
		Type:      network.RelayOutbox,
	}})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"mycology", "golang"}}, &feed)

	// The widen runs as a background task now: flush, then re-read.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"mycology", "golang"}}, &feed)

	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != "remote-1" {
		t.Fatalf("feed = %+v, want the second member's remote post merged in", feed.Posts)
	}
	if !contains(feed.ConsultedRelays, "wss://myco.example") || !contains(feed.ConsultedRelays, "wss://go.example") {
		t.Fatalf("consultedRelays = %v, want the union of both members' relays", feed.ConsultedRelays)
	}
}

// TestPost_EmptyTagSetWidenDeduplicatesSharedRelays: the members' union
// is a set — two members reaching the same relay report it once, so the
// routing observable stays a faithful report of what was asked, not a
// per-member accumulation.
func TestPost_EmptyTagSetWidenDeduplicatesSharedRelays(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "from go relay", Tags: []string{"golang"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, _ := newRoutingUser(t, net, []network.Note{remote})

	shared := []network.Relay{{
		ID:        "wss://go.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://go.example"}},
		Type:      network.RelayOutbox,
	}}
	alice.DiscoveredRelaysForTest("golang", shared)
	alice.DiscoveredRelaysForTest("rust", shared)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"golang", "rust"}}, &feed)

	// The widen runs as a background task now: flush, then re-read.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"golang", "rust"}}, &feed)

	if len(feed.ConsultedRelays) != 1 || feed.ConsultedRelays[0] != "wss://go.example" {
		t.Fatalf("consultedRelays = %v, want the shared relay reported once", feed.ConsultedRelays)
	}
}

// TestPost_StaleTagFeedWidensAgain pins the feed-freeze fix: a cold
// tag's first capped fetch used to be its last — the feed was never
// empty again, the follow-scoped pump delivered no stranger tag
// posts, and the feed stopped loading new ones forever. The widen gate
// is staleness: once the newest local note is older than the window,
// the next read asks the network again and ingests what came since.
func TestPost_StaleTagFeedWidensAgain(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-fresh", Content: "a new post", Tags: []string{"mycology"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// The local tag has content — but all of it older than the
	// staleness window: exactly the frozen-feed state.
	createAtTime(t, alice, "an old post", time.Now().Add(-time.Hour).Unix(), "mycology")

	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	// The widen runs as a background task now: flush, then re-read —
	// the fetched posts land in storage, and the second read merges
	// them and reports the re-consulted relay.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &feed)

	if !contains(dialer.dialed, "wss://myco.example") {
		t.Fatalf("dialer was asked to dial %v, want the discovered relay re-consulted on a stale feed", dialer.dialed)
	}
	found := false
	for _, p := range feed.Posts {
		if p.Note.ID == "remote-fresh" {
			found = true
		}
	}
	if !found {
		t.Fatalf("feed = %+v, want the fresh remote post merged into the stale local feed", feed.Posts)
	}
	if !contains(feed.ConsultedRelays, "wss://myco.example") {
		t.Fatalf("consultedRelays = %v, want the re-widen reported", feed.ConsultedRelays)
	}
}

// TestPost_ForcedWidenOnReopen pins the reopen gesture: a Widen
// request re-consults the relays even when the local feed is FRESH —
// the user re-entering a tag asks for whatever is newest, exactly
// like reloading a page on a centralized platform. The dial-move
// re-requests never set the flag (they cannot reopen the flood), so
// this is the only path past the staleness gate.
func TestPost_ForcedWidenOnReopen(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-newest", Content: "newest yet", Tags: []string{"mycology"}, Kind: post.Kind}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// A FRESH local post: inside the staleness window, so without the
	// flag this feed would never consult anyone (ThickLocalFeedSkips
	// pins exactly that).
	createAtTime(t, alice, "a fresh local post", time.Now().Unix(), "mycology")

	alice.DiscoveredRelaysForTest("mycology", []network.Relay{{
		ID:        "wss://myco.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://myco.example"}},
		Type:      network.RelayTemp,
	}})

	// Without the flag: no dial (the fresh-feed contract).
	var plain post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &plain)
	if len(dialer.dialed) != 0 {
		t.Fatalf("dialer was asked to dial %v, want no dials on a fresh feed without the widen flag", dialer.dialed)
	}

	// With the flag: the widen enqueues (reads never network, ticket
	// 13 — the flag forces the ask past the staleness gate, it does
	// not bring the network into the read). The test's synchronous
	// handle drains the AfterFunc(0) task before returning, so the
	// dialer records the consult by the time the read answers — the
	// shape to pin is the MERGE: the flag's consult lands, the next
	// read carries the newest remote post.
	var reopened post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology", Widen: true}, &reopened)
	alice.post.TestFlushQueuedWiden()
	if !contains(dialer.dialed, "wss://myco.example") {
		t.Fatalf("dialer was asked to dial %v, want the discovered relay consulted by the enqueued widen", dialer.dialed)
	}
	var merged post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "mycology"}, &merged)
	found := false
	for _, p := range merged.Posts {
		if p.Note.ID == "remote-newest" {
			found = true
		}
	}
	if !found {
		t.Fatalf("feed = %+v, want the newest remote post merged in on reopen", merged.Posts)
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

// TestPost_AuthorShelfOlderCursorKeepsSameSecondPosts exercises the public
// post.feed read a Shelf uses to reveal another held page. The cursor is
// returned by the read rather than calculated by the client from a timestamp
// alone: posts sharing a second must be ordered by event ID as well.
func TestPost_AuthorShelfOlderCursorKeepsSameSecondPosts(t *testing.T) {
	alice := newUser(t, &enginetest.FakeNetwork{})
	author := social.Contact{Node: social.NewNode(alice.pubkey(), "")}
	for _, note := range []network.Note{
		{ID: "same-b", Kind: post.Kind, Timestamp: time.Unix(200, 0), Author: author, Tags: []string{"kept"}},
		{ID: "same-a", Kind: post.Kind, Timestamp: time.Unix(200, 0), Author: author, Tags: []string{"kept"}},
		{ID: "older", Kind: post.Kind, Timestamp: time.Unix(100, 0), Author: author, Tags: []string{"kept"}},
		{ID: "other-tag", Kind: post.Kind, Timestamp: time.Unix(500, 0), Author: author, Tags: []string{"other"}},
		{ID: "comment", Kind: network.KindComment, Timestamp: time.Unix(400, 0), Author: author, Tags: []string{"kept"}},
	} {
		if err := alice.store.Notes().Save(context.Background(), note); err != nil {
			t.Fatalf("save %s: %v", note.ID, err)
		}
	}

	var first post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Authors: []string{alice.pubkey()}, Tag: "kept", Limit: 2, IncludeRead: true,
	}, &first)
	if len(first.Posts) != 2 || first.Posts[0].Note.ID != "same-b" || first.Posts[1].Note.ID != "same-a" {
		t.Fatalf("first held page = %+v, want the timestamp/event-ID-ordered same-second posts", first.Posts)
	}
	if !first.HasMore || first.NextCursor == nil {
		t.Fatalf("first page hasMore=%v nextCursor=%+v, want a cursor for the held older post", first.HasMore, first.NextCursor)
	}
	if first.NextCursor.CreatedAt != 200 || first.NextCursor.EventID != "same-a" {
		t.Fatalf("cursor = %+v, want the full boundary of same-a at second 200", first.NextCursor)
	}

	var second post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Authors: []string{alice.pubkey()}, Tag: "kept", Limit: 2, IncludeRead: true,
		Before: first.NextCursor,
	}, &second)
	if len(second.Posts) != 1 || second.Posts[0].Note.ID != "older" {
		t.Fatalf("older page = %+v, want only the held older post without losing or repeating a same-second row", second.Posts)
	}
	if second.HasMore || second.NextCursor != nil {
		t.Fatalf("older page hasMore=%v nextCursor=%+v, want no fictitious further held page", second.HasMore, second.NextCursor)
	}
}

// TestPost_AuthorShelfCursorIncludesAlreadyReadPosts keeps the public Shelf
// page contract independent of the personalized unread-first follow feed.
func TestPost_AuthorShelfCursorIncludesAlreadyReadPosts(t *testing.T) {
	alice := newUser(t, &enginetest.FakeNetwork{})
	base := timeNow() - 3600
	for i := 0; i < 30; i++ {
		seedPost(t, alice, fmt.Sprintf("post-%02d", i), alice.pubkey(), base+int64(i), "kept")
	}
	for i := 15; i < 30; i++ {
		reportRead(t, alice, fmt.Sprintf("post-%02d", i))
	}
	// A hot oldest post would otherwise jump into the first page, ahead of
	// newer posts whose timestamps are then on the wrong side of its cursor.
	for i := 0; i < 2; i++ {
		reply := network.Note{
			ID: fmt.Sprintf("hot-reply-%d", i), Kind: network.KindComment,
			Timestamp: time.Unix(base+100, 0), Author: social.Contact{Node: social.NewNode("reader", "")},
			ReplyTo: &network.NoteRef{ID: "post-00", Root: "post-00"},
		}
		if err := alice.store.Notes().Save(context.Background(), reply); err != nil {
			t.Fatalf("save hot reply: %v", err)
		}
	}

	var first post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Authors: []string{alice.pubkey()}, Limit: 15, IncludeRead: true,
	}, &first)
	if len(first.Posts) != 15 || first.Posts[0].Note.ID != "post-29" || first.Posts[14].Note.ID != "post-15" {
		t.Fatalf("first Shelf page = %+v, want the newest 15 posts in chronological order", first.Posts)
	}
	if !first.HasMore || first.NextCursor == nil || first.NextCursor.EventID != "post-15" {
		t.Fatalf("first page hasMore=%v cursor=%+v, want an older-page boundary after post-15", first.HasMore, first.NextCursor)
	}

	var second post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Authors: []string{alice.pubkey()}, Limit: 15, IncludeRead: true, Before: first.NextCursor,
	}, &second)
	if len(second.Posts) != 15 || second.Posts[0].Note.ID != "post-14" || second.Posts[14].Note.ID != "post-00" {
		t.Fatalf("second Shelf page = %+v, want the remaining 15 older posts without skipping read rows", second.Posts)
	}
	if second.HasMore || second.NextCursor != nil {
		t.Fatalf("second page hasMore=%v cursor=%+v, want the end of held history", second.HasMore, second.NextCursor)
	}
}

// (ticket 25): authors limits the feed to posts by the followed set,
// tag still intersects when present, comments stay out (kind-scoped),
// and an empty authors list is no filter at all — the pre-ticket-25
// tag feed byte for byte.
func TestPost_FeedFiltersByAuthors(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	alice.handle(t, "create", post.CreateRequest{Content: "alice's tagged post", Tags: []string{"myco"}}, nil)
	bob.handle(t, "create", post.CreateRequest{Content: "bob's tagged post", Tags: []string{"myco"}}, nil)
	bob.handle(t, "create", post.CreateRequest{Content: "bob's other post", Tags: []string{"offtopic"}}, nil)
	carol.handle(t, "create", post.CreateRequest{Content: "carol's post", Tags: []string{"offtopic"}}, nil)

	// Follows bob and carol: their three posts, not alice's own.
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{bob.pubkey(), carol.pubkey()}}, &feed)
	if len(feed.Posts) != 3 {
		t.Fatalf("feed = %d posts, want bob's two and carol's one", len(feed.Posts))
	}
	contents := map[string]bool{}
	for _, p := range feed.Posts {
		contents[p.Note.Content] = true
	}
	for _, want := range []string{"bob's tagged post", "bob's other post", "carol's post"} {
		if !contents[want] {
			t.Fatalf("feed contents = %v, missing %q", contents, want)
		}
	}
	if contents["alice's tagged post"] {
		t.Fatalf("feed contents = %v, alice's own post must not surface in the follow feed", contents)
	}

	// Follows only bob: his two posts, neither carol's nor alice's.
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{bob.pubkey()}}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("feed = %d posts, want bob's two", len(feed.Posts))
	}
	for _, p := range feed.Posts {
		if p.Note.Content == "carol's post" || p.Note.Content == "alice's tagged post" {
			t.Fatalf("feed = %+v, non-bob post surfaced", feed.Posts)
		}
	}

	// Tag intersects with the author set: bob's tagged post only.
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{bob.pubkey()}, Tag: "myco"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.Content != "bob's tagged post" {
		t.Fatalf("tag+authors feed = %+v, want bob's tagged post only", feed.Posts)
	}

	// Empty authors: no filter — the ordinary tag feed, both tagged
	// posts regardless of who authored them.
	alice.handle(t, "feed", post.FeedRequest{Tag: "myco"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("tag-only feed = %d posts, want both tagged posts (alice's and bob's)", len(feed.Posts))
	}
}

func TestPost_AttachContextThenReadItBack(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a post with context", Tags: []string{"golang"}}, &created)

	// The context target is a wiki revision alice holds; the post module
	// does not own wiki, so seed the revision through the store directly.
	rev := repository.WikiRevision{
		ID: "rev-1", DTag: "golang-basics", Title: "Golang Basics",
		Content: "the article body", AuthorPubkey: alice.pubkey(), CreatedAt: 1000,
	}
	if err := alice.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("save revision: %v", err)
	}

	var attached post.AttachContextResponse
	alice.handle(t, "attachContext", post.AttachContextRequest{
		PostID: created.Note.ID, AuthorPubkey: alice.pubkey(), DTag: rev.DTag, RevisionID: rev.ID,
	}, &attached)
	if !attached.Attached {
		t.Fatal("attachContext reported not attached")
	}

	var got post.GetContextResponse
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 1 {
		t.Fatalf("contexts = %+v, want the one attachment", got.Contexts)
	}
	c := got.Contexts[0]
	if c.Context.DTag != rev.DTag || c.Context.RevisionID != rev.ID {
		t.Fatalf("context = %+v, want the attached revision", c.Context)
	}
	if c.Context.Revision == nil || c.Context.Revision.Content != "the article body" {
		t.Fatalf("joined revision = %+v, want the stored one", c.Context.Revision)
	}
	if c.Context.AttacherPubkey != alice.pubkey() {
		t.Fatalf("attacher = %s, want alice", c.Context.AttacherPubkey)
	}
}

// Attaching context to a post the caller's node does not hold must fail:
// the reference's post endpoint has to exist locally, orphans come only
// from backfill ordering.
func TestPost_AttachContextRejectsAnUnknownPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "alice's post", Tags: []string{"golang"}}, &created)

	rev := repository.WikiRevision{
		ID: "rev-1", DTag: "golang-basics", Title: "Golang Basics",
		Content: "the article body", AuthorPubkey: bob.pubkey(), CreatedAt: 1000,
	}
	if err := bob.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("save revision: %v", err)
	}

	payload, _ := json.Marshal(post.AttachContextRequest{
		PostID: created.Note.ID, AuthorPubkey: alice.pubkey(), DTag: rev.DTag, RevisionID: rev.ID,
	})
	if _, err := bob.engine.Handle(context.Background(), "post", "attachContext", payload); err == nil {
		t.Fatal("bob attaching context naming a revision he does not hold should fail")
	}

	var got post.GetContextResponse
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 0 {
		t.Fatalf("contexts after refused attach = %+v, want empty", got.Contexts)
	}
}

// TestPost_AttachedContextFederates (ADR 0035): an attachment is a
// signed kind:30007 event, so a post's readers meet the checks other
// people attached. Before federation the row never left the attacher's
// node — factcheck2 measured a claim post with 22 exposures and zero
// visible attachments for exactly this reason.
func TestPost_AttachedContextFederates(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "grains are modern poison", Tags: []string{"health"}}, &created)

	// bob's own article, held on bob's node; alice's post reached bob's
	// node with the kind:1 federation the posts subscription already
	// does, so bob can attach to it.
	rev := repository.WikiRevision{
		ID: "rev-1", DTag: "grains", Title: "Grains", Content: "the evidence",
		AuthorPubkey: bob.pubkey(), CreatedAt: 1000,
	}
	if err := bob.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("save revision: %v", err)
	}

	var attached post.AttachContextResponse
	bob.handle(t, "attachContext", post.AttachContextRequest{
		PostID: created.Note.ID, AuthorPubkey: bob.pubkey(), DTag: rev.DTag, RevisionID: rev.ID,
	}, &attached)
	if !attached.Attached || !attached.Published {
		t.Fatalf("attachContext = %+v, want attached and published", attached)
	}

	// The post author's node ingested the event: alice's read shows
	// bob's attachment, attributed to bob.
	var got post.GetContextResponse
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 1 || got.Contexts[0].Context.AttacherPubkey != bob.pubkey() {
		t.Fatalf("alice's contexts = %+v, want bob's one federated attachment", got.Contexts)
	}

	// And on bob's own node exactly one row stands: his own echo meets
	// the attached_at guard and changes nothing, the community-note
	// echo shape.
	var bobGot post.GetContextResponse
	bob.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &bobGot)
	if len(bobGot.Contexts) != 1 {
		t.Fatalf("attacher's own contexts = %+v, want exactly one", bobGot.Contexts)
	}
}

// TestPost_AttachedContextCollapsesToOneCardPerArticle: the same
// article attached from two nodes reaches the reader as two attacher
// rows (federation, ADR 0035) and renders as one card — through the
// attacher this reader trusts more.
func TestPost_AttachedContextCollapsesToOneCardPerArticle(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net) // post author
	bob := newUser(t, net)   // article author and first attacher
	carol := newUser(t, net) // second attacher
	dave := newUser(t, net)  // the scored viewer

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a crowded claim", Tags: []string{"health"}}, &created)

	rev := repository.WikiRevision{
		ID: "rev-1", DTag: "grains", Title: "Grains", Content: "the evidence",
		AuthorPubkey: bob.pubkey(), CreatedAt: 1000,
	}
	for _, u := range []*user{bob, carol, dave} {
		if err := u.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
			t.Fatalf("save revision: %v", err)
		}
	}
	for _, u := range []*user{bob, carol} {
		var attached post.AttachContextResponse
		u.handle(t, "attachContext", post.AttachContextRequest{
			PostID: created.Note.ID, AuthorPubkey: bob.pubkey(), DTag: rev.DTag, RevisionID: rev.ID,
		}, &attached)
		if !attached.Attached || !attached.Published {
			t.Fatalf("attachContext = %+v, want attached and published", attached)
		}
	}

	ctx := context.Background()
	if err := dave.store.WoT().SaveSelfRating(ctx, "", carol.pubkey(), wot.FromLean(0.8, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save trust carol: %v", err)
	}
	if err := dave.store.WoT().SaveSelfRating(ctx, "", bob.pubkey(), wot.FromLean(0.2, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save trust bob: %v", err)
	}

	var got post.GetContextResponse
	dave.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 1 {
		t.Fatalf("contexts = %+v, want the same-article rows collapsed into one", got.Contexts)
	}
	if got.Contexts[0].Context.AttacherPubkey != carol.pubkey() {
		t.Fatalf("attacher = %s, want carol (the more trusted recommendation)", got.Contexts[0].Context.AttacherPubkey)
	}
}

// TestPost_AttachedContextIngestDropsForgedTriple: an attachment event
// naming a revision the ingesting node holds, but under an article
// that revision does not belong to, is a forged card label and never
// becomes a row. (A naming of a not-yet-held revision stays storable —
// backfill ordering — and degrades to the cardless reference the read
// join already renders.)
func TestPost_AttachedContextIngestDropsForgedTriple(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a post worth mislabeling", Tags: []string{"health"}}, &created)

	rev := repository.WikiRevision{
		ID: "rev-1", DTag: "grains", Title: "Grains", Content: "the evidence",
		AuthorPubkey: bob.pubkey(), CreatedAt: 1000,
	}
	if err := alice.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("save revision: %v", err)
	}

	forged := nostr.Event{
		PubKey: carol.pubkey(), Kind: post.KindContextAttach, CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"d", created.Note.ID},
			{"e", created.Note.ID},
			{"context", "rev-1", alice.pubkey(), "stolen-identity"},
			{"p", alice.pubkey()},
		},
	}
	if err := carol.id.Signer.Sign(&forged); err != nil {
		t.Fatalf("sign forged attachment: %v", err)
	}
	if err := net.Publish(context.Background(), forged); err != nil {
		t.Fatalf("publish forged attachment: %v", err)
	}

	var got post.GetContextResponse
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 0 {
		t.Fatalf("contexts = %+v, want the forged attachment dropped at ingestion", got.Contexts)
	}
}

// TestPost_TagCountsCensusAndPrefixFilter proves the tag census
// (ui-rework ticket 10): most-used-first ordering, kind scoping (a
// comment carrying its root's tags does not inflate the count), and
// the prefix filter the tag browser's search box sends.
func TestPost_TagCountsCensusAndPrefixFilter(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var first post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a", Tags: []string{"golang", "nostr"}}, &first)
	var second post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "b", Tags: []string{"golang"}}, &second)

	// A comment on the first post carries its root's tags (rating
	// credit, ADR 0008) but must not count toward the census.
	alice.handleModule(t, "comment", "create", comment.CreateRequest{RootID: first.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "c"}, nil)

	var counts post.TagCountsResponse
	alice.handle(t, "tagCounts", post.TagCountsRequest{}, &counts)
	if len(counts.Tags) != 2 {
		t.Fatalf("census = %+v, want 2 tags", counts.Tags)
	}
	if counts.Tags[0].Tag != "golang" || counts.Tags[0].Count != 2 {
		t.Fatalf("census[0] = %+v, want golang x2 (most used first)", counts.Tags[0])
	}
	if counts.Tags[1].Tag != "nostr" || counts.Tags[1].Count != 1 {
		t.Fatalf("census[1] = %+v, want nostr x1", counts.Tags[1])
	}

	alice.handle(t, "tagCounts", post.TagCountsRequest{Prefix: "go"}, &counts)
	if len(counts.Tags) != 1 || counts.Tags[0].Tag != "golang" {
		t.Fatalf("prefix census = %+v, want golang only", counts.Tags)
	}
}

// TestPost_TrendingTagsWindowKindScopeAndLimit proves the trending
// read (feed tailoring): the recency window drops older held posts,
// kind scoping keeps a comment's copied root tags out of the count,
// the discovery ring stays excluded, and the row cap holds. The
// windowed count is a LOCAL truth over held posts — this test pins
// exactly that contract.
func TestPost_TrendingTagsWindowKindScopeAndLimit(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Two fresh golang posts and one fresh nostr post (create stamps
	// nostr.Now(), always inside any sane window).
	var first post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a", Tags: []string{"golang"}}, &first)
	alice.handle(t, "create", post.CreateRequest{Content: "b", Tags: []string{"golang", "nostr"}}, &first)

	// A comment on the first post carries its root's tags (rating
	// credit) but must not count toward trending.
	alice.handleModule(t, "comment", "create", comment.CreateRequest{RootID: first.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "c"}, nil)

	// An old golang post (100h back, outside the 48h default window)
	// held by this node — trending must drop it while the all-time
	// census still counts it.
	old := network.NoteFromEvent(func() nostr.Event {
		evt := nostr.Event{
			ID: "trending-old", PubKey: alice.pubkey(), Kind: post.Kind,
			Content: "old", CreatedAt: nostr.Timestamp(time.Now().Add(-100 * time.Hour).Unix()),
		}
		evt.Tags = nostr.Tags{{"t", "golang"}}
		return evt
	}())
	if err := alice.store.Notes().Save(context.Background(), old); err != nil {
		t.Fatalf("save old note: %v", err)
	}

	// A stranger's tagged sample into the discovery ring — excluded
	// like every ordinary feed excludes it.
	strangerTagged := network.NoteFromEvent(func() nostr.Event {
		evt := nostr.Event{
			ID: "trending-ring", PubKey: "stranger-key", Kind: post.Kind,
			Content: "ring", CreatedAt: nostr.Now(),
		}
		evt.Tags = nostr.Tags{{"t", "golang"}}
		return evt
	}())
	if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), strangerTagged); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}

	// Default window: golang x1 and nostr x1 — the census is
	// AUTHOR-DIVERSE now (the xvd-stat fix): two posts under golang by
	// the same author count as one VOICE, because a tag is only as
	// trending as the number of different people talking in it. The
	// old post and the ring's sample are still excluded.
	var trending post.TrendingTagsResponse
	alice.handle(t, "trendingTags", post.TrendingTagsRequest{}, &trending)
	if len(trending.Tags) != 2 {
		t.Fatalf("trending = %+v, want 2 tags (old post and ring sample excluded)", trending.Tags)
	}
	if trending.Tags[0].Tag != "golang" || trending.Tags[0].Count != 1 {
		t.Fatalf("trending[0] = %+v, want golang x1 (one voice: both posts are alice's)", trending.Tags[0])
	}
	if trending.Tags[1].Tag != "nostr" || trending.Tags[1].Count != 1 {
		t.Fatalf("trending[1] = %+v, want nostr x1", trending.Tags[1])
	}

	// A wider window reaches the old post: golang x1 — still one voice
	// (the old post is alice's too; a diverse count never grows with
	// one author's volume, only with a second author joining).
	alice.handle(t, "trendingTags", post.TrendingTagsRequest{WindowHours: 200}, &trending)
	if len(trending.Tags) != 2 || trending.Tags[0].Tag != "golang" || trending.Tags[0].Count != 1 {
		t.Fatalf("wide-window trending = %+v, want golang x1 (one voice)", trending.Tags)
	}

	// The row cap: one row keeps only the busiest tag.
	alice.handle(t, "trendingTags", post.TrendingTagsRequest{Limit: 1}, &trending)
	if len(trending.Tags) != 1 || trending.Tags[0].Tag != "golang" {
		t.Fatalf("capped trending = %+v, want only golang", trending.Tags)
	}

	// The census is untouched by the window: golang still x3 there.
	var census post.TagCountsResponse
	alice.handle(t, "tagCounts", post.TagCountsRequest{}, &census)
	if len(census.Tags) != 2 || census.Tags[0].Tag != "golang" || census.Tags[0].Count != 3 {
		t.Fatalf("census after trending = %+v, want golang x3 (all-time)", census.Tags)
	}
}

// TestPost_DiscoveryFeedPagesTheRingAndOrdinaryFeedsExcludeIt proves
// the discovery ring's read side (implicit-endorsement ticket 05): the
// discoveryFeed op returns the flagged rows newest first with the
// engagement readouts an ordinary card renders, and every ordinary
// feed path (all, tag, author) excludes the flagged rows — the spec's
// "never silently mixed" (Q21).
func TestPost_DiscoveryFeedPagesTheRingAndOrdinaryFeedsExcludeIt(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// An ordinary post by alice (tagged, so both the tag feed and the
	// all feed can be checked against the ring's rows).
	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ordinary", Tags: []string{"golang", "sweeptag"}}, &created)

	// Two stranger posts into the ring, directly through the repo (the
	// sub's ingest is transport glue tested at the FFI root; the
	// module's contract is only the read side). Tagged with the same
	// tag the ordinary post carries — the exclusion assertion reads a
	// scoped feed and must see the ordinary row but never a ring row.
	strangers := make([]network.Note, 2)
	for i := range strangers {
		id, err := identity.Generate()
		if err != nil {
			t.Fatalf("identity.Generate: %v", err)
		}
		evt := nostr.Event{
			ID: fmt.Sprintf("discovery-%d", i), PubKey: id.Signer.Pubkey(),
			Kind: post.Kind, Content: fmt.Sprintf("stranger post %d", i),
			CreatedAt: nostr.Now() + nostr.Timestamp(i),
			Tags:      nostr.Tags{{"t", "sweeptag"}},
		}
		strangers[i] = network.NoteFromEvent(evt)
		if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), strangers[i]); err != nil {
			t.Fatalf("SaveDiscoveryNote: %v", err)
		}
	}

	var disc post.FeedResponse
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{}, &disc)
	if len(disc.Posts) != 2 {
		t.Fatalf("discoveryFeed returned %d posts, want the ring's 2", len(disc.Posts))
	}
	// Newest first.
	if disc.Posts[0].Note.ID != strangers[1].ID || disc.Posts[1].Note.ID != strangers[0].ID {
		t.Fatalf("discoveryFeed order = [%s, %s], want newest first", disc.Posts[0].Note.ID, disc.Posts[1].Note.ID)
	}
	// Ordinary feeds exclude the ring: the all feed shows only
	// alice's ordinary post.
	var all post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "sweeptag"}, &all)
	if len(all.Posts) != 1 || all.Posts[0].Note.ID != created.Note.ID {
		ids := make([]string, 0, len(all.Posts))
		for _, p := range all.Posts {
			ids = append(ids, p.Note.ID)
		}
		t.Fatalf("all feed = %v, want only the ordinary post (never silently mixed)", ids)
	}

	// The census excludes the ring too (a stranger's tagged sample is
	// not held-post count).
	strangerTagged := network.NoteFromEvent(func() nostr.Event {
		evt := nostr.Event{ID: "discovery-tagged", PubKey: "stranger-key", Kind: post.Kind,
			Content: "tagged stranger", CreatedAt: nostr.Now()}
		evt.Tags = nostr.Tags{{"t", "golang"}}
		return evt
	}())
	if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), strangerTagged); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}
	var counts post.TagCountsResponse
	alice.handle(t, "tagCounts", post.TagCountsRequest{}, &counts)
	for _, c := range counts.Tags {
		if c.Tag == "golang" && c.Count != 1 {
			t.Fatalf("golang census = %d, want 1 (discovery rows never count)", c.Count)
		}
	}

	// The author path INCLUDES the ring (user report against ticket
	// 05's original exclusion): clicking a Discovery card's author opens
	// their profile, and an empty posts section there reads as "this
	// person has nothing" — worse than showing the sampled posts. The
	// author-scoped read is exactly the one deliberately-opened place
	// stranger rows may show; the timeline reads above stay excluded.
	var authorFeed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{"stranger-key"}}, &authorFeed)
	if len(authorFeed.Posts) == 0 {
		t.Fatalf("author feed for a stranger = 0 posts, want their sampled ring rows (a Discovery author's profile must show their posts)")
	}

	// The unfiltered list excludes the ring too: that read backs
	// repobridge's Snapshot (the content this node offers peers via
	// Fulfiller and gap-detects against via Backfill), and the
	// retention settings readout — a ring row in either would offer a
	// stranger's post as our content or count the sample as cache.
	listed, err := alice.store.Notes().List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, n := range listed {
		if n.ID != created.Note.ID {
			t.Fatalf("unfiltered List contains %s, want only the ordinary post (ring rows never reach Snapshot)", n.ID)
		}
	}
}

// TestPost_DiscoveryFeedHonorsLimitAndCeiling proves the pagination
// contract: an omitted limit answers one default page (DefaultFeedLimit),
// never the whole ring.
func TestPost_DiscoveryFeedHonorsLimitAndCeiling(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	for i := range post.DefaultFeedLimit + 10 {
		evt := nostr.Event{
			ID: fmt.Sprintf("d-%d", i), PubKey: "stranger-key", Kind: post.Kind,
			Content: fmt.Sprintf("post %d", i), CreatedAt: nostr.Now() + nostr.Timestamp(i),
		}
		if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), network.NoteFromEvent(evt)); err != nil {
			t.Fatalf("SaveDiscoveryNote: %v", err)
		}
	}

	var disc post.FeedResponse
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{}, &disc)
	if len(disc.Posts) != post.DefaultFeedLimit {
		t.Fatalf("discoveryFeed(no limit) = %d posts, want the default page %d", len(disc.Posts), post.DefaultFeedLimit)
	}
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{Limit: 3}, &disc)
	if len(disc.Posts) != 3 {
		t.Fatalf("discoveryFeed(limit 3) = %d posts, want 3", len(disc.Posts))
	}
}

// TestPost_DiscoveryFeedPagesByOffset proves the scroll cursor: offset
// walks the newest-first ring toward older posts without overlap, and a
// past-the-end offset answers the empty page the frontend reads as "no
// more to load" (the user's report: "when I scroll down it's not updated
// with new posts" — a head-only page meant the scroll could never reach
// past the first fetch).
func TestPost_DiscoveryFeedPagesByOffset(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	for i := range 7 {
		evt := nostr.Event{
			ID: fmt.Sprintf("page-%d", i), PubKey: "stranger-key", Kind: post.Kind,
			Content: fmt.Sprintf("post %d", i), CreatedAt: nostr.Now() + nostr.Timestamp(i),
		}
		if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), network.NoteFromEvent(evt)); err != nil {
			t.Fatalf("SaveDiscoveryNote: %v", err)
		}
	}

	// Pages of three walking the ring: all seven posts, no post
	// repeated — the third page is short (one left), which is the
	// exhausted signal the frontend reads.
	seen := map[string]bool{}
	want := []int{3, 3, 1}
	for page, n := range want {
		var disc post.FeedResponse
		alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{Limit: 3, Offset: page * 3}, &disc)
		if len(disc.Posts) != n {
			t.Fatalf("discoveryFeed(offset %d) = %d posts, want %d", page*3, len(disc.Posts), n)
		}
		for _, p := range disc.Posts {
			if seen[p.Note.ID] {
				t.Fatalf("post %s repeated across pages", p.Note.ID)
			}
			seen[p.Note.ID] = true
		}
	}
	if len(seen) != 7 {
		t.Fatalf("pages covered %d distinct posts, want all 7", len(seen))
	}

	// Past the end: the empty page, not an error.
	var disc post.FeedResponse
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{Limit: 3, Offset: 7}, &disc)
	if len(disc.Posts) != 0 {
		t.Fatalf("discoveryFeed(offset 7) = %d posts, want 0 (past the end of the ring)", len(disc.Posts))
	}
}

// TestPost_RingTrimKeepsNewestAndFollowFlipPromotes proves the ring's
// lifetime rules (spec Q20): the trim keeps the newest rows oldest
// dropped with no protection, and ClearDiscoveryForAuthor is the follow
// flip — the rows stay, the ring stops owning them, and the ordinary
// feeds surface them.
func TestPost_RingTrimKeepsNewestAndFollowFlipPromotes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	for i := range 5 {
		evt := nostr.Event{
			ID: fmt.Sprintf("trim-%d", i), PubKey: "stranger-key", Kind: post.Kind,
			Content: fmt.Sprintf("post %d", i), CreatedAt: nostr.Now() + nostr.Timestamp(i),
			Tags: nostr.Tags{{"t", "sweeptag"}},
		}
		if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), network.NoteFromEvent(evt)); err != nil {
			t.Fatalf("SaveDiscoveryNote: %v", err)
		}
	}
	if removed, err := alice.store.Notes().TrimDiscoveryRing(context.Background(), 3); err != nil || removed != 2 {
		t.Fatalf("TrimDiscoveryRing(3) = (%d, %v), want (2, nil)", removed, err)
	}
	var disc post.FeedResponse
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{}, &disc)
	if len(disc.Posts) != 3 {
		t.Fatalf("ring after trim = %d posts, want 3 newest", len(disc.Posts))
	}

	// The follow flip: promote the kept rows and read them from the
	// ordinary all feed.
	if n, err := alice.store.Notes().ClearDiscoveryForAuthor(context.Background(), "stranger-key"); err != nil || n != 3 {
		t.Fatalf("ClearDiscoveryForAuthor = (%d, %v), want (3, nil)", n, err)
	}
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{}, &disc)
	if len(disc.Posts) != 0 {
		t.Fatalf("ring after follow flip = %d posts, want 0 (unflagged rows leave the ring)", len(disc.Posts))
	}
	var all post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "sweeptag"}, &all)
	if len(all.Posts) != 3 {
		t.Fatalf("sweeptag feed after follow flip = %d posts, want the 3 promoted stranger posts", len(all.Posts))
	}
}

// TestPost_DiscoverySaveNeverFlagsAnOrdinaryRow is the third
// self-review fix (found reviewing the upsert clauses): a stranger's
// post can already exist as an ordinary row — a followed friend's
// kind:6 repost materializes the embedded original through Save, and
// the pump's dedup map never saw that id (it entered storage through
// the engine, not a sub reader). SaveDiscoveryNote's ON CONFLICT used
// to force discovered = 1, pulling the friend's reposted target out
// of the ordinary feeds and under the ring trim. The upsert now only
// touches rows that are already ring rows.
func TestPost_DiscoverySaveNeverFlagsAnOrdinaryRow(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// The friend's reposted target: an ordinary row by a stranger,
	// stored through the ordinary path (exactly the materialized
	// embedded original in rating/endorsements.go).
	evt := nostr.Event{
		ID: "embedded-original", PubKey: "stranger-key", Kind: post.Kind,
		Content: "reposted by a friend", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"t", "sweeptag"}},
	}
	ordinary := network.NoteFromEvent(evt)
	if err := alice.store.Notes().Save(context.Background(), ordinary); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// The discovery sub later samples the same id.
	if err := alice.store.Notes().SaveDiscoveryNote(context.Background(), ordinary); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}

	// The row stays ordinary: the all feed still shows it, the ring
	// stays empty.
	var all post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "sweeptag"}, &all)
	if len(all.Posts) != 1 || all.Posts[0].Note.ID != "embedded-original" {
		ids := make([]string, 0, len(all.Posts))
		for _, p := range all.Posts {
			ids = append(ids, p.Note.ID)
		}
		t.Fatalf("all feed after the ring sampled an ordinary row = %v, want the ordinary post", ids)
	}
	var disc post.FeedResponse
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{}, &disc)
	if len(disc.Posts) != 0 {
		t.Fatalf("ring after sampling an ordinary row = %d posts, want 0 (an ordinary row never joins the ring)", len(disc.Posts))
	}
}

// TestPost_FeedCarriesAuthorTrustPerTag (trust-surfacing ticket 01):
// the per-tag author-trust read the tag chips and the feed filter's
// trust axis consume. Rating an author under one tag surfaces trust in
// that tag only — absent, never zero, for tags never rated; and the
// same author's other posts carry it too (the reported symptom: only
// the rated post's own aggregate ever changed on screen).
func TestPost_FeedCarriesAuthorTrustPerTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var golangPost, rustPost, unratedPost post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "go things", Tags: []string{"golang", "nostr"}}, &golangPost)
	alice.handle(t, "create", post.CreateRequest{Content: "rust things", Tags: []string{"rust"}}, &rustPost)
	alice.handle(t, "create", post.CreateRequest{Content: "something else", Tags: []string{"unrated"}}, &unratedPost)

	// Bob rates the golang post at quality 0.8: directional evidence
	// {r: 0.6, w: 0} for alice under golang and nostr. Its projection
	// is P = 1.6/2.6 = 8/13; neutral quality no longer adds two-sided
	// certainty (ADR 0039).
	bob.handleModule(t, "rating", "rate", rating.RateRequest{
		PostID: golangPost.Note.ID, Quality: 0.8}, nil)
	bob.handleModule(t, "rating", "rate", rating.RateRequest{
		PostID: rustPost.Note.ID, Quality: 0.8}, nil)

	// AuthorTrust is the *viewer's* trust in the author, so the feed
	// read happens on bob's engine (alice's own view of herself is
	// unrated by definition — self-rating is a separate mechanism).
	wantTrust := wot.FromLean(0.8, 1).P()
	var feed post.FeedResponse
	bob.handle(t, "feed", post.FeedRequest{Tags: []string{"golang", "rust", "unrated"}}, &feed)
	if len(feed.Posts) != 3 {
		t.Fatalf("feed = %d posts, want all three", len(feed.Posts))
	}
	for _, p := range feed.Posts {
		switch p.Note.ID {
		case golangPost.Note.ID:
			if len(p.AuthorTrust) != 2 ||
				math.Abs(p.AuthorTrust["golang"]-wantTrust) > 1e-9 || math.Abs(p.AuthorTrust["nostr"]-wantTrust) > 1e-9 {
				t.Fatalf("golang post AuthorTrust = %v, want both tags at P=8/13 (every tag carries the one 0.8 rating)", p.AuthorTrust)
			}
		case rustPost.Note.ID:
			// Disjoint tag sets on two rated posts exercise both memo
			// orders: whichever comes first must not hide the other's tag.
			if len(p.AuthorTrust) != 1 || math.Abs(p.AuthorTrust["rust"]-wantTrust) > 1e-9 {
				t.Fatalf("rust post AuthorTrust = %v, want rust at P=8/13", p.AuthorTrust)
			}
		case unratedPost.Note.ID:
			if _, ok := p.AuthorTrust["unrated"]; ok {
				t.Fatalf("unrated post AuthorTrust = %v, want the tag absent, not a fake zero", p.AuthorTrust)
			}
		}
	}
}

// TestPost_FeedCarriesAuthorNameAndAvatar pins the profile enrichment
// (kind-0-profiles ticket 03): a note's author shape arrives on the
// wire with the name/avatar the profile module ingested for them, and
// an author with no stored kind-0 keeps empty fields (the frontend
// falls back to npub) rather than a fabricated one. Both authors share
// the feed so the per-author memo's copy rule is exercised too: each
// post carries only its own author's fields.
func TestPost_FeedCarriesAuthorNameAndAvatar(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	named := strings.Repeat("aa", 32)
	anonymous := strings.Repeat("bb", 32)
	for i, author := range []string{named, anonymous} {
		evt := nostr.Event{
			ID: fmt.Sprintf("enrich-%d", i), PubKey: author, Kind: post.Kind,
			Content: "a post", CreatedAt: nostr.Now() + nostr.Timestamp(i),
		}
		if err := alice.store.Notes().Save(context.Background(), network.NoteFromEvent(evt)); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	if err := alice.store.Nodes().Save(context.Background(), social.Node{
		Pubkey: named, Name: "Alice", AvatarURL: "https://example.com/a.png", UpdatedAt: 4000,
	}); err != nil {
		t.Fatalf("save profile node: %v", err)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{named, anonymous}}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("feed = %d posts, want 2", len(feed.Posts))
	}
	for _, p := range feed.Posts {
		switch p.Note.Author.Node.Pubkey {
		case named:
			if p.Note.Author.Node.Name != "Alice" || p.Note.Author.Node.AvatarURL != "https://example.com/a.png" {
				t.Fatalf("named author = %+v, want the stored name and avatar", p.Note.Author.Node)
			}
		case anonymous:
			if p.Note.Author.Node.Name != "" || p.Note.Author.Node.AvatarURL != "" {
				t.Fatalf("anonymous author = %+v, want empty fields (the npub fallback's input)", p.Note.Author.Node)
			}
		}
	}
}

// TestPost_AuthorsFeedEmptyWidensToNetwork pins the friends-feed
// history fix (user report: "the home feed is empty although I have
// some friends in follows"): the pump's live tail only sees posts
// published after startup and the Backfill only pages older from what
// is held — day zero holds nothing by a followed author, so the
// authors feed used to answer empty forever. An empty (or stale)
// author feed now asks the network: the planner reads the followed
// authors' outbox relays (the bootstrap fallback carries day zero),
// and what comes back is ingested and served.
func TestPost_AuthorsFeedEmptyWidensToNetwork(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{
		ID:        "remote-friend-post",
		Content:   "a followed friend's post",
		Kind:      post.Kind,
		Author:    social.Contact{Node: social.NewNode("bob", "")},
		Timestamp: time.Now(),
	}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// Day zero: nothing local by the followed author, but their outbox
	// relay is known — exactly the state after a fresh follow.
	alice.view.SetRelayList("bob", []network.Relay{{
		ID:        "wss://bob-outbox.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://bob-outbox.example"}},
		Type:      network.RelayOutbox,
	}})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{"bob"}}, &feed)

	// The widen runs as a background task now (reads never network):
	// flush the queue, then re-read — the fetched post is in storage
	// by the second read, the dialer recorded the consult, and the
	// consulted report rides the re-read via LastConsulted.
	alice.post.TestFlushQueuedWiden()
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{"bob"}}, &feed)

	if !contains(dialer.dialed, "wss://bob-outbox.example") {
		t.Fatalf("dialer was asked to dial %v, want the followed author's outbox relay consulted", dialer.dialed)
	}
	found := false
	for _, p := range feed.Posts {
		if p.Note.ID == "remote-friend-post" {
			found = true
		}
	}
	if !found {
		t.Fatalf("feed = %+v, want the fetched friend post merged in", feed.Posts)
	}
	if !contains(feed.ConsultedRelays, "wss://bob-outbox.example") {
		t.Fatalf("consultedRelays = %v, want the outbox relay reported", feed.ConsultedRelays)
	}
}

// TestPost_AuthorsFeedFreshStaysLocal pins the other side of the widen
// gate: a follow feed whose newest post is inside the staleness
// window never consults the network — the follow-scoped pump owns
// fresh posts from followed authors, and re-asking would be a
// query-per-read flood (the tag feed's own rule, applied to authors).
func TestPost_AuthorsFeedFreshStaysLocal(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-should-not-appear", Content: "noise", Kind: post.Kind}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	// A fresh local post by the followed author, saved directly: a
	// signed event authored by bob cannot come from alice's signer, so
	// the store write is the honest way to hold one.
	fresh := network.Note{
		ID:        "fresh-local",
		Content:   "a fresh local post",
		Kind:      post.Kind,
		Author:    social.Contact{Node: social.NewNode("bob", "")},
		Timestamp: time.Now(),
	}
	if err := alice.store.Notes().Save(context.Background(), fresh); err != nil {
		t.Fatalf("save fresh post: %v", err)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Authors: []string{"bob"}}, &feed)

	if len(dialer.dialed) != 0 {
		t.Fatalf("dialer was asked to dial %v, want no dials on a fresh author feed", dialer.dialed)
	}
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != "fresh-local" {
		t.Fatalf("feed = %+v, want exactly the fresh local post", feed.Posts)
	}
}

// TestPost_DeletePublishesKind5AndRemovesTheTree (post-lifecycle
// ticket 02): the op signs and publishes a NIP-09 kind:5 naming the
// target, removes the note and its held comment tree (own comments
// excepted), and cleans the reverse-direction edition edges so a
// sibling's editions read no longer lists the deleted member.
func TestPost_DeletePublishesKind5AndRemovesTheTree(t *testing.T) {
	net := enginetest.NewRecordingNet()
	// Both users stand before the post exists: FakeNetwork has no
	// replay for late joiners, so bob must already be registered to
	// receive the post and be able to comment on it.
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "to be deleted", Tags: []string{"golang"}}, &created)

	// A foreign comment under the post (dies with the root) and one of
	// alice's own (survives: her words, not collateral).
	bob.handleModule(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "bob's comment under alice's post"}, nil)
	alice.handleModule(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "alice's own comment under her post"}, nil)

	// A rating fixture; scoped cache-purge tests own its bounded-orphan
	// semantics after the old incidental FK cascade was retired.
	bob.handleModule(t, "rating", "rate", rating.RateRequest{
		PostID: created.Note.ID, Quality: 0.8}, nil)

	// An edition of the post, published by alice: the sibling the
	// edition-edge cleanup must stop listing once the original is gone.
	var edition post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content:     "the translation",
		Tags:        []string{"i18n"},
		TranslateOf: created.Note.ID,
		Lang:        "cs",
	}, &edition)
	var editions post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: edition.Note.ID}, &editions)
	if len(editions.Editions) != 2 {
		t.Fatalf("editions before delete = %d members, want 2", len(editions.Editions))
	}

	var resp post.DeleteResponse
	alice.handle(t, "delete", post.DeleteRequest{ID: created.Note.ID}, &resp)
	if !resp.Deleted || resp.NotesGone != 2 {
		t.Fatalf("delete response = %+v, want deleted with 2 notes gone (root + bob's comment)", resp)
	}
	if !resp.Published {
		t.Fatalf("delete response = %+v, want published=true on a healthy network", resp)
	}

	// The wire asked relays to forget: exactly one kind:5, naming the
	// target, signed by alice.
	del := net.OfKind(nostr.KindDeletion)
	if len(del) != 1 {
		t.Fatalf("published %d kind:5 events, want exactly 1", len(del))
	}
	e := del[0]
	if e.PubKey != alice.pubkey() {
		t.Fatalf("kind:5 pubkey = %s, want alice's %s", e.PubKey, alice.pubkey())
	}
	if tag := e.Tags.Find("e"); len(tag) < 2 || tag[1] != created.Note.ID {
		t.Fatalf("kind:5 e-tag = %v, want the deleted post's id", e.Tags.Find("e"))
	}

	// The note is gone; alice's own comment survives (positively:
	// NotesGone == 2 above only implies the exception fired).
	if _, err := alice.store.Notes().Get(context.Background(), created.Note.ID); err == nil {
		t.Fatal("deleted post is still retrievable")
	}
	aliceComments, err := alice.store.Notes().ListByRoot(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatalf("ListByRoot after delete: %v", err)
	}
	if len(aliceComments) != 1 || aliceComments[0].Content != "alice's own comment under her post" {
		contents := make([]string, 0, len(aliceComments))
		for _, n := range aliceComments {
			contents = append(contents, n.Content)
		}
		t.Fatalf("own comments under the deleted root = %v, want only alice's own", contents)
	}
	alice.handle(t, "editions", post.EditionsRequest{ID: edition.Note.ID}, &editions)
	if len(editions.Editions) != 1 || editions.Editions[0].ID != edition.Note.ID {
		t.Fatalf("editions after delete = %+v, want only the surviving edition", editions.Editions)
	}

}

// TestPost_DeleteRejectsForeignAndUnknownTargets: only one's own held
// posts are deletable — someone else's id and an unheld id are errors,
// never silent no-ops.
func TestPost_DeleteRejectsForeignAndUnknownTargets(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob's words", Tags: []string{"misc"}}, &created)

	payload, _ := json.Marshal(post.DeleteRequest{ID: created.Note.ID})
	if _, err := alice.engine.Handle(context.Background(), "post", "delete", payload); err == nil {
		t.Fatal("delete of another author's post succeeded, want an error")
	}

	payload, _ = json.Marshal(post.DeleteRequest{ID: "never-existed"})
	if _, err := alice.engine.Handle(context.Background(), "post", "delete", payload); err == nil {
		t.Fatal("delete of an unheld id succeeded, want an error")
	}
}

// TestPost_DeleteAppliesLocallyWhenPublishFails: the
// successful-but-unpublished contract — local state is authoritative.
func TestPost_DeleteAppliesLocallyWhenPublishFails(t *testing.T) {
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

	var created post.CreateResponse
	payload, _ := json.Marshal(post.CreateRequest{Content: "hi", Tags: []string{"misc"}})
	out, err := e.Handle(context.Background(), "post", "create", payload)
	if err != nil {
		t.Fatalf("Handle(create): %v", err)
	}
	_ = json.Unmarshal(out, &created)

	payload, _ = json.Marshal(post.DeleteRequest{ID: created.Note.ID})
	out, err = e.Handle(context.Background(), "post", "delete", payload)
	if err != nil {
		t.Fatalf("Handle(delete): %v, want a successful (if unpublished) delete", err)
	}
	var resp post.DeleteResponse
	_ = json.Unmarshal(out, &resp)
	if !resp.Deleted || resp.Published {
		t.Fatalf("delete response = %+v, want deleted locally with published=false", resp)
	}
	if _, err := store.Notes().Get(context.Background(), created.Note.ID); err == nil {
		t.Fatal("post still retrievable after an unpublished delete")
	}
}

// forgetHost is the noteForgetHost widening's test stand: it records
// every id the delete handler asked the delivery-side dedup to forget.
type forgetHost struct {
	forgetCalls []string
}

func (h *forgetHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}
func (h *forgetHost) ForgetIngestDedup(eventID string) {
	h.forgetCalls = append(h.forgetCalls, eventID)
}

// TestPost_DeleteForgetsTheIngestDedup pins the local-loss recovery
// seam (the relay-amnesia scenario's app-side debt): a row deletion
// must clear the delivery-side dedup entries with it, or a replay of
// the deleted note is skipped forever and re-fetching the deleted note
// after a local loss is impossible by construction. A host without the
// seam keeps the delete working unchanged (the pre-seam behavior).
func TestPost_DeleteForgetsTheIngestDedup(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()
	host := &forgetHost{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"post":      (&post.Post{}).HyfaeModule(),
		"relayhost": host.HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(enginetest.NewRecordingNet()), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer e.Shutdown(context.Background())

	var created post.CreateResponse
	payload, _ := json.Marshal(post.CreateRequest{Content: "hi", Tags: []string{"misc"}})
	out, err := e.Handle(context.Background(), "post", "create", payload)
	if err != nil {
		t.Fatalf("Handle(create): %v", err)
	}
	_ = json.Unmarshal(out, &created)
	if created.Note.ID == "" {
		t.Fatal("create response missing note id")
	}

	payload, _ = json.Marshal(post.DeleteRequest{ID: created.Note.ID})
	out, err = e.Handle(context.Background(), "post", "delete", payload)
	if err != nil {
		t.Fatalf("Handle(delete): %v", err)
	}

	if len(host.forgetCalls) != 1 || host.forgetCalls[0] != created.Note.ID {
		t.Fatalf("the delete never asked the dedup to forget the deleted row: %v, want [%s]", host.forgetCalls, created.Note.ID)
	}
}

// TestPost_DeleteWithoutForgetSeemStillWorks pins the nil-seam
// posture: a host without the noteForgetHost widening (every
// pre-seam fixture) keeps the delete working unchanged.
func TestPost_DeleteWithoutForgetSeemStillWorks(t *testing.T) {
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
	}, engine.WithSigner(id.Signer), engine.WithPublisher(enginetest.NewRecordingNet()), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer e.Shutdown(context.Background())

	var created post.CreateResponse
	payload, _ := json.Marshal(post.CreateRequest{Content: "hi", Tags: []string{"misc"}})
	out, err := e.Handle(context.Background(), "post", "create", payload)
	if err != nil {
		t.Fatalf("Handle(create): %v", err)
	}
	_ = json.Unmarshal(out, &created)

	payload, _ = json.Marshal(post.DeleteRequest{ID: created.Note.ID})
	if _, err = e.Handle(context.Background(), "post", "delete", payload); err != nil {
		t.Fatalf("Handle(delete) without the seam: %v", err)
	}
	if _, err := store.Notes().Get(context.Background(), created.Note.ID); err == nil {
		t.Fatal("the row survived a delete on a host without the seam")
	}
}

// TestPost_IngestedKind5FromTheAuthorDeletes (post-lifecycle ticket
// 02): a kind:5 arriving over the wire from the target's author
// removes the held note; from anyone else it does nothing; for an
// unheld id it does nothing.
func TestPost_IngestedKind5FromTheAuthorDeletes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "alice's post", Tags: []string{"golang"}}, &created)
	// Wait-free: FakeNetwork delivers synchronously, so bob already
	// holds alice's post here.

	// Bob's own comment under alice's post: spec D3's own-comment
	// exception on the INGEST side — the local user's words survive
	// someone else's deleted root. A third-party comment (alice's)
	// under the same root is collateral and dies with it.
	bob.handleModule(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "bob's own comment under alice's post"}, nil)
	alice.handleModule(t, "comment", "create", comment.CreateRequest{RootID: created.Note.ID, Agreement: new(0.8), Quality: new(0.5), Content: "alice's comment under her own post"}, nil)

	// A stranger's kind:5 naming the post: nothing may happen.
	strangerEvt := nostr.Event{
		PubKey:    bob.pubkey(),
		Kind:      nostr.KindDeletion,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", created.Note.ID}},
	}
	if err := net.Publish(context.Background(), strangerEvt); err != nil {
		t.Fatalf("publish stranger kind:5: %v", err)
	}
	if _, err := bob.store.Notes().Get(context.Background(), created.Note.ID); err != nil {
		t.Fatal("stranger's kind:5 removed alice's post from bob's store")
	}

	// The author's kind:5: bob applies it.
	authorEvt := nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      nostr.KindDeletion,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", created.Note.ID}},
	}
	if err := net.Publish(context.Background(), authorEvt); err != nil {
		t.Fatalf("publish author kind:5: %v", err)
	}
	if _, err := bob.store.Notes().Get(context.Background(), created.Note.ID); err == nil {
		t.Fatal("author's kind:5 did not remove the post from bob's store")
	}

	// The tree followed the root, except bob's own words: the ingest
	// path's own-comment exception keys on THIS device's user (spec
	// D3), not the remote deleter — the earlier evt.PubKey keying
	// inverted the rule (the deleter's comments survived while the
	// local user's died). ListByRoot still answers for a deleted root
	// (the walk is over the notes table, not a held-root check), so
	// the survivors read out directly.
	bobComments, err := bob.store.Notes().ListByRoot(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatalf("ListByRoot after delete: %v", err)
	}
	if len(bobComments) != 1 || bobComments[0].Content != "bob's own comment under alice's post" {
		contents := make([]string, 0, len(bobComments))
		for _, n := range bobComments {
			contents = append(contents, n.Content)
		}
		t.Fatalf("comments under the deleted root = %v, want only bob's own", contents)
	}

	// A kind:5 for an id nobody holds: a no-op, not an error.
	ghostEvt := nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      nostr.KindDeletion,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", "never-held-anywhere"}},
	}
	if err := net.Publish(context.Background(), ghostEvt); err != nil {
		t.Fatalf("publish ghost kind:5: %v", err)
	}
}

// TestPost_GetContextHidesMutedAttachments pins ADR 0034's
// hideAttachments switch: the muted article's teaser leaves the
// context list while an unmuted article's stays, the OTHER switch
// (muteRevisions alone) hides nothing, and unmuting restores the
// teaser. The wiki module is deliberately absent from this engine —
// the mute rides the shared store, the post module's own seam.
// TestPost_FeedCardAttachedCheckDegradesWithoutCommunity pins ticket
// 07's marker on this suite's engine, which registers no community
// module: an attached post still carries the marker (presence is a
// store fact), but the tier stays empty — the verdict needs the
// community seam. A post with no attachment omits the field entirely.
func TestPost_FeedCardAttachedCheckDegradesWithoutCommunity(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var withCheck post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a post with an attached check", Tags: []string{"golang"}}, &withCheck)
	var bare post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a post with no check", Tags: []string{"golang"}}, &bare)

	// Seeded straight into the viewer's store: context rows are
	// node-local, and the attach op itself is pinned elsewhere — this
	// test targets the feed-card marker, not the write path.
	rev := repository.WikiRevision{
		ID: "rev-atlas", DTag: "atlas", Title: "Atlas",
		Content: "the article body", AuthorPubkey: bob.pubkey(), CreatedAt: 1700000000,
	}
	if err := alice.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
		t.Fatalf("save revision: %v", err)
	}
	if err := alice.store.Notes().SavePostContext(context.Background(), repository.PostWikiContext{
		PostID: withCheck.Note.ID, AttacherPubkey: alice.pubkey(),
		AuthorPubkey: bob.pubkey(), DTag: rev.DTag, RevisionID: rev.ID, AttachedAt: 1700000000,
	}); err != nil {
		t.Fatalf("save context: %v", err)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang"}, &feed)
	markers := map[string]*post.AttachedCheckSummary{}
	for _, p := range feed.Posts {
		markers[p.Note.ID] = p.AttachedCheck
	}
	if m := markers[withCheck.Note.ID]; m == nil {
		t.Fatal("feed card omits the marker on an attached post even without the community tally")
	} else {
		if m.AuthorPubkey != bob.pubkey() || m.DTag != "atlas" {
			t.Fatalf("marker names (%s, %s), want bob's atlas", m.AuthorPubkey, m.DTag)
		}
		if m.Tier != "" {
			t.Fatalf("tier = %q, want empty - no community module means no verdict", m.Tier)
		}
		if m.RevisedAt != 1700000000 {
			t.Fatalf("revisedAt = %d, want the article's revision time", m.RevisedAt)
		}
	}
	if m := markers[bare.Note.ID]; m != nil {
		t.Fatalf("unattached post carries a marker: %+v", m)
	}
}

func TestPost_GetContextHidesMutedAttachments(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net) // the second attacher's identity, a plain pubkey

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "a post with two contexts", Tags: []string{"myco"}}, &created)

	// Two attachments need two attachers - post_wiki_context is keyed
	// (post, attacher), so one attacher's second attach replaces the
	// first. The rows are seeded straight into alice's store (context
	// rows are per-node, and the attach op itself is pinned by
	// TestPost_AttachContextThenReadItBack); this test targets
	// getContext's mute filter, not the write path.
	mine := repository.WikiRevision{
		ID: "rev-mine", DTag: "my-guide", Title: "My Guide",
		Content: "my article body", AuthorPubkey: alice.pubkey(), CreatedAt: 1000,
	}
	theirs := repository.WikiRevision{
		ID: "rev-theirs", DTag: "their-guide", Title: "Their Guide",
		Content: "their article body", AuthorPubkey: bob.pubkey(), CreatedAt: 1000,
	}
	for _, rev := range []repository.WikiRevision{mine, theirs} {
		if err := alice.store.Wiki().SaveRevision(context.Background(), rev); err != nil {
			t.Fatalf("save revision: %v", err)
		}
		if err := alice.store.Notes().SavePostContext(context.Background(), repository.PostWikiContext{
			PostID: created.Note.ID, AttacherPubkey: rev.AuthorPubkey,
			AuthorPubkey: rev.AuthorPubkey, DTag: rev.DTag, RevisionID: rev.ID, AttachedAt: 1000,
		}); err != nil {
			t.Fatalf("save context: %v", err)
		}
	}

	var got post.GetContextResponse
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 2 {
		t.Fatalf("contexts = %d, want both attachments before any mute", len(got.Contexts))
	}

	// Hide only THEIR article: mine stays.
	if err := alice.store.Wiki().SaveMute(context.Background(), repository.WikiMute{
		AuthorPubkey: theirs.AuthorPubkey, DTag: theirs.DTag, HideAttachments: true,
	}); err != nil {
		t.Fatalf("save mute: %v", err)
	}
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 1 || got.Contexts[0].Context.DTag != mine.DTag {
		t.Fatalf("contexts after hide = %+v, want only the unmuted article", got.Contexts)
	}

	// The other switch alone hides nothing: a revisions-only mute keeps
	// the teaser visible.
	if err := alice.store.Wiki().SaveMute(context.Background(), repository.WikiMute{
		AuthorPubkey: theirs.AuthorPubkey, DTag: theirs.DTag, MuteRevisions: true,
	}); err != nil {
		t.Fatalf("save mute: %v", err)
	}
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 2 {
		t.Fatalf("contexts after revisions-only mute = %d, want both (the switches are independent)", len(got.Contexts))
	}

	// Unmuting restores the teaser.
	if err := alice.store.Wiki().DeleteMute(context.Background(), theirs.AuthorPubkey, theirs.DTag); err != nil {
		t.Fatalf("delete mute: %v", err)
	}
	alice.handle(t, "getContext", post.GetContextRequest{PostID: created.Note.ID}, &got)
	if len(got.Contexts) != 2 {
		t.Fatalf("contexts after unmute = %d, want both", len(got.Contexts))
	}
}

// ─── on-demand profile backfill (relays-as-trackers ticket 21) ─────────────

// TestPost_AskNetworkIssuesScopedShelfWant is the public feed seam for an
// explicit Shelf ask. It observes the serialized discovery request, and checks
// that an immediate duplicate shares both query ID and status without emitting
// another want. A changed tag is a different request, never the same ask.
func TestPost_AskNetworkIssuesScopedShelfWant(t *testing.T) {
	net := &enginetest.FakeNetwork{}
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
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(&scriptedDialer{conn: &scriptedConn{}}) // no remote content: proves the ASK fired, not that it found anything

	noteStore := network.NewNoteStore(8)
	var publishedWants = make(chan network.Note, 3)
	queue := network.NewDeliveryQueueFunc(func(n network.Note) error { publishedWants <- n; return nil })
	backfill := network.NewBackfill(conn, noteStore, noteStore, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue)
	defer backfill.Stop()

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn, backfill: backfill}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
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
	u := &user{id: id, store: store, engine: e, view: view, conn: conn}

	var resp post.FeedResponse
	u.handle(t, "feed", post.FeedRequest{Authors: []string{"alice"}}, &resp)
	if resp.Pending {
		t.Fatal("Pending must be false before AskNetwork is ever requested")
	}

	req := post.FeedRequest{
		Authors: []string{"alice"}, Tag: " GOLANG ", AskNetwork: true,
		Before: &post.FeedCursor{CreatedAt: 200, EventID: "same-b"},
	}
	u.handle(t, "feed", req, &resp)
	if !resp.Pending || !resp.AskIssued || resp.QueryID == "" {
		t.Fatalf("ask status = issued %v, pending %v, query %q; the queue must accept one distinct ask", resp.AskIssued, resp.Pending, resp.QueryID)
	}
	firstQuery := resp.QueryID
	select {
	case note := <-publishedWants:
		want, ok := network.ParseWantList(note)
		if !ok {
			t.Fatal("explicit Shelf ask did not publish a want-list")
		}
		if want.Handle != resp.QueryID || want.Until != time.Unix(200, 0) ||
			len(want.Authors) != 1 || want.Authors[0] != "alice" ||
			len(want.Tags) != 1 || want.Tags[0] != "golang" ||
			len(want.Kinds) != 1 || want.Kinds[0] != network.KindTextNote {
			t.Fatalf("want = %+v; author, tag, kind, cursor and query ID must share the public Shelf request", want)
		}
	case <-time.After(time.Second):
		t.Fatal("AskNetwork must reach Backfill.RequestShelfHistory")
	}

	req.Tag = "golang"
	req.Before.EventID = "same-a"
	u.handle(t, "feed", req, &resp)
	if !resp.Pending || resp.AskIssued || resp.QueryID != firstQuery {
		t.Fatalf("duplicate status = %+v; it must reuse the original query without claiming another want", resp)
	}
	select {
	case note := <-publishedWants:
		t.Fatalf("duplicate emitted another want: %s", note.ID)
	default:
	}

	req.Tag = "other"
	u.handle(t, "feed", req, &resp)
	if !resp.AskIssued {
		t.Fatal("a changed tag is a different Shelf ask, not a duplicate")
	}
	select {
	case note := <-publishedWants:
		want, ok := network.ParseWantList(note)
		if !ok || want.Handle != resp.QueryID || len(want.Tags) != 1 || want.Tags[0] != "other" {
			t.Fatalf("changed-tag want = %+v, query %q", want, resp.QueryID)
		}
	case <-time.After(time.Second):
		t.Fatal("changed-tag ask did not publish its own want")
	}

	var multi post.FeedResponse
	u.handle(t, "feed", post.FeedRequest{Authors: []string{"alice", "bob"}, AskNetwork: true}, &multi)
	if multi.Pending || multi.AskIssued || multi.QueryID != "" {
		t.Fatalf("multi-author explicit status = %+v; no single Shelf subject exists", multi)
	}
	select {
	case note := <-publishedWants:
		t.Fatalf("multi-author feed emitted a Shelf want: %s", note.ID)
	default:
	}
}

// TestPost_AskNetworkIgnoredForMultiAuthorFeed confirms RequestProfile is
// never chased for a home/tag-shaped feed (more than one author): there
// is no single "whose profile is this" subject for it.
func TestPost_AskNetworkIgnoredForMultiAuthorFeed(t *testing.T) {
	net := &enginetest.FakeNetwork{}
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
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(&scriptedDialer{conn: &scriptedConn{}})

	noteStore := network.NewNoteStore(8)
	queue := network.NewDeliveryQueueFunc(func(network.Note) error { return nil })
	backfill := network.NewBackfill(conn, noteStore, noteStore, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue)

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn, backfill: backfill}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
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
	u := &user{id: id, store: store, engine: e, view: view, conn: conn}

	var resp post.FeedResponse
	u.handle(t, "feed", post.FeedRequest{Authors: []string{"alice", "bob"}, AskNetwork: true}, &resp)
	if resp.Pending {
		t.Fatal("Pending must stay false for a multi-author feed")
	}
	if backfill.IsProfilePending("alice") || backfill.IsProfilePending("bob") {
		t.Fatal("AskNetwork must be ignored for a multi-author feed: no single profile subject exists")
	}
}

// TestPost_FetchByIdJoinsTheOutstandingLedger pins the owner's "one
// registry" rule: a fetchById ask is a public request the user sent —
// it must register in Backfill's pending-ID ledger so the Network
// requests screen's Outstanding list shows it for the ask's flight,
// the same class the notice resolver's RequestByID covers. A held id
// asks nothing and registers nothing.
func TestPost_FetchByIdJoinsTheOutstandingLedger(t *testing.T) {
	net := &enginetest.FakeNetwork{}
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
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(&scriptedDialer{conn: &scriptedConn{}}) // nothing found: proves the ledger entry, not the fetch

	noteStore := network.NewNoteStore(8)
	queue := network.NewDeliveryQueueFunc(func(network.Note) error { return nil })
	backfill := network.NewBackfill(conn, noteStore, noteStore, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue)
	defer backfill.Stop()

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn, backfill: backfill}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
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
	u := &user{id: id, store: store, engine: e, view: view, conn: conn}

	var resp post.FetchByIdResponse
	u.handle(t, "fetchById", post.FetchByIdRequest{ID: "dead-ref"}, &resp)
	if resp.Found {
		t.Fatal("the scripted conn holds nothing; Found must be false")
	}
	if !backfill.IsPending("dead-ref") {
		t.Fatal("a fetchById ask must register in the outstanding ledger while its fetch is in flight")
	}
}


// TestWidenFromPlainGoroutine drives the widen from a plain goroutine —
// the queue worker's exact calling shape (background=true, no handle
// wrapper) — and verifies the fetched note lands in storage. It
// isolates the queue worker's Save from the handle path: if Save only
// works under a request wrapper, this test says so directly.
func TestWidenFromPlainGoroutine(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	remote := network.Note{ID: "remote-1", Content: "x", Tags: []string{"mycology"}, Kind: post.Kind, Timestamp: time.Now()}
	alice, dialer := newRoutingUser(t, net, []network.Note{remote})

	done := make(chan struct{})
	var ids []string
	var widenErr error
	go func() {
		defer close(done)
		ids, widenErr = alice.post.WidenForTest("mycology")
	}()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("widen goroutine hung (8s)")
	}
	if widenErr != nil {
		t.Fatalf("widen: %v", widenErr)
	}
	t.Logf("widen consulted=%v dialed=%v", ids, dialer.dialed)
	got, err := alice.store.Notes().ListByTag(context.Background(), "mycology", post.Kind)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("store notes = %d, want 1 — the widen's Save never landed (consulted=%v dialed=%v)", len(got), ids, dialer.dialed)
	}
}
