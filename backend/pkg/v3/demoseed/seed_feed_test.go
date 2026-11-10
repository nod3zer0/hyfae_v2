package demoseed

// The feed surface: engagement numbers, the trust chip, feed ordering,
// and the attached check card — everything a feed card renders, read
// back through the same ops the app uses.

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSeededFeedShowsEngagementTrustAndCheck(t *testing.T) {
	demo, _ := seedAndBoot(t)
	rows := feedOf(t, demo)
	if len(rows) != 53 {
		t.Fatalf("feed rows = %d, want the original 12 cards plus 41 ordinary social posts", len(rows))
	}

	// The showcase post: two reposts, one comment, a trust entry per
	// tag it carries — the card's chips all have data behind them.
	// Tag-scoped because ticket 07 gave art a second (substrate-only)
	// post; the showcase is the two-tag cultivation one.
	art := postByTag(t, rows, "art", "cultivation")
	if art.RepostCount != 2 {
		t.Fatalf("art reposts = %d, want 2 (dee, fay)", art.RepostCount)
	}
	if art.CommentCount != 1 {
		t.Fatalf("art comments = %d, want cay's comment", art.CommentCount)
	}
	for _, tag := range art.Tags {
		if art.Trust[tag] <= 0 {
			t.Fatalf("art trust under %q = %v, want a rendered chip's positive mass; got %v", tag, art.Trust[tag], art.Trust)
		}
	}

	// demo's first post carries dee's comment (post.commented's
	// surface). The cultivation tag pins P0 against demo's ticket-07
	// foraging post.
	if got := postByTag(t, rows, demoName, "cultivation").CommentCount; got != 1 {
		t.Fatalf("demo post comments = %d, want dee's question", got)
	}

	// The self-repost: demo resurfaced dee's foraging find, so its
	// card shows the reposted-by-self state. Excerpt-keyed: ticket 07
	// gave dee a SECOND foraging post (neither tag nor author order
	// can tell them apart).
	if !postByExcerpt(t, rows, "dee", "Chicken of the woods on the old oak").RepostedBySelf {
		t.Fatal("dee's post not marked repostedBySelf - demo's day -6 repost is missing")
	}

	// Trust ordering: the well-rated author sits above the
	// negatively-rated one in the feed (orderFeed's trust axis). Both
	// of art's posts rank above cay's original bleach post. Pin that card
	// by tag too: the ordinary-social chapter added an unrelated cay post,
	// so the first author-match is no longer necessarily the fixture.
	cay := postByTag(t, rows, "cay", "cultivation")
	showIdx, cayIdx := -1, -1
	for i, row := range rows {
		if row.ID == cay.ID {
			cayIdx = i
		}
	}
	for i, r := range rows {
		if r.ID == art.ID {
			showIdx = i
		}
	}
	if showIdx == -1 {
		t.Fatalf("the showcase row %s left the feed between lookups", art.ID)
	}
	if showIdx > cayIdx {
		t.Fatalf("feed order puts cay above art: trust ranking did not surface the showcase post (art at %d, cay at %d)",
			showIdx, cayIdx)
	}

	// The check card: art's post carries demo's attachment of bee's
	// article, joined to the pinned revision's content.
	payload, err := json.Marshal(map[string]any{"postId": art.ID})
	if err != nil {
		t.Fatal(err)
	}
	out, err := demo.eng.Handle(context.Background(), "post", "getContext", payload)
	if err != nil {
		t.Fatalf("post.getContext: %v", err)
	}
	var gc struct {
		Contexts []struct {
			Context struct {
				AuthorPubkey string `json:"authorPubkey"`
				DTag         string `json:"dTag"`
				Revision     *struct {
					Title string `json:"title"`
				} `json:"revision"`
			} `json:"context"`
		} `json:"contexts"`
	}
	if err := json.Unmarshal(out, &gc); err != nil {
		t.Fatalf("read getContext: %v", err)
	}
	if len(gc.Contexts) != 1 {
		t.Fatalf("contexts on art's post = %d, want the one attached article: %s", len(gc.Contexts), out)
	}
	if gc.Contexts[0].Context.DTag != pasteDTag || gc.Contexts[0].Context.AuthorPubkey != castPubkey(t, "bee") {
		t.Fatalf("attached article = (%s, %s), want bee's %q", gc.Contexts[0].Context.AuthorPubkey, gc.Contexts[0].Context.DTag, pasteDTag)
	}
	if gc.Contexts[0].Context.Revision == nil || gc.Contexts[0].Context.Revision.Title != "Substrate pasteurization" {
		t.Fatalf("attached revision not joined to its content: %+v", gc.Contexts[0].Context.Revision)
	}
}
