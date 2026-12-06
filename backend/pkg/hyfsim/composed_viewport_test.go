package hyfsim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// Composed-viewport tests (ADR 0033): the observation, the snapshot,
// and the morning report all read the composed tag feed — rank params
// at every default over the persona's strongest interest tag — so a
// run measures the builder's per-viewer output instead of the shared
// recency page that made every persona's feed byte-identical in fame6.

// bootComposedWorld boots alice (an idle reader) and bob (four scripted
// posts: three golang, one mycology), runs the scripted phase, and
// hands back the config so tests can push MaxTurns for a second,
// snapshot-crossing run. Callers hand-act alice's ratings to give her
// a strongest tag.
func bootComposedWorld(t *testing.T) (*hyfsim.Config, *hyfsim.World, *hyfsim.Driver, func()) {
	t.Helper()
	cfg := &hyfsim.Config{
		TurnInterval:  time.Millisecond,
		MaxTurns:      10,
		SnapshotEvery: 2,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{
				Name: "bob",
				Card: "another sim test persona",
				Script: []hyfsim.ScriptedAction{
					{Module: "post", Op: "create", Request: raw(`{"content":"go-post-1","tags":["golang"]}`)},
					{Module: "post", Op: "create", Request: raw(`{"content":"go-post-2","tags":["golang"]}`)},
					{Module: "post", Op: "create", Request: raw(`{"content":"go-post-3","tags":["golang"]}`)},
					{Module: "post", Op: "create", Request: raw(`{"content":"funghi-post","tags":["mycology"]}`)},
				},
			},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"bob", "alice"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	driver.Run(context.Background()) // bob's four posts land
	return cfg, world, driver, func() { hyfsim.ShutdownRun(world, log) }
}

// postIDsByContent reads alice's golang feed once and maps content to
// post id — a metric read, marks nothing. The read scopes to golang
// (the posts this harness seeds carry it); the unscoped all-tags feed
// read is gone (materialized-pools spec: a no-tag request is a caller
// error, not a firehose).
func postIDsByContent(t *testing.T, alice *hyfsim.Persona) map[string]string {
	t.Helper()
	var feed struct {
		Posts []struct {
			Note struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := alice.ActJSON(context.Background(), "post", "feed", map[string]any{"limit": 10, "tag": "golang"}, &feed); err != nil {
		t.Fatalf("feed read: %v", err)
	}
	ids := map[string]string{}
	for _, p := range feed.Posts {
		ids[p.Note.Content] = p.Note.ID
	}
	return ids
}

// rateAliceOn hand-acts alice's compass ratings on the named posts —
// the rating history both the stance model and the strongest-tag
// derivation learn from.
func rateAliceOn(t *testing.T, alice *hyfsim.Persona, contents ...string) {
	t.Helper()
	ids := postIDsByContent(t, alice)
	for _, c := range contents {
		id, ok := ids[c]
		if !ok {
			t.Fatalf("post %q not in alice's feed", c)
		}
		if _, err := alice.Act(context.Background(), "rating", "rate",
			json.RawMessage(fmt.Sprintf(`{"postId":%q,"agreement":0.6,"quality":0.7}`, id))); err != nil {
			t.Fatalf("alice rates %q: %v", c, err)
		}
	}
}

// lastPrompt returns the full text of the most recent LLM request.
func lastPrompt(t *testing.T, bodies *[][]byte) string {
	t.Helper()
	b := *bodies
	var req struct {
		Messages []hyfsim.Message `json:"messages"`
	}
	if err := json.Unmarshal(b[len(b)-1], &req); err != nil {
		t.Fatalf("unmarshal llm request: %v", err)
	}
	var sb strings.Builder
	for _, m := range req.Messages {
		sb.WriteString(m.Content)
		sb.WriteString("\n")
	}
	return sb.String()
}

// TestBrain_ObservationRendersComposedFeed: alice's rating history
// makes golang her strongest tag, so her viewport reads the composed
// golang feed — the prompt header names the tag, the golang posts
// serve, and the mycology post (outside the tag) does not.
func TestBrain_ObservationRendersComposedFeed(t *testing.T) {
	_, world, driver, done := bootComposedWorld(t)
	defer done()
	alice := world.Persona("alice")
	rateAliceOn(t, alice, "go-post-1", "go-post-2")

	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	brain.Decide(context.Background(), alice, driver)

	prompt := lastPrompt(t, bodies)
	for _, want := range []string{
		"(composed for you from #golang,",
		"go-post-3", // the golang post alice never rated still serves
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("observation missing %q (got %s)", want, prompt)
		}
	}
	if strings.Contains(prompt, "funghi-post") {
		t.Errorf("observation served the mycology post on the composed golang feed:\n%s", prompt)
	}
}

// TestBrain_ObservationFallsBackWithoutTagHistory: a persona with no
// ratings and no posts has no strongest tag — the viewport stays on
// the default recency feed, which serves every tag, and the prompt
// carries no composed header.
func TestBrain_ObservationFallsBackWithoutTagHistory(t *testing.T) {
	_, world, driver, done := bootComposedWorld(t)
	defer done()
	alice := world.Persona("alice")

	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	brain.Decide(context.Background(), alice, driver)

	prompt := lastPrompt(t, bodies)
	if strings.Contains(prompt, "composed for you from #") {
		t.Errorf("observation composed a TAG feed for a persona with no tag history:\n%s", prompt)
	}
	// The no-history fallback composes over alice's followed author
	// (bob): the social graph is the remaining interest signal — a
	// bare all-tags firehose read is a caller error, never a
	// fallback. The author feed serves both tags' posts.
	if !strings.Contains(prompt, "composed for you from your followed authors") {
		t.Errorf("observation missing the author-composed header:\n%s", prompt)
	}
	if !strings.Contains(prompt, "funghi-post") {
		t.Errorf("the followed-author feed should serve every tag the author uses:\n%s", prompt)
	}
}

// TestSnapshot_RecordsComposedFeed: the snapshot's feedTopIds come
// from the same composed feed the persona's viewport reads, and the
// composedTag field names the tag — the byte-identical check across
// personas keys on it.
func TestSnapshot_RecordsComposedFeed(t *testing.T) {
	cfg, world, driver, done := bootComposedWorld(t)
	defer done()
	alice := world.Persona("alice")
	rateAliceOn(t, alice, "go-post-1", "go-post-2")

	// A second scripted phase crosses the snapshot threshold with
	// alice's ratings in place.
	cfg.MaxTurns = 20
	driver.Run(context.Background())

	files, err := filepath.Glob(filepath.Join(world.RunDir(), "snapshots", "snapshot-*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no snapshots written (err %v)", err)
	}
	sort.Strings(files)
	data, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var snap struct {
		Personas []struct {
			Name        string   `json:"name"`
			FeedTopIDs  []string `json:"feedTopIds"`
			ComposedTag string   `json:"composedTag"`
		} `json:"personas"`
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	var ps *struct {
		Name        string   `json:"name"`
		FeedTopIDs  []string `json:"feedTopIds"`
		ComposedTag string   `json:"composedTag"`
	}
	for i := range snap.Personas {
		if snap.Personas[i].Name == "alice" {
			ps = &snap.Personas[i]
		}
	}
	if ps == nil {
		t.Fatal("alice missing from snapshot")
	}
	if ps.ComposedTag != "golang" {
		t.Errorf("alice composedTag = %q, want golang", ps.ComposedTag)
	}
	funghi := postIDsByContent(t, alice)["funghi-post"]
	for _, id := range ps.FeedTopIDs {
		if id == funghi {
			t.Errorf("snapshot feedTopIds include the mycology post on the composed golang feed")
		}
	}
	if len(ps.FeedTopIDs) == 0 {
		t.Error("snapshot feedTopIds empty")
	}
}
