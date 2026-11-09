package demoseed

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type seedWikiRevision struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	ForkOf       string `json:"forkOf"`
	RawEvent     []byte `json:"rawEvent"`
}

func seededWikiRevisions(t *testing.T, demo *persona, author, dTag string) []seedWikiRevision {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"authorPubkey": castPubkey(t, author), "dTag": dTag})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "wiki", "listRevisions", payload)
	if err != nil {
		t.Fatalf("wiki.listRevisions %s/%s: %v", author, dTag, err)
	}
	var resp struct {
		Revisions []seedWikiRevision `json:"revisions"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read revisions for %s/%s: %v", author, dTag, err)
	}
	return resp.Revisions
}

func oneSeededWikiRevision(t *testing.T, demo *persona, author, dTag string) seedWikiRevision {
	t.Helper()
	revs := seededWikiRevisions(t, demo, author, dTag)
	if len(revs) != 1 {
		t.Fatalf("%s/%s has %d revisions, want its one competing fork: %+v", author, dTag, len(revs), revs)
	}
	return revs[0]
}

// Two articles now have ten real editors: bee and demo on their respective
// mainlines, plus four forks of each base revision. Every edit is a signed
// immutable event with fork lineage and concrete, competing authored prose.
func TestSeededWikiHasTenEditorsWithConcreteCompetingRevisions(t *testing.T) {
	demo, _ := seedAndBoot(t)

	beeMain := seededWikiRevisions(t, demo, "bee", pasteDTag)
	if len(beeMain) != 3 {
		t.Fatalf("pasteurization mainline has %d revisions, want original, rewrite, and synthesis", len(beeMain))
	}
	for _, want := range []string{"65-75 C", "never an unheated bleach dunk", "drops, not a stream"} {
		if !strings.Contains(beeMain[2].Content, want) {
			t.Errorf("pasteurization synthesis lacks %q: %q", want, beeMain[2].Content)
		}
	}
	coffeeMain := seededWikiRevisions(t, demo, "demo", coffeeDTag)
	if len(coffeeMain) != 2 {
		t.Fatalf("coffee mainline has %d revisions, want original and collaborative synthesis", len(coffeeMain))
	}
	for _, want := range []string{"three parts hydrated coarse sawdust", "grains smaller than a pea", "damp palm and a drop or two"} {
		if !strings.Contains(coffeeMain[1].Content, want) {
			t.Errorf("coffee synthesis lacks %q: %q", want, coffeeMain[1].Content)
		}
	}

	type forkFixture struct {
		author, dTag, baseID, phrase string
	}
	forks := []forkFixture{
		{"art", pasteDTag, beeMain[1].ID, "65-70 C"},
		{"ivy", pasteDTag, beeMain[1].ID, "second thermometer"},
		{"noa", pasteDTag, beeMain[1].ID, "unheated bleach dunk"},
		{"ren", pasteDTag, beeMain[1].ID, "cool it below 30 C"},
		{"dee", coffeeDTag, coffeeMain[0].ID, "three parts hydrated sawdust"},
		{"fay", coffeeDTag, coffeeMain[0].ID, "Freeze is not a substitute for cleanliness"},
		{"kit", coffeeDTag, coffeeMain[0].ID, "releases only a drop or two"},
		{"liv", coffeeDTag, coffeeMain[0].ID, "coarse hardwood fuel pellets"},
	}
	editors := map[string]bool{
		castPubkey(t, "bee"):  true,
		castPubkey(t, "demo"): true,
	}
	forkIDs := map[string]string{}
	for _, fixture := range forks {
		rev := oneSeededWikiRevision(t, demo, fixture.author, fixture.dTag)
		if rev.AuthorPubkey != castPubkey(t, fixture.author) || rev.ForkOf != fixture.baseID {
			t.Errorf("%s/%s lineage = author %s forkOf %s, want author %s base %s",
				fixture.author, fixture.dTag, rev.AuthorPubkey, rev.ForkOf, castPubkey(t, fixture.author), fixture.baseID)
		}
		if !strings.Contains(rev.Content, fixture.phrase) {
			t.Errorf("%s/%s competing prose lacks %q: %q", fixture.author, fixture.dTag, fixture.phrase, rev.Content)
		}
		if rev.ID == "" || len(rev.RawEvent) == 0 {
			t.Errorf("%s/%s did not retain its signed immutable event: %+v", fixture.author, fixture.dTag, rev)
		}
		editors[rev.AuthorPubkey] = true
		forkIDs[fixture.author] = rev.ID
	}
	if len(editors) != 10 {
		t.Fatalf("editors across the two articles = %d, want ten distinct people", len(editors))
	}
	for _, revs := range [][]seedWikiRevision{beeMain, coffeeMain} {
		for _, rev := range revs {
			if rev.ID == "" || len(rev.RawEvent) == 0 {
				t.Errorf("mainline revision did not retain its signed event: %+v", rev)
			}
		}
	}

	// Eight merge requests preserve the proposal relationship to the exact
	// base and proposed IDs; nothing invents a partial or address-based API.
	for _, article := range []struct {
		target, dTag, baseID string
		proposers            []string
	}{
		{"bee", pasteDTag, beeMain[1].ID, []string{"art", "ivy", "noa", "ren"}},
		{"demo", coffeeDTag, coffeeMain[0].ID, []string{"dee", "fay", "kit", "liv"}},
	} {
		payload, err := json.Marshal(map[string]any{
			"targetAuthorPubkey": castPubkey(t, article.target), "targetDTag": article.dTag,
		})
		if err != nil {
			t.Fatal(err)
		}
		out, err := demo.eng.Handle(context.Background(), "wiki", "listMergeRequests", payload)
		if err != nil {
			t.Fatalf("wiki.listMergeRequests %s/%s: %v", article.target, article.dTag, err)
		}
		var resp struct {
			MergeRequests []struct {
				ID                 string `json:"id"`
				BaseRevisionID     string `json:"baseRevisionId"`
				ProposedRevisionID string `json:"proposedRevisionId"`
				ProposerPubkey     string `json:"proposerPubkey"`
				Message            string `json:"message"`
			} `json:"mergeRequests"`
		}
		if err := json.Unmarshal(out, &resp); err != nil {
			t.Fatalf("read merge requests for %s/%s: %v", article.target, article.dTag, err)
		}
		if len(resp.MergeRequests) != 4 {
			t.Fatalf("merge requests for %s/%s = %d, want four competing editors: %+v",
				article.target, article.dTag, len(resp.MergeRequests), resp.MergeRequests)
		}
		seen := map[string]bool{}
		for _, mr := range resp.MergeRequests {
			if mr.ID == "" || mr.BaseRevisionID != article.baseID || mr.Message == "" {
				t.Errorf("incomplete merge request for %s/%s: %+v", article.target, article.dTag, mr)
			}
			wantProposed := ""
			for _, proposer := range article.proposers {
				if mr.ProposerPubkey == castPubkey(t, proposer) {
					wantProposed = forkIDs[proposer]
					seen[proposer] = true
				}
			}
			if wantProposed == "" || mr.ProposedRevisionID != wantProposed {
				t.Errorf("merge request proposal = %s from %s, want the matching signed fork %s",
					mr.ProposedRevisionID, mr.ProposerPubkey, wantProposed)
			}
		}
		for _, proposer := range article.proposers {
			if !seen[proposer] {
				t.Errorf("merge requests for %s/%s omit %s", article.target, article.dTag, proposer)
			}
		}
	}

	// Whole-revision endorsements are stored against exact event IDs and
	// signed demo's pubkey. The API model has no span or line endorsement.
	for _, fixture := range []struct {
		author, dTag string
		rev          seedWikiRevision
	}{
		{"art", pasteDTag, oneSeededWikiRevision(t, demo, "art", pasteDTag)},
		{"ren", pasteDTag, oneSeededWikiRevision(t, demo, "ren", pasteDTag)},
		{"dee", coffeeDTag, oneSeededWikiRevision(t, demo, "dee", coffeeDTag)},
		{"liv", coffeeDTag, oneSeededWikiRevision(t, demo, "liv", coffeeDTag)},
	} {
		endorsements, err := demo.store.Wiki().ListEndorsementsByArticle(
			context.Background(), castPubkey(t, fixture.author), fixture.dTag, 10, 0)
		if err != nil {
			t.Fatalf("list endorsements for %s/%s: %v", fixture.author, fixture.dTag, err)
		}
		if len(endorsements) != 1 {
			t.Fatalf("endorsements for %s/%s = %d, want demo's whole-revision verdict",
				fixture.author, fixture.dTag, len(endorsements))
		}
		e := endorsements[0]
		if e.RevisionID != fixture.rev.ID || e.LabelerPubkey != demo.pubkey() || e.Verdict != "endorse" || e.Reason == "" {
			t.Errorf("endorsement for %s/%s = %+v, want demo's reasoned verdict on %s",
				fixture.author, fixture.dTag, e, fixture.rev.ID)
		}
		counts, err := demo.store.Wiki().EndorsementCounts(context.Background(), fixture.rev.ID)
		if err != nil {
			t.Fatalf("endorsement counts for %s: %v", fixture.rev.ID, err)
		}
		if counts.Endorse != 1 || counts.Debunk != 0 {
			t.Errorf("whole-revision tally for %s = %+v, want 1 endorse / 0 debunk", fixture.rev.ID, counts)
		}
	}
}

type seededComment struct {
	ID      string
	Content string
	Author  struct {
		Node struct {
			Pubkey string
		}
	}
	ReplyTo *struct {
		Root string
	}
	Anchor *struct {
		Quote string `json:"quote"`
	} `json:"anchor"`
}

func seededRevisionComments(t *testing.T, demo *persona, revisionID string) []seededComment {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"rootId": revisionID})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "comment", "list", payload)
	if err != nil {
		t.Fatalf("comment.list for revision %s: %v", revisionID, err)
	}
	var resp struct {
		Comments []seededComment `json:"comments"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read comments for revision %s: %v", revisionID, err)
	}
	return resp.Comments
}

func TestSeededWikiDebateRootsAtImmutableRevisionEvents(t *testing.T) {
	demo, _ := seedAndBoot(t)
	beeMain := seededWikiRevisions(t, demo, "bee", pasteDTag)
	coffeeMain := seededWikiRevisions(t, demo, "demo", coffeeDTag)
	pasteArt := oneSeededWikiRevision(t, demo, "art", pasteDTag)
	pasteIvy := oneSeededWikiRevision(t, demo, "ivy", pasteDTag)
	pasteNoa := oneSeededWikiRevision(t, demo, "noa", pasteDTag)
	pasteRen := oneSeededWikiRevision(t, demo, "ren", pasteDTag)
	coffeeDee := oneSeededWikiRevision(t, demo, "dee", coffeeDTag)
	coffeeFay := oneSeededWikiRevision(t, demo, "fay", coffeeDTag)
	coffeeKit := oneSeededWikiRevision(t, demo, "kit", coffeeDTag)
	coffeeLiv := oneSeededWikiRevision(t, demo, "liv", coffeeDTag)

	threads := []struct {
		rev     seedWikiRevision
		authors []string
		quote   string
	}{
		{beeMain[1], []string{"cay"}, "60-80 C"},
		{pasteArt, []string{"elm"}, "65-70 C"},
		{pasteIvy, []string{"fay", "kit"}, "second thermometer"},
		{pasteNoa, []string{"jo", "hal"}, "unheated bleach dunk"},
		{pasteRen, []string{"demo"}, "cool it below 30 C"},
		{coffeeMain[0], []string{"art", "bee"}, "no more than one part grounds to two"},
		{coffeeMain[1], []string{"hal", "ren"}, "shallow trial bags"},
		{coffeeDee, []string{"cay"}, "three parts hydrated sawdust"},
		{coffeeFay, []string{"elm"}, "Freeze is not a substitute for cleanliness"},
		{coffeeKit, []string{"ivy"}, "only a drop or two"},
		{coffeeLiv, []string{"noa"}, "coarse hardwood fuel pellets"},
	}
	total := 0
	quoted := false
	for _, thread := range threads {
		comments := seededRevisionComments(t, demo, thread.rev.ID)
		if len(comments) != len(thread.authors) {
			t.Fatalf("revision %s has %d comments, want %d: %+v",
				thread.rev.ID, len(comments), len(thread.authors), comments)
		}
		total += len(comments)
		seen := map[string]bool{}
		for _, comment := range comments {
			if comment.ID == "" || comment.Content == "" || comment.ReplyTo == nil || comment.ReplyTo.Root != thread.rev.ID {
				t.Errorf("comment is not rooted at immutable revision %s: %+v", thread.rev.ID, comment)
			}
			for _, author := range thread.authors {
				if comment.Author.Node.Pubkey == castPubkey(t, author) {
					seen[author] = true
				}
			}
			if comment.Anchor != nil && comment.Anchor.Quote == thread.quote && strings.Contains(thread.rev.Content, thread.quote) {
				quoted = true
			}
		}
		for _, author := range thread.authors {
			if !seen[author] {
				t.Errorf("revision %s thread lacks %s: %+v", thread.rev.ID, author, comments)
			}
		}
	}
	if total != 15 {
		t.Fatalf("revision-rooted comments = %d, want fifteen concrete debate contributions", total)
	}
	if !quoted {
		t.Fatal("no revision-rooted comment retained a quote anchor matching its immutable root text")
	}
}
