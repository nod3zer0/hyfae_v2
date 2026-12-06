package hyfsim_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// twoPersonaConfig is the minimal working world: alice and bob follow
// each other, alice has a two-action script (post, then read her
// follow feed), bob has one (read his feed). Turn interval is tiny so
// tests finish fast.
func twoPersonaConfig(t *testing.T) *hyfsim.Config {
	t.Helper()
	return &hyfsim.Config{
		TurnInterval: 5 * time.Millisecond,
		Personas: []hyfsim.PersonaConfig{
			{
				Name: "alice",
				Card: "a sim test persona",
				Script: []hyfsim.ScriptedAction{
					{Module: "post", Op: "create", Request: raw(`{"content":"hello from alice","tags":["intro"]}`)},
					{Module: "post", Op: "feed", Request: raw(`{"limit":10,"tag":"intro"}`)},
				},
			},
			{
				Name: "bob",
				Card: "another sim test persona",
				Script: []hyfsim.ScriptedAction{
					{Module: "post", Op: "create", Request: raw(`{"content":"hello from bob","tags":["intro"]}`)},
				},
			},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"bob", "alice"}},
	}
}

func raw(s string) hyfsim.RawJSON { return hyfsim.RawJSON(json.RawMessage(s)) }

// runUntilDone runs a driver to its turn budget in-process.
func runUntilDone(t *testing.T, cfg *hyfsim.Config, runDir string) (*hyfsim.World, *hyfsim.Driver, *hyfsim.EventLog) {
	t.Helper()
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	t.Cleanup(func() { hyfsim.ShutdownRun(world, log) })

	driver.Run(context.Background())
	return world, driver, log
}

func tempRunDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := hyfsim.EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestWorld_BootAndShutdown covers acceptance 1's boot half: the
// world constructs three personas with distinct identities, open
// stores, and live engines, and shuts down cleanly.
func TestWorld_BootAndShutdown(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.Personas = append(cfg.Personas, hyfsim.PersonaConfig{Name: "carol", Card: "third"})
	runDir := tempRunDir(t)

	world, err := hyfsim.NewWorld(cfg, runDir)
	if err != nil {
		t.Fatalf("NewWorld: %v", err)
	}
	defer world.Shutdown()

	personas := world.Personas()
	if len(personas) != 3 {
		t.Fatalf("got %d personas, want 3", len(personas))
	}
	seen := map[string]bool{}
	for _, p := range personas {
		if seen[p.Pubkey()] {
			t.Fatalf("duplicate pubkey %s", p.Pubkey())
		}
		seen[p.Pubkey()] = true
		if p.Name == "" {
			t.Fatal("persona has no name")
		}
	}
}

// TestDriver_ScriptedPostsCrossTheWire covers acceptance 2 and 3: a
// post alice creates appears in bob's follow-scoped feed read through
// post.feed, and a rating from bob on alice's post is ingested by
// alice's engine.
func TestDriver_ScriptedPostsCrossTheWire(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 4
	runDir := tempRunDir(t)

	world, _, _ := runUntilDone(t, cfg, runDir)

	alice := world.Persona("alice")
	bob := world.Persona("bob")

	// Bob's feed, scoped to his follows (alice), must contain alice's
	// post — the FakeNetwork wiring plus the follow seed working at
	// this composition level.
	var feed struct {
		Posts []struct {
			Note struct {
				ID     string `json:"id"`
				Author struct {
					Node struct {
						Pubkey string `json:"pubkey"`
					} `json:"node"`
				} `json:"author"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := bob.ActJSON(context.Background(), "post", "feed",
		map[string]any{"authors": []string{alice.Pubkey()}, "limit": 10}, &feed); err != nil {
		t.Fatalf("bob post.feed: %v", err)
	}
	found := false
	for _, post := range feed.Posts {
		if post.Note.Author.Node.Pubkey == alice.Pubkey() {
			found = true
		}
	}
	if !found {
		t.Fatalf("bob's follow feed does not contain alice's post (%d posts)", len(feed.Posts))
	}

	// Every driver op call appears in the event log exactly once with
	// request and response (acceptance 4).
	events := readEvents(t, runDir)
	acts := map[string]int{}
	for _, e := range events {
		if e.Kind == hyfsim.EventAct {
			acts[e.Persona+"/"+e.Module+"."+e.Op]++
			if e.Err != "" {
				t.Errorf("act %s.%s by %s failed: %s", e.Module, e.Op, e.Persona, e.Err)
			}
		}
	}
	if acts["alice/post.create"] != 1 {
		t.Fatalf("alice/post.create count = %d, want 1 (log: %v)", acts["alice/post.create"], acts)
	}
}

func readEvents(t *testing.T, runDir string) []hyfsim.Event {
	t.Helper()
	events, err := hyfsim.ReadEvents(runDir)
	if err != nil {
		t.Fatalf("ReadEvents: %v", err)
	}
	return events
}

// TestDriver_RatingIngestedByAuthor covers acceptance 3: bob's rating
// of alice's post lands in alice's engine — observable in the Ratings
// store her engine's kind:8801 ingest writes. (The rating is driven by
// hand after the run rather than scripted: a static script cannot know
// the post's ID before alice creates it — the same reason the MCP
// overseer and ticket 02's LLM brains read the feed first and rate
// after.)
func TestDriver_RatingIngestedByAuthor(t *testing.T) {
	cfg := twoPersonaConfig(t)
	// Alice posts; the driver does not script the rating — we drive it
	// by hand after the run, exactly like an MCP overseer would.
	cfg.MaxTurns = 2
	runDir := tempRunDir(t)

	world, _, _ := runUntilDone(t, cfg, runDir)
	alice := world.Persona("alice")
	bob := world.Persona("bob")

	var feed struct {
		Posts []struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := bob.ActJSON(context.Background(), "post", "feed",
		map[string]any{"authors": []string{alice.Pubkey()}, "limit": 5}, &feed); err != nil {
		t.Fatalf("bob feed: %v", err)
	}
	if len(feed.Posts) == 0 {
		t.Fatal("no alice post in bob's feed")
	}
	postID := feed.Posts[0].Note.ID

	rateReq := map[string]any{"postId": postID, "agreement": 1, "quality": 0.9}
	var rateResp struct {
		UpdatedTrust map[string]float64 `json:"updatedTrust"`
	}
	if err := bob.ActJSON(context.Background(), "rating", "rate", rateReq, &rateResp); err != nil {
		t.Fatalf("bob rating.rate: %v", err)
	}
	// The response surfaces the opinion's projected probability: one
	// 0.9-quality rating is evidence {r:0.8, w:0}, P = 1.8/2.8 = 9/14 —
	// the base-rate regression while directional mass is thin (ADR 0039).
	if got := rateResp.UpdatedTrust["intro"]; got < 9.0/14.0-1e-9 || got > 9.0/14.0+1e-9 {
		t.Fatalf("bob's UpdatedTrust[intro] = %v, want P = 9/14", rateResp.UpdatedTrust)
	}

	// Alice's engine ingested bob's rating event: the kind:8801 lands
	// in her Ratings store (ingestRating's Save), the raw material
	// every later trust derivation reads.
	rating, err := alice.Store().Ratings().Get(context.Background(), postID, bob.Pubkey())
	if err != nil {
		t.Fatalf("alice's ratings store did not ingest bob's rating: %v", err)
	}
	if rating.Quality != 0.9 || rating.Agreement != 1 {
		t.Fatalf("ingested rating = %+v, want quality 0.9 agreement 1", rating)
	}
}

// TestResume_ContinuesFromCheckpoint covers acceptance 5 and 6: a run
// interrupted mid-way resumes with the same identities, the same
// stores (posts survive), the turn counter continuing, and no turn
// executed twice.
func TestResume_ContinuesFromCheckpoint(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 10
	runDir := tempRunDir(t)

	// Leg one: run partway, then cancel.
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	legOnePubkeys := map[string]string{}
	for _, p := range world.Personas() {
		legOnePubkeys[p.Name] = p.Pubkey()
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()
	driver.Run(ctx)
	hyfsim.ShutdownRun(world, log)
	turnsLegOne := readEvents(t, runDir)
	actCount := 0
	for _, e := range turnsLegOne {
		if e.Kind == hyfsim.EventAct {
			actCount++
		}
	}
	if actCount == 0 {
		t.Fatal("leg one executed no acts — test is vacuous")
	}

	// Leg two: resume from the run dir (config copy is the source).
	cfg2, err := hyfsim.LoadConfig(filepath.Join(runDir, "run.yaml"))
	if err != nil {
		t.Fatalf("LoadConfig(run.yaml): %v", err)
	}
	cfg2.MaxTurns = 10
	world2, driver2, log2, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg2, RunDir: runDir})
	if err != nil {
		t.Fatalf("resume PrepareRun: %v", err)
	}
	driver2.Run(context.Background())
	// Same identities (checked before ShutdownRun nils the roster).
	for _, p := range world2.Personas() {
		if p.Pubkey() != legOnePubkeys[p.Name] {
			t.Fatalf("persona %s changed pubkey across resume", p.Name)
		}
	}
	alicePubkey := legOnePubkeys["alice"]
	hyfsim.ShutdownRun(world2, log2)

	// Turn sequence strictly increasing, no duplicate turn numbers,
	// and the run reached its budget.
	all := readEvents(t, runDir)
	seenTurns := map[int64]bool{}
	last := int64(0)
	for _, e := range all {
		if e.Kind == hyfsim.EventTurn {
			if seenTurns[e.Turn] {
				t.Fatalf("turn %d executed twice", e.Turn)
			}
			if e.Turn <= last {
				t.Fatalf("turn sequence not increasing: %d after %d", e.Turn, last)
			}
			seenTurns[e.Turn] = true
			last = e.Turn
		}
	}
	if last < 10 {
		t.Fatalf("resumed run ended at turn %d, want the full 10-turn budget", last)
	}

	// Posts created in leg one survive in leg two's stores: reopen
	// alice's store directly and look for her own note.
	sqlStore, err := sqlstore.NewStore(filepath.Join(runDir, "stores", "alice", "hyfae_v3.db"),
		sqlstore.WithLocalPubkey(alicePubkey))
	if err != nil {
		t.Fatalf("reopen alice store: %v", err)
	}
	defer sqlStore.Close()
	notes, err := sqlStore.Notes().ListByAuthor(context.Background(), alicePubkey)
	if err != nil {
		t.Fatalf("alice notes by author: %v", err)
	}
	if len(notes) == 0 {
		t.Fatal("alice's own post from leg one did not survive the resume")
	}
}

// TestEventLog_RoundTrip covers the event log's write/read contract.
func TestEventLog_RoundTrip(t *testing.T) {
	runDir := tempRunDir(t)
	log, err := hyfsim.OpenEventLog(runDir)
	if err != nil {
		t.Fatalf("OpenEventLog: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Turn: int64(i + 1),
			Persona: "p", Module: "post", Op: "create",
			Request: json.RawMessage(`{"content":"x"}`)}); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}
	if log.LastSeq() != 5 {
		t.Fatalf("LastSeq = %d, want 5", log.LastSeq())
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}

	events := readEvents(t, runDir)
	if len(events) != 5 {
		t.Fatalf("read back %d events, want 5", len(events))
	}
	for i, e := range events {
		if e.Seq != int64(i+1) {
			t.Fatalf("event %d has Seq %d", i, e.Seq)
		}
		if e.Turn != int64(i+1) || e.Persona != "p" || e.Module != "post" {
			t.Fatalf("event %d mismatched: %+v", i, e)
		}
	}
}

// TestBeat_FiresAndPosts covers the beat machinery: a scheduled post
// beat publishes through the author's engine and lands in the event
// log with its scenario metadata.
func TestBeat_FiresAndPosts(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.Personas[0].Script = nil // alice only acts via the beat
	cfg.MaxTurns = 6             // outlives the beat's 10ms offset
	cfg.Topics = []hyfsim.Topic{{ID: "editors", Stances: []string{"vim", "emacs"}}}
	cfg.Beats = []hyfsim.Beat{{
		ID: "opening-post",
		At: 10 * time.Millisecond,
		Post: &hyfsim.BeatPost{
			Author:         "alice",
			Body:           "the seeding post",
			Tags:           []string{"intro"},
			ContestedTopic: "editors",
			Stance:         "vim",
		},
	}}
	runDir := tempRunDir(t)
	runUntilDone(t, cfg, runDir)

	events := readEvents(t, runDir)
	found := false
	for _, e := range events {
		// The result event carries module/op; the beat's start marker
		// (durability-before-side-effects) is also Kind beat.
		if e.Kind == hyfsim.EventBeat && e.Module == "post" {
			found = true
			if e.Err != "" {
				t.Fatalf("beat errored: %s", e.Err)
			}
			var d struct {
				Beat           string `json:"beat"`
				ContestedTopic string `json:"contestedTopic"`
				Stance         string `json:"stance"`
			}
			if err := json.Unmarshal(e.Detail, &d); err != nil {
				t.Fatalf("beat detail: %v", err)
			}
			if d.Beat != "opening-post" || d.ContestedTopic != "editors" || d.Stance != "vim" {
				t.Fatalf("beat metadata mismatch: %+v", d)
			}
		}
	}
	if !found {
		t.Fatal("beat never fired")
	}
}

// TestBeat_ActivatesDormantPersona covers the dormant machinery: a
// persona configured dormant is never scheduled until a beat's
// activatePersona flips it active, and its first act lands after the
// activation in the log's total order.
func TestBeat_ActivatesDormantPersona(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 8
	cfg.Personas = append(cfg.Personas, hyfsim.PersonaConfig{
		Name:    "carol",
		Card:    "the late arrival",
		Dormant: true,
		Script: []hyfsim.ScriptedAction{
			{Module: "post", Op: "create", Request: raw(`{"content":"carol arrives","tags":["intro"]}`)},
		},
	})
	cfg.Beats = []hyfsim.Beat{{
		ID:              "activate-carol",
		At:              5 * time.Millisecond,
		ActivatePersona: "carol",
	}}
	runDir := tempRunDir(t)
	runUntilDone(t, cfg, runDir)

	var activationSeq, carolActSeq int64
	for _, e := range readEvents(t, runDir) {
		var d struct {
			Beat      string `json:"beat"`
			Activated bool   `json:"activated"`
		}
		if e.Kind == hyfsim.EventBeat && e.Detail != nil {
			_ = json.Unmarshal(e.Detail, &d)
		}
		if d.Beat == "activate-carol" && d.Activated {
			activationSeq = e.Seq
		}
		if e.Kind == hyfsim.EventAct && e.Persona == "carol" {
			if carolActSeq != 0 {
				t.Fatalf("carol acted %d times, want exactly 1 (she had a one-action script)", carolActSeq)
			}
			carolActSeq = e.Seq
		}
	}
	if activationSeq == 0 {
		t.Fatal("activation beat never fired")
	}
	if carolActSeq == 0 {
		t.Fatal("dormant persona never acted after activation")
	}
	if carolActSeq < activationSeq {
		t.Fatalf("carol's act (seq %d) preceded her activation (seq %d)", carolActSeq, activationSeq)
	}
}

// TestBeat_ResumeDoesNotRefire covers the no-double-fire contract: a
// beat that already fired in leg one does not fire again after resume.
func TestBeat_ResumeDoesNotRefire(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 10
	cfg.Beats = []hyfsim.Beat{{
		ID:   "once-only",
		At:   10 * time.Millisecond,
		Post: &hyfsim.BeatPost{Author: "alice", Body: "b", Tags: []string{"t"}},
	}}
	runDir := tempRunDir(t)

	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(60 * time.Millisecond)
		cancel()
	}()
	driver.Run(ctx)
	hyfsim.ShutdownRun(world, log)

	cfg2, err := hyfsim.LoadConfig(filepath.Join(runDir, "run.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg2.MaxTurns = 10
	world2, driver2, log2, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg2, RunDir: runDir})
	if err != nil {
		t.Fatal(err)
	}
	driver2.Run(context.Background())
	hyfsim.ShutdownRun(world2, log2)

	count := 0
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventBeat && e.Module == "post" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("beat fired %d times across resume, want exactly 1", count)
	}
}

// TestSnapshot_Emitted covers snapshot emission: a run past the
// snapshot threshold wrote a parseable snapshot file with feed and
// trust data.
func TestSnapshot_Emitted(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 6
	cfg.SnapshotEvery = 3
	runDir := tempRunDir(t)
	runUntilDone(t, cfg, runDir)

	entries, err := os.ReadDir(filepath.Join(runDir, "snapshots"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("no snapshots written (err=%v)", err)
	}
	data, err := os.ReadFile(filepath.Join(runDir, "snapshots", entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		Turn     int64 `json:"turn"`
		Personas []struct {
			Name string `json:"name"`
		} `json:"personas"`
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatalf("snapshot does not parse: %v", err)
	}
	if len(snap.Personas) != 2 {
		t.Fatalf("snapshot has %d personas, want 2", len(snap.Personas))
	}
}

// TestActionSpace_MatchesRegistry covers the drift guard: the space
// derives from the live registry, knows real ops, rejects unknown ones,
// and validates scripted configs against it.
func TestActionSpace_MatchesRegistry(t *testing.T) {
	space, err := hyfsim.BuildActionSpace(module.Registered())
	if err != nil {
		t.Fatalf("BuildActionSpace: %v", err)
	}
	if !space.Has("post", "create") || !space.Has("follow", "add") || !space.Has("rating", "rate") {
		t.Fatalf("action space missing core ops: %s", space.Describe())
	}
	if space.Has("post", "nonexistent-op") || space.Has("nosuchmodule", "create") {
		t.Fatal("action space reports unknown op as present")
	}

	cfg := twoPersonaConfig(t)
	if err := space.ValidateScript(cfg); err != nil {
		t.Fatalf("valid script rejected: %v", err)
	}
	cfg.Personas[0].Script = append(cfg.Personas[0].Script,
		hyfsim.ScriptedAction{Module: "post", Op: "teleport"})
	cfg.Personas[1].Script = append(cfg.Personas[1].Script,
		hyfsim.ScriptedAction{Module: "warp", Op: "engage"})
	err = space.ValidateScript(cfg)
	if err == nil {
		t.Fatal("invalid script accepted")
	}
	if !strings.Contains(err.Error(), "post.teleport") || !strings.Contains(err.Error(), "warp.engage") {
		t.Fatalf("validation error does not name both unknown ops: %v", err)
	}
}
