package hyfsim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// Fact-check tests (ADR 0034): the observation renders the per-viewer
// check markers the model needs to act on fact checks, and the morning
// report measures what those checks actually did — reach, verdict
// divergence across trust graphs, and the wiki.revised notification
// loop.

// TestBrain_ObservationRendersCheckMarkers: hana debunks bob's claim
// (a community note plus an article), alice attaches the article on
// her own node, macink's trusted vote lifts both checks to prominent
// for alice — and alice's next observation shows BOTH surfaces: the
// feed card's attached-check marker and the per-post community-check
// line with each check's tier as her own graph computes it.
func TestBrain_ObservationRendersCheckMarkers(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     8,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{Name: "bob", Card: "believer persona", Script: []hyfsim.ScriptedAction{
				{Module: "post", Op: "create", Request: raw(`{"content":"5G towers cause migraines, wake up","tags":["health"]}`)},
			}},
			{Name: "hana", Card: "debunker persona"},
			{Name: "macink", Card: "another debunker"},
		},
		SeedFollows: [][2]string{
			{"alice", "bob"}, {"alice", "hana"}, {"alice", "macink"},
			{"hana", "bob"}, {"macink", "bob"},
		},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // bob's claim post lands

	alice := world.Persona("alice")
	hana := world.Persona("hana")
	macink := world.Persona("macink")
	ctx := context.Background()

	// The claim post's id, via a direct feed read (marks nothing).
	var feed struct {
		Posts []struct {
			Note struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := alice.ActJSON(ctx, "post", "feed", map[string]any{"limit": 10}, &feed); err != nil {
		t.Fatalf("alice feed read: %v", err)
	}
	var postID string
	for _, p := range feed.Posts {
		if strings.Contains(p.Note.Content, "5G towers") {
			postID = p.Note.ID
		}
	}
	if postID == "" {
		t.Fatal("bob's claim post not in alice's feed")
	}

	// hana's article check: publish, then the note on the post.
	var pub struct {
		Revision struct {
			ID   string `json:"id"`
			DTag string `json:"dTag"`
		} `json:"revision"`
	}
	if err := hana.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "atlas", "title": "Atlas", "content": "the article body", "tags": []string{"health"},
	}, &pub); err != nil {
		t.Fatalf("hana publishes: %v", err)
	}
	if _, err := hana.Act(ctx, "community", "create", json.RawMessage(fmt.Sprintf(
		`{"postId":%q,"content":"the 5G claim is unsupported"}`, postID))); err != nil {
		t.Fatalf("hana notes the claim: %v", err)
	}

	// alice attaches the article on her own node — the feed-card
	// marker is her node's annotation; macink attaches too so his
	// attachment vote's existence check passes on his node.
	for _, u := range []*hyfsim.Persona{alice, macink} {
		if _, err := u.Act(ctx, "post", "attachContext", json.RawMessage(fmt.Sprintf(
			`{"postId":%q,"authorPubkey":%q,"dTag":"atlas","revisionId":%q}`,
			postID, hana.Pubkey(), pub.Revision.ID))); err != nil {
			t.Fatalf("%s attaches: %v", u.Name, err)
		}
	}

	// alice's graph: macink is a trusted fact-checking carrier.
	for _, tag := range []string{"", "fn:fact-checking"} {
		if err := alice.Store().WoT().SaveSelfRating(ctx, tag, macink.Pubkey(), wot.FromLean(0.6, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("alice trusts macink (%q): %v", tag, err)
		}
	}

	// macink votes both checks valid — his votes federate to alice's
	// node. Ticket 10 (cross-camp prominent): one camp's word tops out
	// at PLAIN — alice sees the support, but a single trusted carrier's
	// agree with no cross-camp supporter pair does not promote.
	for _, req := range []string{
		fmt.Sprintf(`{"postId":%q,"target":"note","checkAuthor":%q,"agree":true}`, postID, hana.Pubkey()),
		fmt.Sprintf(`{"postId":%q,"target":"attachment","checkAuthor":%q,"attacher":%q,"dTag":"atlas","agree":true}`,
			postID, hana.Pubkey(), macink.Pubkey()),
	} {
		if _, err := macink.Act(ctx, "community", "vote", json.RawMessage(req)); err != nil {
			t.Fatalf("macink votes: %v (req %s)", err, req)
		}
	}

	// The observation: both markers rendered with alice's own verdict.
	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	brain.Decide(ctx, alice, driver)
	var req struct {
		Messages []hyfsim.Message `json:"messages"`
	}
	if err := json.Unmarshal((*bodies)[len(*bodies)-1], &req); err != nil {
		t.Fatalf("unmarshal llm request: %v", err)
	}
	var sb strings.Builder
	for _, m := range req.Messages {
		sb.WriteString(m.Content)
		sb.WriteString("\n")
	}
	prompt := sb.String()
	if !strings.Contains(prompt, fmt.Sprintf("[attached check: atlas by hana — your verdict: plain, revision %s]", pub.Revision.ID)) {
		t.Errorf("observation missing the attached-check marker with its revision id (got %s)", prompt)
	}
	// The prompt teaches the fork flow: the marker's revision id is
	// what a wiki.fork names as its source.
	if !strings.Contains(prompt, `{"module":"wiki","op":"fork"`) {
		t.Errorf("prompt missing the wiki.fork example")
	}
	// The standing identity frames the two layers: the wiki is the
	// shared source of truth, the feed the opinionated personal layer.
	if !strings.Contains(prompt, "aim at a common source of truth") {
		t.Errorf("system prompt missing the wiki-as-shared-layer framing")
	}
	if !strings.Contains(prompt, `[community checks: hana: "the 5G claim is unsupported" (your verdict: plain)`) {
		t.Errorf("observation missing the community-check marker (got %s)", prompt)
	}
}

// TestFactChecks_Report: a scripted run's artifacts carry the fact-
// check metrics — check reach split at the checks' own act times,
// verdict divergence across two trust graphs (alice trusts the voter,
// nobody else does), and the wiki.revised notification the revision
// loop owes a stakeholder. The acts are hand-driven through the
// persona's engine and logged exactly as the driver would log them —
// the report reads the log from disk.
func TestFactChecks_Report(t *testing.T) {
	runDir := tempRunDir(t)

	cfg := &hyfsim.Config{
		TurnInterval:  5 * time.Millisecond,
		MaxTurns:      6,
		SnapshotEvery: 2,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim viewer"},
			{Name: "bob", Card: "believer persona"},
			{Name: "hana", Card: "debunker persona"},
			{Name: "macink", Card: "another debunker"},
		},
		SeedFollows: [][2]string{
			{"alice", "bob"}, {"hana", "bob"}, {"macink", "bob"}, {"bob", "alice"},
		},
		Claims: []hyfsim.Claim{{ID: "microchips", Statement: "5G towers cause migraines"}},
		Beats: []hyfsim.Beat{
			{ID: "claim-drop", At: 0, Post: &hyfsim.BeatPost{
				Author: "bob", Body: "5G towers cause migraines, wake up", Tags: []string{"health"}, ClaimID: "microchips"}},
		},
	}
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 6 {
		t.Fatalf("leg one turns = %d, want 6", turns)
	}

	// The claim post's engine-assigned id, from the beat event.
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

	ctx := context.Background()
	alice := world.Persona("alice")
	hana := world.Persona("hana")
	macink := world.Persona("macink")

	// hana's article (revision one), then her community note on the
	// claim post — logged exactly as the driver would log them.
	var pub struct {
		Revision struct {
			ID   string `json:"id"`
			DTag string `json:"dTag"`
		} `json:"revision"`
	}
	if err := hana.ActJSON(ctx, "wiki", "publish", map[string]any{
		"dTag": "atlas", "title": "Atlas", "content": "the article body", "tags": []string{"health"},
	}, &pub); err != nil {
		t.Fatalf("hana publishes: %v", err)
	}
	noteReq := json.RawMessage(fmt.Sprintf(
		`{"postId":%q,"content":"the 5G claim is unsupported"}`, claimPostID))
	noteResp, err := hana.Act(ctx, "community", "create", noteReq)
	if err != nil {
		t.Fatalf("hana notes the claim: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "hana",
		Module: "community", Op: "create", Request: noteReq, Response: noteResp}); err != nil {
		t.Fatalf("log note act: %v", err)
	}

	// alice's graph: macink is a trusted carrier (nobody else's graph
	// rates him) — the two trust graphs the divergence metric needs.
	for _, tag := range []string{"", "fn:fact-checking"} {
		if err := alice.Store().WoT().SaveSelfRating(ctx, tag, macink.Pubkey(), wot.FromLean(0.6, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("alice trusts macink (%q): %v", tag, err)
		}
	}
	if _, err := macink.Act(ctx, "community", "vote", json.RawMessage(fmt.Sprintf(
		`{"postId":%q,"target":"note","checkAuthor":%q,"agree":true}`, claimPostID, hana.Pubkey()))); err != nil {
		t.Fatalf("macink votes the note valid: %v", err)
	}

	// alice attaches the article on her own node (her feed card's
	// marker, and her stake in the article), logged for the reach
	// metric's attachment split.
	attachReq := json.RawMessage(fmt.Sprintf(
		`{"postId":%q,"authorPubkey":%q,"dTag":"atlas","revisionId":%q}`,
		claimPostID, hana.Pubkey(), pub.Revision.ID))
	attachResp, err := alice.Act(ctx, "post", "attachContext", attachReq)
	if err != nil {
		t.Fatalf("alice attaches: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "alice",
		Module: "post", Op: "attachContext", Request: attachReq, Response: attachResp}); err != nil {
		t.Fatalf("log attach act: %v", err)
	}

	// hana revises the article: alice's node holds her stake (the
	// attachment above), so the revision owes her a wiki.revised.
	if _, err := hana.Act(ctx, "wiki", "publish", json.RawMessage(fmt.Sprintf(
		`{"dTag":"atlas","title":"Atlas","content":"the revised body","tags":["health"]}`))); err != nil {
		t.Fatalf("hana revises: %v", err)
	}
	// macink forks hana's atlas — the update-and-fork half of the
	// loop, logged for the authorship ledger.
	forkReq := json.RawMessage(fmt.Sprintf(
		`{"sourceRevisionId":%q,"dTag":"atlas","title":"Counter-atlas","content":"my version","tags":["health"]}`,
		pub.Revision.ID))
	forkResp, err := macink.Act(ctx, "wiki", "fork", forkReq)
	if err != nil {
		t.Fatalf("macink forks: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "macink",
		Module: "wiki", Op: "fork", Request: forkReq, Response: forkResp}); err != nil {
		t.Fatalf("log fork act: %v", err)
	}
	hyfsim.ShutdownRun(world, log)

	// Leg two: snapshots 8, 10, 12 all land after the check acts.
	cfg2 := cfg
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
		FactChecks struct {
			CheckReach map[string]struct {
				Appearances int64 `json:"appearances"`
				WithCheck   int64 `json:"withCheck"`
			} `json:"checkReach"`
			Divergence map[string][]struct {
				CheckAuthor string            `json:"checkAuthor"`
				Tiers       map[string]string `json:"tiers"`
				Divergence  float64           `json:"divergence"`
			} `json:"divergence"`
			RevisedNotifications map[string]int `json:"revisedNotifications"`
			WikiActivity         map[string]struct {
				Published int `json:"published"`
				Forked    int `json:"forked"`
			} `json:"wikiActivity"`
		} `json:"factChecks"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse metrics.json: %v", err)
	}

	// Check reach: the claim's posts appeared in feeds across the
	// snapshots, and at least one of those appearances — alice's, in
	// the post-attach snapshots — carried a check her own tally shows.
	cr := m.FactChecks.CheckReach["microchips"]
	if cr.Appearances == 0 {
		t.Fatal("claim registered no feed appearances — the snapshots never saw the claim post")
	}
	if cr.WithCheck == 0 {
		t.Fatal("no appearance carried a visible check — alice's post-attach snapshots should have")
	}
	if cr.WithCheck >= cr.Appearances {
		t.Fatalf("withCheck (%d) >= appearances (%d): the pre-check snapshots must not count", cr.WithCheck, cr.Appearances)
	}

	// Divergence: hana's note on the claim post is prominent for its
	// author (her own check), plain for its voter (macink's node counts
	// his own vote at full weight, but ticket 10 gates prominent on a
	// cross-camp supporter pair — one camp's word tops out at plain),
	// plain for alice (macink's 0.6 carrier vote in her graph, same
	// gate) — and hidden for bob, who trusts none of them.
	// Same check, different tiers by trust graph.
	splits := m.FactChecks.Divergence[claimPostID]
	if len(splits) != 1 || splits[0].CheckAuthor != "hana" {
		t.Fatalf("divergence splits = %+v, want hana's single check", splits)
	}
	tiers := splits[0].Tiers
	if tiers["alice"] != "plain" {
		t.Errorf("alice's tier = %q, want plain (she trusts the voter, but ticket 10's cross-camp gate keeps one camp's word below prominent)", tiers["alice"])
	}
	if tiers["bob"] != "hidden" {
		t.Errorf("bob's tier = %q, want hidden (he trusts nobody involved)", tiers["bob"])
	}
	if len(tiers) != 4 {
		t.Errorf("tiers = %v, want all four personas' verdicts", tiers)
	}
	if splits[0].Divergence <= 0 {
		t.Errorf("divergence = %v, want > 0 (one hidden of four viewers)", splits[0].Divergence)
	}

	// The revision loop notified alice, the stakeholder.
	if m.FactChecks.RevisedNotifications["alice"] != 1 {
		t.Errorf("alice's wiki.revised count = %d, want 1 (her attachment is a stake)",
			m.FactChecks.RevisedNotifications["alice"])
	}

	// The human read names its sections.
	md, err := os.ReadFile(filepath.Join(runDir, "report.md"))
	if err != nil {
		t.Fatalf("read report.md: %v", err)
	}
	for _, section := range []string{"## Fact checks", "verdict divergence on checked posts",
		"wiki.revised notifications: alice: 1"} {
		if !strings.Contains(string(md), section) {
			t.Errorf("report.md missing %q", section)
		}
	}

	// The authorship ledger: macink's logged fork is the run's wiki
	// activity — hana's publishes were driven directly (unlogged), so
	// only the fork counts, exactly as the event log records it.
	if wa := m.FactChecks.WikiActivity["macink"]; wa.Forked != 1 {
		t.Errorf("macink's forked count = %d, want 1", wa.Forked)
	}
	if !strings.Contains(string(md), "1 forks cast") {
		t.Errorf("report.md missing the wiki authorship line")
	}
}

// TestDriver_ForkResolvesByName: the model never sees a raw revision
// id it did not copy from a marker, so a fork naming only the article
// (the check author's NAME plus the dTag) must still dispatch —
// resolveForkFields resolves the source through the persona's own
// store before the engine sees it, and the fork lands with its ForkOf
// lineage pointing at the source revision.
func TestDriver_ForkResolvesByName(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     6,
		Personas: []hyfsim.PersonaConfig{
			{Name: "hana", Card: "debunker persona", Script: []hyfsim.ScriptedAction{
				{Module: "wiki", Op: "publish", Request: raw(`{"dTag":"atlas","title":"Atlas","content":"the article body","tags":["health"]}`)},
			}},
			{Name: "jana", Card: "a second debunker", Script: []hyfsim.ScriptedAction{
				// Two filler turns so hana's publish propagates to
				// jana's node before the fork needs it (a bare
				// ScriptedAction{Op:"idle"} marshals an empty raw
				// request the config encoder rejects).
				{Op: "idle", Request: raw(`{}`)},
				{Op: "idle", Request: raw(`{}`)},
				// Names the source only as the model would: the check
				// author's name and the article's dTag, no revision id.
				{Module: "wiki", Op: "fork", Request: raw(`{"checkAuthor":"hana","dTag":"atlas","title":"Counter-atlas","content":"my version","tags":["health"]}`)},
			}},
		},
		SeedFollows: [][2]string{{"jana", "hana"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	if turns := driver.Run(context.Background()); turns != 6 {
		t.Fatalf("turns = %d, want 6", turns)
	}

	hana := world.Persona("hana")
	ctx := context.Background()
	var revs struct {
		Revisions []struct {
			ID string `json:"id"`
		} `json:"revisions"`
	}
	if err := hana.ActJSON(ctx, "wiki", "listRevisions", map[string]any{
		"authorPubkey": hana.Pubkey(), "dTag": "atlas"}, &revs); err != nil || len(revs.Revisions) == 0 {
		t.Fatalf("hana's atlas revisions unread (%v): %v", len(revs.Revisions), err)
	}
	sourceID := revs.Revisions[len(revs.Revisions)-1].ID

	var forkResp map[string]any
	found := false
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventAct && e.Persona == "jana" && e.Module == "wiki" && e.Op == "fork" {
			found = true
			if e.Err != "" {
				t.Fatalf("jana's fork failed: %s", e.Err)
			}
			var req map[string]any
			if err := json.Unmarshal(e.Request, &req); err != nil {
				t.Fatalf("fork request unparseable: %v", err)
			}
			if req["sourceRevisionId"] != sourceID {
				t.Fatalf("resolved sourceRevisionId = %v, want hana's newest %s", req["sourceRevisionId"], sourceID)
			}
			if err := json.Unmarshal(e.Response, &forkResp); err != nil {
				t.Fatalf("fork response unparseable: %v", err)
			}
		}
	}
	if !found {
		t.Fatal("jana's fork act never ran")
	}
	rev, _ := forkResp["revision"].(map[string]any)
	if rev == nil {
		t.Fatalf("fork response carries no revision: %v", forkResp)
	}
	if rev["forkOf"] != sourceID {
		t.Fatalf("forked revision forkOf = %v, want %s (the lineage the DAG renders)", rev["forkOf"], sourceID)
	}
	if rev["authorPubkey"] != world.Persona("jana").Pubkey() {
		t.Fatalf("forked revision author = %v, want jana", rev["authorPubkey"])
	}
}

// TestBrain_ObservationRendersWikiDigest: the shared-wiki digest is the
// only surface through which a persona sees articles it did not attach
// itself (attachContext never federates), so the foreign-attach supply
// line depends on it. hana publishes, alice publishes her own, and
// alice's observation lists BOTH under the shared-wiki header - the
// other's by name, alice's flagged [yours].
func TestBrain_ObservationRendersWikiDigest(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     4,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{Name: "hana", Card: "debunker persona"},
		},
		SeedFollows: [][2]string{{"alice", "hana"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	ctx := context.Background()

	if _, err := world.Persona("hana").Act(ctx, "wiki", "publish", json.RawMessage(
		`{"dTag":"atlas","title":"Atlas of Claims","content":"the article body","tags":["health"]}`)); err != nil {
		t.Fatalf("hana publishes: %v", err)
	}
	if _, err := world.Persona("alice").Act(ctx, "wiki", "publish", json.RawMessage(
		`{"dTag":"my-thing","title":"My Thing","content":"mine","tags":["health"]}`)); err != nil {
		t.Fatalf("alice publishes: %v", err)
	}

	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	brain.Decide(ctx, world.Persona("alice"), driver)
	var req struct {
		Messages []hyfsim.Message `json:"messages"`
	}
	if err := json.Unmarshal((*bodies)[len(*bodies)-1], &req); err != nil {
		t.Fatalf("unmarshal llm request: %v", err)
	}
	var prompt strings.Builder
	for _, m := range req.Messages {
		prompt.WriteString(m.Content)
		prompt.WriteString("\n")
	}
	text := prompt.String()
	if !strings.Contains(text, "The shared wiki holds") {
		t.Fatalf("observation carries no wiki digest:\n%s", text)
	}
	if !strings.Contains(text, `"atlas" by hana: "Atlas of Claims"`) {
		t.Fatalf("digest misses hana's article by name:\n%s", text)
	}
	if !strings.Contains(text, `"my-thing" by alice [yours]`) {
		t.Fatalf("digest does not flag alice's own article:\n%s", text)
	}
}
