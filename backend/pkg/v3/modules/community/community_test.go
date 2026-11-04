package community_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	community "nod3zer0/hyfae-v2/backend/pkg/v3/modules/community"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine — post and community modules both
// registered, since an attachment check needs a post to annotate.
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

// TestCommunity_FeedCardCarriesAttachedCheck pins ticket 07's marker on
// the post module's feed card: the top attachment's article coordinates,
// this viewer's verdict tier, and the latest known revision time. The
// marker survives a hidden tier — attachment presence is a store fact;
// only the verdict is per-viewer.
func TestCommunity_FeedCardCarriesAttachedCheck(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net) // post author
	carol := newUser(t, net) // article author
	dave := newUser(t, net)  // the viewer
	frank := newUser(t, net) // agrees
	gina := newUser(t, net)  // disagrees

	postID := publishPost(t, alice, "a post with an attached check")

	ctx := context.Background()
	for _, u := range []*user{dave, frank, gina} {
		rev := repository.WikiRevision{
			ID: "rev-atlas", DTag: "atlas", Title: "Atlas",
			Content: "the article body", AuthorPubkey: carol.pubkey(), CreatedAt: 1700000000,
		}
		if err := u.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("save revision: %v", err)
		}
		u.handle(t, "post", "attachContext", post.AttachContextRequest{
			PostID: postID, AuthorPubkey: carol.pubkey(), DTag: "atlas", RevisionID: "rev-atlas",
		}, nil)
	}
	for _, tv := range []struct {
		voter  *user
		weight float64
	}{
		{frank, 0.6},
		{gina, 0.7},
	} {
		if err := dave.store.WoT().SaveSelfRating(ctx, "", tv.voter.pubkey(), wot.FromLean(tv.weight, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save overall trust: %v", err)
		}
		if err := dave.store.WoT().SaveSelfRating(ctx, "fn:fact-checking", tv.voter.pubkey(), wot.FromLean(tv.weight, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save carrier weight: %v", err)
		}
	}

	card := func() *post.AttachedCheckSummary {
		var feed post.FeedResponse
		dave.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
		for _, p := range feed.Posts {
			if p.Note.ID == postID {
				return p.AttachedCheck
			}
		}
		t.Fatal("the post never appeared in dave's feed")
		return nil
	}

	frank.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: frank.pubkey(), DTag: "atlas", Agree: true,
	}, nil)
	marker := card()
	if marker == nil {
		t.Fatal("feed card omits the attached-check marker on an attached post")
	}
	if marker.AuthorPubkey != carol.pubkey() || marker.DTag != "atlas" {
		t.Fatalf("marker names (%s, %s), want carol's atlas", marker.AuthorPubkey, marker.DTag)
	}
	if marker.Tier != "plain" {
		t.Fatalf("tier = %q, want plain (ticket 10: frank is a trusted carrier at 0.6 but a lone camp, no cross-camp pair)", marker.Tier)
	}
	if marker.RevisedAt != 1700000000 {
		t.Fatalf("revisedAt = %d, want the article's revision time", marker.RevisedAt)
	}

	gina.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: gina.pubkey(), DTag: "atlas", Agree: false,
	}, nil)
	// Net -0.1: the verdict sinks to hidden, but the marker stays —
	// presence is a store fact, only the tier is the judgement.
	marker = card()
	if marker == nil {
		t.Fatal("feed card dropped the marker when the tier sank to hidden")
	}
	if marker.Tier != "hidden" {
		t.Fatalf("tier after the disagree = %q, want hidden", marker.Tier)
	}
}

// TestCommunity_DisagreeSinksAnAttachment pins ADR 0034's attachment
// votes through post.getContext: an agreed attachment shows, a net
// disagreement sinks it below the gate for that viewer — the
// connection being judged is the fit between the ARTICLE and the
// post, whichever node attached it.
func TestCommunity_DisagreeSinksAnAttachment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net) // post author
	carol := newUser(t, net) // article author
	dave := newUser(t, net)  // the viewer
	frank := newUser(t, net) // agrees
	gina := newUser(t, net)  // disagrees

	postID := publishPost(t, alice, "a post needing context")

	// The article, attached from three nodes: federation (ADR 0035)
	// delivers all three attacher rows to every node, which is exactly
	// why the tally keys on the article coordinates rather than the
	// attacher — and why the read collapses same-article rows into the
	// one card this test counts.
	ctx := context.Background()
	for _, u := range []*user{dave, frank, gina} {
		rev := repository.WikiRevision{
			ID: "rev-atlas", DTag: "atlas", Title: "Atlas",
			Content: "the article body", AuthorPubkey: carol.pubkey(), CreatedAt: 1000,
		}
		if err := u.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("save revision: %v", err)
		}
		u.handle(t, "post", "attachContext", post.AttachContextRequest{
			PostID: postID, AuthorPubkey: carol.pubkey(), DTag: "atlas", RevisionID: "rev-atlas",
		}, nil)
	}

	// dave's trust: overall opens both voters' ingest gates,
	// fn:fact-checking sets their carrier weights (frank 0.6, gina
	// 0.7 — her disagreement outweighs his agreement).
	for _, tv := range []struct {
		voter  *user
		weight float64
	}{
		{frank, 0.6},
		{gina, 0.7},
	} {
		if err := dave.store.WoT().SaveSelfRating(ctx, "", tv.voter.pubkey(), wot.FromLean(tv.weight, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save overall trust: %v", err)
		}
		if err := dave.store.WoT().SaveSelfRating(ctx, "fn:fact-checking", tv.voter.pubkey(), wot.FromLean(tv.weight, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save carrier weight: %v", err)
		}
	}

	frank.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: frank.pubkey(), DTag: "atlas", Agree: true,
	}, nil)

	var got post.GetContextResponse
	dave.handle(t, "post", "getContext", post.GetContextRequest{PostID: postID}, &got)
	if len(got.Contexts) != 1 {
		t.Fatalf("contexts after the agree = %d, want the attachment shown", len(got.Contexts))
	}

	gina.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: gina.pubkey(), DTag: "atlas", Agree: false,
	}, nil)

	// Net tally 0.6 - 0.7 = -0.1: hidden, the teaser drops — for
	// dave. The article itself, and the post, are untouched.
	dave.handle(t, "post", "getContext", post.GetContextRequest{PostID: postID}, &got)
	if len(got.Contexts) != 0 {
		t.Fatalf("contexts after the disagree = %d, want the sunk attachment dropped", len(got.Contexts))
	}

	var feed post.FeedResponse
	dave.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	found := false
	for _, p := range feed.Posts {
		if p.Note.ID == postID {
			found = true
		}
	}
	if !found {
		t.Fatal("the post left dave's feed - a check vote must never touch the post")
	}
}

// TestCommunity_GetContextRowsCarryVerdicts pins post-improve-flow
// ticket 02: getContext rows carry their verdict state — the viewer's
// tally and tier AND the viewer's own vote (myVote, omitted until
// cast) — so the Improve sheet renders a cast vote as cast instead of
// the card row's forgetful local _voted.
func TestCommunity_GetContextRowsCarryVerdicts(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net) // post author
	carol := newUser(t, net) // article author
	dave := newUser(t, net)  // the viewer
	frank := newUser(t, net) // a trusted voter
	gina := newUser(t, net)  // a stranger dave has no judgment of

	postID := publishPost(t, alice, "a post needing context")

	ctx := context.Background()
	if err := dave.store.Wiki().SaveRevision(ctx, repository.WikiRevision{
		ID: "rev-atlas", DTag: "atlas", Title: "Atlas",
		Content: "the article body", AuthorPubkey: carol.pubkey(), CreatedAt: 1000,
	}); err != nil {
		t.Fatalf("save revision: %v", err)
	}
	dave.handle(t, "post", "attachContext", post.AttachContextRequest{
		PostID: postID, AuthorPubkey: carol.pubkey(), DTag: "atlas", RevisionID: "rev-atlas",
	}, nil)

	row := func() post.ContextEntry {
		var got post.GetContextResponse
		dave.handle(t, "post", "getContext", post.GetContextRequest{PostID: postID}, &got)
		if len(got.Contexts) != 1 {
			t.Fatalf("contexts = %d, want the one attachment row", len(got.Contexts))
		}
		return got.Contexts[0]
	}

	// Nobody voted: the row reports only the facts that exist — tally 0,
	// and neither tier nor myVote.
	if got := row(); got.Tally != 0 || got.Tier != "" || got.MyVote != nil {
		t.Fatalf("unvoted row = {tally %v tier %q myVote %v}, want {0 \"\" nil}", got.Tally, got.Tier, got.MyVote)
	}

	// dave trusts frank; frank's agree carries dave's 0.6 trust into
	// the tally (the Def 14.6 discounting reprizes the float — assert
	// the row's facts, not the arithmetic). Lone camp, so plain, not
	// prominent (the ticket-10 bridge gate).
	for _, tag := range []string{"", "fn:fact-checking"} {
		if err := dave.store.WoT().SaveSelfRating(ctx, tag, frank.pubkey(), wot.FromLean(0.6, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save trust: %v", err)
		}
	}
	frank.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: dave.pubkey(), DTag: "atlas", Agree: true,
	}, nil)
	voted := row()
	if voted.Tally <= 0 || voted.Tier != "plain" || voted.MyVote != nil {
		t.Fatalf("voted row = {tally %v tier %q myVote %v}, want {positive \"plain\" nil}", voted.Tally, voted.Tier, voted.MyVote)
	}

	// A stranger's vote is not evidence (the trustEndorseFloor rule):
	// gina's agree moves nothing of dave's arithmetic — the row reports
	// the same tally and still owes dave no myVote.
	gina.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: dave.pubkey(), DTag: "atlas", Agree: true,
	}, nil)
	if got := row(); got.Tally != voted.Tally || got.Tier != "plain" || got.MyVote != nil {
		t.Fatalf("row after the stranger's vote = {tally %v tier %q myVote %v}, want unchanged {%v \"plain\" nil}", got.Tally, got.Tier, got.MyVote, voted.Tally)
	}

	// dave votes: the row now reports his latest verdict as myVote.
	// (The disagree case would sink this row under his own weight-1
	// vote — the disagree-sink test above already owns that rule.)
	dave.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "attachment", CheckAuthor: carol.pubkey(),
		Attacher: dave.pubkey(), DTag: "atlas", Agree: true,
	}, nil)
	got := row()
	if got.MyVote == nil || !*got.MyVote {
		t.Fatalf("myVote after dave's agree = %v, want a present true", got.MyVote)
	}
}
