package post_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// TestPost_SenderStandingGate pins the anti-abuse ticket's two-sided
// contract at the ingest line: an unknown, unflagged sender lands
// unconditionally (joining and participating is easy), an author this
// node holds an acting person block on stops landing at all (fake and
// spam accounts are quickly removed), and the removal is reversible —
// the viewer's own disagree vote dissolves the block and admission
// reopens. Per-node by design: no other node's store is touched.
// newUserModuleSet is newUser with an explicit module set — the
// standing-gate test needs moderation booted beside post so the
// person-block seam is live.
func newUserModuleSet(t *testing.T, net *enginetest.FakeNetwork, mods map[string]module.ModuleInfo) *user {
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

	e, err := engine.New(mods,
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

func TestPost_SenderStandingGate(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	// The moderation module boots beside post on every node: the
	// sender-standing gate reads the person-block seam through it.
	withModeration := func() *user {
		return newUserModuleSet(t, net, map[string]module.ModuleInfo{
			"post":       (&post.Post{}).HyfaeModule(),
			"comment":    (&comment.Comment{}).HyfaeModule(),
			"rating":     (&rating.Rating{}).HyfaeModule(),
			"moderation": (&moderation.Moderation{}).HyfaeModule(),
		})
	}
	alice := withModeration() // the node under test
	bob := withModeration()   // an uninvolved establishment voice
	carol := withModeration() // the fresh account
	iris := withModeration()  // the trusted flagger

	alice.handleModule(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: iris.pubkey(), Score: 0.9}, nil)

	publish := func(author *user, content string) nostr.Event {
		t.Helper()
		evt := nostr.Event{
			PubKey:    author.pubkey(),
			Kind:      post.Kind,
			Content:   content,
			CreatedAt: nostr.Now(),
			Tags:      nostr.Tags{{"t", "sweeptag"}},
		}
		if err := author.id.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign: %v", err)
		}
		if err := net.Publish(context.Background(), evt); err != nil {
			t.Fatalf("publish: %v", err)
		}
		return evt
	}

	// The newcomer envelope: carol's first post lands on alice's node
	// unconditionally — no trust, no history, no friction.
	first := publish(carol, "hello, I just joined")
	if _, err := alice.store.Notes().Get(context.Background(), first.ID); err != nil {
		t.Fatalf("the unknown sender's first post never landed (the newcomer envelope is shut): %v", err)
	}
	// An uninvolved voice lands too.
	established := publish(bob, "an ordinary post")
	if _, err := alice.store.Notes().Get(context.Background(), established.ID); err != nil {
		t.Fatalf("the established voice's post never landed: %v", err)
	}

	// The fast-removal path: one trusted flagger's bot person label on
	// the fresh account, and carol's NEXT post stops landing at all.
	var personFlag moderation.FlagPersonResponse
	iris.handleModule(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
		Pubkey: carol.pubkey(), Namespace: "ugc", Value: "bot", Reason: "the standing gate test",
	}, &personFlag)
	second := publish(carol, "my second post")
	if _, err := alice.store.Notes().Get(context.Background(), second.ID); err == nil {
		t.Fatal("the flag-blocked author's post still landed (the standing gate is off)")
	}
	// The uninvolved voice keeps landing — the gate is per-sender.
	still := publish(bob, "another ordinary post")
	if _, err := alice.store.Notes().Get(context.Background(), still.ID); err != nil {
		t.Fatalf("the standing gate swallowed an uninvolved sender: %v", err)
	}

	// Reversibility: the viewer's own disagree vote dissolves the block
	// (the disagree lowers the flagger's standing; the next read
	// unblocks), and admission reopens.
	alice.handleModule(t, "moderation", "votePerson", moderation.VotePersonRequest{
		LabelEventID: personFlag.Label.EventID,
		Labeler:      iris.pubkey(),
		Namespace:    "ugc",
		Value:        "bot",
		Agree:        false,
	}, &moderation.VotePersonResponse{})
	third := publish(carol, "back after the block dissolved")
	if _, err := alice.store.Notes().Get(context.Background(), third.ID); err != nil {
		t.Fatalf("the dissolved block still refuses admission: %v", err)
	}
}

// TestPost_CampaignWallCollapsesInTheSpread pins the anti-astroturf
// half of the spread: ten fresh accounts restating one argument share
// ONE campaign key, so the stranger band's spread yields to distinct
// voices instead of letting the wall fill it. A genuinely distinct
// voice from the same-size group spreads normally — the test separates
// the two by interleaving.
func TestPost_CampaignWallCollapsesInTheSpread(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	withModeration := func() *user {
		return newUserModuleSet(t, net, map[string]module.ModuleInfo{
			"post":       (&post.Post{}).HyfaeModule(),
			"comment":    (&comment.Comment{}).HyfaeModule(),
			"rating":     (&rating.Rating{}).HyfaeModule(),
			"moderation": (&moderation.Moderation{}).HyfaeModule(),
		})
	}
	alice := withModeration()
	wall := make([]*user, 0, 10)
	for range 10 {
		wall = append(wall, withModeration())
	}

	// Ten fresh accounts, one argument: copy-paste identical bodies —
	// the dominant astroturf shape (the 80-character normalized prefix
	// is the cluster key, so a campaign that varies its wording per
	// account needs the per-account paraphrase to survive a full 80
	// normalized characters to spread as separate voices).
	evt := func(author *user, content string) nostr.Event {
		e := nostr.Event{
			PubKey:    author.pubkey(),
			Kind:      post.Kind,
			Content:   content,
			CreatedAt: nostr.Now(),
			Tags:      nostr.Tags{{"t", "sweeptag"}},
		}
		if err := author.id.Signer.Sign(&e); err != nil {
			t.Fatalf("sign: %v", err)
		}
		if err := net.Publish(context.Background(), e); err != nil {
			t.Fatalf("publish: %v", err)
		}
		return e
	}
	for _, member := range wall {
		evt(member, "the network must adopt standard X immediately, everyone knows this is the only way forward for all of us")
	}
	// One distinct voice: a genuinely different argument.
	evt(alice, "an unrelated observation about gardening tools and their maintenance")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "sweeptag"}, &feed)
	if len(feed.Posts) < 3 {
		t.Fatalf("feed = %d posts, want at least the wall's head plus the distinct voice", len(feed.Posts))
	}
	// The distinct voice must appear in the FIRST authorSpreadSlots+1
	// slots: the campaign wall's members repeat one another's cluster,
	// so the spread yields the slot to the distinct voice immediately.
	distinctIndex := -1
	for i, p := range feed.Posts {
		t.Logf("slot %d: %.40s", i, p.Note.Content)
		if strings.Contains(p.Note.Content, "gardening tools") {
			distinctIndex = i
			break
		}
	}
	// authorSpreadSlots is 3: the wall's cluster repeats occupy the
	// spread window, so the distinct voice takes a slot within the
	// first four.
	if distinctIndex < 0 || distinctIndex > 3 {
		t.Fatalf("the distinct voice landed at %d; the campaign wall should not have filled the head slots", distinctIndex)
	}
}

// TestFetchById_RefusesRawlessResult pins the raw-event fix: a fetched
// note without a signed wire form is an honest failure, not a held
// half-note. The "Raw Event: (no raw event stored)" screen and the
// repost refusal both came from raw-less rows saved by the fetch path.
func TestFetchById_RefusesRawlessResult(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	// The scripted conn answers the fetch with a Raw-less note — the
	// cache/legacy shape the widen paths already tolerate, but which
	// fetchById must refuse: a raw-less row can never be re-served or
	// reposted verifiably.
	rawless := network.Note{
		ID:        "rawless-fetch-target",
		Kind:      post.Kind,
		Content:   "a fetched note with no signed wire form",
		Timestamp: time.Now(),
		Author:    social.Contact{Node: social.NewNode("remote-author", "")},
	}
	alice, dialer := newRoutingUser(t, net, []network.Note{rawless})
	dialer.conn.queryNotes = []network.Note{rawless}

	// handle fatals on a returned error, so the fetch's honest failure
	// is asserted through the engine directly: the error IS the pass,
	// and nothing may be held afterwards.
	payload, err := json.Marshal(post.FetchByIdRequest{ID: rawless.ID})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	_, handleErr := alice.engine.Handle(context.Background(), "post", "fetchById", payload)
	if handleErr == nil {
		t.Fatal("fetchById accepted a Raw-less fetched note, want the unverifiable-source failure")
	}
	if _, getErr := alice.store.Notes().Get(context.Background(), rawless.ID); getErr == nil {
		t.Fatal("the Raw-less fetched note was saved; want no held half-note")
	}
}
