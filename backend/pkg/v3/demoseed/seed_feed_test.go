package demoseed

// The feed surface: engagement numbers, the trust chip, and feed
// ordering — everything a feed card renders, read back through the
// same ops the app uses.

import (
	"context"
	"strings"
	"testing"
)

func TestSeededFeedShowsEngagementTrustAndCheck(t *testing.T) {
	demo, _ := seedAndBoot(t)
	rows := feedOf(t, demo)
	if len(rows) != 65 {
		t.Fatalf("feed rows = %d, want the original 12 cards plus 47 ordinary social posts plus the objects chapter's 6", len(rows))
	}

	// The showcase post: two reposts, one comment, a trust entry per
	// tag it carries — the card's chips all have data behind them.
	// Tag-scoped because ticket 07 gave art a second (woodwork-only)
	// post; the showcase is the two-tag cooking one.
	art := postByTag(t, rows, "art", "cooking")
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
	// surface). The cooking tag pins P0 against demo's ticket-07
	// photography post.
	if got := postByTag(t, rows, demoName, "cooking").CommentCount; got != 1 {
		t.Fatalf("demo post comments = %d, want dee's question", got)
	}

	// The self-repost: demo resurfaced dee's kingfisher find, so its
	// card shows the reposted-by-self state. Excerpt-keyed: ticket 07
	// gave dee a SECOND photography post (neither tag nor author order
	// can tell them apart).
	if !postByExcerpt(t, rows, "dee", "A kingfisher on the reservoir fence").RepostedBySelf {
		t.Fatal("dee's post not marked repostedBySelf - demo's day -6 repost is missing")
	}

	// Trust ordering: the well-rated author sits above the
	// negatively-rated one in the feed (orderFeed's trust axis). Both
	// of art's posts rank above cay's original cookie post. Pin that card
	// by tag too: the ordinary-social chapter added an unrelated cay post,
	// so the first author-match is no longer necessarily the fixture.
	cay := postByTag(t, rows, "cay", "cooking")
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

}

// TestSeededHomeTagsBranchExcludesDiscoveryRing pins the home-union's
// tag branch against the ring: the discovery-sampled strangers' posts
// (SaveDiscoveryNote, discovered=1) are the Discovery tab's material and
// must not surface in a Home tag read — the owner's "seed posts leak to
// home" report, guarded at the exact boundary the tags branch owns.
// The authors branch's inclusion of discovered rows is deliberate (the
// profile-page rationale, ListNotesByAuthor's comment) and is NOT this
// test's subject.
func TestSeededHomeTagsBranchExcludesDiscoveryRing(t *testing.T) {
	demo, _ := seedAndBoot(t)
	ctx := context.Background()
	// The ring's own rows: discovered=1.
	ring, err := demo.store.Notes().ListDiscoveryNotes(ctx)
	if err != nil {
		t.Fatalf("ListDiscoveryNotes: %v", err)
	}
	if len(ring) == 0 {
		t.Fatalf("discovery ring empty; the seed's ring half did not run")
	}
	ringIDs := make(map[string]struct{}, len(ring))
	for _, n := range ring {
		ringIDs[n.ID] = struct{}{}
	}
	// The tags branch as the home union issues it: the scenario's tag
	// set, one read per tag (the same ListNotesByTag the backend runs).
	tags := ScenarioTags()
	for _, tag := range tags {
		notes, err := demo.store.Notes().ListByTag(ctx, tag, 1)
		if err != nil {
			t.Fatalf("ListByTag %q: %v", tag, err)
		}
		for _, n := range notes {
			if _, leaked := ringIDs[n.ID]; leaked {
				t.Fatalf("tag %q feed leaked a discovery-ring row (%s, %q)", tag, n.ID[:min(8, len(n.ID))], n.Content[:min(40, len(n.Content))])
			}
		}
	}
	// The ring stays visible where it belongs.
	disc, err := demo.eng.Handle(ctx, "post", "discoveryFeed", []byte(`{}`))
	if err != nil {
		t.Fatalf("discoveryFeed: %v", err)
	}
	if !strings.Contains(string(disc), ring[0].ID[:min(8, len(ring[0].ID))]) {
		t.Fatalf("discoveryFeed did not render the ring's own rows")
	}
}
