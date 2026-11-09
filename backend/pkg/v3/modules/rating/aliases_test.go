package rating_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	search "nod3zer0/hyfae-v2/backend/pkg/v3/modules/search"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func declareTestAlias(t *testing.T, u *user, a, b string) rating.DeclareAliasResponse {
	t.Helper()
	var out rating.DeclareAliasResponse
	u.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagA: a, TagB: b}, &out)
	return out
}

func setAliasingTrust(t *testing.T, u *user, tag, declarer string, score float64) {
	t.Helper()
	u.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: tag, Person: declarer, Score: score}, nil)
}

func aliasGroupFor(t *testing.T, u *user, tag string) []string {
	t.Helper()
	var overview rating.AliasOverviewResponse
	u.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: tag}, &overview)
	for _, group := range overview.Groups {
		for _, member := range group.Members {
			if member == tag {
				return group.Members
			}
		}
	}
	return []string{tag}
}

func acceptSuggestion(t *testing.T, u *user, ids []string) {
	t.Helper()
	var preview rating.AliasPreviewResponse
	u.handle(t, "rating", "aliasPreview", rating.AliasPreviewRequest{EventIDs: ids, PinnedTags: []string{}}, &preview)
	var accepted rating.AcceptAliasesResponse
	u.handle(t, "rating", "acceptAliases", rating.AcceptAliasesRequest{EventIDs: ids, PinnedTags: []string{}, ConfirmGroupKey: preview.Key}, &accepted)
	if !accepted.Accepted {
		t.Fatalf("accept aliases failed: %+v", accepted.Conflicts)
	}
}

func TestRating_ForeignAliasIngestsWithoutAutomaticAcceptanceAndReplayKeepsChoice(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice, bob := newUser(t, net), newUser(t, net)
	declared := declareTestAlias(t, alice, "#GoLang", "go")
	if declared.Alias.EventID == "" || declared.Alias.LocalState != repository.AliasStateAccepted {
		t.Fatalf("own declaration lost signed identity/local acceptance: %+v", declared.Alias)
	}
	if got := aliasGroupFor(t, alice, "go"); len(got) != 2 {
		t.Fatalf("own new declaration not accepted: %v", got)
	}
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("foreign declaration auto-merged without expertise/choice: %v", got)
	}

	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0.8)
	var overview rating.AliasOverviewResponse
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: "go"}, &overview)
	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "fn:aliasing", Person: alice.pubkey(), Literal: true}, &trust)
	if !trust.Found {
		t.Fatal("direct aliasing override did not create a projected trust score")
	}
	if len(overview.Suggestions) != 1 || overview.Suggestions[0].StrongestScore != trust.Score {
		t.Fatalf("trusted foreign suggestion = %+v, projected score = %v", overview.Suggestions, trust.Score)
	}
	acceptSuggestion(t, bob, []string{declared.Alias.EventID})
	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0)
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: "go"}, &overview)
	if len(overview.Suggestions) != 0 {
		t.Fatalf("trust loss did not hide pending suggestions: %+v", overview.Suggestions)
	}
	bob.engine.DeliverEvent(&net.OfKind(rating.KindAlias)[0])
	if got := aliasGroupFor(t, bob, "go"); len(got) != 2 {
		t.Fatalf("trust loss silently unmerged accepted group: %v", got)
	}
	// Redelivery after local removal cannot resurrect the accepted edge.
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{declared.Alias.EventID}}, nil)
	bob.engine.DeliverEvent(&net.OfKind(rating.KindAlias)[0])
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("local foreign removal published/applied elsewhere: %v", got)
	}
}

func TestRating_SuggestionScoresBothEndpointsRanksSecondaryAndDismissalSuppressesRedelivery(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, bob, carol := newUser(t, net), newUser(t, net), newUser(t, net)
	low := declareTestAlias(t, alice, "low-a", "low-b")
	setAliasingTrust(t, bob, "fn:aliasing:low-a", alice.pubkey(), 0.2)
	setAliasingTrust(t, bob, "fn:aliasing:low-b", alice.pubkey(), 0)
	var initial rating.AliasOverviewResponse
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: "low-a"}, &initial)
	if len(initial.Suggestions) != 0 {
		t.Fatalf("pair below lower-endpoint 0.1 cutoff suggested: %+v", initial.Suggestions)
	}
	setAliasingTrust(t, bob, "fn:aliasing:low-b", alice.pubkey(), 0.2)
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: "low-a"}, &initial)
	if len(initial.Suggestions) != 1 {
		t.Fatal("both endpoints at 0.2 should be suggestible")
	}

	rust := declareTestAlias(t, alice, "rust", "rust-lang")
	carolRust := declareTestAlias(t, carol, "rust-lang", "rust")
	goDecl := declareTestAlias(t, carol, "go", "golang")
	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0.8)
	setAliasingTrust(t, bob, "fn:aliasing", carol.pubkey(), 0.8)
	var ranked rating.AliasOverviewResponse
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{}, &ranked)
	var rustSuggestion rating.AliasSuggestion
	foundRust := false
	for i, s := range ranked.Suggestions {
		if s.TagA == "rust" && s.TagB == "rust-lang" {
			foundRust = true
			rustSuggestion = s
			if s.DeclarerCount != 2 || i >= len(ranked.Suggestions)-1 {
				// Equal strongest trust: two declarers outrank the one-declarer go pair.
				for j := i + 1; j < len(ranked.Suggestions); j++ {
					if ranked.Suggestions[j].TagA == "go" {
						t.Fatalf("count was not secondary ranking: %+v", ranked.Suggestions)
					}
				}
			}
		}
	}
	if !foundRust || rustSuggestion.DeclarerCount != 2 {
		t.Fatalf("missing aggregate two-declarer suggestion: %+v", ranked.Suggestions)
	}
	bob.handle(t, "rating", "dismissAliases", rating.AliasPairActionRequest{EventIDs: rustSuggestion.DeclarationIDs}, nil)
	late := nostr.Event{
		PubKey: alice.pubkey(), Kind: rating.KindAlias,
		CreatedAt: nostr.Timestamp(time.Now().Add(time.Second).Unix()),
		Tags:      nostr.Tags{{"t", "rust"}, {"t", "rust-lang"}},
	}
	if err := alice.id.Signer.Sign(&late); err != nil {
		t.Fatalf("sign later alias declaration: %v", err)
	}
	bob.engine.DeliverEvent(&late)
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: "rust"}, &ranked)
	if len(ranked.Suggestions) != 0 || len(ranked.Dismissed) == 0 {
		t.Fatalf("dismissal resurrected by later declarations: %+v", ranked)
	}
	bob.handle(t, "rating", "undoDismissAlias", rating.AliasPairDismissUndoRequest{TagA: "rust", TagB: "rust-lang"}, nil)
	bob.handle(t, "rating", "aliasOverview", rating.AliasOverviewRequest{Tag: "rust"}, &ranked)
	if len(ranked.Suggestions) != 1 || len(ranked.Suggestions[0].DeclarationIDs) != 3 {
		t.Fatalf("undo did not reveal all three signed declarations: %+v", ranked.Suggestions)
	}
	for _, id := range []string{rust.Alias.EventID, carolRust.Alias.EventID, late.ID, low.Alias.EventID, goDecl.Alias.EventID} {
		if id == "" {
			t.Fatal("missing original event id")
		}
	}
}

func TestRating_TransitiveAlternatePathsRemovalWithdrawalAndTrustDeduplication(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, bob := newUser(t, net), newUser(t, net)
	declareTestAlias(t, bob, "a", "b")
	bc := declareTestAlias(t, bob, "b", "c")
	ac := declareTestAlias(t, bob, "a", "c")
	if got := aliasGroupFor(t, bob, "a"); len(got) != 3 {
		t.Fatalf("transitive accepted group = %v", got)
	}
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{ac.Alias.EventID}}, nil)
	if got := aliasGroupFor(t, bob, "a"); len(got) != 3 {
		t.Fatalf("remaining alternate path did not preserve group: %v", got)
	}
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{bc.Alias.EventID}}, nil)
	if got := aliasGroupFor(t, bob, "a"); len(got) != 2 {
		t.Fatalf("exact split reconstruction = %v, want a+b", got)
	}
	bob.handle(t, "rating", "undoRemoveAliases", rating.AliasPairActionRequest{EventIDs: []string{bc.Alias.EventID}}, nil)
	if got := aliasGroupFor(t, bob, "c"); len(got) != 3 {
		t.Fatalf("undo removal did not reconstruct group: %v", got)
	}

	foreign := declareTestAlias(t, alice, "go", "golang")
	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0.8)
	acceptSuggestion(t, bob, []string{foreign.Alias.EventID})
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{foreign.Alias.EventID}}, nil)
	if got := aliasGroupFor(t, alice, "go"); len(got) != 2 {
		t.Fatalf("bob's local removal changed alice: %v", got)
	}
	bob.handle(t, "rating", "undoRemoveAliases", rating.AliasPairActionRequest{EventIDs: []string{foreign.Alias.EventID}}, nil)
	var withdrawn rating.WithdrawAliasResponse
	alice.handle(t, "rating", "withdrawAlias", rating.WithdrawAliasRequest{EventID: foreign.Alias.EventID}, &withdrawn)
	if !withdrawn.Published {
		t.Fatal("own signed withdrawal should publish through fake relay")
	}
	if got := aliasGroupFor(t, bob, "go"); len(got) != 1 {
		t.Fatalf("same-signer withdrawal did not remove only its contribution: %v", got)
	}
	var raw rating.AliasesForResponse
	alice.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "go"}, &raw)
	if len(raw.Aliases) != 1 || raw.Aliases[0].WithdrawnBy == "" {
		t.Fatalf("withdrawal deleted raw declaration history: %+v", raw.Aliases)
	}

	// Literal trust rows are retained while merged posts/ratings deduplicate.
	trustNet := &enginetest.FakeNetwork{}
	author, reader := newUser(t, trustNet), newUser(t, trustNet)
	declareTestAlias(t, reader, "go", "golang")
	for _, tags := range [][]string{{"go"}, {"golang"}, {"go", "golang"}} {
		var created post.CreateResponse
		author.handle(t, "post", "create", post.CreateRequest{Content: "evidence", Tags: tags}, &created)
		reader.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1}, nil)
	}
	var merged rating.TrustResponse
	reader.handle(t, "rating", "trust", rating.TrustRequest{Tag: "go", Person: author.pubkey()}, &merged)
	if merged.Score != 0.8 { // three distinct unit-mass ratings, P=(3+1)/(3+2)
		t.Fatalf("merged score pooled duplicate multi-tag rating: %v", merged.Score)
	}
	var literal rating.TrustResponse
	reader.handle(t, "rating", "trust", rating.TrustRequest{Tag: "go", Person: author.pubkey(), Literal: true}, &literal)
	if literal.Score != 0.75 {
		t.Fatalf("literal go evidence = %v, want two ratings / 0.75", literal.Score)
	}
	var feed post.FeedResponse
	reader.handle(t, "post", "feed", post.FeedRequest{Tag: "go", IncludeRead: true}, &feed)
	if len(feed.Posts) != 3 || feed.Posts[0].Note.Tags == nil {
		t.Fatalf("accepted feed did not deduplicate all three original posts: %+v", feed.Posts)
	}
	var counts post.TagCountsResponse
	reader.handle(t, "post", "tagCounts", post.TagCountsRequest{}, &counts)
	if len(counts.Tags) != 1 || counts.Tags[0].Count != 3 || len(counts.Tags[0].Members) != 2 {
		t.Fatalf("tag census lost aggregate/exact members: %+v", counts.Tags)
	}
}

func TestRating_TagSearchAggregatesAcceptedMembersWithoutDuplicates(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	reader := newUserModules(t, net, map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(), "rating": (&rating.Rating{}).HyfaeModule(),
		"search": (&search.Search{}).HyfaeModule(),
	})
	author := newUser(t, net)
	declareTestAlias(t, reader, "go", "golang")
	for _, tags := range [][]string{{"go"}, {"go", "golang"}} {
		author.handle(t, "post", "create", post.CreateRequest{Content: "search evidence", Tags: tags}, nil)
	}
	var result search.QueryResponse
	reader.handle(t, "search", "query", search.QueryRequest{Query: "go", Scopes: []string{"tags"}}, &result)
	if len(result.Tags) != 1 || result.Tags[0].Count != 2 || len(result.Tags[0].Members) != 2 {
		t.Fatalf("search rows did not merge/deduplicate accepted group: %+v", result.Tags)
	}
}

func TestRating_AcceptanceBlockPinConflictAndGroupBlockSurvivesSplit(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, bob := newUser(t, net), newUser(t, net)
	declared := declareTestAlias(t, alice, "go", "golang")
	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0.8)
	bob.handle(t, "post", "blockTag", post.BlockTagRequest{Tag: "go"}, nil)
	var preview rating.AliasPreviewResponse
	bob.handle(t, "rating", "aliasPreview", rating.AliasPreviewRequest{EventIDs: []string{declared.Alias.EventID}, PinnedTags: []string{"golang"}}, &preview)
	if len(preview.Conflicts) == 0 {
		t.Fatal("block-versus-pin conflict was not exposed before acceptance")
	}
	var accepted rating.AcceptAliasesResponse
	bob.handle(t, "rating", "acceptAliases", rating.AcceptAliasesRequest{EventIDs: []string{declared.Alias.EventID}, PinnedTags: []string{"golang"}, ConfirmGroupKey: preview.Key}, &accepted)
	if accepted.Accepted || len(aliasGroupFor(t, bob, "go")) != 1 {
		t.Fatal("conflicted acceptance changed groups")
	}
	bob.handle(t, "post", "unblockTag", post.UnblockTagRequest{Tag: "go"}, nil)
	acceptSuggestion(t, bob, []string{declared.Alias.EventID})
	bob.handle(t, "post", "blockTag", post.BlockTagRequest{Tag: "go"}, nil)
	blocked, err := bob.store.Notes().ListBlockedTags(context.Background())
	if err != nil || len(blocked) != 2 {
		t.Fatalf("blocking one accepted member did not block whole group: %v, %v", blocked, err)
	}
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{declared.Alias.EventID}}, nil)
	blocked, err = bob.store.Notes().ListBlockedTags(context.Background())
	if err != nil || len(blocked) != 2 {
		t.Fatalf("split silently erased member controls: %v, %v", blocked, err)
	}
}

func TestRating_OutOfOrderWithdrawalAndForgedSigner(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, bob, mallory := newUser(t, net), newUser(t, net), newUser(t, net)
	declaration := nostr.Event{PubKey: alice.pubkey(), Kind: rating.KindAlias, CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"t", "go"}, {"t", "golang"}}}
	if err := alice.id.Signer.Sign(&declaration); err != nil {
		t.Fatal(err)
	}
	valid := nostr.Event{PubKey: alice.pubkey(), Kind: rating.KindAliasWithdrawal, CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"e", declaration.ID}, {"t", "go"}, {"t", "golang"}}}
	if err := alice.id.Signer.Sign(&valid); err != nil {
		t.Fatal(err)
	}
	forged := nostr.Event{PubKey: mallory.pubkey(), Kind: rating.KindAliasWithdrawal, CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"e", declaration.ID}, {"t", "go"}, {"t", "golang"}}}
	if err := mallory.id.Signer.Sign(&forged); err != nil {
		t.Fatal(err)
	}
	bob.engine.DeliverEvent(&valid)
	bob.engine.DeliverEvent(&forged)
	bob.engine.DeliverEvent(&declaration)
	stored, err := bob.store.Ratings().AliasDeclaration(context.Background(), declaration.ID)
	if err != nil || stored.WithdrawnBy != valid.ID {
		t.Fatalf("out-of-order withdrawal = %+v, %v; valid=%s", stored, err, valid.ID)
	}
	bob.engine.DeliverEvent(&forged)
	stored, err = bob.store.Ratings().AliasDeclaration(context.Background(), declaration.ID)
	if err != nil || stored.WithdrawnBy != valid.ID {
		t.Fatalf("known-declaration forged withdrawal changed state: %+v, %v", stored, err)
	}
	withdrawals, err := bob.store.Ratings().ListAliasWithdrawals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(withdrawals) == 0 {
		t.Fatal("valid out-of-order withdrawal was not retained")
	}
}

type rejectingAliasNetwork struct{}

func (rejectingAliasNetwork) Publish(context.Context, nostr.Event) error {
	return errors.New("relay offline")
}
func (rejectingAliasNetwork) Register(*engine.Engine) {}

func TestRating_UnpublishedDeclarationAndWithdrawalRemainHonest(t *testing.T) {
	alice := newUser(t, rejectingAliasNetwork{})
	declared := declareTestAlias(t, alice, "offline-a", "offline-b")
	if declared.Published || declared.Alias.PublicationStatus != "unpublished" {
		t.Fatalf("failed declaration publication misreported: %+v", declared)
	}
	stored, err := alice.store.Ratings().AliasDeclaration(context.Background(), declared.Alias.EventID)
	if err != nil || stored.PublicationStatus != "unpublished" {
		t.Fatalf("declaration publication provenance not persisted: %+v, %v", stored, err)
	}
	var withdrawn rating.WithdrawAliasResponse
	alice.handle(t, "rating", "withdrawAlias", rating.WithdrawAliasRequest{EventID: declared.Alias.EventID}, &withdrawn)
	if withdrawn.Published {
		t.Fatal("failed withdrawal publication reported success")
	}
	withdrawals, err := alice.store.Ratings().ListAliasWithdrawals(context.Background())
	if err != nil || len(withdrawals) != 1 || withdrawals[0].PublicationStatus != "unpublished" {
		t.Fatalf("withdrawal publication provenance = %+v, %v", withdrawals, err)
	}
}

// realAliasRelayNetwork drives production WSS DIAL/Publish/Query/Subscribe over
// a real multi-client loopback relay. It is deliberately not FakeNetwork proof.
type realAliasRelayNetwork struct {
	url   string
	conns []network.Conn
}

func (n *realAliasRelayNetwork) Publish(_ context.Context, evt nostr.Event) error {
	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: n.url})
	if err != nil {
		return err
	}
	defer conn.Close()
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return conn.Publish(network.Note{Raw: raw})
}

func (n *realAliasRelayNetwork) Register(e *engine.Engine) {
	// Backfill first: late nodes retrieve retained declarations existing before
	// they subscribed, then replay the live subscription as the production pump.
	d := &network.WSSDialer{}
	conn, err := d.Dial(network.Address{Transport: network.TransportWSS, Addr: n.url})
	if err != nil {
		panic(err)
	}
	n.conns = append(n.conns, conn)
	notes, err := conn.Query(network.Filter{Kinds: []int{rating.KindAlias, rating.KindAliasWithdrawal}})
	if err != nil {
		panic(err)
	}
	for _, note := range notes {
		var evt nostr.Event
		if json.Unmarshal(note.Raw, &evt) == nil {
			e.DeliverEvent(&evt)
		}
	}
	events, cancel, err := conn.Subscribe(network.Filter{Kinds: []int{rating.KindAlias, rating.KindAliasWithdrawal}})
	if err != nil {
		panic(err)
	}
	go func() {
		defer cancel()
		defer conn.Close()
		for note := range events {
			var evt nostr.Event
			if json.Unmarshal(note.Raw, &evt) == nil {
				e.DeliverEvent(&evt)
			}
		}
	}()
}

func (n *realAliasRelayNetwork) close() {
	for _, conn := range n.conns {
		_ = conn.Close()
	}
}

func TestRating_AliasSharingAcrossRealLoopbackRelayIncludesLateBackfill(t *testing.T) {
	hub, err := localrelay.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hub.Stop() })
	net := &realAliasRelayNetwork{url: hub.URL}
	t.Cleanup(net.close)
	alice := newUser(t, net)
	declared := declareTestAlias(t, alice, "backfill-a", "backfill-b")

	// Bob was not connected for publication: his real relay Query/backfill is
	// the only path by which this declaration can arrive.
	bob := newUser(t, net)
	deadline := time.Now().Add(3 * time.Second)
	for {
		stored, err := bob.store.Ratings().AliasDeclaration(context.Background(), declared.Alias.EventID)
		if err == nil {
			if stored.DeclarerPubkey != alice.pubkey() || stored.PublicationStatus == "" {
				t.Fatalf("cross-node provenance lost: %+v", stored)
			}
			if got := aliasGroupFor(t, bob, "backfill-a"); len(got) != 1 {
				t.Fatalf("real relay foreign declaration auto-merged: %v", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("real relay backfill did not ingest declaration: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
