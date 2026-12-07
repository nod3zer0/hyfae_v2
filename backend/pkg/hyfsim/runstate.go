package hyfsim

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
)

// runState is the durable checkpoint a resume reads: the global turn
// counter, the per-persona turn position and memory, and the persona
// identities. Written as state.json in the run directory, rewritten
// atomically (write-temp-fsync-rename) before each turn's actions, so
// a kill mid-run loses at most the in-flight turn (it is skipped on
// resume, never re-run), and never the run.
type runState struct {
	Turn     int64          `json:"turn"`
	Started  time.Time      `json:"started"`
	Personas []personaState `json:"personas"`

	// SteeredRates and SteeredStances carry the overseer's overrides
	// so they survive a kill-rebuild-resume (the config copy reloads
	// from run.yaml; without this every steer would revert on restart
	// while memory notes persisted — half a steer lost).
	SteeredRates   map[string]float64           `json:"steeredRates,omitempty"`
	SteeredStances map[string]map[string]string `json:"steeredStances,omitempty"`

	Forcing InterventionState `json:"forcing,omitempty"`

	Extra map[string]string `json:"extra,omitempty"`
}

// personaState is one persona's durable slice.
type personaState struct {
	Name       string   `json:"name"`
	Mnemonic   string   `json:"mnemonic"`
	TurnsDone  int      `json:"turnsDone"`
	Memory     []string `json:"memory"`
	LastAction string   `json:"lastAction"`
	Active     bool     `json:"active"`

	// Belief is phase 2's durable per-claim belief vector (Verenia
	// SPEC phase 2), nil/absent when the machinery is off. Persisted
	// so a resumed run continues the trajectory rather than restarting
	// it flat.
	Belief *beliefVector `json:"belief,omitempty"`
}

// statePath is the checkpoint file's location in a run dir.
func statePath(runDir string) string { return filepath.Join(runDir, "state.json") }

// saveState writes the checkpoint atomically (fsynced temp file,
// then rename).
func saveState(runDir string, st *runState) error {
	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("hyfsim: encode state: %w", err)
	}
	tmp := statePath(runDir) + ".tmp"
	if err := writeSynced(tmp, data); err != nil {
		return fmt.Errorf("hyfsim: write state: %w", err)
	}
	if err := os.Rename(tmp, statePath(runDir)); err != nil {
		return fmt.Errorf("hyfsim: commit state: %w", err)
	}
	return nil
}

// loadState reads the checkpoint (nil when the run is fresh).
func loadState(runDir string) (*runState, error) {
	data, err := os.ReadFile(statePath(runDir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("hyfsim: read state: %w", err)
	}
	var st runState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("hyfsim: parse state: %w", err)
	}
	return &st, nil
}

// saveConfigCopy persists the run's config (with any identities the
// harness filled in) as run.yaml — the record of what this run was,
// and the source of truth a resume loads. (The final counters live in
// state.json alongside it.)
func saveConfigCopy(runDir string, cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("hyfsim: encode run config: %w", err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "run.yaml"), data, 0o644); err != nil {
		return fmt.Errorf("hyfsim: write run config: %w", err)
	}
	return nil
}

// turnCounter is the run's global, atomically-advanced turn number.
type turnCounter struct {
	n atomic.Int64
}

func (t *turnCounter) next() int64 { return t.n.Add(1) }
func (t *turnCounter) load() int64 { return t.n.Load() }
func (t *turnCounter) set(v int64) { t.n.Store(v) }
