package community_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	community "nod3zer0/hyfae-v2/backend/pkg/v3/modules/community"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user bundles one identity's engine — post and community modules both
// registered, since a community note needs a post to annotate.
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
		"community": (&community.Community{}).HyfaeModule(),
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

// publishPost creates a post as u and returns its id.
func publishPost(t *testing.T, u *user, content string) string {
	t.Helper()
	var created post.CreateResponse
	u.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &created)
	return created.Note.ID
}

func TestCommunity_CanNoteOnAPostWithASpanAnchor(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	postID := publishPost(t, alice, "the quoted span sits here")

	var created community.CreateResponse
	bob.handle(t, "community", "create", community.CreateRequest{
		PostID:  postID,
		Content: "this claim needs a source",
		Quote:   "quoted span",
		Prefix:  "the ",
		Suffix:  " sits here",
	}, &created)

	if created.Note.PostID != postID {
		t.Fatalf("Note.PostID = %q, want the annotated post's id", created.Note.PostID)
	}
	if created.Note.Anchor == nil || created.Note.Anchor.Quote != "quoted span" ||
		created.Note.Anchor.Prefix != "the " || created.Note.Anchor.Suffix != " sits here" {
		t.Fatalf("Note.Anchor = %+v, want the quote/prefix/suffix triple to round-trip", created.Note.Anchor)
	}

	// The raw event is verifiable wire bytes, addressed per NIP-33.
	var evt nostr.Event
	if err := json.Unmarshal(created.Note.RawEvent, &evt); err != nil {
		t.Fatalf("RawEvent is not a valid event: %v", err)
	}
	if ok, err := evt.CheckSignature(); err != nil || !ok {
		t.Fatalf("RawEvent's signature does not verify: ok=%v err=%v", ok, err)
	}
	if evt.Kind != community.KindCommunityNote {
		t.Fatalf("event kind = %d, want %d", evt.Kind, community.KindCommunityNote)
	}
	if d := evt.Tags.Find("d"); len(d) < 2 || d[1] != postID {
		t.Fatalf("event's d tag = %v, want the post id (NIP-33 address)", d)
	}

	// And the anchor survives the repository round-trip (re-derived
	// from the raw event on list, Media's rule).
	var list community.ListResponse
	bob.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if len(list.Notes) != 1 {
		t.Fatalf("list = %+v, want exactly one note", list.Notes)
	}
	if list.Notes[0].Anchor == nil || list.Notes[0].Anchor.Quote != "quoted span" {
		t.Fatalf("listed Anchor = %+v, want the anchor re-derived from the raw event", list.Notes[0].Anchor)
	}
}

func TestCommunity_ReNotingReplacesThePreviousNote(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	postID := publishPost(t, alice, "a post worth annotating")

	var first community.CreateResponse
	bob.handle(t, "community", "create", community.CreateRequest{
		PostID: postID, Content: "first note",
	}, &first)

	// The replace guard is strictly-newer (NIP-33's own semantics: a
	// replacement must carry a greater created_at, and nostr timestamps
	// are one-second granularity), so a same-second re-note waits out
	// the clock the same way it would on a relay.
	time.Sleep(1100 * time.Millisecond)

	var second community.CreateResponse
	bob.handle(t, "community", "create", community.CreateRequest{
		PostID: postID, Content: "second note",
	}, &second)

	// One note per person per post: the replaceable-kind semantics the
	// table mirrors.
	var list community.ListResponse
	bob.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if len(list.Notes) != 1 {
		t.Fatalf("list = %+v, want exactly one note after re-noting", list.Notes)
	}
	if list.Notes[0].Content != "second note" {
		t.Fatalf("content = %q, want the replacing note", list.Notes[0].Content)
	}
}

func TestCommunity_TwoAuthorsEachKeepOneNote(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	postID := publishPost(t, alice, "a contested post")

	bob.handle(t, "community", "create", community.CreateRequest{PostID: postID, Content: "bob's note"}, nil)
	carol.handle(t, "community", "create", community.CreateRequest{PostID: postID, Content: "carol's note"}, nil)

	// fakeNetwork.Publish delivers synchronously, so alice's engine has
	// ingested both strangers' notes through her subscription.
	var list community.ListResponse
	alice.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if len(list.Notes) != 2 {
		t.Fatalf("list = %+v, want one note per author (two total)", list.Notes)
	}
	contents := map[string]bool{}
	for _, n := range list.Notes {
		contents[n.Content] = true
	}
	if !contents["bob's note"] || !contents["carol's note"] {
		t.Fatalf("list contents = %v, want both authors' notes", contents)
	}
}

func TestCommunity_StaleReplayCannotFlipANewerNoteBack(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	postID := publishPost(t, alice, "a replayed post")

	var created community.CreateResponse
	bob.handle(t, "community", "create", community.CreateRequest{
		PostID: postID, Content: "current note",
	}, &created)

	// A stale replay of the same event (older created_at, same
	// address): the upsert's created_at guard ignores it.
	if err := bob.store.Notes().SaveCommunityNote(context.Background(), repository.CommunityNote{
		PostID:       postID,
		AuthorPubkey: bob.pubkey(),
		Content:      "stale note",
		RawEvent:     created.Note.RawEvent,
		CreatedAt:    created.Note.CreatedAt - 100,
	}); err != nil {
		t.Fatalf("SaveCommunityNote: %v", err)
	}

	var list community.ListResponse
	bob.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if len(list.Notes) != 1 || list.Notes[0].Content != "current note" {
		t.Fatalf("list = %+v, want the newer note to survive the stale replay", list.Notes)
	}
}

func TestCommunity_NoteOnAnUnknownPostFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net)

	payload, _ := json.Marshal(community.CreateRequest{PostID: "does-not-exist", Content: "note"})
	if _, err := bob.engine.Handle(context.Background(), "community", "create", payload); err == nil {
		t.Fatal("expected create to fail when the annotated post is not held locally")
	}
}

func TestCommunity_IngestDropsADTaglessEvent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	postID := publishPost(t, alice, "a post")

	// A kind:30005 event with no d tag: signed by bob, so the signature
	// is valid, but the address is absent — ingest must drop it rather
	// than storing a row keyed on the empty string.
	evt := nostr.Event{
		PubKey:    bob.pubkey(),
		Kind:      community.KindCommunityNote,
		Content:   "no address",
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"e", postID}},
	}
	if err := bob.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	bob.engine.DeliverEvent(&evt)

	var list community.ListResponse
	alice.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if len(list.Notes) != 0 {
		t.Fatalf("list = %+v, want the d-tag-less event dropped on ingest", list.Notes)
	}
}
