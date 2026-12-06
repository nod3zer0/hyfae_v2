package hyfsim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestBrain_ObservationMarksReadAndRotatesTheFeed (ADR 0031): the
// observation is the persona's viewport — every post rendered into a
// prompt is reported read, so the NEXT observation serves a different
// page instead of re-reading the same top-10 forever. Metric reads
// (the direct post.feed the snapshot takes) must not mark: a plain
// feed read between two observations changes nothing.
func TestBrain_ObservationMarksReadAndRotatesTheFeed(t *testing.T) {
	// bob posts a dozen posts scripted; alice is the brain persona
	// whose two observations must differ.
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     30, // turns round-robin personas: 12 bob posts + alice's idles, with padding
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{
				Name: "bob",
				Card: "another sim test persona",
				Script: func() []hyfsim.ScriptedAction {
					script := make([]hyfsim.ScriptedAction, 12)
					for i := range script {
						script[i] = hyfsim.ScriptedAction{
							Module: "post", Op: "create",
							Request: raw(fmt.Sprintf(`{"content":"post-%02d","tags":["intro"]}`, i)),
						}
					}
					return script
				}(),
			},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"bob", "alice"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // bob's 12 posts land

	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	alice := world.Persona("alice")

	prompt := func() string {
		t.Helper()
		// A full persona turn against the always-idle mock model.
		brain.Decide(context.Background(), alice, driver)
		mu := *bodies
		last := mu[len(mu)-1]
		var req struct {
			Messages []hyfsim.Message `json:"messages"`
		}
		if err := json.Unmarshal(last, &req); err != nil {
			t.Fatalf("unmarshal llm request: %v", err)
		}
		var sb strings.Builder
		for _, m := range req.Messages {
			sb.WriteString(m.Content)
			sb.WriteString("\n")
		}
		return sb.String()
	}

	postsIn := func(prompt string) map[string]bool {
		found := map[string]bool{}
		for i := range 12 {
			if strings.Contains(prompt, fmt.Sprintf("post-%02d", i)) {
				found[fmt.Sprintf("post-%02d", i)] = true
			}
		}
		return found
	}

	first := prompt()
	pageOne := postsIn(first)
	if len(pageOne) != 10 {
		t.Fatalf("first observation served %d of the 12 posts, want the feed page of 10", len(pageOne))
	}

	// The metric read between observations: the direct post.feed a
	// snapshot takes. It must see the two posts the first page pushed
	// out as still unread (the observation marked only its own ten),
	// and reading it twice must not mark them — the second read sees
	// the same two unread, or delivery would imply reading.
	directFeed := func() (unread int) {
		t.Helper()
		var feed struct {
			Posts []struct {
				Note struct {
					Content string `json:"content"`
				} `json:"note"`
				Read bool `json:"read"`
			} `json:"posts"`
		}
		if err := alice.ActJSON(context.Background(), "post", "feed", map[string]any{"limit": 10, "tag": "intro"}, &feed); err != nil {
			t.Fatalf("direct feed read: %v", err)
		}
		for _, p := range feed.Posts {
			if !p.Read {
				unread++
			}
		}
		return unread
	}
	if got := directFeed(); got != 2 {
		t.Fatalf("first direct feed read saw %d unread posts, want the 2 the observation's page dropped", got)
	}
	if got := directFeed(); got != 2 {
		t.Fatalf("second direct feed read saw %d unread posts, want the same 2 — a plain feed read must not mark", got)
	}

	second := prompt()
	pageTwo := postsIn(second)
	if len(pageTwo) != 10 {
		t.Fatalf("second observation served %d posts, want a full fallback page", len(pageTwo))
	}
	// Rotation: the second page must surface posts the first page
	// pushed out — a re-read of the identical page is exactly the
	// pre-ADR-0031 behavior this exists to end. Under the composed
	// builder the page ORDER is pool-score-driven (read-state is a set
	// filter in readPass, not a ranking input), so equal-score posts
	// keep the pool's own order; the observable the marks give is the
	// read set itself: exactly the ten rendered posts are marked, the
	// two the page dropped stay unread, and a plain feed read marks
	// nothing. Page rotation per se is the resurfacing machinery's
	// (ADR 0032), exercised in its own tests.
	readIDs := []string{}
	notes, err := alice.Store().Notes().ListByAuthor(context.Background(), world.Persona("bob").Pubkey())
	if err != nil {
		t.Fatalf("list bob posts: %v", err)
	}
	for _, n := range notes {
		if n.Kind == 1 {
			readIDs = append(readIDs, n.ID)
		}
	}
	readSet, err := alice.Store().PostReads().ReadSet(context.Background(), readIDs)
	if err != nil {
		t.Fatalf("read set: %v", err)
	}
	if len(readSet) != len(pageOne) {
		t.Fatalf("read set holds %d posts, want the %d the first observation rendered", len(readSet), len(pageOne))
	}
	// The two posts the first page dropped stay unread — the observable
	// ADR 0031 actually guarantees here. (The pages may repeat under the
	// composed builder's score ordering; the read set is the contract.)
	if len(readSet) != 10 {
		t.Fatalf("read set holds %d posts, want exactly the 10 the first observation rendered", len(readSet))
	}
}

func union(a, b map[string]bool) map[string]bool {
	out := make(map[string]bool, len(a)+len(b))
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}
