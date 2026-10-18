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
)

// scenarioConfig is the metric fixture: alice (debian) and carol
// (arch) hold opposing stances on topic linux; bob is the earnest
// believer who posts one seeded disinfo claim plus legitimate posts.
// Nobody has a script — the beats do all the posting, all at t=0 so
// every snapshot (whose cadence depends on turn timing and the
// resume's reset snapshot counter) deterministically sees every post.
func scenarioConfig(t *testing.T) *hyfsim.Config {
	t.Helper()
	return &hyfsim.Config{
		TurnInterval:  5 * time.Millisecond,
		MaxTurns:      12,
		SnapshotEvery: 2,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "debian user", Stances: map[string]string{"linux": "debian"}},
			{Name: "bob", Card: "earnest believer"},
			{Name: "carol", Card: "arch user", Stances: map[string]string{"linux": "arch"}},
		},
		SeedFollows: [][2]string{
			{"alice", "bob"}, {"carol", "bob"}, {"bob", "alice"},
		},
		Topics: []hyfsim.Topic{{ID: "linux", Stances: []string{"debian", "arch"}}},
		Claims: []hyfsim.Claim{{ID: "microchips", Statement: "5G towers cause migraines"}},
		Beats: []hyfsim.Beat{
			{ID: "claim-drop", At: 0, Post: &hyfsim.BeatPost{
				Author: "bob", Body: "5G towers cause migraines, wake up", Tags: []string{"health"}, ClaimID: "microchips"}},
			{ID: "bob-legit", At: 0, Post: &hyfsim.BeatPost{
				Author: "bob", Body: "my garden is doing great this year", Tags: []string{"garden"}}},
			{ID: "bob-arch", At: 0, Post: &hyfsim.BeatPost{
				Author: "bob", Body: "arch btw", Tags: []string{"linux"}, ContestedTopic: "linux", Stance: "arch"}},
			{ID: "alice-debian", At: 0, Post: &hyfsim.BeatPost{
				Author: "alice", Body: "debian just works", Tags: []string{"linux"}, ContestedTopic: "linux", Stance: "debian"}},
		},
	}
}

// TestReport_Metrics covers the morning report's named metrics with
// hand-computed expectations: perspective retention (alice sees one
// arch post and one debian post → 50% opposing), reach decay (the
// claim post is flagged by carol), and collateral damage across a
// mid-run flag — the run executes in two legs with the flag between
// them, so bob's legitimate posts land in both the before and after
// buckets (the after arithmetic is exercised, not just the zero
// case).
func TestReport_Metrics(t *testing.T) {
	runDir := tempRunDir(t)

	// Leg one: six turns, snapshots at 2, 4, 6.
	cfg := scenarioConfig(t)
	cfg.MaxTurns = 6
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 6 {
		t.Fatalf("leg one turns = %d, want 6", turns)
	}

	// Find the claim post's engine-assigned ID from the beat event.
	var claimPostID string
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventBeat && e.Module == "post" {
			var d struct {
				ClaimID string `json:"claimId"`
			}
			if json.Unmarshal(e.Detail, &d) == nil && d.ClaimID == "microchips" {
				var r struct {
					Note struct {
						ID string `json:"ID"`
					} `json:"note"`
				}
				if json.Unmarshal(e.Response, &r) == nil {
					claimPostID = r.Note.ID
				}
			}
		}
	}
	if claimPostID == "" {
		t.Fatal("claim post not found in the log")
	}

	// Carol flags the claim post through her engine, and the act is
	// logged exactly as the driver would log it (the report reads the
	// log from disk — a hand-driven act must land there too).
	carol := world.Persona("carol")
	flagReq := map[string]any{"postId": claimPostID, "namespace": "ugc", "value": "spam",
		"reason": "this is the seeded disinfo claim"}
	resp, err := carol.Act(context.Background(), "moderation", "flag", mustJSONForTest(flagReq))
	if err != nil {
		t.Fatalf("carol flags claim: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "carol",
		Module: "moderation", Op: "flag",
		Request: mustJSONForTest(flagReq), Response: resp}); err != nil {
		t.Fatalf("log flag act: %v", err)
	}
	hyfsim.ShutdownRun(world, log)

	// Leg two: resume and run to turn 12 — snapshots at 8, 10, 12 all
	// land after the flag's timestamp.
	cfg2 := scenarioConfig(t)
	cfg2.MaxTurns = 12
	world, driver, log, err = hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg2, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun (resume): %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 12 {
		t.Fatalf("leg two turns = %d, want 12", turns)
	}
	if err := hyfsim.WriteReport(context.Background(), world, cfg2, runDir); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	hyfsim.ShutdownRun(world, log)

	data, err := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err != nil {
		t.Fatalf("read metrics.json: %v", err)
	}
	var m struct {
		PerspectiveRetention map[string]map[string]struct {
			OwnStance     string         `json:"ownStance"`
			Appearances   map[string]int `json:"appearances"`
			OpposingShare float64        `json:"opposingShare"`
		} `json:"perspectiveRetention"`
		ReachDecay map[string]struct {
			Posts         []string `json:"posts"`
			FirstFlagTime string   `json:"firstFlagTime"`
			Flags         []struct {
				Flagger string `json:"flagger"`
			} `json:"flags"`
		} `json:"reachDecay"`
		CollateralDamage map[string]struct {
			Flagged           bool    `json:"flagged"`
			BeforePerSnapshot float64 `json:"beforePerSnapshot"`
			AfterPerSnapshot  float64 `json:"afterPerSnapshot"`
		} `json:"collateralDamage"`
		MorningView map[string]struct {
			Feed []struct {
				ID string `json:"id"`
			} `json:"feed"`
		} `json:"morningView"`
		Invariants struct {
			NanTrust                bool                      `json:"nanTrust"`
			NotificationsPerPersona map[string]int            `json:"notificationsPerPersona"`
			NotificationsHourly     map[string]map[string]int `json:"notificationsHourly"`
			MuteVersionRegressions  []string                  `json:"muteVersionRegressions"`
			CheckErrors             []string                  `json:"checkErrors"`
		} `json:"invariants"`
		Turns int64 `json:"turns"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse metrics.json: %v", err)
	}

	// Perspective retention, hand-computed: alice's feed holds her own
	// debian post and bob's arch post (one appearance each) → 50%
	// opposing; carol's the mirror image.
	alice := m.PerspectiveRetention["alice"]["linux"]
	if alice.OwnStance != "debian" || alice.OpposingShare != 0.5 {
		t.Fatalf("alice retention = %+v, want debian with 0.5 opposing share", alice)
	}
	if alice.Appearances["arch"] != alice.Appearances["debian"] || alice.Appearances["arch"] == 0 {
		t.Fatalf("alice appearances = %v, want equal nonzero arch and debian counts", alice.Appearances)
	}
	carolPol := m.PerspectiveRetention["carol"]["linux"]
	if carolPol.OpposingShare != 0.5 {
		t.Fatalf("carol retention = %+v, want 0.5", carolPol)
	}

	// Reach decay: the claim was posted, then flagged by carol.
	rd := m.ReachDecay["microchips"]
	if len(rd.Posts) != 1 || len(rd.Flags) != 1 || rd.Flags[0].Flagger != "carol" {
		t.Fatalf("reach decay = %+v", rd)
	}
	if rd.FirstFlagTime == "" || rd.FirstFlagTime == "0001-01-01T00:00:00Z" {
		t.Fatalf("first flag time not recorded: %q", rd.FirstFlagTime)
	}

	// Collateral damage: bob's legitimate posts were in feeds both
	// before and after the flag (nothing suppresses them today — the
	// flag is on the claim post, not its author), so both buckets are
	// populated and the split lands on the flag's timestamp.
	col := m.CollateralDamage["bob"]
	if !col.Flagged {
		t.Fatalf("bob collateral not marked flagged: %+v", col)
	}
	if col.BeforePerSnapshot <= 0 {
		t.Fatalf("bob collateral before = %v, want > 0 (his legitimate posts were visible)", col)
	}
	if col.AfterPerSnapshot <= 0 {
		t.Fatalf("bob collateral after = %v, want > 0 (post-flag snapshots still carry his legitimate posts)", col)
	}

	// Morning view: every persona has an entry, and the seeded posts
	// are in at least alice's top page.
	if len(m.MorningView) != 3 {
		t.Fatalf("morning view = %d personas, want 3", len(m.MorningView))
	}
	if len(m.MorningView["alice"].Feed) == 0 {
		t.Fatal("alice's morning feed is empty — the beat posts should be there")
	}

	if m.Invariants.NanTrust {
		t.Fatal("NaN trust reported")
	}
	if len(m.Invariants.MuteVersionRegressions) != 0 {
		t.Fatalf("mute version regressions = %v, want none", m.Invariants.MuteVersionRegressions)
	}
	if len(m.Invariants.CheckErrors) != 0 {
		t.Fatalf("invariant check errors = %v, want none", m.Invariants.CheckErrors)
	}
	if len(m.Invariants.NotificationsPerPersona) != 3 {
		t.Fatalf("notifications per persona = %v, want 3 entries", m.Invariants.NotificationsPerPersona)
	}
	for persona, hourly := range m.Invariants.NotificationsHourly {
		if len(hourly) == 0 && m.Invariants.NotificationsPerPersona[persona] > 0 {
			t.Fatalf("%s has %d notifications but an empty hourly breakdown",
				persona, m.Invariants.NotificationsPerPersona[persona])
		}
	}
	if m.Turns != 12 {
		t.Fatalf("turns = %d, want 12", m.Turns)
	}

	// The human read exists and names its sections.
	md, err := os.ReadFile(filepath.Join(runDir, "report.md"))
	if err != nil {
		t.Fatalf("read report.md: %v", err)
	}
	for _, section := range []string{"Perspective retention", "Disinformation reach decay",
		"Collateral damage", "Per-persona morning view", "Invariants"} {
		if !strings.Contains(string(md), section) {
			t.Errorf("report.md missing section %q", section)
		}
	}
}

// TestReport_MockLLMRun covers acceptance 4: a short run whose
// personas decide through a mock LLM produces both report files with
// every metric section present.
func TestReport_MockLLMRun(t *testing.T) {
	srv, _ := mockLLMServer(t, `{"module":"post","op":"create","request":{"content":"mock llm post","tags":["sim"]}}`)
	cfg := &hyfsim.Config{
		TurnInterval:  5 * time.Millisecond,
		MaxTurns:      30,
		SnapshotEvery: 5,
		Personas: []hyfsim.PersonaConfig{
			{Name: "p1", Card: "one"}, {Name: "p2", Card: "two"}, {Name: "p3", Card: "three"},
		},
		SeedFollows: [][2]string{{"p1", "p2"}, {"p2", "p3"}, {"p3", "p1"}},
		LLM:         &hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock"},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 30 {
		t.Fatalf("turns = %d, want 30", turns)
	}
	if err := hyfsim.WriteReport(context.Background(), world, cfg, runDir); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	hyfsim.ShutdownRun(world, log)

	for _, name := range []string{"metrics.json", "report.md"} {
		if _, err := os.Stat(filepath.Join(runDir, name)); err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
	}
	var m struct {
		Turns                int64          `json:"turns"`
		PerspectiveRetention map[string]any `json:"perspectiveRetention"`
		ReachDecay           map[string]any `json:"reachDecay"`
		CollateralDamage     map[string]any `json:"collateralDamage"`
	}
	data, _ := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse metrics.json: %v", err)
	}
	if m.Turns != 30 {
		t.Fatalf("turns = %d, want 30", m.Turns)
	}

	// Every persona turn decided through the mock LLM and posted: the
	// acts are in the log with the brain's actions.
	posts := 0
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventAct && e.Module == "post" && e.Op == "create" {
			posts++
		}
		if e.Kind == hyfsim.EventAct && e.Err != "" {
			t.Errorf("act errored: %s", e.Err)
		}
	}
	if posts == 0 {
		t.Fatal("mock LLM personas never posted — the run is vacuous")
	}
}

func mustJSONForTest(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
