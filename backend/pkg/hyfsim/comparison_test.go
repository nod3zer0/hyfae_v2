package hyfsim

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func comparisonTurn(content string) []ReplayTurn {
	return []ReplayTurn{{Turn: 1, Persona: "alice", Action: ScriptedAction{Module: "post", Op: "create", Request: rawTestJSON(`{"content":"` + content + `","tags":["go"]}`)}}}
}

func writeComparisonTrace(t *testing.T, dir, content string) {
	t.Helper()
	if err := EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	trace := &ReplayTrace{Version: ReplayTraceVersion, Config: Config{Clock: ClockVirtual, MaxTurns: 1, Personas: []PersonaConfig{{Name: "alice"}}}, Turns: comparisonTurn(content)}
	if err := SaveReplayTrace(dir, trace); err != nil {
		t.Fatal(err)
	}
}

func TestRunComparison_RequiresIdenticalTracesAndComputesEffects(t *testing.T) {
	control, treatment := t.TempDir(), t.TempDir()
	writeComparisonTrace(t, control, "one")
	writeComparisonTrace(t, treatment, "different")
	if err := validateComparableWorkloads(control, treatment); err == nil {
		t.Fatal("compared different workloads")
	}
	writeComparisonTrace(t, treatment, "one")

	before, controlAfter, treatmentAfter := 5.0, 2.0, 4.0
	for _, tc := range []struct {
		dir   string
		slots int64
		after *float64
	}{{control, 3, &controlAfter}, {treatment, 1, &treatmentAfter}} {
		m := Metrics{
			ReachDecay:       map[string]ReachCurve{"claim": {SnapshotTurns: []int64{1}, Appearances: []int64{tc.slots}}},
			CollateralDamage: map[string]Collateral{"alice": {BeforePerSnapshot: &before, AfterPerSnapshot: tc.after}},
		}
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tc.dir, "metrics.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "comparison")
	if err := WriteRunComparison(control, treatment, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "comparison.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got RunComparison
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Claims) != 1 || len(got.Claims[0].Points) != 1 || got.Claims[0].Points[0].Delta == nil || *got.Claims[0].Points[0].Delta != -2 {
		t.Fatalf("reach comparison = %+v", got.Claims)
	}
	if len(got.Collateral) != 1 || got.Collateral[0].DifferenceInEffects == nil || math.Abs(*got.Collateral[0].DifferenceInEffects-2) > 1e-9 {
		t.Fatalf("collateral comparison = %+v", got.Collateral)
	}
}

func TestCanonicalReplayWorkload_NormalizesGeneratedIDsAndPorts(t *testing.T) {
	trace := func(id, relay string) *ReplayTrace {
		events := []Event{{Kind: EventAct, Module: "post", Op: "create", Persona: "alice",
			Response: json.RawMessage(rawTestJSON(`{"note":{"id":"` + id + `"}}`))}}
		return &ReplayTrace{
			RelayURLs: []string{relay}, EntityIDs: replayEntityIDs(events),
			Turns: []ReplayTurn{{Turn: 1, Persona: "alice", Action: ScriptedAction{Module: "moderation", Op: "flag",
				Request: rawTestJSON(`{"postId":"` + id + `","relay":"` + relay + `"}`)}}},
		}
	}
	aTurns, _ := canonicalReplayWorkload(trace("aaaaaaaa", "ws://127.0.0.1:10001"))
	bTurns, _ := canonicalReplayWorkload(trace("bbbbbbbb", "ws://127.0.0.1:20002"))
	if !reflect.DeepEqual(aTurns, bTurns) {
		t.Fatalf("logical workloads differ after ID/port normalization:\n%+v\n%+v", aTurns, bTurns)
	}
}

func TestWriteReport_PreservesPriorOutputsAndProvenance(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureRunDir(dir); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{MaxTurns: 1, TurnInterval: time.Millisecond, Personas: []PersonaConfig{{Name: "alice"}}}
	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer ShutdownRun(world, log)
	driver.Run(context.Background())
	if err := WriteReport(context.Background(), world, cfg, dir); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteReport(context.Background(), world, cfg, dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(original) != string(after) {
		t.Fatal("regeneration overwrote report.md")
	}
	entries, err := filepath.Glob(filepath.Join(dir, "report-reregenerated-*.md"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("regenerated reports = %v, %v", entries, err)
	}
	provenance, err := os.ReadFile(filepath.Join(dir, "reports.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Split(strings.TrimSpace(string(provenance)), "\n")) != 2 {
		t.Fatalf("report provenance = %s", provenance)
	}
}
