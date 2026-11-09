package wiki_test

import (
	"context"
	"math"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	wiki "nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type attributionFixture struct {
	alice    *user
	bob      *user
	rater    *user
	original repository.WikiRevision
	ownEdit  repository.WikiRevision
	current  repository.WikiRevision
}

// newAttributionFixture uses public write operations and the ordinary signed
// event ingestion path. Bob's first fork is byte-for-byte unchanged, so any
// credit on his later edit must survive real ancestry rather than author tags.
func newAttributionFixture(t *testing.T, net *enginetest.FakeNetwork) attributionFixture {
	t.Helper()
	alice := newUser(t, net)
	bob := newUser(t, net)
	rater := newUser(t, net)

	var original wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{
		DTag: "guide", Title: "Guide", Content: "origin one\nshared\norigin three", Tags: []string{"Health"},
	}, &original)
	var ownEdit wiki.PublishResponse
	alice.handle(t, "publish", wiki.PublishRequest{
		DTag: "guide", Title: "Guide", Content: "origin one\nshared\norigin three\nalice addition", Tags: []string{"Health"},
	}, &ownEdit)
	var fork wiki.ForkResponse
	bob.handle(t, "fork", wiki.ForkRequest{
		SourceRevisionID: ownEdit.Revision.ID,
		DTag:             "bobs-guide",
		Title:            "Bob's guide",
		Content:          ownEdit.Revision.Content,
		Tags:             []string{"Health"},
	}, &fork)
	var current wiki.PublishResponse
	bob.handle(t, "publish", wiki.PublishRequest{
		DTag: "bobs-guide", Title: "Bob's guide", Content: "bob rewrite\nshared\norigin three\nalice addition\nbob addition", Tags: []string{"Health"},
	}, &current)

	return attributionFixture{
		alice: alice, bob: bob, rater: rater,
		original: original.Revision, ownEdit: ownEdit.Revision,
		current: current.Revision,
	}
}

func TestWiki_BlameAttributesLinesAcrossOwnRevisionsAndUnchangedFork(t *testing.T) {
	fixture := newAttributionFixture(t, &enginetest.FakeNetwork{})

	var blame wiki.BlameResponse
	fixture.bob.handle(t, "blame", wiki.BlameRequest{RevisionID: fixture.current.ID}, &blame)
	if !blame.Complete || blame.RevisionID != fixture.current.ID {
		t.Fatalf("blame header = revision %q complete %v, want complete %q", blame.RevisionID, blame.Complete, fixture.current.ID)
	}
	want := []wiki.BlameLine{
		{Number: 1, Content: "bob rewrite", AuthorPubkey: fixture.bob.pubkey(), RevisionID: fixture.current.ID},
		{Number: 2, Content: "shared", AuthorPubkey: fixture.alice.pubkey(), RevisionID: fixture.original.ID},
		{Number: 3, Content: "origin three", AuthorPubkey: fixture.alice.pubkey(), RevisionID: fixture.original.ID},
		{Number: 4, Content: "alice addition", AuthorPubkey: fixture.alice.pubkey(), RevisionID: fixture.ownEdit.ID},
		{Number: 5, Content: "bob addition", AuthorPubkey: fixture.bob.pubkey(), RevisionID: fixture.current.ID},
	}
	if len(blame.Lines) != len(want) {
		t.Fatalf("blame has %d lines, want %d: %+v", len(blame.Lines), len(want), blame.Lines)
	}
	for i := range want {
		if blame.Lines[i] != want[i] {
			t.Errorf("blame line %d = %+v, want %+v", i+1, blame.Lines[i], want[i])
		}
	}

	span, err := wiki.BlameRevision(context.Background(), fixture.bob.store.Wiki(), fixture.current.ID, 2, 4)
	if err != nil {
		t.Fatalf("BlameRevision(span): %v", err)
	}
	if len(span.Lines) != 3 {
		t.Fatalf("span has %d lines, want 3", len(span.Lines))
	}
	for i := range span.Lines {
		if span.Lines[i] != want[i+1] {
			t.Errorf("span line %d = %+v, want original whole-body line %+v", i, span.Lines[i], want[i+1])
		}
	}
}

func TestWiki_BlameLaterOriginalAuthorRevisionUsesItsOwnChain(t *testing.T) {
	fixture := newAttributionFixture(t, &enginetest.FakeNetwork{})

	var later wiki.PublishResponse
	fixture.alice.handle(t, "publish", wiki.PublishRequest{
		DTag: "guide", Title: "Guide", Content: "origin one\nshared\norigin three\nalice addition\nalice later", Tags: []string{"health"},
	}, &later)
	var blame wiki.BlameResponse
	fixture.alice.handle(t, "blame", wiki.BlameRequest{RevisionID: later.Revision.ID}, &blame)
	if !blame.Complete || len(blame.Lines) != 5 {
		t.Fatalf("later original-author blame = %+v, want five complete lines", blame)
	}
	wantRevisions := []string{fixture.original.ID, fixture.original.ID, fixture.original.ID, fixture.ownEdit.ID, later.Revision.ID}
	for i, revisionID := range wantRevisions {
		if blame.Lines[i].Number != i+1 || blame.Lines[i].AuthorPubkey != fixture.alice.pubkey() || blame.Lines[i].RevisionID != revisionID {
			t.Errorf("later line %d = %+v, want Alice's revision %s", i+1, blame.Lines[i], revisionID)
		}
	}
}

func TestWiki_BlameMissingAndCyclicAncestryAreHonest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	user := newUser(t, net)
	ctx := context.Background()
	save := func(rev repository.WikiRevision) {
		t.Helper()
		if err := user.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("SaveRevision(%s): %v", rev.ID, err)
		}
	}

	t.Run("missing fork parent", func(t *testing.T) {
		save(repository.WikiRevision{
			ID: "child-of-missing", DTag: "missing", Content: "unknown\nalso unknown",
			AuthorPubkey: "alice", CreatedAt: 2, ForkOf: "not-held",
		})
		var blame wiki.BlameResponse
		user.handle(t, "blame", wiki.BlameRequest{RevisionID: "child-of-missing"}, &blame)
		if blame.Complete || len(blame.Lines) != 2 {
			t.Fatalf("missing-parent blame = %+v, want two incomplete lines", blame)
		}
		for i, line := range blame.Lines {
			if line.Number != i+1 || line.Content == "" || line.AuthorPubkey != "" || line.RevisionID != "" {
				t.Errorf("missing-parent line %d = %+v, want numbered content with unknown attribution", i+1, line)
			}
		}
	})

	t.Run("fork cycle", func(t *testing.T) {
		save(repository.WikiRevision{
			ID: "cycle-a", DTag: "cycle-a", Content: "same", AuthorPubkey: "alice", CreatedAt: 1, ForkOf: "cycle-b",
		})
		save(repository.WikiRevision{
			ID: "cycle-b", DTag: "cycle-b", Content: "same", AuthorPubkey: "bob", CreatedAt: 2, ForkOf: "cycle-a",
		})
		var blame wiki.BlameResponse
		user.handle(t, "blame", wiki.BlameRequest{RevisionID: "cycle-a"}, &blame)
		if blame.Complete || len(blame.Lines) != 1 || blame.Lines[0].Content != "same" ||
			blame.Lines[0].AuthorPubkey != "" || blame.Lines[0].RevisionID != "" {
			t.Fatalf("cyclic blame = %+v, want one honestly unknown line", blame)
		}
	})
}

func TestWiki_BlameZeroBodyHasNoCreditLines(t *testing.T) {
	user := newUser(t, &enginetest.FakeNetwork{})
	var empty wiki.PublishResponse
	user.handle(t, "publish", wiki.PublishRequest{Title: "Empty", Content: ""}, &empty)

	var blame wiki.BlameResponse
	user.handle(t, "blame", wiki.BlameRequest{RevisionID: empty.Revision.ID}, &blame)
	if !blame.Complete || len(blame.Lines) != 0 {
		t.Fatalf("empty body blame = %+v, want complete with no credit lines", blame)
	}
	if _, err := wiki.BlameRevision(context.Background(), user.store.Wiki(), empty.Revision.ID, 1, 1); err == nil {
		t.Fatal("BlameRevision accepted a one-line span on an empty body")
	}
}

func TestWiki_EndorseSplitsWholeVersionEvidenceAcrossContributorsAndTags(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	fixture := newAttributionFixture(t, net)
	rater := fixture.rater

	var endorsement wiki.EndorseResponse
	rater.handle(t, "endorse", wiki.EndorseRequest{RevisionID: fixture.current.ID, Verdict: "endorse"}, &endorsement)
	if !endorsement.Published {
		t.Fatal("endorsement was not published")
	}

	// Three of five current lines are Alice's (two from her genesis and one
	// from her own edit); Bob authored the rewritten and newly added two.
	// Each axis receives exactly one unit in total, not one unit per person.
	for _, tag := range []string{"fn:wiki-editing", "fn:wiki-editing:health"} {
		alice := selfEvidence(t, rater, tag, fixture.alice.pubkey())
		bob := selfEvidence(t, rater, tag, fixture.bob.pubkey())
		if alice.R != 0.6 || alice.W != 0 {
			t.Errorf("%s Alice evidence = %+v, want {R:0.6 W:0}", tag, alice)
		}
		if bob.R != 0.4 || bob.W != 0 {
			t.Errorf("%s Bob evidence = %+v, want {R:0.4 W:0}", tag, bob)
		}
		if total := alice.R + alice.W + bob.R + bob.W; math.Abs(total-1) > 1e-12 {
			t.Errorf("%s contributor evidence mass = %v, want exactly one unit", tag, total)
		}
	}
	if skill := selfEvidence(t, rater, "fn:wiki-editing", rater.pubkey()); skill.R != 0.5 || skill.W != 0 {
		t.Fatalf("rater's unchanged skill accrual = %+v, want {R:0.5 W:0}", skill)
	}
	if skill := selfEvidence(t, rater, "fn:wiki-editing:health", rater.pubkey()); skill.R != 0.5 || skill.W != 0 {
		t.Fatalf("rater's unchanged per-tag skill accrual = %+v, want {R:0.5 W:0}", skill)
	}
}

func TestWiki_EndorsePassageCreditsOnlySelectedContributors(t *testing.T) {
	fixture := newAttributionFixture(t, &enginetest.FakeNetwork{})
	var response wiki.EndorseResponse
	fixture.rater.handle(t, "endorse", wiki.EndorseRequest{
		RevisionID: fixture.current.ID, Verdict: "endorse", StartLine: 2, EndLine: 4,
	}, &response)
	if response.Endorsement.StartLine != 2 || response.Endorsement.EndLine != 4 {
		t.Fatalf("stored passage = %d..%d, want 2..4", response.Endorsement.StartLine, response.Endorsement.EndLine)
	}
	foreign, err := fixture.bob.store.Wiki().Endorsement(context.Background(), fixture.current.ID, fixture.rater.pubkey())
	if err != nil {
		t.Fatalf("foreign endorsement was not delivered: %v", err)
	}
	if foreign.StartLine != 2 || foreign.EndLine != 4 || foreign.Verdict != "endorse" {
		t.Fatalf("foreign replay lost passage scope: %+v", foreign)
	}

	// The selected lines are entirely Alice's. The selected passage itself is
	// the denominator, so Bob's two lines outside it receive no diluted share.
	for _, tag := range []string{"fn:wiki-editing", "fn:wiki-editing:health"} {
		alice := selfEvidence(t, fixture.rater, tag, fixture.alice.pubkey())
		bob := selfEvidence(t, fixture.rater, tag, fixture.bob.pubkey())
		if alice.R != 1 || alice.W != 0 {
			t.Errorf("%s Alice evidence = %+v, want {R:1 W:0}", tag, alice)
		}
		if bob.Mass() != 0 {
			t.Errorf("%s Bob received out-of-passage evidence %+v", tag, bob)
		}
	}
}
