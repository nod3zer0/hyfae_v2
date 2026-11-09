package demoseed

// The wiki surface: the article's three-revision mainline history (the
// revision detail screen's data), the demo's saved-article library row, and
// the notification that fired when bee revised what the demo had staked on.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSeededWikiCarriesRevisionsAndLibrary(t *testing.T) {
	demo, _ := seedAndBoot(t)
	bee := castPubkey(t, "bee")

	payload, err := json.Marshal(map[string]any{"authorPubkey": bee, "dTag": pasteDTag})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "wiki", "listRevisions", payload)
	if err != nil {
		t.Fatalf("wiki.listRevisions: %v", err)
	}
	var revs struct {
		Revisions []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"revisions"`
	}
	if err := json.Unmarshal(out, &revs); err != nil {
		t.Fatalf("read listRevisions: %v", err)
	}
	if len(revs.Revisions) != 3 {
		t.Fatalf("revisions = %d, want original, day -2 rewrite, and collaborative synthesis", len(revs.Revisions))
	}
	// The rewrite is a real correction, not a typo fix: the lime
	// alternative the attached check already hedged with.
	if want := "cold-pasteurize"; !strings.Contains(revs.Revisions[1].Content, want) {
		t.Fatalf("second revision does not carry the %q correction: %q", want, revs.Revisions[1].Content)
	}
	if want := "never an unheated bleach dunk"; !strings.Contains(revs.Revisions[2].Content, want) ||
		!strings.Contains(revs.Revisions[2].Content, "65-75 C") ||
		!strings.Contains(revs.Revisions[2].Content, "drops, not a stream") {
		t.Fatalf("third revision does not synthesize the temperature, safety, and drainage edits: %q", revs.Revisions[2].Content)
	}

	// The demo's library holds the saved article - the reading list
	// and the wiki.revised notification's stake.
	out, err = demo.eng.Handle(context.Background(), "wiki", "library", []byte(`{}`))
	if err != nil {
		t.Fatalf("wiki.library: %v", err)
	}
	var lib struct {
		Saved []struct {
			AuthorPubkey string `json:"authorPubkey"`
			DTag         string `json:"dTag"`
		} `json:"saved"`
	}
	if err := json.Unmarshal(out, &lib); err != nil {
		t.Fatalf("read wiki.library: %v", err)
	}
	found := false
	for _, s := range lib.Saved {
		if s.AuthorPubkey == bee && s.DTag == pasteDTag {
			found = true
		}
	}
	if !found {
		t.Fatalf("library = %+v, want (%s, %s) saved", lib.Saved, bee, pasteDTag)
	}
}

// The wiki home surfaces ticket 07 (web-run Finding B) found empty on
// the first browser pass: My Articles (the library's authored
// section) and Discover (wiki.trending). The demo now authors one
// article and fay/dee one each, so no tab renders a single lonely
// card — and every card has its body, since a revision carries its
// content inline.
func TestSeededWikiFillsHomeSurfaces(t *testing.T) {
	demo, _ := seedAndBoot(t)
	demoPub := demo.pubkey()

	// My Articles: exactly the demo's own coffee-ground article,
	// joined to its (only, so far) revision's content.
	out, err := demo.eng.Handle(context.Background(), "wiki", "library", []byte(`{}`))
	if err != nil {
		t.Fatalf("wiki.library: %v", err)
	}
	var lib struct {
		Authored []struct {
			AuthorPubkey string `json:"authorPubkey"`
			DTag         string `json:"dTag"`
			Revision     *struct {
				Title   string `json:"title"`
				Content string `json:"content"`
			} `json:"revision"`
		} `json:"authored"`
	}
	if err := json.Unmarshal(out, &lib); err != nil {
		t.Fatalf("read wiki.library: %v", err)
	}
	if len(lib.Authored) != 1 {
		t.Fatalf("authored articles = %d, want the demo's one: %+v", len(lib.Authored), lib.Authored)
	}
	if lib.Authored[0].AuthorPubkey != demoPub || lib.Authored[0].DTag != coffeeDTag {
		t.Fatalf("authored article = (%s, %s), want the demo's %q",
			lib.Authored[0].AuthorPubkey, lib.Authored[0].DTag, coffeeDTag)
	}
	if lib.Authored[0].Revision == nil || lib.Authored[0].Revision.Content == "" {
		t.Fatalf("authored article carries no body: %+v", lib.Authored[0])
	}

	// Discover: four articles (bee's, the demo's, fay's, dee's), each
	// with a titled, bodied latest revision. Order is NOT asserted -
	// same-second wall stamps make the ranking tie-prone (ticket 07's
	// secondary note).
	out, err = demo.eng.Handle(context.Background(), "wiki", "trending", []byte(`{"limit":50}`))
	if err != nil {
		t.Fatalf("wiki.trending: %v", err)
	}
	var trend struct {
		Articles []struct {
			AuthorPubkey string `json:"authorPubkey"`
			DTag         string `json:"dTag"`
			Revision     struct {
				Title   string `json:"title"`
				Content string `json:"content"`
			} `json:"revision"`
		} `json:"articles"`
	}
	if err := json.Unmarshal(out, &trend); err != nil {
		t.Fatalf("read wiki.trending: %v", err)
	}
	if len(trend.Articles) != 12 {
		t.Fatalf("trending articles = %d, want four originals plus eight competing contributor forks: %+v", len(trend.Articles), trend.Articles)
	}
	seen := map[string]map[string]bool{}
	for _, a := range trend.Articles {
		if a.Revision.Title == "" || a.Revision.Content == "" {
			t.Fatalf("article %q renders an empty card (no title or body): %+v", a.DTag, a)
		}
		if seen[a.DTag] == nil {
			seen[a.DTag] = map[string]bool{}
		}
		seen[a.DTag][a.AuthorPubkey] = true
	}
	wantAuthors := map[string][]string{
		pasteDTag:   {"bee", "art", "ivy", "noa", "ren"},
		coffeeDTag:  {"demo", "dee", "fay", "kit", "liv"},
		brineDTag:   {"fay"},
		chickenDTag: {"dee"},
	}
	for dTag, names := range wantAuthors {
		if len(seen[dTag]) != len(names) {
			t.Fatalf("trending %q authors = %v, want exactly %d", dTag, seen[dTag], len(names))
		}
		for _, name := range names {
			if !seen[dTag][castPubkey(t, name)] {
				t.Fatalf("trending %q authors = %v, missing contributor %q", dTag, seen[dTag], name)
			}
		}
	}
}
