package hyfsim_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestScenarioRefs_ScriptRatesItsOwnRunPost is the acceptance case for
// the @by:/@pk: scripted-reference vocabulary (subjective-logic ticket
// 11, forcing.go): a pure scripted scenario names the post its own
// earlier turn created by AUTHOR — "@by:art", "@by:art#0" — and the
// persona a probe reads by "@pk:art". Personas act concurrently within
// a scheduling sweep, so a reference may only reach one sweep back
// (bob idles his first turn before rating): the resolver's doc comment
// is the contract, this test is its proof.
func TestScenarioRefs_ScriptRatesItsOwnRunPost(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: 2 * time.Millisecond,
		MaxTurns:     12,
		Personas: []hyfsim.PersonaConfig{
			{Name: "art", Card: "poster", Script: []hyfsim.ScriptedAction{
				{Module: "post", Op: "create", Request: raw(`{"content":"the claim under test","tags":["science"]}`)},
			}},
			{Name: "bob", Card: "rater", Script: []hyfsim.ScriptedAction{
				{Op: "idle"}, // art's post lands in sweep one; bob rates from sweep two on
				{Module: "rating", Op: "rate", Request: raw(`{"postId":"@by:art#0","agreement":0.8,"quality":0.9}`)},
			}},
			{Name: "vee", Card: "prober", Script: []hyfsim.ScriptedAction{
				{Module: "rating", Op: "trustForPerson", Request: raw(`{"person":"@pk:art","tags":["science"]}`)},
			}},
		},
		SeedFollows: [][2]string{{"bob", "art"}, {"vee", "art"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	artPubkey := world.Persona("art").Pubkey()
	if turns := driver.Run(context.Background()); turns != 12 {
		t.Fatalf("turns = %d, want 12", turns)
	}
	hyfsim.ShutdownRun(world, log)

	var createAct, rateAct, probeAct *hyfsim.Event
	events := readEvents(t, runDir)
	for i := range events {
		e := &events[i]
		if e.Kind != hyfsim.EventAct {
			continue
		}
		switch {
		case e.Module == "post" && e.Op == "create":
			createAct = e
		case e.Module == "rating" && e.Op == "rate":
			rateAct = e
		case e.Module == "rating" && e.Op == "trustForPerson":
			probeAct = e
		}
	}
	if createAct == nil || createAct.Err != "" {
		t.Fatalf("no clean post.create in the log (act=%+v)", createAct)
	}
	if rateAct == nil {
		t.Fatal("no rating.rate act landed — the @by: placeholder never dispatched")
	}
	if rateAct.Err != "" {
		t.Fatalf("rating failed: %s", rateAct.Err)
	}
	// The dispatched request carries the RESOLVED post id, not the
	// placeholder — dedup and the engine see the exact recorded bytes.
	var created struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	if err := json.Unmarshal(createAct.Response, &created); err != nil || created.Note.ID == "" {
		t.Fatalf("could not read the created post id from %s: %v", createAct.Response, err)
	}
	postID := created.Note.ID
	if s := string(rateAct.Request); !strings.Contains(s, postID) || strings.Contains(s, "@by:") {
		t.Fatalf("dispatched rating request = %s, want resolved id %s", s, postID)
	}
	if probeAct == nil || probeAct.Err != "" {
		t.Fatalf("probe failed (act=%+v)", probeAct)
	}
	if s := string(probeAct.Request); !strings.Contains(s, artPubkey) {
		t.Fatalf("probe request = %s, want art's pubkey %s", s, artPubkey)
	}
}
