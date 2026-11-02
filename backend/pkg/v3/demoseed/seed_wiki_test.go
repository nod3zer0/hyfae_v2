package demoseed

// The wiki surface: the article's two-revision history (the revision
// detail screen's data), the demo's saved-article library row, and
// the notification that fired when bee revised what the demo had
// staked on.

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
	if len(revs.Revisions) != 2 {
		t.Fatalf("revisions = %d, want the original and bee's day -2 rewrite", len(revs.Revisions))
	}
	// The rewrite is a real correction, not a typo fix: the lime
	// alternative the community note already hedged with.
	if want := "cold-pasteurize"; !strings.Contains(revs.Revisions[1].Content, want) {
		t.Fatalf("second revision does not carry the %q correction: %q", want, revs.Revisions[1].Content)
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
