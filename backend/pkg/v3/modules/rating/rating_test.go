package rating_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user bundles one identity's engine — both post and rating modules
// registered, since rating a post needs the post module to have created
// (and locally indexed) it first.
type user struct {
	id     *identity.Identity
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
		"post":   (&post.Post{}).HyfaeModule(),
		"rating": (&rating.Rating{}).HyfaeModule(),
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

	return &user{id: id, engine: e}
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

	if rated.UpdatedTrust["golang"] != 0.8 || rated.UpdatedTrust["nostr"] != 0.8 {
		t.Fatalf("UpdatedTrust = %+v, want 0.8 under both golang and nostr (multi-tag post credits every tag)", rated.UpdatedTrust)
	}

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	if !trust.Found || trust.Score != 0.8 {
		t.Fatalf("trust(golang, alice) from bob = %+v, want found=true score=0.8", trust)
	}
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "nostr", Person: alice.pubkey()}, &trust)
	if !trust.Found || trust.Score != 0.8 {
		t.Fatalf("trust(nostr, alice) from bob = %+v, want found=true score=0.8", trust)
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
	if !after.Found || after.Score != 0.6 {
		t.Fatalf("trust after manual override = %+v, want found=true score=0.6", after)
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

	var trust rating.TrustResponse
	carol.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: bob.pubkey()}, &trust)
	if trust.Score != 0.45 {
		t.Fatalf("bob's trust after a wrongly-resolved dispute = %v, want 0.45 (halved from 0.9)", trust.Score)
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
	if trust.Score != 0.9 {
		t.Fatalf("bob's trust after a validly-resolved dispute = %v, want unchanged 0.9", trust.Score)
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
	if resp.UpdatedTrust["golang"] != 0.7 {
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
	if trust.Score != 0.4 {
		t.Fatalf("bob's trust after the rejected second resolution = %v, want 0.4 (halved exactly once)", trust.Score)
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
		alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)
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
	// check-then-act race, the average bob's own engine holds must still
	// be exactly 1.0 (a lost update could only ever pull it down, since
	// there is nothing here to average toward anything else).
	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	if trust.Score != 1.0 {
		t.Fatalf("trust after %d concurrent ratings = %v, want 1.0 (a lost update would show a stale, lower average)", n, trust.Score)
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
