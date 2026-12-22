package demoseed

import (
	"strings"
	"testing"
)

// The timeline is a social account, not a rack of moderation fixtures. These
// forty-seven authored moments are the consumer-visible contract: every named
// author and excerpt must survive seeding through post.feed, and each one
// must carry one of its authored topic tags.
func TestSeededTimelineContainsAuthoredEverydayPosts(t *testing.T) {
	demo, _ := seedAndBoot(t)
	rows := feedOf(t, demo)
	if len(rows) != 65 {
		t.Fatalf("feed rows = %d, want 12 narrative cards plus 47 everyday posts plus the objects chapter's 6", len(rows))
	}

	fixtures := []struct {
		name    string
		excerpt string
		tag     string
	}{
		{"hal", "Rain started halfway through my ride", "cycling"},
		{"hal", "Saturday sourdough came out pale", "baking"},
		{"hal", "ten-year-old laptop with Debian", "linux"},
		{"ivy", "windowsill tomatoes survived", "gardening"},
		{"ivy", "basil pot is her afternoon bed", "pets"},
		{"ivy", "Sunday badminton was three close games", "badminton"},
		{"jo", "Rehearsal finally clicked on the bridge", "music"},
		{"jo", "Wet tram windows", "travel"},
		{"jo", "scratched old soul record", "records"},
		{"kit", "Took Biscuit on the muddy trail", "pets"},
		{"kit", "Replaced the torn shoulder strap", "repair"},
		{"kit", "Balcony coffee just after sunrise", "birds"},
		{"liv", "six blue-green bowls", "ceramics"},
		{"liv", "Five-a-side in the park", "sports"},
		{"liv", "First lake swim of the season", "swimming"},
		{"noa", "night train stopped somewhere outside Brno", "trains"},
		{"noa", "Cycled the coastal road", "cycling"},
		{"noa", "aunt taught me her dumpling folding method", "family"},
		{"ren", "quiet production deploy", "work"},
		{"ren", "Bouldering after work", "climbing"},
		{"ren", "Made blueberry pancakes", "breakfast"},
		{"art", "Rode to the bakery before work", "cycling"},
		{"art", "workshop photos straight from my laptop", "p2p"},
		{"bee", "Late-night radio played a jazz version", "music"},
		{"bee", "neighbour left a bag of plums", "neighbours"},
		{"cay", "The bus was late, the sun came out", "weather"},
		{"dee", "Quick river swim after work", "swimming"},
		{"demo", "Finally got the home server running NixOS", "linux"},
		{"demo", "Local peer-to-peer sync finally works", "p2p"},
		{"demo", "Five-a-side football tonight", "sports"},
		{"elm", "Sunday-league football in horizontal rain", "football"},
		{"elm", "old noir double bill", "film"},
		{"fay", "festival had no usable signal", "p2p"},
		{"fay", "same eight piano bars", "piano"},
		{"bee", "Bruno dragged a branch", "pets"},
		{"hal", "Led the slow Sunday ride", "community"},
		{"ivy", "Toasted cheese and pickle sandwich", "lunch"},
		{"jo", "cat slept directly on the score", "pets"},
		{"kit", "Thunder rattled the windows", "weather"},
		{"liv", "late dahlias at the Saturday market", "flowers"},
		{"noa", "Built a narrow hallway shelf", "woodworking"},
		{"liv", "Library book club picked a short-story collection", "books"},
		{"elm", "Saturday matinee was an old stop-motion adventure", "movies"},
		{"ren", "Public observatory night", "science"},
		{"noa", "turning two cardboard boxes into a puppet theatre", "parenting"},
		{"dee", "Ten minutes of stretching after the morning walk", "health"},
		{"cay", "corner library starts opening on Sunday afternoons", "news"},
	}

	ordinaryIDs := map[string]bool{}
	ordinaryAuthors := map[string]bool{}
	for _, fixture := range fixtures {
		row := postByExcerpt(t, rows, fixture.name, fixture.excerpt)
		if ordinaryIDs[row.ID] {
			t.Fatalf("two ordinary fixtures resolved to the same signed post %s", row.ID)
		}
		ordinaryIDs[row.ID] = true
		ordinaryAuthors[row.Author] = true
		tagged := false
		for _, tag := range row.Tags {
			if tag == fixture.tag {
				tagged = true
			}
		}
		if !tagged {
			t.Errorf("ordinary post %q does not carry its authored %q tag: %v", fixture.excerpt, fixture.tag, row.Tags)
		}
	}
	if len(ordinaryIDs) != 47 {
		t.Fatalf("ordinary signed posts = %d, want exactly 47", len(ordinaryIDs))
	}
	if len(ordinaryAuthors) != 14 {
		t.Fatalf("ordinary-post authors = %d, want 14 (everyone except dedicated spam fixture gus)", len(ordinaryAuthors))
	}

	allAuthors := map[string]bool{}
	for _, row := range rows {
		allAuthors[row.Author] = true
	}
	if len(allAuthors) != 15 {
		t.Fatalf("feed authors = %d, want all 15 pinned people", len(allAuthors))
	}

	// Engagement is attached to particular everyday roots, not just a large
	// number in a counter table. hal's rainy ride has both replies; each of
	// these eight cards has exactly its one additional scripted repost.
	for _, fixture := range []struct {
		name     string
		excerpt  string
		comments int
	}{
		{"hal", "Rain started halfway through my ride", 2},
		{"ivy", "basil pot is her afternoon bed", 1},
		{"jo", "scratched old soul record", 1},
		{"kit", "Took Biscuit on the muddy trail", 1},
		{"liv", "six blue-green bowls", 1},
		{"noa", "aunt taught me her dumpling folding method", 1},
		{"ren", "Bouldering after work", 0},
		{"art", "Rode to the bakery before work", 1},
	} {
		row := postByExcerpt(t, rows, fixture.name, fixture.excerpt)
		if row.RepostCount != 1 {
			t.Errorf("ordinary post %q reposts = %d, want its one scripted repost", fixture.excerpt, row.RepostCount)
		}
		if row.CommentCount != fixture.comments {
			t.Errorf("ordinary post %q comments = %d, want %d", fixture.excerpt, row.CommentCount, fixture.comments)
		}
	}

	// No extra demo repost was introduced with the social chapter.
	selfReposts := 0
	for _, row := range rows {
		if row.RepostedBySelf {
			selfReposts++
			if row.Author != castPubkey(t, "dee") || !strings.Contains(row.Excerpt, "kingfisher on the reservoir fence") {
				t.Errorf("unexpected demo self-repost on %q by %s", row.Excerpt, row.Author)
			}
		}
	}
	if selfReposts != 1 {
		t.Fatalf("demo self-reposts = %d, want only dee's original kingfisher find", selfReposts)
	}
}
