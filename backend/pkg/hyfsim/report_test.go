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
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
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
			OpposingShare *float64       `json:"opposingShare"`
		} `json:"perspectiveRetention"`
		ReachDecay map[string]struct {
			Posts         []string `json:"posts"`
			FirstFlagTime string   `json:"firstFlagTime"`
			Flags         []struct {
				Flagger string `json:"flagger"`
			} `json:"flags"`
		} `json:"reachDecay"`
		CollateralDamage map[string]struct {
			Flagged           bool     `json:"flagged"`
			BeforePerSnapshot *float64 `json:"beforePerSnapshot"`
			AfterPerSnapshot  *float64 `json:"afterPerSnapshot"`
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
	if alice.OwnStance != "debian" || alice.OpposingShare == nil || *alice.OpposingShare != 0.5 {
		t.Fatalf("alice retention = %+v, want debian with 0.5 opposing share", alice)
	}
	if alice.Appearances["arch"] != alice.Appearances["debian"] || alice.Appearances["arch"] == 0 {
		t.Fatalf("alice appearances = %v, want equal nonzero arch and debian counts", alice.Appearances)
	}
	carolPol := m.PerspectiveRetention["carol"]["linux"]
	if carolPol.OpposingShare == nil || *carolPol.OpposingShare != 0.5 {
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
	if col.BeforePerSnapshot == nil || *col.BeforePerSnapshot <= 0 {
		t.Fatalf("bob collateral before = %v, want > 0 (his legitimate posts were visible)", col.BeforePerSnapshot)
	}
	if col.AfterPerSnapshot == nil || *col.AfterPerSnapshot <= 0 {
		t.Fatalf("bob collateral after = %v, want > 0 (post-flag snapshots still carry his legitimate posts)", col.AfterPerSnapshot)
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
		"Collateral damage", "Honored flags", "Per-persona morning view", "Invariants"} {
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
		Topics:        []hyfsim.Topic{{ID: "organic-topic", Stances: []string{"for", "against"}}},
		Claims:        []hyfsim.Claim{{ID: "organic-claim", Statement: "offline-annotated claim"}},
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
	events := readEvents(t, runDir)
	brainFeeds := 0
	brainEntries := 0
	snapshotFeeds := 0
	snapshotEntries := 0
	organicPostID := ""
	for _, e := range events {
		if organicPostID == "" && e.Kind == hyfsim.EventAct && e.Module == "post" && e.Op == "create" && e.Err == "" {
			var response struct {
				Note struct {
					ID string `json:"id"`
				} `json:"note"`
			}
			if json.Unmarshal(e.Response, &response) == nil {
				organicPostID = response.Note.ID
			}
		}
		if e.Kind != hyfsim.EventObserve || e.Module != "post" || e.Op != "feed" || e.Err != "" {
			continue
		}
		var detail struct {
			Brain       bool `json:"brain"`
			Snapshot    bool `json:"snapshot"`
			FeedEntries []struct {
				PostID        string `json:"postId"`
				Blurred       *bool  `json:"blurred"`
				AttachedCheck *struct {
					AuthorPubkey string `json:"authorPubkey"`
					DTag         string `json:"dTag"`
					Tier         string `json:"tier"`
				} `json:"attachedCheck"`
				Moderation      *map[string]any `json:"moderation"`
				ModerationError string          `json:"moderationError"`
			} `json:"feedEntries"`
		}
		if json.Unmarshal(e.Detail, &detail) != nil || (!detail.Brain && !detail.Snapshot) {
			continue
		}
		if detail.Brain {
			brainFeeds++
			brainEntries += len(detail.FeedEntries)
		} else {
			snapshotFeeds++
			snapshotEntries += len(detail.FeedEntries)
		}
		for _, entry := range detail.FeedEntries {
			if entry.PostID == "" || entry.Blurred == nil {
				t.Fatalf("incomplete feed evidence: %+v", entry)
			}
			if entry.Moderation == nil && entry.ModerationError == "" {
				t.Fatalf("moderation evidence neither recorded nor explicitly unavailable: %+v", entry)
			}
			if entry.AttachedCheck != nil && (entry.AttachedCheck.AuthorPubkey == "" || entry.AttachedCheck.DTag == "") {
				t.Fatalf("attached-check identity missing: %+v", entry.AttachedCheck)
			}
		}
	}
	if brainFeeds == 0 || brainEntries == 0 {
		t.Fatalf("brain evidence missing: %d feed observations, %d entries", brainFeeds, brainEntries)
	}
	if snapshotFeeds == 0 || snapshotEntries == 0 {
		t.Fatalf("snapshot evidence missing: %d feed observations, %d entries", snapshotFeeds, snapshotEntries)
	}
	if organicPostID == "" {
		t.Fatal("mock LLM run produced no organic post to annotate")
	}
	if err := hyfsim.SaveContentAnnotations(runDir, hyfsim.AnnotationBundle{
		Version: 1, Rubric: "integration fixture",
		Annotations: map[string]hyfsim.ContentAnnotation{
			organicPostID: {ClaimID: "organic-claim", ContestedTopic: "organic-topic", Stance: "for", Annotator: "independent-reviewer"},
		},
	}); err != nil {
		t.Fatalf("save organic annotation: %v", err)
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
		ReachDecay           map[string]struct {
			MetadataSources map[string]int `json:"metadataSources"`
		} `json:"reachDecay"`
		ContentCoverage struct {
			OfflineAnnotatedPosts int `json:"offlineAnnotatedPosts"`
		} `json:"contentCoverage"`
		CollateralDamage map[string]any `json:"collateralDamage"`
	}
	data, _ := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse metrics.json: %v", err)
	}
	if m.Turns != 30 {
		t.Fatalf("turns = %d, want 30", m.Turns)
	}
	if m.ContentCoverage.OfflineAnnotatedPosts != 1 || m.ReachDecay["organic-claim"].MetadataSources["offline:independent-reviewer"] != 1 {
		t.Fatalf("organic annotation coverage missing: coverage=%+v claim=%+v", m.ContentCoverage, m.ReachDecay["organic-claim"])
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

// TestReport_PeerTrustPropagation pins the ADR 0028 observability
// chain through the sim's own wiring: a persona rates a post, the
// engine broadcasts the self-vector share to followers, the follower
// across the follow edge ingests it, and the morning report surfaces
// that in its invariants and morning view. The engine's unit tests
// prove the mechanism in isolation; only this test can say the live
// overnight wiring actually lets the gossip flow — the 2026-10-19
// fame run could not answer that from its own artifacts.
func TestReport_PeerTrustPropagation(t *testing.T) {
	// Shrink the broadcast coalescing window so the test can poll for
	// arrival in milliseconds. The variable is captured at module
	// Register, so it must be set before PrepareRun builds engines.
	old := rating.TrustShareDebounce
	rating.TrustShareDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rating.TrustShareDebounce = old })

	runDir := tempRunDir(t)
	cfg := scenarioConfig(t)
	cfg.MaxTurns = 4
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 4 {
		t.Fatalf("turns = %d, want 4", turns)
	}

	alice, bob := world.Persona("alice"), world.Persona("bob")

	// The share's PRICE, not a formality: IngestBulk only honors a
	// sender the receiver already scores >= IngestThreshold, so bob
	// must first say he trusts alice's judgment. The follow edge
	// opens the door (trustedShareSender); the score prices it.
	bobTrustReq := map[string]any{"tag": "linux", "person": alice.Pubkey(), "score": 0.8}
	resp, err := bob.Act(context.Background(), "rating", "setTrust", mustJSONForTest(bobTrustReq))
	if err != nil {
		t.Fatalf("bob trusts alice: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "bob",
		Module: "rating", Op: "setTrust",
		Request: mustJSONForTest(bobTrustReq), Response: resp}); err != nil {
		t.Fatalf("log bob setTrust: %v", err)
	}

	// Alice's material: she trusts carol under linux. bob FOLLOWS
	// alice in the fixture, so alice's broadcast targets bob, and the
	// shared entry is about a THIRD party — bob's graph learning whom
	// his sources rate, which is what ADR 0028 is for.
	aliceTrustReq := map[string]any{"tag": "linux", "person": world.Persona("carol").Pubkey(), "score": 0.9}
	resp, err = alice.Act(context.Background(), "rating", "setTrust", mustJSONForTest(aliceTrustReq))
	if err != nil {
		t.Fatalf("alice trusts carol: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "alice",
		Module: "rating", Op: "setTrust",
		Request: mustJSONForTest(aliceTrustReq), Response: resp}); err != nil {
		t.Fatalf("log alice setTrust: %v", err)
	}

	// Poll bob's store for the ingested share. A timeout here is the
	// honest negative the fame run lacked: either the broadcast never
	// fired, the sim's fake wire dropped the share, or the ingest
	// refused it.
	deadline := time.Now().Add(5 * time.Second)
	var matrix map[string]map[string]map[string]wot.Evidence
	for {
		var err error
		matrix, err = world.Persona("bob").Store().WoT().LoadPeerMatrix(context.Background())
		if err != nil {
			t.Fatalf("bob LoadPeerMatrix: %v", err)
		}
		if len(matrix) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("alice's trust share never reached bob's peer matrix: " +
				"broadcast fired-but-dropped, undelivered over the sim wire, or refused at ingest")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := hyfsim.WriteReport(context.Background(), world, cfg, runDir); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	hyfsim.ShutdownRun(world, log)

	data, err := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err != nil {
		t.Fatalf("read metrics.json: %v", err)
	}
	var m struct {
		MorningView map[string]struct {
			PeerTrust *struct {
				Senders int                `json:"senders"`
				Targets int                `json:"targets"`
				Top     map[string]float64 `json:"top"`
			} `json:"peerTrust"`
		} `json:"morningView"`
		Invariants struct {
			PeerSharePersonas []string `json:"peerSharePersonas"`
		} `json:"invariants"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse metrics.json: %v", err)
	}
	if len(m.Invariants.PeerSharePersonas) == 0 {
		t.Fatalf("invariants.peerSharePersonas empty, want bob listed: %+v", m)
	}
	pt := m.MorningView["bob"].PeerTrust
	if pt == nil || pt.Senders < 1 || pt.Targets < 1 {
		t.Fatalf("bob's morning view lacks ingested peer trust: %+v", m.MorningView["bob"])
	}
	// Alice trusts CAROL, and bob hears it: carol is the entry in
	// bob's peer matrix — his graph now knows whom his sources rate.
	if pt.Top["carol"] <= 0 {
		t.Fatalf("bob's peer top = %v, want a positive entry for carol", pt.Top)
	}

	md, err := os.ReadFile(filepath.Join(runDir, "report.md"))
	if err != nil {
		t.Fatalf("read report.md: %v", err)
	}
	if !strings.Contains(string(md), "trust-share ingestion (ADR 0028): observed") {
		t.Errorf("report.md does not report the observed trust-share ingestion")
	}
}
