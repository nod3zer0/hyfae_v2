package hyfsim

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// ReplayTurn is the final workload decision dispatched for one global turn.
// Request already contains harness resolutions/coercions; replay never asks an
// LLM to rediscover names, IDs or article revisions.
type ReplayTurn struct {
	Turn    int64          `json:"turn"`
	Persona string         `json:"persona"`
	Action  ScriptedAction `json:"action"`
}

// ReplayBeat fixes a scenario injection to the global turn boundary at which
// it fired in the source run rather than to provider-dependent wall time.
type ReplayBeat struct {
	Turn int64 `json:"turn"`
	Beat Beat  `json:"beat"`
}

// ReplayTrace is a self-contained workload and identity manifest.
type ReplayTrace struct {
	Version   int               `json:"version"`
	Config    Config            `json:"config"`
	RelayURLs []string          `json:"relayUrls,omitempty"`
	EntityIDs map[string]string `json:"entityIds,omitempty"` // runtime ID -> per-creator ordinal
	Turns     []ReplayTurn      `json:"turns"`
	Beats     []ReplayBeat      `json:"beats"`
}

// BuildReplayTrace derives the deterministic workload recorded by an existing
// run. It intentionally selects final think entries, not raw LLM responses.
func BuildReplayTrace(runDir string) (*ReplayTrace, error) {
	events, err := ReadEvents(runDir)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadConfig(filepath.Join(runDir, "run.yaml"))
	if err != nil {
		return nil, err
	}
	state, err := loadState(runDir)
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, fmt.Errorf("hyfsim: %s has no checkpoint; cannot replay identities", runDir)
	}
	mnemonics := map[string]string{}
	for _, p := range state.Personas {
		mnemonics[p.Name] = p.Mnemonic
	}
	for i := range cfg.Personas {
		cfg.Personas[i].Mnemonic = mnemonics[cfg.Personas[i].Name]
		if cfg.Personas[i].Mnemonic == "" {
			return nil, fmt.Errorf("hyfsim: replay identity for %s missing", cfg.Personas[i].Name)
		}
		cfg.Personas[i].Script = nil
	}
	beats := map[string]Beat{}
	for _, b := range cfg.Beats {
		beats[b.ID] = b
	}
	configCopy := *cfg
	configCopy.LLM = nil
	configCopy.Clock = ClockVirtual
	configCopy.ReplayFrom = ""
	trace := &ReplayTrace{Version: ReplayTraceVersion, Config: configCopy, Turns: []ReplayTurn{}, Beats: []ReplayBeat{}}
	if cfg.relayMode() {
		metrics, err := readMetrics(runDir)
		if err != nil {
			return nil, fmt.Errorf("hyfsim: relay replay requires a written relay report: %w", err)
		}
		if metrics.Relay == nil || len(metrics.Relay.Hubs) == 0 {
			return nil, fmt.Errorf("hyfsim: relay replay has no measured hub topology")
		}
		for _, hub := range metrics.Relay.Hubs {
			trace.RelayURLs = append(trace.RelayURLs, hub.URL)
		}
		if len(trace.RelayURLs) != cfg.relayCount() {
			return nil, fmt.Errorf("hyfsim: relay replay has %d hub URLs, want %d", len(trace.RelayURLs), cfg.relayCount())
		}
	}
	decisions := map[int64]Event{}
	for _, e := range events {
		switch e.Kind {
		case EventThink:
			if e.Op != "" {
				// Reshaping/dedup entries precede the final decision for the
				// same turn. Only the final dispatched shape is the workload.
				decisions[e.Turn] = e
			}
		case EventBeat:
			var detail struct {
				Beat    string `json:"beat"`
				Started bool   `json:"started"`
			}
			if json.Unmarshal(e.Detail, &detail) != nil || !detail.Started {
				continue
			}
			b, ok := beats[detail.Beat]
			if !ok {
				return nil, fmt.Errorf("hyfsim: replay beat %q is not in run.yaml (runtime injections require an explicit scenario export)", detail.Beat)
			}
			trace.Beats = append(trace.Beats, ReplayBeat{Turn: e.Turn, Beat: b})
		}
	}
	trace.EntityIDs = replayEntityIDs(events)
	if len(decisions) == 0 {
		return nil, fmt.Errorf("hyfsim: %s contains no dispatch decisions to replay", runDir)
	}
	for turn, e := range decisions {
		trace.Turns = append(trace.Turns, ReplayTurn{Turn: turn, Persona: e.Persona,
			Action: ScriptedAction{Module: e.Module, Op: e.Op, Request: RawJSON(e.Request)}})
	}
	sort.SliceStable(trace.Turns, func(i, j int) bool { return trace.Turns[i].Turn < trace.Turns[j].Turn })
	sort.SliceStable(trace.Beats, func(i, j int) bool { return trace.Beats[i].Turn < trace.Beats[j].Turn })
	seen := map[int64]bool{}
	for _, t := range trace.Turns {
		if t.Persona == "" || trace.Config.Persona(t.Persona) == nil {
			return nil, fmt.Errorf("hyfsim: trace turn %d names unknown persona %q", t.Turn, t.Persona)
		}
		if seen[t.Turn] {
			return nil, fmt.Errorf("hyfsim: multiple final decisions for turn %d", t.Turn)
		}
		seen[t.Turn] = true
	}
	return trace, nil
}

// SaveReplayTrace writes a portable workload manifest.
func SaveReplayTrace(runDir string, trace *ReplayTrace) error {
	data, err := json.MarshalIndent(trace, "", "  ")
	if err != nil {
		return err
	}
	return writeSynced(filepath.Join(runDir, "trace.json"), data)
}

// WriteReplayTrace creates the run's replay manifest beside its other records.
func WriteReplayTrace(runDir string) error {
	trace, err := BuildReplayTrace(runDir)
	if err != nil {
		return err
	}
	return SaveReplayTrace(runDir, trace)
}

// LoadReplayTrace parses either trace.json itself or a directory containing it.
func LoadReplayTrace(path string) (*ReplayTrace, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("hyfsim: replay trace: %w", err)
	}
	if st.IsDir() {
		path = filepath.Join(path, "trace.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("hyfsim: read replay trace: %w", err)
	}
	var trace ReplayTrace
	if err := json.Unmarshal(data, &trace); err != nil {
		return nil, fmt.Errorf("hyfsim: parse replay trace: %w", err)
	}
	if trace.Version != ReplayTraceVersion {
		return nil, fmt.Errorf("hyfsim: replay trace version %d, want %d", trace.Version, ReplayTraceVersion)
	}
	validationConfig := trace.Config
	validationConfig.ReplayFrom = "loaded-trace"
	if err := validationConfig.Validate(); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	for _, turn := range trace.Turns {
		if seen[turn.Turn] || turn.Persona == "" || trace.Config.Persona(turn.Persona) == nil {
			return nil, fmt.Errorf("hyfsim: invalid or duplicate replay turn %d (%s)", turn.Turn, turn.Persona)
		}
		seen[turn.Turn] = true
	}
	return &trace, nil
}

// resolveReplayConfig uses the trace as the workload and the supplied config
// solely as explicit experiment overrides. An override can be a few YAML keys;
// it need not repeat the cast or scenario.
func resolveReplayConfig(overrides *Config) (*Config, *ReplayTrace, error) {
	trace, err := LoadReplayTrace(overrides.ReplayFrom)
	if err != nil {
		return nil, nil, err
	}
	if overrides.LLM != nil {
		return nil, nil, fmt.Errorf("hyfsim: replay replays stored actions and does not use llm")
	}
	cfg := trace.Config
	cfg.ReplayFrom = overrides.ReplayFrom
	cfg.Clock = ClockVirtual
	if overrides.MaxTurns > 0 {
		cfg.MaxTurns = overrides.MaxTurns
	}
	if overrides.SnapshotEvery > 0 {
		cfg.SnapshotEvery = overrides.SnapshotEvery
	}
	if overrides.TurnInterval > 0 {
		cfg.TurnInterval = overrides.TurnInterval
	}
	if overrides.Seed != 0 {
		cfg.Seed = overrides.Seed
	}
	if overrides.Controls.ModerationEffects != nil {
		cfg.Controls.ModerationEffects = overrides.Controls.ModerationEffects
	}
	if overrides.Net != "" {
		cfg.Net = overrides.Net
		cfg.Relays = overrides.Relays
		cfg.RelayPins = overrides.RelayPins
		cfg.BackfillSweep = overrides.BackfillSweep
		cfg.NoBackfill = overrides.NoBackfill
	}
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	return &cfg, trace, nil
}
