package demoseed

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSeededDiscoveryRingSurvivesColdBootWithoutEnteringHome(t *testing.T) {
	demo, _ := seedAndBoot(t)
	ctx := context.Background()
	want := []struct {
		content string
		tags    []string
	}{
		{
			content: "An old compact camera found in a charity shop: every cat photograph is blurry and every street photograph is accidental art.",
			tags:    []string{"photography", "cats"},
		},
		{
			content: "Repair café today: one radio, two lamps, and a kettle saved from the tip. The owner stayed to learn how the kettle switch works.",
			tags:    []string{"repair", "diy"},
		},
		{
			content: "Book club swapped novels on the station platform tonight. I arrived with one battered mystery and left with a poetry collection and three recommendations.",
			tags:    []string{"books", "reading"},
		},
		{
			content: "Finally watched the animated film everyone at rehearsal kept quoting. The background paintings alone deserved the big screen.",
			tags:    []string{"movies", "film"},
		},
		{
			content: "The science museum's simple pendulum room kept us busy for an hour: change one length, watch a completely different pattern appear.",
			tags:    []string{"science", "education"},
		},
		{
			content: "Pickup football in the park welcomed three complete beginners today. Nobody kept score, everyone learned a name, and the rematch is next Saturday.",
			tags:    []string{"sports", "football"},
		},
	}

	var ring struct {
		Posts []struct {
			Note struct {
				Content string   `json:"Content"`
				Tags    []string `json:"Tags"`
			} `json:"note"`
		} `json:"posts"`
	}
	out, err := demo.eng.Handle(ctx, "post", "discoveryFeed", []byte(`{"limit":15}`))
	if err != nil {
		t.Fatalf("post.discoveryFeed: %v", err)
	}
	if err := json.Unmarshal(out, &ring); err != nil {
		t.Fatalf("decode post.discoveryFeed: %v", err)
	}
	got := make(map[string][]string, len(ring.Posts))
	for _, row := range ring.Posts {
		got[row.Note.Content] = row.Note.Tags
	}
	for _, sample := range want {
		tags, ok := got[sample.content]
		if !ok {
			t.Errorf("discovery ring omits the signed stranger post %q", sample.content)
			continue
		}
		for _, tag := range sample.tags {
			if !slices.Contains(tags, tag) {
				t.Errorf("discovery post %q tags = %v, want #%s", sample.content, tags, tag)
			}
		}
	}
	if len(ring.Posts) != len(want) {
		t.Errorf("discovery ring has %d rows, want %d broad-topic stranger posts", len(ring.Posts), len(want))
	}

	scoped, err := json.Marshal(map[string]any{"limit": 100, "tags": ScenarioTags()})
	if err != nil {
		t.Fatalf("marshal feed request: %v", err)
	}
	out, err = demo.eng.Handle(ctx, "post", "feed", scoped)
	if err != nil {
		t.Fatalf("post.feed: %v", err)
	}
	for _, sample := range want {
		if strings.Contains(string(out), sample.content) {
			t.Errorf("discovery-only post leaked into the ordinary Home feed: %q", sample.content)
		}
	}
}
