package demoseed

// The community-notes surface: bee's note on the showcase post carries
// the two agree votes (dee and fay), bee's note on dee's foraging find
// carries fay's one — the post card's inline read, with this viewer's
// per-note verdict (tally and tier), exactly as the app renders it.

import (
	"context"
	"encoding/json"
	"testing"
)

func listNotes(t *testing.T, demo *persona, postID string) []map[string]any {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"postId": postID})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "community", "list", payload)
	if err != nil {
		t.Fatalf("community.list: %v", err)
	}
	var resp struct {
		Notes []map[string]any `json:"notes"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read community.list: %v", err)
	}
	return resp.Notes
}

func TestSeededCommunityNotesCarryVerdicts(t *testing.T) {
	demo, _ := seedAndBoot(t)
	rows := feedOf(t, demo)
	bee := castPubkey(t, "bee")

	// Tag/excerpt-scoped lookups: ticket 07 gave art a second post and
	// dee two more, so author-order lookups hit whichever card the
	// trust-ordered feed sorts first; dee's find keys by prose because
	// both new foraging cards share the (author, tag) pair.
	showcase := listNotes(t, demo, postByTag(t, rows, "art", "cultivation").ID)
	if len(showcase) != 1 {
		t.Fatalf("notes on the showcase post = %d, want bee's one: %+v", len(showcase), showcase)
	}
	if showcase[0]["note"].(map[string]any)["authorPubkey"] != bee {
		t.Fatalf("showcase note author = %v, want bee", showcase[0]["note"])
	}
	// The two scripted agree votes (dee and fay), weighted by this
	// viewer's fn:fact-checking judgment of each — the number is a
	// verdict, not a count. Plain, not prominent, is the honest tier:
	// prominent is the community's word and asks the agreeing voters
	// for a seen co-rating history of habitual dissent (bridge.go's
	// five-rating floor), which a two-vote note between a friend and a
	// followee simply does not have.
	showTally, _ := showcase[0]["tally"].(float64)
	if showTally <= 0 {
		t.Fatalf("showcase note tally = %v, want the votes to net positive", showTally)
	}
	if tier, _ := showcase[0]["tier"].(string); tier != "plain" {
		t.Fatalf("showcase note tier = %q, want plain (visible, no prominent claim)", tier)
	}

	// The single-vote twin: same author, plainer post, fay's one
	// ballot — visible too, and lighter than the showcase note.
	find := listNotes(t, demo, postByExcerpt(t, rows, "dee", "Chicken of the woods on the old oak").ID)
	if len(find) != 1 {
		t.Fatalf("notes on dee's post = %d, want bee's one: %+v", len(find), find)
	}
	if find[0]["note"].(map[string]any)["authorPubkey"] != bee {
		t.Fatalf("foraging note author = %v, want bee", find[0]["note"])
	}
	findTally, _ := find[0]["tally"].(float64)
	if findTally <= 0 {
		t.Fatalf("foraging note tally = %v, want fay's vote to count", findTally)
	}
	if tier, _ := find[0]["tier"].(string); tier != "plain" {
		t.Fatalf("foraging note tier = %q, want plain", tier)
	}
	if findTally >= showTally {
		t.Fatalf("foraging tally %v >= showcase tally %v — the showcase note carries two votes, the foraging note one",
			findTally, showTally)
	}
}
