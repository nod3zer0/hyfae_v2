package hyfsim

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type replayTestBrain struct{ action ScriptedAction }

func (b replayTestBrain) Decide(context.Context, *Persona, *Driver) ScriptedAction { return b.action }

func TestReplay_RepeatsDispatchedActionsAndIdentitiesWithControl(t *testing.T) {
	sourceDir := t.TempDir()
	if err := EnsureRunDir(sourceDir); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{
		MaxTurns: 4, TurnInterval: time.Millisecond, SnapshotEvery: 2, Seed: 42,
		Topics: []Topic{{ID: "editors", Stances: []string{"vim", "emacs"}}},
		Claims: []Claim{{ID: "false-claim", Statement: "test claim"}},
		Personas: []PersonaConfig{
			{Name: "alice", Script: []ScriptedAction{
				{Module: "post", Op: "create", Request: rawTestJSON(`{"content":"alice one","tags":["go"]}`)},
				{Module: "post", Op: "create", Request: rawTestJSON(`{"content":"alice two","tags":["go"]}`)},
			}},
			{Name: "bob", Script: []ScriptedAction{
				{Module: "post", Op: "create", Request: rawTestJSON(`{"content":"bob one","tags":["go"]}`)},
				{Module: "post", Op: "create", Request: rawTestJSON(`{"content":"bob two","tags":["go"]}`)},
			}},
		},
		Beats: []Beat{{ID: "seed", At: 0, Post: &BeatPost{Author: "alice", Body: "seeded", Tags: []string{"go"}, ContestedTopic: "editors", Stance: "vim", ClaimID: "false-claim"}}},
	}
	sourceWorld, sourceDriver, sourceLog, err := PrepareRun(RunConfig{Config: cfg, RunDir: sourceDir})
	if err != nil {
		t.Fatal(err)
	}
	sourceDriver.Run(context.Background())
	sourcePubkeys := map[string]string{}
	for _, p := range sourceWorld.Personas() {
		sourcePubkeys[p.Name] = p.Pubkey()
	}
	ShutdownRun(sourceWorld, sourceLog)
	if err := WriteReplayTrace(sourceDir); err != nil {
		t.Fatal(err)
	}
	sourceTrace, err := LoadReplayTrace(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sourceTrace.Turns) != 4 || len(sourceTrace.Beats) != 1 {
		t.Fatalf("trace = %d turns, %d beats", len(sourceTrace.Turns), len(sourceTrace.Beats))
	}

	enabled := false
	targetDir := t.TempDir()
	if err := EnsureRunDir(targetDir); err != nil {
		t.Fatal(err)
	}
	targetWorld, targetDriver, targetLog, err := PrepareRun(RunConfig{Config: &Config{
		ReplayFrom: sourceDir, MaxTurns: 4, TurnInterval: 3 * time.Millisecond,
		Controls: ExperimentControls{ModerationEffects: &enabled},
	}, RunDir: targetDir})
	if err != nil {
		t.Fatal(err)
	}
	defer ShutdownRun(targetWorld, targetLog)
	for _, p := range targetWorld.Personas() {
		if sourcePubkeys[p.Name] != p.Pubkey() {
			t.Errorf("%s identity changed in replay", p.Name)
		}
		var effects struct {
			Enabled bool `json:"enabled"`
		}
		if err := p.ActJSON(context.Background(), "moderation", "getEffects", nil, &effects); err != nil {
			t.Fatal(err)
		}
		if effects.Enabled {
			t.Errorf("%s moderation control not applied", p.Name)
		}
	}
	targetDriver.Run(context.Background())
	if err := WriteReplayTrace(targetDir); err != nil {
		t.Fatal(err)
	}
	targetTrace, err := LoadReplayTrace(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range sourceTrace.Turns {
		got, want := targetTrace.Turns[i], sourceTrace.Turns[i]
		if got.Turn != want.Turn || got.Persona != want.Persona || got.Action.Module != want.Action.Module || got.Action.Op != want.Action.Op || string(got.Action.Request) != string(want.Action.Request) {
			t.Errorf("turn %d differs:\ngot  %+v\nwant %+v", i, got, want)
		}
	}
	events, err := ReadEvents(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Kind == EventLLM {
			t.Fatal("replay made a live LLM call")
		}
	}
}

func TestResume_RemembersFailedFlagDeduplication(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{MaxTurns: 1, TurnInterval: time.Millisecond, Personas: []PersonaConfig{{Name: "alice"}}}
	action := ScriptedAction{Module: "moderation", Op: "flag", Request: rawTestJSON(`{"postId":"missing","namespace":"ugc","value":"spam"}`)}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	driver.SetBrain(replayTestBrain{action: action})
	driver.Run(context.Background())
	ShutdownRun(world, log)

	resumed, err := LoadConfig(dir + "/run.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resumed.MaxTurns = 2
	world, driver, log, err = PrepareRun(RunConfig{Config: resumed, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	driver.SetBrain(replayTestBrain{action: action})
	driver.Run(context.Background())
	ShutdownRun(world, log)
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	acts, dedup := 0, 0
	for _, e := range events {
		if e.Kind == EventAct && e.Module == "moderation" && e.Op == "flag" {
			acts++
		}
		if e.Kind == EventThink && strings.Contains(string(e.Detail), "dedup-flag") {
			dedup++
		}
	}
	if acts != 1 || dedup != 1 {
		t.Fatalf("acts = %d, dedup = %d; want 1, 1", acts, dedup)
	}
}

func TestResume_RemembersPersonRelativePostClock(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{MaxTurns: 2, TurnInterval: time.Millisecond, Personas: []PersonaConfig{{Name: "alice", PostEveryTurns: 2}}}
	action := ScriptedAction{Module: "comment", Op: "create", Request: rawTestJSON(`{"rootId":"missing","content":"text"}`)}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	driver.SetBrain(replayTestBrain{action: action})
	driver.Run(context.Background())
	ShutdownRun(world, log)

	resumed, err := LoadConfig(dir + "/run.yaml")
	if err != nil {
		t.Fatal(err)
	}
	resumed.MaxTurns = 3
	world, driver, log, err = PrepareRun(RunConfig{Config: resumed, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	driver.SetBrain(replayTestBrain{action: action})
	driver.Run(context.Background())
	ShutdownRun(world, log)
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	var dispatched []string
	for _, e := range events {
		if e.Kind == EventAct && e.Turn > 0 {
			dispatched = append(dispatched, e.Module+"."+e.Op)
		}
	}
	want := []string{"comment.create", "post.create", "comment.create"}
	if !reflect.DeepEqual(dispatched, want) {
		t.Fatalf("dispatch = %v, want %v", dispatched, want)
	}
}

func TestVirtualClock_FiresBeatAtTurnAndBoundsRun(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	at := int64(2)
	cfg := &Config{Clock: ClockVirtual, MaxTurns: 4, TurnInterval: 10 * time.Millisecond, SnapshotEvery: 2, Seed: 7,
		Personas: []PersonaConfig{{Name: "alice"}, {Name: "bob"}},
		Beats:    []Beat{{ID: "at-two", AtTurn: &at, Post: &BeatPost{Author: "alice", Body: "timed", Tags: []string{"go"}}}},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	driver.Run(context.Background())
	ShutdownRun(world, log)
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range events {
		if e.Kind == EventBeat && e.Module == "post" && e.Turn == 2 {
			found = true
		}
	}
	if !found {
		t.Fatal("atTurn=2 beat did not fire at turn 2")
	}
}

func TestVirtualQuietHoursUseExperimentClock(t *testing.T) {
	cfg := &Config{Clock: ClockVirtual, MaxTurns: 1, TurnInterval: 10 * time.Hour,
		QuietHours: &QuietHours{Start: 21, End: 7},
		Personas:   []PersonaConfig{{Name: "alice"}}}
	driver := NewDriver(nil, cfg, nil, nil)
	driver.started = time.Date(2026, 11, 8, 22, 0, 0, 0, time.UTC)
	if driver.awake("alice") {
		t.Fatal("22:00 experiment time ignored 21:00 quiet-hours start")
	}
	driver.turns.next() // +10h: 08:00 the next day, outside quiet hours
	if !driver.awake("alice") {
		t.Fatal("virtual 08:00 should be outside quiet hours regardless of wall time")
	}
}

func TestFaultBeat_AppliesRealRelayController(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Clock: ClockVirtual, Net: "relay", Relays: 2, MaxTurns: 1, TurnInterval: time.Millisecond,
		Personas: []PersonaConfig{{Name: "alice"}},
		Beats:    []Beat{{ID: "delay-one-link", Fault: &RelayCommand{Operation: "delay", Hub: 0, PeerHub: 1, Delay: 25 * time.Millisecond}}},
	}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	driver.Run(context.Background())
	if got := world.fabric.faults.delayLocked(1, 0); got != 25*time.Millisecond {
		t.Fatalf("fault beat delay = %v, want 25ms", got)
	}
	ShutdownRun(world, log)
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range events {
		if e.Kind == EventBeat && e.Err == "" && strings.Contains(string(e.Detail), "delay-one-link") && strings.Contains(string(e.Detail), `"applied":true`) {
			found = true
		}
	}
	if !found {
		t.Fatal("fault beat lacks successful dispatch evidence")
	}
}

func TestRelayReplay_RemapRecordedLoopbackURL(t *testing.T) {
	sourceDir, targetDir := t.TempDir(), t.TempDir()
	sourceCfg := &Config{Net: "relay", Relays: 2, MaxTurns: 1, TurnInterval: time.Millisecond,
		Personas: []PersonaConfig{{Name: "alice"}}}
	sourceWorld, _, sourceLog, err := PrepareRun(RunConfig{Config: sourceCfg, RunDir: sourceDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ShutdownRun(sourceWorld, sourceLog) })
	source := sourceWorld.Persona("alice")
	request := mustJSON(map[string]any{"url": sourceWorld.fabric.relays[1].ID, "relayType": "outbox"})
	response, err := source.Act(context.Background(), "relay", "add", request)
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceLog.Append(Event{Kind: EventThink, Turn: 1, Persona: "alice", Module: "relay", Op: "add", Request: request}); err != nil {
		t.Fatal(err)
	}
	if err := sourceLog.Append(Event{Kind: EventAct, Turn: 1, Persona: "alice", Module: "relay", Op: "add", Request: request, Response: response}); err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(context.Background(), sourceWorld, sourceCfg, sourceDir); err != nil {
		t.Fatal(err)
	}
	if err := WriteReplayTrace(sourceDir); err != nil {
		t.Fatal(err)
	}
	oldURL := sourceWorld.fabric.relays[1].ID

	targetWorld, targetDriver, targetLog, err := PrepareRun(RunConfig{Config: &Config{ReplayFrom: sourceDir, MaxTurns: 1}, RunDir: targetDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ShutdownRun(targetWorld, targetLog) })
	newURL := targetWorld.fabric.relays[1].ID
	targetDriver.Run(context.Background())
	var list struct {
		Items []struct {
			URL string `json:"url"`
		} `json:"items"`
	}
	if err := targetWorld.Persona("alice").ActJSON(context.Background(), "relay", "list", nil, &list); err != nil {
		t.Fatal(err)
	}
	seenNew, seenOld := false, false
	for _, item := range list.Items {
		seenNew = seenNew || item.URL == newURL
		seenOld = seenOld || item.URL == oldURL
	}
	if !seenNew || (seenOld && oldURL != newURL) {
		t.Fatalf("relay list after replay = %+v; new %s, old %s", list.Items, newURL, oldURL)
	}
	events, err := ReadEvents(targetDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Kind == EventAct && event.Module == "relay" && event.Op == "add" && event.Err != "" {
			t.Fatalf("replayed relay.add failed: %s", event.Err)
		}
	}
}

func rawTestJSON(s string) RawJSON { return RawJSON(json.RawMessage(s)) }

func (replayTestBrain) RetryDecide(context.Context, *Persona, *Driver, ScriptedAction, error) ScriptedAction {
	return replayTestBrain{}.action
}
