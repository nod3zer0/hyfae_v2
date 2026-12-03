package demoseed

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSeededDiscoveryRingSurvivesColdBootWithoutEnteringHome(t *testing.T) {
	demo, _ := seedAndBoot(t)
	ctx := context.Background()
	const first = "An old compact camera found in a charity shop: every cat photograph is blurry and every street photograph is accidental art."
	const second = "Repair café today: one radio, two lamps, and a kettle saved from the tip. The owner stayed to learn how the kettle switch works."

	var ring struct {
		Posts []struct {
			Note struct {
				Content string `json:"Content"`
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
	var texts []string
	for _, row := range ring.Posts {
		texts = append(texts, row.Note.Content)
	}
	for _, want := range []string{first, second} {
		assertContains := false
		for _, text := range texts {
			if text == want {
				assertContains = true
			}
		}
		if !assertContains {
			t.Errorf("discovery ring omits the signed stranger post %q; got %q", want, texts)
		}
	}
	if len(ring.Posts) != 2 {
		t.Errorf("discovery ring has %d rows, want exactly two seeded stranger posts", len(ring.Posts))
	}

	scoped, err := json.Marshal(map[string]any{"limit": 100, "tags": ScenarioTags()})
	if err != nil {
		t.Fatalf("marshal feed request: %v", err)
	}
	out, err = demo.eng.Handle(ctx, "post", "feed", scoped)
	if err != nil {
		t.Fatalf("post.feed: %v", err)
	}
	if strings.Contains(string(out), first) || strings.Contains(string(out), second) {
		t.Fatal("discovery-only posts leaked into the ordinary Home/All feed")
	}
}
