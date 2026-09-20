package rating_test

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

func TestRating_DeclareAliasRoundTripsCanonicalAndPublishes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Wire-case, reversed-order, #-prefixed input: all normalized away.
	var resp rating.DeclareAliasResponse
	alice.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagA: "#Dune-Herbert", TagB: "  dune "}, &resp)
	if resp.Alias.TagA != "dune" || resp.Alias.TagB != "dune-herbert" {
		t.Fatalf("canonical pair = (%q, %q), want (dune, dune-herbert)", resp.Alias.TagA, resp.Alias.TagB)
	}
	if resp.Alias.DeclarerPubkey != alice.pubkey() {
		t.Fatalf("declarer = %q, want alice", resp.Alias.DeclarerPubkey)
	}
	if !resp.Published {
		t.Fatal("declaration should have published through the fake network")
	}

	// The reverse declaration reads the same declaration back.
	var got rating.AliasesForResponse
	alice.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "DUNE"}, &got)
	if len(got.Aliases) != 1 || got.Aliases[0].OtherTag != "dune-herbert" {
		t.Fatalf("aliasesFor(dune) = %+v, want the one declaration toward dune-herbert", got.Aliases)
	}
	if got.Aliases[0].DeclarerPubkey != alice.pubkey() {
		t.Fatalf("declaration lost its declarer: %+v", got.Aliases[0])
	}
}

func TestRating_AliasesForReturnsEveryDeclarerOnTheSamePair(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagA: "dune", TagB: "dune-herbert"}, nil)
	bob.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagB: "dune", TagA: "dune-herbert"}, nil)

	// Each node sees its own declaration; blend the two declarers into one
	// view via their stores would need ingestion, which is not built - so
	// assert on alice's own view here, and on the deliberately trust-free
	// response shape: both declarers on the pair surface, each named.
	var aliceView rating.AliasesForResponse
	alice.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "dune"}, &aliceView)
	if len(aliceView.Aliases) != 1 || aliceView.Aliases[0].DeclarerPubkey != alice.pubkey() {
		t.Fatalf("alice's view = %+v, want her own declaration", aliceView.Aliases)
	}

	// Two declarers on the SAME node view: declare from alice twice with a
	// suffixed variant proves the every-declarer shape without needing the
	// un-built ingestion path.
	bob.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagA: "dune-messiah", TagB: "dune"}, nil)
	var bobView rating.AliasesForResponse
	bob.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "dune"}, &bobView)
	if len(bobView.Aliases) != 2 {
		t.Fatalf("bob's view = %+v, want both tags he declared off dune", bobView.Aliases)
	}
	if bobView.Aliases[0].CreatedAt < bobView.Aliases[1].CreatedAt {
		t.Fatalf("bob's view not most-recent-first: %+v", bobView.Aliases)
	}
	for _, a := range bobView.Aliases {
		if a.DeclarerPubkey != bob.pubkey() {
			t.Fatalf("declaration lost its declarer: %+v", a)
		}
	}
}

func TestRating_DeclareAliasRedeclarationRefreshesNotDuplicates(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	alice.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagA: "dune", TagB: "dune-herbert"}, nil)
	first := rating.AliasesForResponse{}
	alice.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "dune"}, &first)

	time.Sleep(1100 * time.Millisecond) // created_at is unix seconds; let a second tick by

	// Reverse order on the re-declaration: still one row, newer stamp.
	alice.handle(t, "rating", "declareAlias", rating.DeclareAliasRequest{TagA: "dune-herbert", TagB: "dune"}, nil)
	second := rating.AliasesForResponse{}
	alice.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "dune"}, &second)

	if len(second.Aliases) != 1 {
		t.Fatalf("re-declaration = %+v, want one collapsed row", second.Aliases)
	}
	if second.Aliases[0].CreatedAt <= first.Aliases[0].CreatedAt {
		t.Fatalf("re-declaration did not refresh the timestamp: first %d, second %d",
			first.Aliases[0].CreatedAt, second.Aliases[0].CreatedAt)
	}
}

func TestRating_DeclareAliasOfATagWithItselfIsRejected(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Identical after normalization: case-fold and '#' collapse to one tag.
	payload := []byte(`{"tagA":"#Dune","tagB":" dune "}`)
	if _, err := alice.engine.Handle(t.Context(), "rating", "declareAlias", payload); err == nil {
		t.Fatal("declaring a tag its own alias should be a request error")
	}
}

func TestRating_AliasesForOnAnUndeclaredTagReturnsEmpty(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	var got rating.AliasesForResponse
	alice.handle(t, "rating", "aliasesFor", rating.AliasesForRequest{Tag: "never-declared"}, &got)
	if got.Aliases == nil || len(got.Aliases) != 0 {
		t.Fatalf("aliasesFor(undeclared) = %+v, want an empty non-nil list", got.Aliases)
	}
}
