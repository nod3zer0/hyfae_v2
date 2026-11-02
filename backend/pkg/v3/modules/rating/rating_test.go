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
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// user bundles one identity's engine and store — both post and rating
// modules registered, since rating a post needs the post module to have
// created (and locally indexed) it first.
type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

func newUser(t *testing.T, net *enginetest.FakeNetwork) *user {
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
func newUserModules(t *testing.T, net *enginetest.FakeNetwork, mods map[string]module.ModuleInfo) *user {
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

// befriend seeds an accepted friendship on both sides directly, bypassing
// the friendship module's own request/accept protocol — irrelevant to
// what these propagation tests are proving.
func befriend(t *testing.T, a, b *user) {
	t.Helper()
	if err := a.store.Friendship().Upsert(context.Background(), repository.Friendship{
		PeerPubkey: b.pubkey(), Direction: repository.FriendshipOutgoing, Status: repository.FriendshipAccepted, UpdatedAt: 1,
	}); err != nil {
		t.Fatalf("seed friendship: %v", err)
	}
	if err := b.store.Friendship().Upsert(context.Background(), repository.Friendship{
		PeerPubkey: a.pubkey(), Direction: repository.FriendshipIncoming, Status: repository.FriendshipAccepted, UpdatedAt: 1,
	}); err != nil {
		t.Fatalf("seed friendship: %v", err)
	}
}

// followOnBothStores seeds "follower follows followed" into BOTH stores
// directly, bypassing the follow module's kind-3 protocol (not
// registered on these engines at all). Both halves mirror production:
// each node's store ends up holding the published lists of everyone it
// hears from, so the sender's ListFollowers leg and the receiver's
// own-list leg each find the edge where a real follow put it. (The
// endorsements tests' follow() seeds the follower's own store only —
// the endorsement gate needs only that half.)
func followOnBothStores(t *testing.T, follower, followed *user) {
	t.Helper()
	ctx := context.Background()
	if err := follower.store.Follows().ReplaceAll(ctx, follower.pubkey(), []string{followed.pubkey()}, 1); err != nil {
		t.Fatalf("seed follow edge (receiver): %v", err)
	}
	if err := followed.store.Follows().ReplaceAll(ctx, follower.pubkey(), []string{followed.pubkey()}, 1); err != nil {
		t.Fatalf("seed follow edge (sender): %v", err)
	}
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

	// One rating of quality q writes evidence (r = q, w = 1−q, mass 1);
	// the surfaced score is the projected probability with prior W = 2,
	// a = ½ (ADR 0039): P = (q + 1)/(1 + 2) = 0.6 for q = 0.8.
	const onePointEightOver3 = 1.8 / 3
	if rated.UpdatedTrust["golang"] != onePointEightOver3 || rated.UpdatedTrust["nostr"] != onePointEightOver3 {
		t.Fatalf("UpdatedTrust = %+v, want P=0.6 under both golang and nostr (multi-tag post credits every tag)", rated.UpdatedTrust)
	}

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	if !trust.Found || trust.Score != onePointEightOver3 {
		t.Fatalf("trust(golang, alice) from bob = %+v, want found=true score=0.6", trust)
	}
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "nostr", Person: alice.pubkey()}, &trust)
	if !trust.Found || trust.Score != onePointEightOver3 {
		t.Fatalf("trust(nostr, alice) from bob = %+v, want found=true score=0.6", trust)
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
	// ADR 0039: the manual lean 0.6 rides at the override strength E = 4,
	// so the projected score shrinks toward the base rate:
	// P = (0.6·4 + 1)/(4 + 2) = 3.4/6.
	if !after.Found || after.Score != 3.4/6 {
		t.Fatalf("trust after manual override = %+v, want found=true score=3.4/6 (override lean carried by E=4 of mass)", after)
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
	// Carol's manual override (lean 0.9 at E = 4 → r = 3.6, w = 0.4) is
	// halved in MASS: r = 1.8, w = 0.2 — so P = (1.8 + 1)/4 = 0.7, and
	// uncertainty absorbs the removed half instead of the lean dropping
	// to 0.45 as the pre-evidence scalar model had it.

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	if trust.Score != 0.7 {
		t.Fatalf("bob's trust after a wrongly-resolved dispute = %v, want 0.7 (evidence mass halved from the 0.9-lean override)", trust.Score)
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
	// No penalty path ran, so the override's projection stands:
	// P ≈ (0.9·4 + 1)/6 = 4.6/6 (tolerance-compared: FromLean's own
	// arithmetic carries harmless last-bit noise).
	if math.Abs(trust.Score-4.6/6) > 1e-9 {
		t.Fatalf("bob's trust after a validly-resolved dispute = %v, want unchanged override P≈4.6/6", trust.Score)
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
	// One rating of quality 0.7 → evidence (0.7, 0.3); P = 1.7/3.
	if resp.UpdatedTrust["golang"] != 1.7/3 {
		t.Fatalf("UpdatedTrust = %+v, want trust updated locally despite the publish failure", resp.UpdatedTrust)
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
	// The 0.8-lean override is (3.2, 0.8); halved once → (1.6, 0.4), so
	// P = (1.6 + 1)/4 = 0.65 — and the repository's already-resolved
	// rejection kept it at exactly one halving.
	if trust.Score != 0.65 {
		t.Fatalf("bob's trust after the rejected second resolution = %v, want 0.65 (mass halved exactly once)", trust.Score)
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
	befriend(t, alice, bob)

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
	befriend(t, alice, bob)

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

func TestRating_SignalsFromNonFriendsDoNotPropagate(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	// alice and bob are deliberately NOT friends.

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)

	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if trust.Found {
		t.Fatalf("bob's trust in carol = %+v, want not found — alice is not bob's friend, so her signal must not propagate", trust)
	}
}

// TestRating_PropagatesATrustedFollowingsBroadcast proves the ADR 0028
// follow leg: with no friendship anywhere in the world, a broadcast
// crosses the public follow edge that points at its sender — bob follows
// alice, so alice's judgment reaches bob, the same opt-in bob already
// used for alice's posts.
func TestRating_PropagatesATrustedFollowingsBroadcast(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	followOnBothStores(t, bob, alice) // bob follows alice; nobody is anyone's friend

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)

	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || trust.Score <= 0 {
		t.Fatalf("bob's trust in carol after followed alice's broadcast = %+v, want a positive propagated score", trust)
	}
}

// TestRating_FollowingDoesNotOpenTheWrongDirection proves the follow leg
// is consented in exactly one direction: alice follows bob, which opens
// bob's judgment toward alice — bob receiving alice's broadcast would
// mean the follow edge was read backwards.
func TestRating_FollowingDoesNotOpenTheWrongDirection(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	followOnBothStores(t, alice, bob) // alice follows bob: alice opted into bob, not the reverse

	var created post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)

	// alice broadcasts (her recipients: her followers — nobody). bob
	// deliberately trusts alice's judgment, which must be irrelevant:
	// trust in someone's judgment is not consent to receive their gossip.
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 0.9}, nil)
	time.Sleep(5 * rating.TrustShareDebounce)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if trust.Found {
		t.Fatalf("bob's trust in carol = %+v, want not found — alice follows bob, which opens bob→alice only", trust)
	}
}

func TestRating_DoesNotRelayAFriendsPropagatedOpinionsFurther(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	dave := newUser(t, net)
	befriend(t, alice, bob)
	befriend(t, bob, carol)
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
	befriend(t, alice, bob)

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
	// Bob's trust in alice (lean 0.8 at OverrideMass 4 → ⟨3.2/6, 0.8/6,
	// 1/3⟩) discounts her quality-only report ⟨0.3, 1/30, 2/3⟩ to
	// b′ = 0.16, d′ = 0.16/9·... = 0.0178, u′ ≈ 0.8222 → fused P ≈ 0.5711
	// — derived from quality alone, her agreement=-1 never in it (ADR 0009).
	want := 0.16 + 0.8222222/2
	if math.Abs(trust.Score-want) > 1e-6 {
		t.Fatalf("propagated trust = %v, want the discounted quality-only fusion ≈ %v", trust.Score, want)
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

	var got rating.FriendAgreementsResponse
	self.handle(t, "rating", "friendAgreements", rating.FriendAgreementsRequest{PostID: created.Note.ID}, &got)
	if len(got.Agreements) != 0 {
		t.Fatalf("friendAgreements before befriending anyone = %+v, want empty (neither alice nor bob is self's friend)", got.Agreements)
	}

	befriend(t, self, alice)
	befriend(t, self, bob)
	self.handle(t, "rating", "friendAgreements", rating.FriendAgreementsRequest{PostID: created.Note.ID}, &got)
	if len(got.Agreements) != 2 {
		t.Fatalf("friendAgreements = %+v, want exactly 2 (alice and bob)", got.Agreements)
	}
	if got.Agreements[0].FriendPubkey != bob.pubkey() || got.Agreements[0].Agreement != -1 {
		t.Fatalf("most-trusted entry = %+v, want bob's real agreement=-1 first", got.Agreements[0])
	}
	if got.Agreements[1].FriendPubkey != alice.pubkey() || got.Agreements[1].Agreement != 1 {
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
	befriend(t, alice, bob)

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
	// (setTrust's pseudo-evidence shape), alice's single 0.9 quality
	// rating landed as {R: 0.9, W: 0.1} (no decay — same instant), and
	// the discount the engine folded between them.
	row := tag.Peers[0]
	if row.Pubkey != alice.pubkey() || !row.Friend {
		t.Fatalf("peer row = %+v, want alice's pubkey marked friend", row)
	}
	trustEv := wot.FromLean(0.8, wot.OverrideMass)
	_, _, trustU := trustEv.Opinion()
	if math.Abs(row.TrustP-trustEv.P()) > 1e-9 || math.Abs(row.TrustU-trustU) > 1e-9 {
		t.Fatalf("peer trust weight = P %v, u %v, want %v / %v", row.TrustP, row.TrustU, trustEv.P(), trustU)
	}
	reported := wot.Evidence{R: 0.9, W: 0.1}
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

	befriend(t, friend1, self)
	befriend(t, friend2, self)

	// The real flow's precondition, mirroring the propagation tests:
	// IngestBulk's gatekeeping only writes a sender's rows when self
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
	if err := self.store.WoT().BatchSavePeerRatings(ctx, friend1.pubkey(),
		map[string]map[string]wot.Evidence{"mycology": {self.pubkey(): {R: 3}}}); err != nil {
		t.Fatalf("self BatchSavePeerRatings(f1): %v", err)
	}
	if err := self.store.WoT().BatchSavePeerRatings(ctx, friend2.pubkey(),
		map[string]map[string]wot.Evidence{"mycology": {self.pubkey(): {R: 8}}}); err != nil {
		t.Fatalf("self BatchSavePeerRatings(f2): %v", err)
	}

	var resp rating.FriendTrustOfResponse
	self.handle(t, "rating", "friendTrustOf", struct{}{}, &resp)
	want := (0.8 + 0.9) / 2
	if len(resp.Tags) != 1 || resp.Tags[0].Tag != "mycology" ||
		math.Abs(resp.Tags[0].Score-want) > 1e-9 || resp.Tags[0].Peers != 2 {
		t.Fatalf("friendTrustOf = %+v, want one axis mycology:%v over 2 peers", resp.Tags, want)
	}
}
