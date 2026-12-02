package rating_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync"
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
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine and store — both post and rating
// modules registered, since rating a post needs the post module to have
// created (and locally indexed) it first.
type testNetwork interface {
	Publish(context.Context, nostr.Event) error
	Register(*engine.Engine)
}

type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

func newUser(t *testing.T, net testNetwork) *user {
	t.Helper()
	return newUserModules(t, net, map[string]module.ModuleInfo{
		"post":   (&post.Post{}).HyfaeModule(),
		"rating": (&rating.Rating{}).HyfaeModule(),
	})
}

// newUserModules boots an engine with an explicit module set, for the tests
// whose subject needs a module the standard newUser does not boot — the
// quarantine tests need moderation, whose predicate rating consults as a
// sibling seam.
func newUserModules(t *testing.T, net testNetwork, mods map[string]module.ModuleInfo) *user {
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

// withShortDebounce shortens rating.TrustShareDebounce for the duration of
// a test, restoring it afterward — Go test functions in this file run
// sequentially, so a leftover override never bleeds into another test.
func withShortDebounce(t *testing.T) {
	t.Helper()
	original := rating.TrustShareDebounce
	rating.TrustShareDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rating.TrustShareDebounce = original })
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

func TestRating_RatingAPostUpdatesTheAuthorsTrustUnderEveryTagItCarries(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang", "nostr"}}, &created)

	var rated rating.RateResponse
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: -1, Quality: 0.8}, &rated)

	// q = 0.8 asserts only positive confidence: R=(2q−1)=0.6, W=0.
	// The W=2, a=½ prior supplies no testimony, so P=(0.6+1)/(0.6+2)=8/13.
	const eightOver13 = 8.0 / 13
	if !approxEq(rated.UpdatedTrust["golang"], eightOver13) || !approxEq(rated.UpdatedTrust["nostr"], eightOver13) {
		t.Fatalf("UpdatedTrust = %+v, want P=8/13 under both golang and nostr (multi-tag post credits every tag)", rated.UpdatedTrust)
	}

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	if !trust.Found || !approxEq(trust.Score, eightOver13) {
		t.Fatalf("trust(golang, alice) from bob = %+v, want found=true score=8/13", trust)
	}
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "nostr", Person: alice.pubkey()}, &trust)
	if !trust.Found || !approxEq(trust.Score, eightOver13) {
		t.Fatalf("trust(nostr, alice) from bob = %+v, want found=true score=8/13", trust)
	}
}

func TestRating_NeutralQualityAbstainsWithoutCreatingEvidence(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	neutral := createPost(t, alice, "neutral", "golang")
	var rated rating.RateResponse
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: neutral.ID, Quality: 0.5}, &rated)
	if rated.UpdatedTrust["golang"] != 0.5 {
		t.Fatalf("neutral UpdatedTrust = %v, want the base-rate projection 0.5", rated.UpdatedTrust["golang"])
	}
	if ev, found := selfEvidence(t, bob, "golang", alice.pubkey()); found || ev.Mass() != 0 {
		t.Fatalf("neutral-only evidence = %+v found=%v, want no stored mass", ev, found)
	}
	if trust := trustOf(t, bob, "golang", alice.pubkey()); trust.Found {
		t.Fatalf("neutral-only trust = %+v, want unknown rather than P=0.5 presented as evidence", trust)
	}

	positive := createPost(t, alice, "positive", "golang")
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: positive.ID, Quality: 0.75}, nil)
	if ev, found := selfEvidence(t, bob, "golang", alice.pubkey()); !found || !approxEq(ev.R, 0.5) || ev.W != 0 {
		t.Fatalf("positive quality evidence = %+v found=%v, want {R:0.5 W:0}, with no minted negative mass", ev, found)
	}

	// Recomputing the decayed history with another neutral row must leave
	// the prior directional testimony untouched instead of diluting it.
	laterNeutral := createPost(t, alice, "later neutral", "golang")
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: laterNeutral.ID, Quality: 0.5}, nil)
	if ev, found := selfEvidence(t, bob, "golang", alice.pubkey()); !found || !approxEq(ev.R, 0.5) || ev.W != 0 {
		t.Fatalf("history after another neutral = %+v found=%v, want unchanged {R:0.5 W:0}", ev, found)
	}
	if trust := trustOf(t, bob, "golang", alice.pubkey()); !trust.Found || !approxEq(trust.Score, 0.6) {
		t.Fatalf("trust after neutral history = %+v, want P=(0.5+1)/(0.5+2)=0.6", trust)
	}
}

func TestRating_TrustAveragesAcrossMultipleRatingsOfTheSameAuthorUnderATag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var p1, p2 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "first", Tags: []string{"golang"}}, &p1)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "second", Tags: []string{"golang"}}, &p2)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: p1.Note.ID, Quality: 1.0}, nil)
	var rated rating.RateResponse
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: p2.Note.ID, Quality: 0.0}, &rated)

	if rated.UpdatedTrust["golang"] != 0.5 {
		t.Fatalf("UpdatedTrust[golang] = %v, want 0.5 (average of 1.0 and 0.0)", rated.UpdatedTrust["golang"])
	}
}

func TestRating_TrustIsPerTagNotGlobal(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var golangPost, rustPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "go", Tags: []string{"golang"}}, &golangPost)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "rust", Tags: []string{"rust"}}, &rustPost)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: golangPost.Note.ID, Quality: 1.0}, nil)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: rustPost.Note.ID, Quality: 0.0}, nil)

	var golangTrust, rustTrust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &golangTrust)
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "rust", Person: alice.pubkey()}, &rustTrust)

	if golangTrust.Score == rustTrust.Score {
		t.Fatalf("golang trust (%v) and rust trust (%v) should differ — there is no single overall trust number", golangTrust.Score, rustTrust.Score)
	}
}

func TestRating_ManualOverrideMakesAnUnratedPersonVisible(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var before rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &before)
	if before.Found {
		t.Fatalf("expected alice to have no trust score before any rating or override, got %+v", before)
	}

	var set rating.SetTrustResponse
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.6}, &set)
	if set.Score != 0.6 {
		t.Fatalf("setTrust response = %+v, want 0.6", set)
	}

	var after rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &after)
	// The 0.6 manual lean asserts R=(2·0.6−1)·4=0.8 and no W.
	// Its projection includes the unit base-rate prior, not invented
	// balancing testimony: P=(0.8+1)/(0.8+2)=9/14.
	if !after.Found || !approxEq(after.Score, 9.0/14) {
		t.Fatalf("trust after manual override = %+v, want found=true score=9/14 (directional override mass 0.8)", after)
	}
}

func TestRating_ADisputeResolvedInvalidCostsTheDisputerTrustInThatTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	// Bob is a trusted member of "golang" from carol's point of view.
	carol.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: bob.pubkey(), Score: 0.9}, nil)

	var disputed rating.DisputeResponse
	bob.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "golang"}, &disputed)
	if disputed.Dispute.Status != "pending" {
		t.Fatalf("dispute status = %q, want pending", disputed.Dispute.Status)
	}

	// Carol reviews it herself and judges it wrong.
	carol.handle(t, "rating", "resolveDispute", rating.ResolveDisputeRequest{
		PostID: created.Note.ID, Tag: "golang", DisputerPubkey: bob.pubkey(), Valid: false,
	}, nil)
	// Carol's 0.9 override is R=(2·0.9−1)·4=3.2, W=0. Halving its
	// mass leaves R=1.6, so P=(1.6+1)/(1.6+2)=13/18. Uncertainty
	// absorbs the removed half; no negative testimony appears.

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	if !approxEq(trust.Score, 13.0/18) {
		t.Fatalf("bob's trust after a wrongly-resolved dispute = %v, want 13/18 (positive override mass halved)", trust.Score)
	}
}

func TestRating_ADisputeResolvedValidDoesNotPenalizeTheDisputer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	carol.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: bob.pubkey(), Score: 0.9}, nil)

	bob.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "golang"}, nil)
	carol.handle(t, "rating", "resolveDispute", rating.ResolveDisputeRequest{
		PostID: created.Note.ID, Tag: "golang", DisputerPubkey: bob.pubkey(), Valid: true,
	}, nil)

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	// No penalty path ran: R=3.2 remains, so P=(3.2+1)/(3.2+2)=21/26.
	if math.Abs(trust.Score-21.0/26) > 1e-9 {
		t.Fatalf("bob's trust after a validly-resolved dispute = %v, want unchanged directional override P=21/26", trust.Score)
	}
}

func TestRating_RespondsWithAnErrorWhenRatingAnUnknownPost(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net)

	payload, _ := json.Marshal(rating.RateRequest{PostID: "does-not-exist", Quality: 1})
	_, err := bob.engine.Handle(context.Background(), "rating", "rate", payload)
	if err == nil {
		t.Fatal("expected rate to fail when the post doesn't exist locally")
	}
}

func TestRating_ValidateFailsWithoutStore(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"rating": (&rating.Rating{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no store configured")
	}
}

func TestRating_ValidateFailsWithoutIdentity(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()
	net := &enginetest.FakeNetwork{}
	_, err = engine.New(map[string]module.ModuleInfo{
		"rating": (&rating.Rating{}).HyfaeModule(),
	}, engine.WithPublisher(net), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no identity configured")
	}
}

func TestRating_ValidateFailsWithoutPublisher(t *testing.T) {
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
		"rating": (&rating.Rating{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithStore(store))
	if err == nil {
		t.Fatal("expected engine.New to fail Validate with no publisher configured")
	}
}

// failPublisher always fails to send, for proving local state (and the
// trust it already updated) survives a send failure rather than being
// lost or reported as an outright failure.
type failPublisher struct{}

func (failPublisher) Publish(context.Context, nostr.Event) error {
	return errors.New("send failed")
}

func TestRating_RateSucceedsAsUnpublishedWhenTheSendFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()
	// Bob's own engine, wired with a publisher that always fails, but he
	// still needs to see alice's post locally to rate it.
	if err := store.Notes().Save(context.Background(), created.Note); err != nil {
		t.Fatalf("seed note: %v", err)
	}
	bobEngine, err := engine.New(map[string]module.ModuleInfo{
		"rating": (&rating.Rating{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(failPublisher{}), engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer bobEngine.Shutdown(context.Background())

	payload, _ := json.Marshal(rating.RateRequest{PostID: created.Note.ID, Quality: 0.7})
	out, err := bobEngine.Handle(context.Background(), "rating", "rate", payload)
	if err != nil {
		t.Fatalf("Handle(rate): %v, want a successful (if unpublished) rate", err)
	}
	var resp rating.RateResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Published {
		t.Fatal("expected Published=false when the send failed")
	}
	// Quality 0.7 contributes R=(2·0.7−1)=0.4 only, so P=1.4/2.4=7/12.
	if !approxEq(resp.UpdatedTrust["golang"], 7.0/12) {
		t.Fatalf("UpdatedTrust = %+v, want P=7/12 locally despite the publish failure", resp.UpdatedTrust)
	}
}

func TestRating_DisputingATagNotOnThePostFails(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	payload, _ := json.Marshal(rating.DisputeRequest{PostID: created.Note.ID, Tag: "rust"})
	_, err := bob.engine.Handle(context.Background(), "rating", "dispute", payload)
	if err == nil {
		t.Fatal("expected dispute to fail for a tag the post never carried")
	}
}

func TestRating_ResolvingADisputeTwiceFailsAndDoesNotDoublePenalize(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	carol.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: bob.pubkey(), Score: 0.8}, nil)
	bob.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "golang"}, nil)

	resolveReq := rating.ResolveDisputeRequest{PostID: created.Note.ID, Tag: "golang", DisputerPubkey: bob.pubkey(), Valid: false}
	carol.handle(t, "rating", "resolveDispute", resolveReq, nil)

	payload, _ := json.Marshal(resolveReq)
	_, err := carol.engine.Handle(context.Background(), "rating", "resolveDispute", payload)
	if err == nil {
		t.Fatal("expected resolving an already-resolved dispute to fail")
	}

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	// The 0.8-lean override is R=2.4, W=0; halved once it is R=1.2,
	// hence P=(1.2+1)/(1.2+2)=11/16. The repository's already-resolved
	// rejection kept it at exactly one halving.
	if !approxEq(trust.Score, 11.0/16) {
		t.Fatalf("bob's trust after the rejected second resolution = %v, want 11/16 (mass halved exactly once)", trust.Score)
	}
}

func TestRating_RateRejectsOutOfRangeAxisValues(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	payload, _ := json.Marshal(rating.RateRequest{PostID: created.Note.ID, Quality: 1.5})
	if _, err := bob.engine.Handle(context.Background(), "rating", "rate", payload); err == nil {
		t.Fatal("expected rate to reject quality > 1")
	}
	payload, _ = json.Marshal(rating.RateRequest{PostID: created.Note.ID, Agreement: -2, Quality: 0.5})
	if _, err := bob.engine.Handle(context.Background(), "rating", "rate", payload); err == nil {
		t.Fatal("expected rate to reject agreement < -1")
	}
}

func TestRating_SetTrustRejectsOutOfRangeScore(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net)

	payload, _ := json.Marshal(rating.SetTrustRequest{Tag: "golang", Person: "someone", Score: 1.5})
	if _, err := bob.engine.Handle(context.Background(), "rating", "setTrust", payload); err == nil {
		t.Fatal("expected setTrust to reject a score outside [0,1]")
	}
}

func TestRating_ConcurrentRatingsOfDifferentPostsBySameRaterDoNotLoseUpdates(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	const n = 20
	postIDs := make([]string, n)
	for i := 0; i < n; i++ {
		var created post.CreateResponse
		// Distinct content per post: identical content from one author in
		// the same second hashes to one note id, collapsing all 20 rating
		// rows into one (the old average masked that; the evidence mass
		// correctly drops to a single unit).
		alice.handle(t, "post", "create", post.CreateRequest{Content: fmt.Sprintf("post %d", i), Tags: []string{"golang"}}, &created)
		postIDs[i] = created.Note.ID
	}

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(postID string) {
			defer wg.Done()
			payload, _ := json.Marshal(rating.RateRequest{PostID: postID, Quality: 1.0})
			if _, err := bob.engine.Handle(context.Background(), "rating", "rate", payload); err != nil {
				t.Errorf("Handle(rate): %v", err)
			}
		}(postIDs[i])
	}
	wg.Wait()

	// Every rating scored quality=1.0, so if none were lost to a
	// check-then-act race, the evidence must be r = 20, w = 0 (a lost
	// update drops a unit of mass and the lean stays pinned at 1.0 —
	// with evidence, what the race steals is certainty, not the mean).
	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	if trust.Score != 21.0/22 {
		t.Fatalf("trust after %d concurrent ratings = %v, want P=21/22 (a lost update would show a smaller mass — score pulled toward ½)", n, trust.Score)
	}
}

func TestRating_RestartDuringConcurrentRatingDoesNotRace(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			payload, _ := json.Marshal(rating.RateRequest{PostID: created.Note.ID, Quality: 0.5})
			bob.engine.Handle(context.Background(), "rating", "rate", payload)
		}
	}()

	for i := 0; i < 20; i++ {
		if err := bob.engine.Restart(context.Background(), "rating"); err != nil {
			t.Fatalf("Restart: %v", err)
		}
	}
	close(stop)
	wg.Wait()
}

// ─── Ticket 09: trust propagation ──────────────────────────────────────────────

func TestRating_PropagatesAFriendsQualityRatingToAnUnratedPerson(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	// Bob must already trust alice's judgment in "golang" for her opinions
	// to propagate to him at all — trusting a friend's taste in a topic is
	// itself a form of direct trust, built the same way as any other.
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)

	// Bob has never rated (or even heard of) carol before this.
	var before rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &before)
	if before.Found {
		t.Fatalf("expected bob to have no trust score for carol yet, got %+v", before)
	}

	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var after rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &after)
	if !after.Found || after.Score <= 0 {
		t.Fatalf("bob's trust in carol after alice's broadcast = %+v, want a positive propagated score", after)
	}
}

func TestRating_PropagatedTrustSurvivesRestart(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var before rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &before)
	if !before.Found || before.Score <= 0 {
		t.Fatalf("expected a propagated trust score for carol before restart, got %+v", before)
	}

	// Provision rebuilds bob's engine from scratch on Restart; it must
	// rehydrate from the persisted peer matrix, not just the self vector,
	// or previously-ingested friends' propagated trust silently vanishes.
	if err := bob.engine.Restart(context.Background(), "rating"); err != nil {
		t.Fatalf("Restart: %v", err)
	}

	var after rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &after)
	if !after.Found || after.Score != before.Score {
		t.Fatalf("trust in carol after restart = %+v, want it unchanged from before restart (%+v)", after, before)
	}
}

func TestRating_TrustSharesArePublicSignedEventsAndPropagateWithoutFollows(t *testing.T) {
	withShortDebounce(t)
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: carolPost(t, carol), Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)
	shares := net.OfKind(rating.KindTrustShare)
	if len(shares) != 1 {
		t.Fatalf("published trust-shares = %d, want 1", len(shares))
	}
	share := shares[0]
	if share.Kind != rating.KindTrustShare || share.PubKey != alice.pubkey() ||
		share.Content == "" || len(share.Tags) != 0 {
		t.Fatalf("wire event = %+v, want a plain public kind-8803 event with no recipient tags", share)
	}
	if ok, err := share.CheckSignature(); err != nil || !ok {
		t.Fatalf("public trust-share signature: ok=%v err=%v", ok, err)
	}

	// Bob neither follows nor has any other relationship with alice. His
	// explicit trust in her judgment, not a relationship gate, admits it.
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)
	bob.engine.DeliverEvent(&share)
	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || trust.Score <= 0 {
		t.Fatalf("trust after public non-followed share = %+v, want positive propagated trust", trust)
	}
}

func carolPost(t *testing.T, author *user) string {
	t.Helper()
	var created post.CreateResponse
	author.handle(t, "post", "create", post.CreateRequest{Content: "public trust-share", Tags: []string{"golang"}}, &created)
	return created.Note.ID
}

// signedTrustShare builds one v2 hot-slice event (trust-share-slices):
// a single-cell partial whose stamp is now — fresh enough that the
// receiver's stamp arbitration accepts it and no decay shifts the
// arithmetic the assertions pin.
func signedTrustShare(t *testing.T, sender *user, tag, target string, ev wot.Evidence) nostr.Event {
	t.Helper()
	content, err := json.Marshal(map[string]any{
		"mode": "partial",
		"cells": []map[string]any{{
			"tag": tag, "target": target, "r": ev.R, "w": ev.W,
			"stamp": time.Now().Unix(),
		}},
	})
	if err != nil {
		t.Fatalf("marshal trust-share: %v", err)
	}
	evt := nostr.Event{
		PubKey:    sender.pubkey(),
		Kind:      rating.KindTrustShare,
		Content:   string(content),
		CreatedAt: nostr.Now(),
	}
	if err := sender.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign trust-share: %v", err)
	}
	return evt
}

func deliverTrustShare(receiver *user, evt nostr.Event) {
	receiver.engine.DeliverEvent(&evt)
}

// peerCellR fishes one sender's stored evidence out of the flat cell
// list the stamped store returns.
func peerCellR(cells []wot.PeerCell, sender, tag, target string) float64 {
	for _, c := range cells {
		if c.Sender == sender && c.Tag == tag && c.Target == target {
			return c.Ev.R
		}
	}
	return math.NaN()
}

func TestRating_IgnoresOwnPublicTrustShareEcho(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	target := newUser(t, net)

	deliverTrustShare(self, signedTrustShare(t, self, "golang", target.pubkey(), wot.Evidence{R: 9}))

	cells, err := self.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("LoadPeerCells: %v", err)
	}
	if len(cells) != 0 {
		t.Fatalf("own public echo entered peer matrix: %+v", cells)
	}
}

func TestRating_UnknownPublicShareGetsAllowanceButNotPeerMatrixAdmission(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	sender := newUser(t, net)
	receiver := newUser(t, net)
	target := newUser(t, net)

	deliverTrustShare(receiver, signedTrustShare(t, sender, "golang", target.pubkey(), wot.Evidence{R: 9}))

	cells, err := receiver.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("LoadPeerCells: %v", err)
	}
	if len(cells) != 0 {
		t.Fatalf("unknown sender's testimony entered peer matrix: %+v", cells)
	}
}

func TestRating_IncomingPublicSharesUseTrustShareBudget(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	sender := newUser(t, net)
	receiver := newUser(t, net)
	target := newUser(t, net)

	// Keep the sender inside the intended gate band. A 0.55 lean creates
	// R=0.4, so P=(0.4+1)/(0.4+2)=7/12≈0.5833: above MergePeerCells' 0.1
	// line but below ClassifyTrust's 0.6 trusted line. The thirteenth
	// event must therefore hit the bounded unknown allowance.
	receiver.handle(t, "rating", "setTrust", rating.SetTrustRequest{
		Person: sender.pubkey(), Score: 0.55,
	}, nil)
	for i := 1; i <= network.EmissionBudgetTrustShare+1; i++ {
		deliverTrustShare(receiver, signedTrustShare(t, sender, "golang", target.pubkey(), wot.Evidence{R: float64(i)}))
	}

	cells, err := receiver.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("LoadPeerCells: %v", err)
	}
	got := peerCellR(cells, sender.pubkey(), "golang", target.pubkey())
	if got != network.EmissionBudgetTrustShare {
		t.Fatalf("last admitted evidence R = %v, want %d (event %d must be dropped)",
			got, network.EmissionBudgetTrustShare, network.EmissionBudgetTrustShare+1)
	}
}

// signedRefreshChunk builds one v2 refresh event (trust-share-slices): a
// chunk of a complete-vector sequence with its framing fields.
func signedRefreshChunk(t *testing.T, sender *user, epoch string, index, count int, complete bool, cells ...map[string]any) nostr.Event {
	t.Helper()
	content, err := json.Marshal(map[string]any{
		"mode": "refresh", "epoch": epoch, "index": index, "count": count,
		"complete": complete, "cells": cells,
	})
	if err != nil {
		t.Fatalf("marshal refresh chunk: %v", err)
	}
	evt := nostr.Event{
		PubKey:    sender.pubkey(),
		Kind:      rating.KindTrustShare,
		Content:   string(content),
		CreatedAt: nostr.Now(),
	}
	if err := sender.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign refresh chunk: %v", err)
	}
	return evt
}

func shareCell(tag, target string, r float64) map[string]any {
	return map[string]any{"tag": tag, "target": target, "r": r, "w": 0.0, "stamp": time.Now().Unix()}
}

// TestRating_RefreshChunksRetractOnlyWhenComplete is the GC contract's
// black-box pin: chunked refreshes merge as they arrive, but the
// retraction (CompletePeerRefresh) fires only when the sequence verifies
// complete — a gap must never masquerade as the sender retracting.
func TestRating_RefreshChunksRetractOnlyWhenComplete(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	receiver := newUser(t, net)
	sender := newUser(t, net)
	target := newUser(t, net)
	other := newUser(t, net)

	// The gate: MergePeerCells only admits a sender the receiver scores
	// above IngestThreshold.
	receiver.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: sender.pubkey(), Score: 0.8}, nil)

	// A hot slice plants one cell (target).
	deliverTrustShare(receiver, signedTrustShare(t, sender, "golang", target.pubkey(), wot.Evidence{R: 6}))
	cells, err := receiver.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("load after hot slice: %v", err)
	}
	if peerCellR(cells, sender.pubkey(), "golang", target.pubkey()) != 6 {
		t.Fatalf("hot slice never landed: %+v", cells)
	}

	// Chunk 0 of a two-chunk refresh carries target2 only. Incomplete:
	// merge happens, no retraction — the hot slice's target must survive.
	deliverTrustShare(receiver, signedRefreshChunk(t, sender, "e1", 0, 2, false,
		shareCell("golang", other.pubkey(), 2)))
	cells, err = receiver.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("load after chunk 0: %v", err)
	}
	if peerCellR(cells, sender.pubkey(), "golang", target.pubkey()) != 6 {
		t.Fatalf("incomplete sequence retracted a cell: %+v", cells)
	}
	if peerCellR(cells, sender.pubkey(), "golang", other.pubkey()) != 2 {
		t.Fatalf("chunk 0 never merged: %+v", cells)
	}

	// Chunk 1 completes the sequence: the keep-set is exactly the pass's
	// enumeration, and the unmentioned target is retracted.
	deliverTrustShare(receiver, signedRefreshChunk(t, sender, "e1", 1, 2, true,
		shareCell("golang", other.pubkey(), 2)))
	cells, err = receiver.store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("load after chunk 1: %v", err)
	}
	if got := peerCellR(cells, sender.pubkey(), "golang", target.pubkey()); got == 6 {
		t.Fatalf("complete pass must retract the unmentioned target: %+v", cells)
	}
	if peerCellR(cells, sender.pubkey(), "golang", other.pubkey()) != 2 {
		t.Fatalf("complete pass must keep its enumerated cells: %+v", cells)
	}
}

func TestRating_DoesNotRelayAFriendsPropagatedOpinionsFurther(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	dave := newUser(t, net)
	// carol is NOT alice's friend — nothing alice says should ever reach
	// carol, whether directly or relayed through bob.

	var created post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	// Confirm bob actually did learn about dave via alice first.
	var bobTrust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: dave.pubkey()}, &bobTrust)
	if !bobTrust.Found {
		t.Fatal("expected bob to have learned about dave via alice's propagated rating")
	}

	// Now bob rates something of his own, triggering his own broadcast to
	// carol — his broadcast must carry only his own direct opinions
	// (selfVector), never what he learned from alice (peerMatrix).
	var carolPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "carol's own post", Tags: []string{"rust"}}, &carolPost)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: carolPost.Note.ID, Quality: 0.5}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var carolTrust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: dave.pubkey()}, &carolTrust)
	if carolTrust.Found {
		t.Fatalf("carol's trust in dave = %+v, want not found — bob must never relay alice's opinion of dave to carol", carolTrust)
	}
}

func TestRating_PropagatedTrustReflectsOnlyQualityNeverAgreement(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)

	// Alice rates with high quality but strong disagreement — propagated
	// trust must reflect only the quality axis.
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: -1, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found {
		t.Fatal("expected a propagated trust score for carol")
	}
	// Bob's directional override is R=2.4, giving trust belief bT=6/11
	// and uncertainty 5/11. Alice's q=0.9 report is R=0.8, W=0, or
	// ⟨b,d,u⟩=⟨2/7,0,5/7⟩. Discounting gives b′=12/77,
	// u′=5/11+(6/11)(5/7)=65/77, d′=0, hence R′=2b′/u′=24/65
	// and fused P=(24/65+1)/(24/65+2)=89/154. Agreement never enters.
	const want = 89.0 / 154
	if math.Abs(trust.Score-want) > 1e-9 {
		t.Fatalf("propagated trust = %v, want the discounted quality-only fusion %v", trust.Score, want)
	}
}

func TestRating_FriendAgreementsShowsRealValuesOrderedByTrustNeverBlended(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	alice := newUser(t, net)
	bob := newUser(t, net)
	dave := newUser(t, net)

	var created post.CreateResponse
	dave.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1, Quality: 0.5}, nil)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: -1, Quality: 0.5}, nil)

	// self trusts bob more than alice, so bob's real, individually-stated
	// disagreement must surface first, never blended with alice's.
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.3}, nil)
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: bob.pubkey(), Score: 0.9}, nil)

	var got rating.FollowedAgreementsResponse
	self.handle(t, "rating", "followedAgreements", rating.FollowedAgreementsRequest{PostID: created.Note.ID}, &got)
	if len(got.Agreements) != 0 {
		t.Fatalf("followedAgreements before befriending anyone = %+v, want empty (neither alice nor bob is self's friend)", got.Agreements)
	}

	if err := self.store.Follows().ReplaceAll(context.Background(), self.pubkey(),
		[]string{alice.pubkey(), bob.pubkey()}, 1); err != nil {
		t.Fatalf("seed follows: %v", err)
	}
	self.handle(t, "rating", "followedAgreements", rating.FollowedAgreementsRequest{PostID: created.Note.ID}, &got)
	if len(got.Agreements) != 2 {
		t.Fatalf("followedAgreements = %+v, want exactly 2 (alice and bob)", got.Agreements)
	}
	if got.Agreements[0].FollowedPubkey != bob.pubkey() || got.Agreements[0].Agreement != -1 {
		t.Fatalf("most-trusted entry = %+v, want bob's real agreement=-1 first", got.Agreements[0])
	}
	if got.Agreements[1].FollowedPubkey != alice.pubkey() || got.Agreements[1].Agreement != 1 {
		t.Fatalf("second entry = %+v, want alice's real agreement=1", got.Agreements[1])
	}
}

// TestRating_DisputesForPostListsThePostsDisputes pins the read the
// post screen's repair list renders: dispute, then read the post's
// disputes back — most recent first, everyone's, not just self's.
func TestRating_DisputesForPostListsThePostsDisputes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	var none rating.DisputesForPostResponse
	alice.handle(t, "rating", "disputesFor", rating.DisputesForPostRequest{PostID: created.Note.ID}, &none)
	if len(none.Disputes) != 0 {
		t.Fatalf("disputes before any dispute = %v, want empty", none.Disputes)
	}

	bob.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "golang"}, nil)

	var listed rating.DisputesForPostResponse
	alice.handle(t, "rating", "disputesFor", rating.DisputesForPostRequest{PostID: created.Note.ID}, &listed)
	if len(listed.Disputes) != 1 {
		t.Fatalf("disputes = %v, want exactly bob's", listed.Disputes)
	}
	d := listed.Disputes[0]
	if d.DisputerPubkey != bob.pubkey() || d.Tag != "golang" || d.Status != "pending" {
		t.Fatalf("dispute = %+v, want bob/golang/pending", d)
	}

	// An empty post id is a client error, not a full-table read.
	var empty struct{}
	_ = empty
	payload, _ := json.Marshal(rating.DisputesForPostRequest{PostID: ""})
	if _, err := alice.engine.Handle(context.Background(), "rating", "disputesFor", payload); err == nil {
		t.Fatal("empty postId should be rejected")
	}
}

// TestRating_DisputeTimestampsFollowTheClockSeam pins the rebindable
// Now() seam on the dispute path: two disputes filed ten fake-seconds
// apart order most-recent-first by THEIR stamps. The old wall-clock
// stamps (time.Now/nostr.Now bypasses) made both rows share the same
// real second under a fake clock and left the read order arbitrary.
func TestRating_DisputeTimestampsFollowTheClockSeam(t *testing.T) {
	savedNow := rating.Now
	t.Cleanup(func() { rating.Now = savedNow })
	cur := time.Now()
	rating.Now = func() time.Time { return cur }

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	bob.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "golang"}, nil)
	cur = cur.Add(10 * time.Second)
	carol.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "golang"}, nil)

	var listed rating.DisputesForPostResponse
	alice.handle(t, "rating", "disputesFor", rating.DisputesForPostRequest{PostID: created.Note.ID}, &listed)
	if len(listed.Disputes) != 2 {
		t.Fatalf("disputes = %v, want both rows", listed.Disputes)
	}
	if listed.Disputes[0].DisputerPubkey != carol.pubkey() {
		t.Fatalf("newest dispute = %s, want carol (filed 10 fake-seconds later)", listed.Disputes[0].DisputerPubkey)
	}
	if listed.Disputes[0].CreatedAt != listed.Disputes[1].CreatedAt+10 {
		t.Fatalf("stamps %d and %d, want exactly 10 fake-seconds apart", listed.Disputes[0].CreatedAt, listed.Disputes[1].CreatedAt)
	}
}

// TestRating_DisputeTagIsNormalizedCaseInsensitively pins the ADR-0010
// normalization on the dispute path end to end: disputing "Golang" on a
// post tagged "golang" finds the post's tag, stores the normalized key,
// and a resolver's "GOLANG" spelling finds the same row — so one
// logical tag never splinters into per-casing dispute records.
func TestRating_DisputeTagIsNormalizedCaseInsensitively(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	carol.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: bob.pubkey(), Score: 0.9}, nil)

	var disputed rating.DisputeResponse
	bob.handle(t, "rating", "dispute", rating.DisputeRequest{PostID: created.Note.ID, Tag: "Golang"}, &disputed)
	if disputed.Dispute.Status != "pending" {
		t.Fatalf("dispute status = %q, want pending (differently-cased tag must still match the post)", disputed.Dispute.Status)
	}
	if disputed.Dispute.Tag != "golang" {
		t.Fatalf("stored dispute tag = %q, want the normalized %q", disputed.Dispute.Tag, "golang")
	}

	carol.handle(t, "rating", "resolveDispute", rating.ResolveDisputeRequest{
		PostID: created.Note.ID, Tag: "GOLANG", DisputerPubkey: bob.pubkey(), Valid: false,
	}, nil)

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	// The resolution found the dispute under its normalized key and the
	// penalty ran: halving R=3.2 gives P=13/18 (same arithmetic as the
	// same-case resolution test).
	if !approxEq(trust.Score, 13.0/18) {
		t.Fatalf("bob's trust after resolving the differently-cased dispute = %v, want 13/18", trust.Score)
	}
}

func TestRating_IngestNotifiesThePostAuthorButNotTheSelfRater(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)

	payload, _ := json.Marshal(struct {
		Agreement float64 `json:"agreement"`
		Quality   float64 `json:"quality"`
	}{Agreement: 0.5, Quality: 0.9})
	evt := &nostr.Event{
		ID:      "rating-from-bob",
		PubKey:  "bob",
		Kind:    rating.KindRating,
		Content: string(payload),
		Tags: nostr.Tags{
			{"e", created.Note.ID},
			{"p", alice.pubkey()},
			{"t", "golang"},
		},
	}

	notifier := &module.MemoryNotifier{}
	ctx := module.Context{
		Context: context.Background(),
		Store:   alice.store,
		Notify:  notifier,
	}
	ingest := ratingHandle(t)
	if err := ingest(ctx, evt); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	notifs := notifier.All()
	if len(notifs) != 1 {
		t.Fatalf("notifications = %d, want exactly one (bob's rating of alice's post)", len(notifs))
	}
	n := notifs[0]
	// Module is filled in by the host's pre-bound notifier at dispatch
	// time, so a direct Handle call can't assert it — Type and For are
	// what this module owns.
	if n.Type != "post.rated" || n.For != alice.pubkey() {
		t.Fatalf("notification = %+v, want post.rated for alice", n)
	}
	var p struct {
		PostID string  `json:"postId"`
		Rater  string  `json:"rater"`
		Tag    string  `json:"tag"`
		Value  float64 `json:"quality"`
	}
	if err := json.Unmarshal(mustMarshal(t, n.Payload), &p); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if p.PostID != created.Note.ID || p.Rater != "bob" || p.Tag != "golang" || p.Value != 0.9 {
		t.Fatalf("payload = %+v, want bob's rating of the post under golang at 0.9", p)
	}

	// The same rating authored by alice — the post's own author — must
	// not notify: ADR 0024's skip-when-signer-is-the-interested-party rule.
	notifier2 := &module.MemoryNotifier{}
	ctx2 := module.Context{Context: context.Background(), Store: alice.store, Notify: notifier2}
	selfEvt := &nostr.Event{
		ID: "self-rating", PubKey: alice.pubkey(), Kind: rating.KindRating, Content: string(payload),
		Tags: evt.Tags,
	}
	if err := ingest(ctx2, selfEvt); err != nil {
		t.Fatalf("ingest self: %v", err)
	}
	if got := len(notifier2.All()); got != 0 {
		t.Fatalf("self-authored rating produced %d notifications, want 0", got)
	}
}

// ratingHandle pulls the "ratings" subscription's Handle out of a fresh
// module instance, the same boundary the engine dispatches through.
func ratingHandle(t *testing.T) func(module.Context, *nostr.Event) error {
	t.Helper()
	for _, sub := range (&rating.Rating{}).Subscriptions() {
		if sub.Name == "ratings" {
			return sub.Handle
		}
	}
	t.Fatal(`no "ratings" subscription found`)
	return nil
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func TestRating_HistoryListsSelfRatingsNewestFirstWithFilterAndCap(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var first, second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "first post", Tags: []string{"mycology"}}, &first)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "second post", Tags: []string{"golang"}}, &second)
	var bobPost post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "bob's own", Tags: []string{"golang"}}, &bobPost)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: first.Note.ID, Agreement: 0.5, Quality: 0.4}, nil)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: second.Note.ID, Agreement: -0.5, Quality: 0.9}, nil)
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: bobPost.Note.ID, Agreement: 1, Quality: 1}, nil)

	// Unfiltered: exactly bob's own two ratings, newest first, each carrying
	// the rated post's excerpt and tags for the history screen.
	var hist rating.HistoryResponse
	bob.handle(t, "rating", "history", rating.HistoryRequest{}, &hist)
	if len(hist.Ratings) != 2 {
		t.Fatalf("history returned %d rows, want 2 (only self's own): %+v", len(hist.Ratings), hist.Ratings)
	}
	// Both ratings were created in the same nostr.Now() second, so
	// created_at ties and the post-id tiebreak orders arbitrarily — assert
	// the weak newest-first property (non-increasing createdAt) plus the
	// exact row set, not one specific arrangement.
	if hist.Ratings[0].CreatedAt < hist.Ratings[1].CreatedAt {
		t.Fatalf("history not newest-first: createdAt [%d, %d]", hist.Ratings[0].CreatedAt, hist.Ratings[1].CreatedAt)
	}
	seen := map[string]bool{}
	for _, rt := range hist.Ratings {
		seen[rt.PostID] = true
	}
	if !seen[first.Note.ID] || !seen[second.Note.ID] {
		t.Fatalf("history rows = %v, want both %s and %s", seen, first.Note.ID, second.Note.ID)
	}
	if hist.Ratings[0].RaterPubkey != bob.pubkey() {
		t.Fatalf("history row rater = %s, want bob (first-person)", hist.Ratings[0].RaterPubkey)
	}
	// Both rows tie on createdAt; check each row's joined fields against
	// its own post rather than assuming an arrangement.
	excerptOf := map[string]string{first.Note.ID: "first post", second.Note.ID: "second post"}
	tagsOf := map[string]string{first.Note.ID: "mycology", second.Note.ID: "golang"}
	for _, row := range hist.Ratings {
		if row.Excerpt != excerptOf[row.PostID] {
			t.Fatalf("history row %s excerpt = %q, want %q", row.PostID, row.Excerpt, excerptOf[row.PostID])
		}
		if len(row.Tags) != 1 || row.Tags[0] != tagsOf[row.PostID] {
			t.Fatalf("history row %s tags = %v, want [%s]", row.PostID, row.Tags, tagsOf[row.PostID])
		}
	}

	// Per-person filter: only the one ratee's row.
	var filtered rating.HistoryResponse
	bob.handle(t, "rating", "history", rating.HistoryRequest{Person: alice.pubkey()}, &filtered)
	if len(filtered.Ratings) != 2 {
		t.Fatalf("filtered history returned %d rows, want 2 (both of alice's posts)", len(filtered.Ratings))
	}

	// Limit caps the list.
	var capped rating.HistoryResponse
	bob.handle(t, "rating", "history", rating.HistoryRequest{Limit: 1}, &capped)
	if len(capped.Ratings) != 1 {
		t.Fatalf("capped history has %d rows, want 1", len(capped.Ratings))
	}

	// The other side sees only their own single rating.
	var aliceHist rating.HistoryResponse
	alice.handle(t, "rating", "history", rating.HistoryRequest{}, &aliceHist)
	if len(aliceHist.Ratings) != 1 || aliceHist.Ratings[0].PostID != bobPost.Note.ID {
		t.Fatalf("alice's history = %+v, want exactly [bob's post]", aliceHist.Ratings)
	}
}

// TestRating_TrustForPersonBatchesPerTagTrust (trust-surfacing ticket 01):
// one op returns the viewer's trust in the author under each requested
// tag, absent for tags never rated — never a fake zero spoke.
func TestRating_TrustForPersonBatchesPerTagTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var golangPost, rustPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "go", Tags: []string{"golang"}}, &golangPost)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "rust", Tags: []string{"rust"}}, &rustPost)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: golangPost.Note.ID, Quality: 1.0}, nil)

	var resp rating.TrustForPersonResponse
	bob.handle(t, "rating", "trustForPerson", rating.TrustForPersonRequest{
		Person: alice.pubkey(), Tags: []string{"golang", "rust"},
	}, &resp)
	// One rating of quality 1.0 → P = (1+1)/3 = 2/3 (rust never rated —
	// absent, not zero).
	if len(resp.Trust) != 1 || resp.Trust["golang"] != 2.0/3 {
		t.Fatalf("trustForPerson = %+v, want only golang:2/3 (rust never rated — absent, not zero)", resp.Trust)
	}
}

// TestRating_TrustBreakdownDecomposesTheFusedScore (trust-breakdown
// feature): the "why this number" op answers with the live engine's
// ExplainScore split — the fused total must equal the number
// trustForPerson reports on the same instant, and every peer row must
// carry the pipeline's own intermediate values (trust weight, reported
// evidence, discounted body), recomputed here through the same wot
// primitives rather than hand-derived constants.
func TestRating_TrustBreakdownDecomposesTheFusedScore(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	// The propagation precondition: bob voices trust in alice's golang
	// judgment before her opinions can propagate to him at all.
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)
	// alice rates carol's post; her trust-share broadcast carries the
	// cell to bob's peer matrix.
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var resp rating.TrustBreakdownResponse
	bob.handle(t, "rating", "trustBreakdown", rating.TrustBreakdownRequest{
		Person: carol.pubkey(), Tags: []string{"golang"},
	}, &resp)
	tag, explained := resp.Tags["golang"]
	if !explained || !tag.Explained || len(tag.Peers) != 1 {
		t.Fatalf("trustBreakdown(golang) = %+v, want explained with exactly one peer row", tag)
	}

	// The row's arithmetic, independently: bob's lean-0.8 trust in alice
	// (setTrust's directional pseudo-evidence), alice's single 0.9 quality
	// rating landed as {R:0.8, W:0} (no decay — same instant), and
	// the discount the engine folded between them.
	row := tag.Peers[0]
	if row.Pubkey != alice.pubkey() || row.Followed {
		t.Fatalf("peer row = %+v, want alice's pubkey with no followed relationship", row)
	}
	trustEv := wot.FromLean(0.8, wot.OverrideMass)
	_, _, trustU := trustEv.Opinion()
	if math.Abs(row.TrustP-trustEv.P()) > 1e-9 || math.Abs(row.TrustU-trustU) > 1e-9 {
		t.Fatalf("peer trust weight = P %v, u %v, want %v / %v", row.TrustP, row.TrustU, trustEv.P(), trustU)
	}
	reported := wot.Evidence{R: 0.8}
	if math.Abs(row.ReportedR-reported.R) > 1e-9 || math.Abs(row.ReportedW-reported.W) > 1e-9 {
		t.Fatalf("row reported = {%v, %v}, want %v", row.ReportedR, row.ReportedW, reported)
	}
	disc := wot.Discount(trustEv, reported)
	if math.Abs(row.DiscountedR-disc.R) > 1e-9 || math.Abs(row.DiscountedW-disc.W) > 1e-9 {
		t.Fatalf("row discounted = {%v, %v}, want %v", row.DiscountedR, row.DiscountedW, disc)
	}

	// The split's pot: no own evidence about carol, so the fused total is
	// the one discounted row — and its projection is the number the post
	// card already shows.
	if tag.OwnR != 0 || tag.OwnW != 0 {
		t.Fatalf("own cell = {%v, %v}, want mass 0 (bob never rated carol)", tag.OwnR, tag.OwnW)
	}
	if math.Abs(tag.FusedR-disc.R) > 1e-9 || math.Abs(tag.FusedW-disc.W) > 1e-9 {
		t.Fatalf("fused = {%v, %v}, want the single discounted row %v", tag.FusedR, tag.FusedW, disc)
	}
	var depth rating.TrustForPersonResponse
	bob.handle(t, "rating", "trustForPerson", rating.TrustForPersonRequest{
		Person: carol.pubkey(), Tags: []string{"golang"},
	}, &depth)
	if math.Abs(tag.FusedP-depth.Trust["golang"]) > 1e-12 {
		t.Fatalf("breakdown fusedP %v != trustForPerson %v on the same instant", tag.FusedP, depth.Trust["golang"])
	}
}

// TestRating_TrustBreakdownOwnOnlyAndAbsent (trust-breakdown feature):
// the sheet's two honest states. Bob rates carol's post himself, with no
// friends and no peer traffic: the own cell is the whole pot, zero peer
// rows. And a tag nothing speaks under comes back Explained=false with
// an empty (non-null) peers array — the absent state is a flag and a
// sentence for the UI, never an error or a zero badge.
func TestRating_TrustBreakdownOwnOnlyAndAbsent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	var resp rating.TrustBreakdownResponse
	bob.handle(t, "rating", "trustBreakdown", rating.TrustBreakdownRequest{
		Person: carol.pubkey(), Tags: []string{"golang", "rust"},
	}, &resp)

	own := resp.Tags["golang"]
	if !own.Explained || own.OwnR != 1.0 || own.OwnW != 0 || len(own.Peers) != 0 {
		t.Fatalf("golang = %+v, want explained with own {1, 0} and no peers", own)
	}
	// One quality-1.0 rating → P = (1+1)/(1+0+2) = 2/3, the same number
	// trustForPerson reports.
	if math.Abs(own.FusedP-2.0/3) > 1e-9 {
		t.Fatalf("fusedP = %v, want 2/3 for a single quality-1.0 rating", own.FusedP)
	}

	absent, present := resp.Tags["rust"]
	if !present || absent.Explained || absent.Peers == nil || len(absent.Peers) != 0 {
		t.Fatalf("rust = %+v (present %v), want Explained=false with an empty, non-null peers array", absent, present)
	}
}

// TestRating_FriendTrustOfAggregatesPeerReports (trust-surfacing ticket
// 01): the own-profile radar's read. Two friends' trust shares each
// carry self under a tag; the op averages their reports and derives
// the tag set from the data.
func TestRating_FriendTrustOfAggregatesPeerReports(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	self := newUser(t, net)
	friend1 := newUser(t, net)
	friend2 := newUser(t, net)

	// The real flow's precondition, mirroring the propagation tests:
	// MergePeerCells' gatekeeping only writes a sender's rows when self
	// trusts them, so self must trust both friends under the tag
	// before their shares can land in its peer matrix.
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{
		Tag: "mycology", Person: friend1.pubkey(), Score: 0.8}, nil)
	self.handle(t, "rating", "setTrust", rating.SetTrustRequest{
		Tag: "mycology", Person: friend2.pubkey(), Score: 0.8}, nil)

	// Both friends' ingested trust shares report self under mycology:
	// friend1 at projected P = 0.8 (r = 3, w = 0 under the W = 2 prior),
	// friend2 at P = 0.9 (r = 8) — written the way ingestTrustShare would
	// have landed them (the friendship-sender check and the ingest path
	// itself are the propagation tests' subject). Exact-P evidence:
	// P = (r + a·W)/(r+w+W) with a = ½, W = 2.
	ctx := context.Background()
	now := time.Now()
	if err := self.store.WoT().SavePeerCells(ctx, friend1.pubkey(),
		[]wot.PeerCell{{Sender: friend1.pubkey(), Tag: "mycology", Target: self.pubkey(),
			Ev: wot.Evidence{R: 3}, Stamp: now, LastSeen: now}}); err != nil {
		t.Fatalf("self SavePeerCells(f1): %v", err)
	}
	if err := self.store.WoT().SavePeerCells(ctx, friend2.pubkey(),
		[]wot.PeerCell{{Sender: friend2.pubkey(), Tag: "mycology", Target: self.pubkey(),
			Ev: wot.Evidence{R: 8}, Stamp: now, LastSeen: now}}); err != nil {
		t.Fatalf("self SavePeerCells(f2): %v", err)
	}

	var resp rating.FollowedTrustOfResponse
	self.handle(t, "rating", "followedTrustOf", struct{}{}, &resp)
	want := (0.8 + 0.9) / 2
	if len(resp.Tags) != 1 || resp.Tags[0].Tag != "mycology" ||
		math.Abs(resp.Tags[0].Score-want) > 1e-9 || resp.Tags[0].Peers != 2 {
		t.Fatalf("followedTrustOf = %+v, want one axis mycology:%v over 2 peers", resp.Tags, want)
	}
}

// withShortAskWindow shortens rating.AskCoalesceWindow for the duration
// of a test, same seam shape as withShortDebounce.
func withShortAskWindow(t *testing.T) {
	t.Helper()
	original := rating.AskCoalesceWindow
	rating.AskCoalesceWindow = 20 * time.Millisecond
	t.Cleanup(func() { rating.AskCoalesceWindow = original })
}

// deliverTrustAsk hands one signed ask event straight to the engine, the
// shape the pump delivers module subscriptions with.
func deliverTrustAsk(t *testing.T, receiver *user, asker *user, author string, cursor int64) {
	t.Helper()
	content, err := json.Marshal(map[string]any{"author": author, "cursor": cursor})
	if err != nil {
		t.Fatalf("marshal ask: %v", err)
	}
	evt := nostr.Event{
		PubKey:    asker.pubkey(),
		Kind:      network.KindTrustAsk,
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{nostr.Tag{"p", author}},
	}
	if err := asker.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign ask: %v", err)
	}
	receiver.engine.DeliverEvent(&evt)
}

func refreshSequences(net *enginetest.RecordingNet) map[string][]nostr.Event {
	out := map[string][]nostr.Event{}
	for _, evt := range net.OfKind(rating.KindTrustShare) {
		var w struct {
			Mode  string `json:"mode"`
			Epoch string `json:"epoch"`
			Index int    `json:"index"`
			Count int    `json:"count"`
			Compl bool   `json:"complete"`
		}
		if json.Unmarshal([]byte(evt.Content), &w) != nil || w.Mode != "refresh" {
			continue
		}
		out[w.Epoch] = append(out[w.Epoch], evt)
	}
	return out
}

// TestRating_CoalescedAsksAnswerWithOnePublicRefresh: N asks for the same
// author inside one window publish ONE refresh sequence, at the most
// conservative cursor, complete — and both askers end holding the whole
// vector, because the answer is public and complete by construction.
func TestRating_CoalescedAsksAnswerWithOnePublicRefresh(t *testing.T) {
	withShortDebounce(t)
	withShortAskWindow(t)
	net := enginetest.NewRecordingNet()
	owner := newUser(t, net)
	asker1 := newUser(t, net)
	asker2 := newUser(t, net)
	p1 := newUser(t, net)
	p2 := newUser(t, net)

	var post1, post2 post.CreateResponse
	p1.handle(t, "post", "create", post.CreateRequest{Content: "one", Tags: []string{"golang"}}, &post1)
	p2.handle(t, "post", "create", post.CreateRequest{Content: "two", Tags: []string{"golang"}}, &post2)
	owner.handle(t, "rating", "rate", rating.RateRequest{PostID: post1.Note.ID, Quality: 0.9}, nil)
	owner.handle(t, "rating", "rate", rating.RateRequest{PostID: post2.Note.ID, Quality: 0.9}, nil)
	// The receivers' gate is unchanged (MergePeerCells admits only a
	// sender the receiver scores above IngestThreshold), so both askers
	// hold a trust edge to the owner before any share can land.
	for _, asker := range []*user{asker1, asker2} {
		asker.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: owner.pubkey(), Score: 0.8}, nil)
	}
	time.Sleep(5 * rating.TrustShareDebounce) // owner's hot slices land on trusted receivers

	// Two asks, one window, different cursors: asker1 claims to hold
	// everything up to a future stamp; asker2 holds nothing (cursor 0 —
	// the conservative one must win the ordering).
	future := time.Now().Add(time.Hour).Unix()
	deliverTrustAsk(t, owner, asker1, owner.pubkey(), future)
	deliverTrustAsk(t, owner, asker2, owner.pubkey(), 0)
	time.Sleep(5 * rating.AskCoalesceWindow)

	seqs := refreshSequences(net)
	if len(seqs) != 1 {
		t.Fatalf("refresh sequences = %d, want 1 coalesced answer: %d", len(seqs), len(seqs))
	}
	for epoch, evts := range seqs {
		var last struct {
			Index int  `json:"index"`
			Count int  `json:"count"`
			Compl bool `json:"complete"`
		}
		if json.Unmarshal([]byte(evts[len(evts)-1].Content), &last) != nil {
			t.Fatalf("epoch %s: unreadable last chunk", epoch)
		}
		if !last.Compl || last.Index != last.Count-1 {
			t.Fatalf("epoch %s: sequence not verified complete: %+v", epoch, last)
		}
		if len(evts) != last.Count {
			t.Fatalf("epoch %s: published %d chunks, count says %d", epoch, len(evts), last.Count)
		}
	}

	// Both askers hold the whole vector: the answer is public and the
	// receivers' own engines ingested it through the fake bus.
	for name, asker := range map[string]*user{"asker1": asker1, "asker2": asker2} {
		cells, err := asker.store.WoT().LoadPeerCells(context.Background())
		if err != nil {
			t.Fatalf("%s LoadPeerCells: %v", name, err)
		}
		held := map[string]bool{}
		for _, c := range cells {
			if c.Tag == "golang" {
				held[c.Target] = true
			}
		}
		if !held[p1.pubkey()] || !held[p2.pubkey()] {
			t.Fatalf("%s holds %v, want both rated authors", name, held)
		}
	}
}

// TestRating_ForeignAskIsNotMineToAnswer: an ask naming a different
// author triggers nothing — the p-tag aimed elsewhere.
func TestRating_ForeignAskIsNotMineToAnswer(t *testing.T) {
	withShortAskWindow(t)
	net := enginetest.NewRecordingNet()
	owner := newUser(t, net)
	asker := newUser(t, net)
	other := newUser(t, net)

	deliverTrustAsk(t, owner, asker, other.pubkey(), 0)
	time.Sleep(5 * rating.AskCoalesceWindow)
	if got := len(refreshSequences(net)); got != 0 {
		t.Fatalf("foreign ask answered with %d refresh sequences, want none", got)
	}
}

// TestRating_RefreshBudgetDegradesToPartial: an ask arriving after the
// publication allowance is burned gets one freshest partial slice —
// something, never silence, and never a chunk sequence claiming a
// completeness it did not finish (a partial never retracts).
func TestRating_RefreshBudgetDegradesToPartial(t *testing.T) {
	withShortDebounce(t)
	withShortAskWindow(t)
	net := enginetest.NewRecordingNet()
	owner := newUser(t, net)
	asker := newUser(t, net)
	author := newUser(t, net)

	var created post.CreateResponse
	author.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	// Burn the publication allowance: twelve debounced broadcasts.
	for i := 0; i < network.EmissionBudgetTrustShare; i++ {
		owner.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.5 + float64(i%3)*0.1}, nil)
		time.Sleep(5 * rating.TrustShareDebounce)
	}
	before := len(net.OfKind(rating.KindTrustShare))

	deliverTrustAsk(t, owner, asker, owner.pubkey(), 0)
	time.Sleep(5 * rating.AskCoalesceWindow)

	after := net.OfKind(rating.KindTrustShare)
	if len(after) != before+1 {
		t.Fatalf("ask produced %d events, want exactly the one degraded partial (%d before)",
			len(after)-before, before)
	}
	var w struct {
		Mode string `json:"mode"`
	}
	if json.Unmarshal([]byte(after[len(after)-1].Content), &w) != nil || w.Mode != "partial" {
		t.Fatalf("degraded answer must be a partial slice, got %s", w.Mode)
	}
}

// TestRating_StaleSweepAsksOnceThenWaits: a sender whose last heard
// trust event ages past the stale window earns exactly one ask per
// window — the ask itself resets the staleness clock, so a slow answer
// never becomes an ask flood — and the ask carries the cursor "newest
// stamp I hold from this sender".
func TestRating_StaleSweepAsksOnceThenWaits(t *testing.T) {
	withShortDebounce(t)
	withShortAskWindow(t)
	originalSweep := rating.StaleSweepPeriod
	rating.StaleSweepPeriod = 20 * time.Millisecond
	t.Cleanup(func() { rating.StaleSweepPeriod = originalSweep })
	savedNow := rating.Now
	t.Cleanup(func() { rating.Now = savedNow })

	net := enginetest.NewRecordingNet()
	receiver := newUser(t, net)
	sender := newUser(t, net)
	target := newUser(t, net)

	// Trust edge (the ingest gate) plus one ingested share, which stamps
	// last-heard at now.
	receiver.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: sender.pubkey(), Score: 0.8}, nil)
	deliverTrustShare(receiver, signedTrustShare(t, sender, "golang", target.pubkey(), wot.Evidence{R: 6}))

	// Advance the clock past the stale window and let two sweeps run.
	cur := time.Now()
	rating.Now = func() time.Time { return cur.Add(25 * time.Hour) }
	time.Sleep(100 * time.Millisecond)

	asks := net.OfKind(network.KindTrustAsk)
	if len(asks) == 0 {
		t.Fatal("stale sender earned no ask at all")
	}
	for _, ask := range asks {
		if evt := ask; evt.PubKey != receiver.pubkey() {
			t.Fatalf("ask published by %s, want the stale receiver", evt.PubKey)
		}
		var w struct {
			Author string `json:"author"`
		}
		if json.Unmarshal([]byte(ask.Content), &w) != nil || w.Author != sender.pubkey() {
			t.Fatalf("ask aimed at %q, want the stale sender", w.Author)
		}
	}
	if len(asks) > 1 {
		t.Fatalf("sweep published %d asks over two sweeps, want one per stale window", len(asks))
	}
}

// TestRating_ChunkGapReasksImmediately: a chunk sequence that loses an
// earlier chunk earns ONE immediate re-ask (not a stale-window wait), and
// the re-ask latches — duplicates must not multiply asks.
func TestRating_ChunkGapReasksImmediately(t *testing.T) {
	withShortDebounce(t)
	withShortAskWindow(t)
	net := enginetest.NewRecordingNet()
	receiver := newUser(t, net)
	sender := newUser(t, net)

	receiver.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: sender.pubkey(), Score: 0.8}, nil)

	// Chunk 1 of 2 arrives with no chunk 0: hole. Once per assembly —
	// the duplicate chunk must not multiply asks.
	deliverTrustShare(receiver, signedRefreshChunk(t, sender, "e9", 1, 2, false,
		shareCell("golang", sender.pubkey(), 1)))
	deliverTrustShare(receiver, signedRefreshChunk(t, sender, "e9", 1, 2, false,
		shareCell("golang", sender.pubkey(), 1)))

	if got := len(net.OfKind(network.KindTrustAsk)); got != 1 {
		t.Fatalf("gapped sequence earned %d asks, want exactly one latched re-ask", got)
	}

	// The missing chunk arrives: the sequence verifies complete and no
	// further ask is earned by the completed assembly — the same single
	// ask is still all the wire ever saw.
	deliverTrustShare(receiver, signedRefreshChunk(t, sender, "e9", 0, 2, false,
		shareCell("golang", sender.pubkey(), 2)))
	if got := len(net.OfKind(network.KindTrustAsk)); got != 1 {
		t.Fatalf("completed sequence changed the ask count to %d, want still one", got)
	}
}
