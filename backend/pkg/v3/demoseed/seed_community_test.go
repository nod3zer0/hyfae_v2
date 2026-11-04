package demoseed

// The attachment check-vote surface (ticket 11: article-backed checks
// only, community notes retired): bee's article attached to the
// showcase post carries the two agree votes (dee and fay), dee's own
// article attached to her foraging find carries fay's one — the post
// card's inline read, with this viewer's per-check verdict (tally and
// tier), exactly as the app renders it.

import (
	"context"
	"encoding/json"
	"testing"
)

func getContext(t *testing.T, demo *persona, postID string) []map[string]any {
	t.Helper()
	payload, err := json.Marshal(map[string]any{"postId": postID})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "post", "getContext", payload)
	if err != nil {
		t.Fatalf("post.getContext: %v", err)
	}
	var resp struct {
		Contexts []map[string]any `json:"contexts"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("read post.getContext: %v", err)
	}
	return resp.Contexts
}

func checkAuthorOf(t *testing.T, row map[string]any) string {
	t.Helper()
	ctx, _ := row["context"].(map[string]any)
	if ctx == nil {
		t.Fatalf("context row carries no context: %+v", row)
	}
	author, _ := ctx["authorPubkey"].(string)
	return author
}

func TestSeededAttachmentChecksCarryVerdicts(t *testing.T) {
	demo, _ := seedAndBoot(t)
	rows := feedOf(t, demo)
	bee := castPubkey(t, "bee")
	dee := castPubkey(t, "dee")

	// Tag/excerpt-scoped lookups: ticket 07 gave art a second post and
	// dee two more, so author-order lookups hit whichever card the
	// trust-ordered feed sorts first; dee's find keys by prose because
	// both new foraging cards share the (author, tag) pair.
	showcase := getContext(t, demo, postByTag(t, rows, "art", "cultivation").ID)
	if len(showcase) != 1 {
		t.Fatalf("checks on the showcase post = %d, want bee's one: %+v", len(showcase), showcase)
	}
	if checkAuthorOf(t, showcase[0]) != bee {
		t.Fatalf("showcase check author = %v, want bee", showcase[0]["context"])
	}
	// The two scripted agree votes (dee and fay), weighted by this
	// viewer's fn:fact-checking judgment of each — the number is a
	// verdict, not a count. Plain, not prominent, is the honest tier:
	// prominent is the community's word and asks the agreeing voters
	// for a seen co-rating history of habitual dissent (bridge.go's
	// five-rating floor), which a two-vote check between a friend and a
	// followee simply does not have.
	showTally, _ := showcase[0]["tally"].(float64)
	if showTally <= 0 {
		t.Fatalf("showcase check tally = %v, want the votes to net positive", showTally)
	}
	if tier, _ := showcase[0]["tier"].(string); tier != "plain" {
		t.Fatalf("showcase check tier = %q, want plain (visible, no prominent claim)", tier)
	}

	// The single-vote twin: dee's own article, plainer post, fay's one
	// ballot — visible too, and lighter than the showcase check.
	find := getContext(t, demo, postByExcerpt(t, rows, "dee", "Chicken of the woods on the old oak").ID)
	if len(find) != 1 {
		t.Fatalf("checks on dee's post = %d, want her own article's one: %+v", len(find), find)
	}
	if checkAuthorOf(t, find[0]) != dee {
		t.Fatalf("foraging check author = %v, want dee", find[0]["context"])
	}
	findTally, _ := find[0]["tally"].(float64)
	if findTally <= 0 {
		t.Fatalf("foraging check tally = %v, want fay's vote to count", findTally)
	}
	if tier, _ := find[0]["tier"].(string); tier != "plain" {
		t.Fatalf("foraging check tier = %q, want plain", tier)
	}
	if findTally >= showTally {
		t.Fatalf("foraging tally %v >= showcase tally %v — the showcase check carries two votes, the foraging check one",
			findTally, showTally)
	}
}
