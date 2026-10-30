package community_test

import (
	"context"
	"encoding/json"
	"math"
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
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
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
	if list.Notes[0].Note.Anchor == nil || list.Notes[0].Note.Anchor.Quote != "quoted span" {
		t.Fatalf("listed Anchor = %+v, want the anchor re-derived from the raw event", list.Notes[0].Note.Anchor)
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
	if list.Notes[0].Note.Content != "second note" {
		t.Fatalf("content = %q, want the replacing note", list.Notes[0].Note.Content)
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
		contents[n.Note.Content] = true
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
	if len(list.Notes) != 1 || list.Notes[0].Note.Content != "current note" {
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

// TestCommunity_CheckVotesTierNotesPerViewer pins ADR 0034's note
// votes: a below-threshold voter leaves the note plain, a trusted
// voter lifts it prominent, a no-trust viewer sees it hidden — the
// same votes, different verdicts per viewer. Agree votes accrue
// fn:fact-checking on the voter's node (check author up a full step,
// voter's own skill a skill step) and, gated and scaled by overall
// trust, on the viewing node too. The post itself never changes.
func TestCommunity_CheckVotesTierNotesPerViewer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net) // post author
	bob := newUser(t, net)   // note author: the check
	carol := newUser(t, net) // voter dave trusts
	eve := newUser(t, net)   // voter dave's weight for is pruned away
	dave := newUser(t, net)  // the viewer
	frank := newUser(t, net) // a viewer with no trust at all

	postID := publishPost(t, alice, "a claim that needs checking")
	bob.handle(t, "community", "create", community.CreateRequest{
		PostID: postID, Content: "the claim misstates the study",
	}, nil)

	// dave's OVERALL trust opens the foreign-accrual gate at INGEST
	// time — it must exist before the vote arrives. The carrier
	// weight (fn:fact-checking) is read at tally time instead.
	ctx := context.Background()
	if err := dave.store.WoT().SaveSelfRating(ctx, "", carol.pubkey(), wot.FromLean(0.6, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save overall trust: %v", err)
	}

	carol.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "note", CheckAuthor: bob.pubkey(), Agree: true,
	}, nil)
	eve.handle(t, "community", "vote", community.VoteRequest{
		PostID: postID, Target: "note", CheckAuthor: bob.pubkey(), Agree: true,
	}, nil)

	// dave's fn:fact-checking weight for eve (0.05) sits below the
	// engine's own pruning floor: it reads as nothing, so eve's vote
	// does not move the note — a below-threshold voter is not
	// evidence.
	var list community.ListResponse
	dave.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if len(list.Notes) != 1 {
		t.Fatalf("dave's list = %+v, want the one note", list.Notes)
	}
	if list.Notes[0].Tier != "hidden" || list.Notes[0].Tally != 0 {
		t.Fatalf("dave's verdict = %+v, want hidden at 0 (eve's weight pruned)", list.Notes[0])
	}

	// dave trusts carol's fact-checking (0.5, a trusted carrier): the
	// note lifts from hidden — and since ticket 10 tops out at PLAIN:
	// a single carrier's agree is one camp's word, and prominent now
	// asks for a cross-camp supporter pair the legs table has not
	// seen (bridge_test.go pins the pair earning prominent).
	if err := dave.store.WoT().SaveSelfRating(ctx, "fn:fact-checking", carol.pubkey(), wot.FromLean(0.5, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save carol's carrier weight: %v", err)
	}
	dave.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if list.Notes[0].Tier != "plain" || list.Notes[0].Tally != 0.5 {
		t.Fatalf("dave's verdict = %+v, want plain at 0.5 (ticket 10: no cross-camp pair, no prominent)", list.Notes[0])
	}

	// frank trusts nobody: the same votes leave the note hidden for
	// him — the verdict is per-viewer, never a global one.
	frank.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if list.Notes[0].Tier != "hidden" || list.Notes[0].Tally != 0 {
		t.Fatalf("frank's verdict = %+v, want hidden at 0 (no trust, no weight)", list.Notes[0])
	}

	// eve's own vote counts at weight 1 for eve herself — and still no
	// prominent: eve's is the only positive-weight supporter she sees,
	// one voice is never a cross-camp pair (ticket 10).
	eve.handle(t, "community", "list", community.ListRequest{PostID: postID}, &list)
	if list.Notes[0].Tier != "plain" || list.Notes[0].Tally != 1 {
		t.Fatalf("eve's verdict = %+v, want plain at 1 (own vote, weight 1, no cross-camp pair)", list.Notes[0])
	}

	// Accrual on carol's node (ticket 05's Dirichlet accrual): her agree
	// adds a full unit on bob's fn:fact-checking standing (global and
	// per-tag — {r: 1}, P = 2/3) and practice testimony on her own
	// skill ({r: 0.5}, P = 0.6).
	engineC, err := wot.Rehydrate(ctx, carol.store.WoT())
	if err != nil {
		t.Fatalf("rehydrate carol's graph: %v", err)
	}
	if s, _ := engineC.GetScore("fn:fact-checking", bob.pubkey()); math.Abs(s-2.0/3.0) > 1e-9 {
		t.Fatalf("bob's global axis on carol's node = %v, want P({r: 1}) = 2/3", s)
	}
	if s, _ := engineC.GetScore("fn:fact-checking:golang", bob.pubkey()); math.Abs(s-2.0/3.0) > 1e-9 {
		t.Fatalf("bob's per-tag axis on carol's node = %v, want P({r: 1}) = 2/3", s)
	}
	if s, _ := engineC.GetScore("fn:fact-checking", carol.pubkey()); math.Abs(s-0.6) > 1e-9 {
		t.Fatalf("carol's own skill axis = %v, want P({r: 0.5}) = 0.6", s)
	}
	// On dave's node the same vote lands as DISCOUNTED evidence: dave's
	// overall standing toward carol (FromLean(0.6, 4): ⟨0.4, 4/15, 1/3⟩)
	// discounts her unit agreement (⟨1/3, 0, 2/3⟩) to b′ = 2/15, u′ =
	// 13/15 ⇒ r′ = 4/13 → P = 17/30 ≈ 0.5667. eve's vote applied
	// nothing — no overall trust, the discount zeroes it outright (the
	// old scaled-step gate retired with ticket 05).
	engineD, err := wot.Rehydrate(ctx, dave.store.WoT())
	if err != nil {
		t.Fatalf("rehydrate dave's graph: %v", err)
	}
	if s, _ := engineD.GetScore("fn:fact-checking", bob.pubkey()); math.Abs(s-17.0/30.0) > 1e-9 {
		t.Fatalf("bob's global axis on dave's node = %v, want the discounted 17/30 (≈0.5667)", s)
	}

	// The post itself is untouched (ADR 0034's hard rule): it still
	// feeds for dave, votes and all.
	var feed post.FeedResponse
	dave.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	found := false
	for _, p := range feed.Posts {
		if p.Note.ID == postID {
			found = true
		}
	}
	if !found {
		t.Fatal("the voted-on post left dave's feed - a check vote must never touch the post")
	}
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
