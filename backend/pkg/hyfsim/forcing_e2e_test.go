package hyfsim_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestForcePost_ReshapesStubbornComment is the acceptance case for
// Config.ForcePostEvery: a mock LLM that ONLY ever comments (the exact
// failure of the 2026-10-19 overnight run — 608 comments, 0 posts) must
// still end up posting once its clock runs out. The stubborn comment
// replies land on a root id that does not exist, so the ONLY way a
// clean post.create act can appear is through the reshaping path.
func TestForcePost_ReshapesStubbornComment(t *testing.T) {
	srv, _ := mockLLMServer(t,
		`{"module":"comment","op":"create","request":{"content":"stubborn take","tags":["sim"],"rootId":"no-such-post"}}`)
	cfg := &hyfsim.Config{
		TurnInterval:   2 * time.Millisecond,
		MaxTurns:       6,
		ForcePostEvery: 3,
		Personas:       []hyfsim.PersonaConfig{{Name: "p1", Card: "stubborn commenter"}},
		LLM:            &hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock"},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 6 {
		t.Fatalf("turns = %d, want 6", turns)
	}
	hyfsim.ShutdownRun(world, log)

	posts, postsErr, comments := 0, 0, 0
	for _, e := range readEvents(t, runDir) {
		if e.Kind != hyfsim.EventAct {
			continue
		}
		switch {
		case e.Module == "post" && e.Op == "create" && e.Err == "":
			posts++
		case e.Module == "post" && e.Op == "create":
			postsErr++
		case e.Module == "comment":
			comments++
		}
	}
	if posts == 0 {
		t.Fatalf("forcing produced no posts (comments=%d) — reshaping never fired", comments)
	}
	if postsErr != 0 {
		t.Errorf("reshaped posts errored %d times — rewrite produced an invalid request", postsErr)
	}
	if comments == 0 {
		t.Error("no comment turns at all — the clock forced every turn, ForcePostEvery ignored")
	}
}

// TestRateOnComment_CouplesRatingToLandedComment is the acceptance case
// for the comment-rates-what-it-comments-on coupling: a scripted persona
// comments on a real post carrying both scores — comment.create must
// receive the request WITHOUT the rating fields, and a rating of the
// root post with exactly those scores must land right after, marked in
// the log as comment-coupled. This coupling is the sim's WoT bootstrap:
// without it self vectors starve and ADR 0028 shares have nothing to
// propagate.
func TestRateOnComment_CouplesRatingToLandedComment(t *testing.T) {
	ctx := context.Background()
	// MaxTurns is a GLOBAL budget and the sweep order is shuffled, so a
	// 1-turn budget could be claimed by p2 (no script → idle) before p1
	// is ever swept. Four turns guarantee each persona is swept at least
	// once; p1's one-action script idles on every later turn, so the
	// comment and its coupled rating still land exactly once.
	cfg := &hyfsim.Config{
		TurnInterval: 2 * time.Millisecond,
		MaxTurns:     4,
		Personas: []hyfsim.PersonaConfig{
			{Name: "p1", Card: "commenter"},
			{Name: "p2", Card: "author"},
		},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}

	var created struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	resp, err := world.Persona("p2").Act(ctx, "post", "create",
		raw(`{"content":"a take worth rating","tags":["sim"]}`))
	if err != nil {
		t.Fatalf("seed post: %v", err)
	}
	if err := json.Unmarshal(resp, &created); err != nil || created.Note.ID == "" {
		t.Fatalf("seed post response %s: %v", resp, err)
	}

	// p1's single scripted turn: a comment carrying both scores. The
	// driver strips the scores and owes the rating after the comment.
	cfg.Personas[0].Script = []hyfsim.ScriptedAction{{Module: "comment", Op: "create",
		Request: raw(`{"rootId":"` + created.Note.ID + `","content":"nice take","agreement":-0.6,"quality":0.8}`)}}

	// The budget stops the run mid-sweep (a persona may claim the turn
	// past the cap before it is noticed), so only "it ran" is asserted —
	// the assertions below are what the turn was for.
	if turns := driver.Run(context.Background()); turns < 2 {
		t.Fatalf("turns = %d, want the budget consumed", turns)
	}

	var commentAct, rateAct *hyfsim.Event
	events := readEvents(t, runDir)
	for i := range events {
		e := &events[i]
		if e.Kind != hyfsim.EventAct {
			continue
		}
		switch {
		case e.Module == "comment" && e.Op == "create":
			commentAct = e
		case e.Module == "rating" && e.Op == "rate":
			rateAct = e
		}
	}
	if commentAct == nil || commentAct.Err != "" {
		t.Fatalf("no clean comment act in the log (act=%+v)", commentAct)
	}
	if s := string(commentAct.Request); strings.Contains(s, "agreement") || strings.Contains(s, "quality") {
		t.Fatalf("dispatched comment request carries rating fields: %s", s)
	}
	if rateAct == nil {
		t.Fatal("no comment-coupled rating act landed")
	}
	if rateAct.Err != "" {
		t.Fatalf("coupled rating failed: %s", rateAct.Err)
	}
	if s := string(rateAct.Request); !strings.Contains(s, created.Note.ID) || !strings.Contains(s, "-0.6") || !strings.Contains(s, "0.8") {
		t.Fatalf("coupled rating request = %s, want the root id and the stated scores", s)
	}

	// The rating row itself, read through p1's own store: the coupling
	// must land as a real rating of the ROOT post (not the comment).
	rows, err := world.Persona("p1").Store().Ratings().ListByRater(ctx, world.Persona("p1").Pubkey(), "", 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("p1 ratings = %+v, err %v — want exactly the coupled row", rows, err)
	}
	if rows[0].PostID != created.Note.ID || rows[0].Agreement != -0.6 || rows[0].Quality != 0.8 {
		t.Fatalf("rating row = %+v, want the root post at -0.6/0.8", rows[0])
	}
	hyfsim.ShutdownRun(world, log)
}
