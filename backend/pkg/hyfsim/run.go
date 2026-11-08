package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// RunConfig carries what a caller wants from one in-process run: where
// the run directory is, and the already-loaded config.
type RunConfig struct {
	Config *Config
	RunDir string
}

// PrepareRun boots a world and a driver for a fresh or resumed run.
//
// Fresh: identities are generated, seed follows are applied through
// the follow module ops (each persona's own engine ingests the follow
// list and the graph), a config copy is written as run.yaml, and the
// persona mnemonics are persisted into state.json so a later resume
// restores the same pubkeys.
//
// Resumed (state.json present): persona identities come from the
// checkpoint's mnemonics, the turn counter continues from the saved
// value, beat bookkeeping is rebuilt from the event log (a beat that
// already fired never fires again), and the run's started time stays
// the original start so beat offsets remain meaningful.
func PrepareRun(rc RunConfig) (*World, *Driver, *EventLog, error) {
	cfg := rc.Config
	var replay *ReplayTrace
	var err error
	if cfg.ReplayFrom != "" {
		cfg, replay, err = resolveReplayConfig(cfg)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	runDir := rc.RunDir

	// Config validation runs here as well as in LoadConfig: library
	// callers (tests, the MCP overseer) pass Config structs directly
	// and must hit the same cross-reference checks file configs do.
	if err := cfg.Validate(); err != nil {
		return nil, nil, nil, err
	}

	// The drift guard: every scripted op must exist in the real
	// registry's surface. Validated before any engine boots so a typo
	// in the config fails at load, not as a mid-run engine error.
	space, err := BuildActionSpace(moduleRegistered())
	if err != nil {
		return nil, nil, nil, fmt.Errorf("hyfsim: build action space: %w", err)
	}
	if err := space.ValidateScript(cfg); err != nil {
		return nil, nil, nil, err
	}
	// The harness itself names a few ops in code (beat posts, seed
	// follows, snapshot feed reads); they sit outside the scripted
	// config so the guard above does not cover them — check them the
	// same way so a registry rename fails at load here too, not as a
	// mid-run engine error.
	for _, op := range [][2]string{
		{"post", "create"}, // beat posts (driver.firePostBeat)
		{"follow", "add"},  // seed follows (seedFollows)
		{"post", "feed"},   // snapshot feed reads (writeSnapshot)
	} {
		if !space.Has(op[0], op[1]) {
			return nil, nil, nil, fmt.Errorf("hyfsim: harness-internal op %s.%s missing from the registry", op[0], op[1])
		}
	}

	// A resume restores identities from the checkpoint; wire the
	// mnemonics into the config copy before booting so newPersona
	// restores rather than generates.
	state, err := loadState(runDir)
	if err != nil {
		return nil, nil, nil, err
	}
	if state != nil {
		for _, ps := range state.Personas {
			if pc := cfg.Persona(ps.Name); pc != nil && pc.Mnemonic == "" {
				pc.Mnemonic = ps.Mnemonic
			}
		}
	}

	world, err := NewWorld(cfg, runDir)
	if err != nil {
		return nil, nil, nil, err
	}

	log, err := OpenEventLog(runDir)
	if err != nil {
		world.Shutdown()
		return nil, nil, nil, err
	}
	// The log is read once on a resume and serves both purposes below
	// (sequence rebuild and beat bookkeeping); a read failure is fatal
	// because an empty beat rebuild would silently re-fire every beat.
	var events []Event
	if state != nil {
		events, err = ReadEvents(runDir)
		if err != nil {
			_ = log.Close()
			world.Shutdown()
			return nil, nil, nil, err
		}
		log.replayInto(events)
	}

	driver := NewDriver(world, cfg, log, state)
	if replay != nil {
		if err := remapReplayRelayURLs(world, replay); err != nil {
			world.Shutdown()
			_ = log.Close()
			return nil, nil, nil, err
		}
		driver.SetReplay(replay)
	}
	if driver.virtualTime() {
		log.SetNowFunc(driver.now)
	}
	if err := applyExperimentControls(context.Background(), world, cfg, log); err != nil {
		world.Shutdown()
		_ = log.Close()
		return nil, nil, nil, err
	}
	// Logged once, fresh or resumed, before anything draws from rng():
	// a run worth replaying exactly needs its seed on record, not just
	// in Config.Seed when the operator remembered to set one.
	_ = log.Append(Event{Kind: EventRNGSeed,
		Detail: mustJSON(map[string]any{"seed": driver.RNGSeed(), "pinned": cfg.Seed != 0})})
	if cfg.LLM != nil {
		// Personas without a Script decide through the LLM (ticket 02);
		// scripted personas stay deterministic either way.
		driver.SetBrain(NewLLMBrain(NewLLMClient(*cfg.LLM), space))
	}

	if state == nil {
		// Fresh run: seed follows before turn one, then persist the
		// initial checkpoint (with mnemonics) and the config copy.
		if err := seedFollows(world, cfg, log); err != nil {
			_ = log.Close()
			world.Shutdown()
			return nil, nil, nil, err
		}
		if err := saveConfigCopy(runDir, cfg); err != nil {
			_ = log.Close()
			world.Shutdown()
			return nil, nil, nil, err
		}
		// Prime every persona's checkpoint slice (mnemonics included)
		// before the first turn so even a kill during turn one resumes
		// with identities intact.
		for _, p := range world.Personas() {
			_ = driver.personaState(p.Name)
		}
		_ = saveState(runDir, driver.state)
	} else {
		_ = log.Append(Event{Kind: EventResume, Turn: state.Turn,
			Detail: mustJSON(map[string]any{"resumedAt": time.Now().Format(time.RFC3339)})})
		// Rebuild beat bookkeeping from the log so a resumed run
		// never re-fires a beat — including beats whose start marker
		// landed but whose post did not (killed mid-beat).
		for _, e := range events {
			if e.Kind == EventBeat {
				var d struct {
					Beat string `json:"beat"`
				}
				if json.Unmarshal(e.Detail, &d) == nil && d.Beat != "" {
					driver.fired[d.Beat] = true
				}
			}
		}
	}

	mode := "fresh"
	if replay != nil {
		mode = "replay"
	}
	if state != nil {
		mode = "resume"
		if replay != nil {
			mode = "replay-resume"
		}
	}
	if err := RecordRunSegment(cfg, runDir, mode); err != nil {
		world.Shutdown()
		_ = log.Close()
		return nil, nil, nil, fmt.Errorf("hyfsim: record provenance: %w", err)
	}
	return world, driver, log, nil
}

// seedFollows applies the config's follow graph through each
// follower's own follow module — real ops on real engines, so the
// kind-3 editions, store rows, and graph edges all exist exactly as
// they would after a real follow.
func seedFollows(world *World, cfg *Config, log *EventLog) error {
	for _, edge := range cfg.SeedFollows {
		follower, followed := edge[0], edge[1]
		fp := world.Persona(follower)
		tp := world.Persona(followed)
		if fp == nil || tp == nil {
			return fmt.Errorf("hyfsim: seed follow %s -> %s: persona missing", follower, followed)
		}
		// On the relay fabric the follower's view learns the followed
		// author's home hub first (the stand-in for the NIP-65
		// introduction a real client would have received), so the pump
		// replan the follow.add fires plans onto it.
		fp.seedOutbox(tp)
		req := map[string]any{"pubkey": tp.Pubkey()}
		resp, err := fp.Act(context.Background(), "follow", "add", mustJSON(req))
		ev := Event{Kind: EventSeed, Persona: follower, Module: "follow", Op: "add",
			Request: mustJSON(req), Detail: mustJSON(map[string]string{"follows": followed})}
		if err != nil {
			ev.Err = err.Error()
			_ = log.Append(ev)
			return fmt.Errorf("hyfsim: seed follow %s -> %s: %w", follower, followed, err)
		}
		ev.Response = resp
		_ = log.Append(ev)
	}
	return nil
}

// ShutdownRun tears a prepared run down in order: log flush, engines,
// stores. The final checkpoint is already on disk (written before every
// turn), so nothing needs a save here.
func ShutdownRun(world *World, log *EventLog) {
	if log != nil {
		_ = log.Close()
	}
	if world != nil {
		world.Shutdown()
	}
}

// EnsureRunDir creates the run directory if absent.
func EnsureRunDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("hyfsim: create run dir: %w", err)
	}
	return nil
}
