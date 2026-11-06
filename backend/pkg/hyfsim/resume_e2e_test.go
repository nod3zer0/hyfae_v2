package hyfsim_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestOverseer_KillRebuildResume is ticket 03's acceptance 5: the
// overseer's fix-then-restart loop, end to end across a real process
// boundary. A subprocess runs the real CLI; it is SIGKILLed mid-run
// (no graceful shutdown — the checkpoint's durability is the whole
// point); the run is then resumed in-process and must continue from
// the checkpoint with no turn executed twice, no beat re-fired, and
// persona identities and per-persona progress intact.
func TestOverseer_KillRebuildResume(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and SIGKILLs the CLI binary")
	}

	// The rebuild step of the loop: compile the CLI fresh. (In the
	// real loop the overseer edits code first; here the same binary
	// stands in for the rebuilt one.)
	bin := filepath.Join(t.TempDir(), "hyfsim")
	build := exec.Command("go", "build", "-tags", "sqlite_fts5", "-o", bin, "./cmd/hyfsim")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}

	runDir := tempRunDir(t)
	cfg := scenarioConfig(t)
	cfg.MaxTurns = 100000 // unbounded in practice; the test kills it
	cfg.TurnInterval = 30 * time.Millisecond
	cfgPath := filepath.Join(t.TempDir(), "kill-e2e.yaml")
	data, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	if err := os.WriteFile(cfgPath, data, 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	proc := exec.Command(bin, "run", cfgPath, "--rundir", runDir)
	procOutput := &strings.Builder{}
	proc.Stdout = procOutput
	proc.Stderr = procOutput
	if err := proc.Start(); err != nil {
		t.Fatalf("start subprocess: %v", err)
	}
	defer func() {
		if proc.ProcessState == nil {
			_ = proc.Process.Kill()
			_ = proc.Wait()
		}
		t.Logf("hyfsim subprocess output:\n%s", procOutput)
	}()

	// Let the run get a few turns in, then kill it without warning.
	waitFor(t, "turns before the kill", func() bool {
		return stateTurn(t, runDir) >= 4
	})
	if err := proc.Process.Kill(); err != nil {
		t.Fatalf("kill subprocess: %v", err)
	}
	_ = proc.Wait()

	pre := readRunState(t, runDir)
	if pre.Turn < 4 {
		t.Fatalf("pre-kill turn = %d, want at least 4", pre.Turn)
	}

	// Resume exactly as the overseer would: the run directory's own
	// config copy, a turn budget a little past the checkpoint, run to
	// completion.
	cfg2, err := hyfsim.LoadConfig(filepath.Join(runDir, "run.yaml"))
	if err != nil {
		t.Fatalf("load run.yaml: %v", err)
	}
	cfg2.MaxTurns = int(pre.Turn) + 6
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg2, RunDir: runDir})
	if err != nil {
		t.Fatalf("resume PrepareRun: %v", err)
	}
	// The resumed world carries the same identities the killed process
	// booted (mnemonics from the checkpoint, not fresh keys).
	for _, p := range world.Personas() {
		if p.Pubkey() == "" {
			t.Fatalf("persona %s has no pubkey after resume", p.Name)
		}
	}
	turns := driver.Run(context.Background())
	if turns < int64(cfg2.MaxTurns) {
		t.Fatalf("resumed run stopped at %d turns, want >= %d", turns, cfg2.MaxTurns)
	}
	hyfsim.ShutdownRun(world, log)

	post := readRunState(t, runDir)
	if post.Turn != int64(cfg2.MaxTurns) {
		t.Fatalf("post-resume turn = %d, want %d", post.Turn, cfg2.MaxTurns)
	}

	// No turn executed twice: every (persona, turn) act pair is
	// unique across the whole log, including across the kill.
	seen := map[string]bool{}
	for _, e := range readEvents(t, runDir) {
		if e.Kind != hyfsim.EventAct && e.Kind != hyfsim.EventThink {
			continue
		}
		key := e.Persona + "@" + strconv.FormatInt(e.Turn, 10)
		if seen[key] {
			t.Fatalf("turn %d executed twice for %s — the checkpoint contract broke", e.Turn, e.Persona)
		}
		seen[key] = true
	}

	// No beat re-fired: each config beat's post/create lands exactly
	// once in the log.
	beatPosts := map[string]int{}
	for _, e := range readEvents(t, runDir) {
		if e.Kind != hyfsim.EventBeat || e.Module != "post" {
			continue
		}
		var d struct {
			Beat string `json:"beat"`
		}
		if json.Unmarshal(e.Detail, &d) == nil {
			beatPosts[d.Beat]++
		}
	}
	for _, b := range cfg.Beats {
		if beatPosts[b.ID] != 1 {
			t.Errorf("beat %q fired %d times, want exactly 1", b.ID, beatPosts[b.ID])
		}
	}

	// Per-persona progress survived: nobody's TurnsDone went backwards
	// across the kill + resume.
	for name, done := range post.PersonasDone {
		if preDone, ok := pre.PersonasDone[name]; ok && done < preDone {
			t.Errorf("persona %s TurnsDone went backwards across resume: %d -> %d", name, preDone, done)
		}
	}

	// And the mnemonics (identities) are unchanged by the resume.
	if len(pre.Mnemonics) != len(post.Mnemonics) {
		t.Fatalf("persona count changed across resume: %d -> %d", len(pre.Mnemonics), len(post.Mnemonics))
	}
	for name, mn := range pre.Mnemonics {
		if post.Mnemonics[name] != mn {
			t.Errorf("persona %s mnemonic changed across resume", name)
		}
	}
}

// stateSnapshot is the checkpoint read as raw JSON (runState is
// unexported; the on-disk contract is what the test cares about).
type runStateSnap struct {
	Turn           int64
	Mnemonics      map[string]string
	PersonasDone   map[string]int
	SteeredRates   map[string]float64
	SteeredStances map[string]map[string]string
}

func readRunState(t *testing.T, runDir string) runStateSnap {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(runDir, "state.json"))
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	var raw struct {
		Turn           int64                        `json:"turn"`
		SteeredRates   map[string]float64           `json:"steeredRates"`
		SteeredStances map[string]map[string]string `json:"steeredStances"`
		Personas       []struct {
			Name      string `json:"name"`
			Mnemonic  string `json:"mnemonic"`
			TurnsDone int    `json:"turnsDone"`
		} `json:"personas"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse state.json: %v", err)
	}
	s := runStateSnap{Turn: raw.Turn, Mnemonics: map[string]string{}, PersonasDone: map[string]int{},
		SteeredRates: raw.SteeredRates, SteeredStances: raw.SteeredStances}
	for _, p := range raw.Personas {
		s.Mnemonics[p.Name] = p.Mnemonic
		s.PersonasDone[p.Name] = p.TurnsDone
	}
	return s
}

// stateTurn is the polling variant of readRunState: a missing
// state.json (the subprocess is still booting its engines) reads as
// turn 0, not a failure.
func stateTurn(t *testing.T, runDir string) int64 {
	t.Helper()
	if _, err := os.Stat(filepath.Join(runDir, "state.json")); err != nil {
		return 0
	}
	return readRunState(t, runDir).Turn
}
