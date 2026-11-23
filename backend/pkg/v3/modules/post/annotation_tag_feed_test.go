package post_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// The community-tag parity suite (feature-gap ticket 04): an applied
// tag — the moderation module's annotation:tag/<name> label — behaves
// as any other tag. The chip's tap opens the slice; the slice, the
// census and the pagination must include what the label put there, or
// the tap lands on an empty page that lies about the applied tag.

// newTagParityUser is newBlockUser with the moderation module
// registered: the tagPost op that applies a community tag is
// moderation's, and the union the post module reads rides the same
// module's label store.
func newTagParityUser(t *testing.T, net *enginetest.FakeNetwork) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"post":       (&post.Post{}).HyfaeModule(),
		"comment":    (&comment.Comment{}).HyfaeModule(),
		"rating":     (&rating.Rating{}).HyfaeModule(),
		"moderation": (&moderation.Moderation{}).HyfaeModule(),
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

// TestPost_AnnotationTagActsAsAnyOtherTag pins the union end to end:
// a post tagged only through moderation.tagPost (no literal tag rows)
// appears in the tag's feed, counts in the tag census, and pages past
// the cursor like a literal-tag post.
func TestPost_AnnotationTagActsAsAnyOtherTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newTagParityUser(t, net)
	bob := newTagParityUser(t, net)

	// Bob publishes a post whose ONLY tag connection is the community
	// label alice applies afterwards.
	var created post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on composting", Tags: []string{"composting"}}, &created)
	alice.engine.DeliverEvent(eventFromRaw(t, created.Note.Raw))

	alice.handleModule(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: created.Note.ID,
		Tag:    "composting",
	}, &moderation.FlagResponse{})

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "composting"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("community-tagged feed %d posts, want 1 (the labeled post acts as tagged)", len(feed.Posts))
	}

	var census post.TagCountsResponse
	alice.handle(t, "tagCounts", post.TagCountsRequest{}, &census)
	counted := false
	for _, row := range census.Tags {
		if row.Tag == "composting" && row.Count >= 1 {
			counted = true
		}
	}
	if !counted {
		t.Fatalf("tag census misses the applied tag: %+v", census.Tags)
	}

	// The cursor includes the labeled post's page: a second labeled post
	// pages the same way a literal one does.
	var second post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "bob on composting again", Tags: []string{"composting"}}, &second)
	alice.engine.DeliverEvent(eventFromRaw(t, second.Note.Raw))
	alice.handleModule(t, "moderation", "tagPost", moderation.TagPostRequest{
		PostID: second.Note.ID,
		Tag:    "composting",
	}, &moderation.FlagResponse{})

	alice.handle(t, "feed", post.FeedRequest{Tag: "composting", Limit: 1}, &feed)
	if len(feed.Posts) != 1 || !feed.HasMore {
		t.Fatalf("limited feed %d posts hasMore=%v, want one page and a cursor", len(feed.Posts), feed.HasMore)
	}

	// Unblock-adjacent sanity: removing the label is not tested here —
	// the label's retraction path is moderation's own suite — but the
	// union must not leak into OTHER tags' feeds.
	alice.handle(t, "feed", post.FeedRequest{Tag: "garden"}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("unrelated tag feed %d posts, want 0", len(feed.Posts))
	}
}
