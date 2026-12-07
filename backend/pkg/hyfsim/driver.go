package hyfsim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Driver runs the simulation loop: it schedules persona turns (staggered
// by activity rate and quiet hours), fires scenario beats at their
// scheduled offsets, checkpoints state before every turn, and records
// everything into the event log. Ticket 01's decision half is the
// persona's Script (deterministic); ticket 02 replaces the brain with an
// LLM call without touching anything here but decide().
type Driver struct {
	ownRecent map[string][]string
	world     *World
	cfg       *Config
	log       *EventLog
	state     *runState
	turns     turnCounter

	// started is the run's wall-clock start (recovered on resume so
	// beat offsets stay meaningful across an interrupted run).
	started time.Time

	// dormant tracks personas not yet activated by a beat (the troll
	// cluster). Seeded from PersonaConfig.Dormant on a fresh run and
	// from the checkpoint's Active flags on resume; empty means all
	// active.
	dormant map[string]bool

	// fired tracks beats that already ran (resume never re-fires).
	fired map[string]bool

	// brain is the decision half — nil means scripted decisions
	// (ticket 01). Ticket 02's LLM client implements Brain and is
	// injected here.
	brain Brain

	replay      *ReplayTrace
	replayTurns map[int64]ReplayTurn

	// stateMu guards d.state and its on-disk writes: with a brain
	// wired, persona turns run concurrently (see runLoop) and every
	// checkpoint rewrites the whole state file. Uncontended in
	// scripted runs, which stay sequential.
	stateMu sync.Mutex

	// The overseer's control surface (ticket 03). Everything the MCP
	// server touches funnels through channels drained by the run
	// goroutine itself, so cfg mutations and persona-memory writes
	// never race the loop; pause/resume is a flag plus a broadcast
	// channel the loop blocks on between sweeps.
	ctlMu    sync.Mutex
	paused   bool
	resumeCh chan struct{}
	injectCh chan Beat
	steerCh  chan Steer

	// injectIDs tracks beat IDs queued but not yet fired, so two
	// rapid injections of the same ID cannot both pass the collision
	// check in InjectBeat (fired only learns the ID at fire time).
	// Guarded by stateMu; entries never retire (fired never forgets
	// either).
	injectIDs map[string]bool

	// forcingMu guards post-cadence clocks, flag dedup, both vote dedups
	// and repost dedup. All are copied into state.json at each checkpoint,
	// so an uninterrupted leg and a resumed leg make the same future
	// intervention decisions from the same history.
	forcingMu       sync.Mutex
	lastPost        map[string]int64
	lastPostPersona map[string]int
	// repostSeenByPersona tracks the repost count each persona last saw
	// per post — the belief update's reposts_seen delta source (phase 2).
	repostSeenByPersona map[string]int
	flagged             map[string]bool
	voted               map[string]bool
	reposted            map[string]bool

	rngOnce sync.Once
	rngRef  *rand.Rand
	rngSeed int64
}

// Steer is one overseer adjustment to a persona: an activity-rate
// override, stance overrides on contested topics ("emphasis"), and/or
// a memory note that lands in the persona's prompt memory ("you've
// been arguing a lot; ease off"). Activity rates and stances are
// persisted in the checkpoint so they survive the overseer's own
// kill-rebuild-resume loop; memory notes ride the persona's memory,
// which the checkpoint already carries.
type Steer struct {
	Persona      string
	ActivityRate *float64
	Stances      map[string]string
	MemoryNote   string
}

// SetBrain injects the decision brain (LLM in ticket 02; nil keeps
// the scripted path).
func (d *Driver) SetBrain(b Brain) { d.brain = b }

// NewDriver wires a driver over a booted world. state may be nil (fresh
// run); a resumed run passes the loaded checkpoint so the turn counter,
// persona memories, and beat bookkeeping continue rather than restart.
func NewDriver(world *World, cfg *Config, log *EventLog, state *runState) *Driver {
	d := &Driver{
		world:               world,
		cfg:                 cfg,
		log:                 log,
		fired:               map[string]bool{},
		dormant:             map[string]bool{},
		resumeCh:            make(chan struct{}),
		injectCh:            make(chan Beat, 16),
		steerCh:             make(chan Steer, 16),
		injectIDs:           map[string]bool{},
		lastPost:            map[string]int64{},
		lastPostPersona:     map[string]int{},
		repostSeenByPersona: map[string]int{},
		ownRecent:           map[string][]string{},
		flagged:             map[string]bool{},
		voted:               map[string]bool{},
		reposted:            map[string]bool{},
	}
	if state != nil {
		d.state = state
		d.turns.set(state.Turn)
		d.started = state.Started
		d.restoreInterventions(state.Forcing)
		// Steered activity rates and stances persist across the
		// overseer's restarts: reapply them to the config copy the
		// scheduler reads (a steer that only lived in memory would
		// silently revert on every kill-rebuild-resume).
		for name, r := range state.SteeredRates {
			if pc := cfg.Persona(name); pc != nil {
				pc.ActivityRate = r
			}
		}
		for name, stances := range state.SteeredStances {
			if pc := cfg.Persona(name); pc != nil && len(stances) > 0 {
				if pc.Stances == nil {
					pc.Stances = map[string]string{}
				}
				for topic, stance := range stances {
					pc.Stances[topic] = stance
				}
			}
		}
		for _, ps := range state.Personas {
			if !ps.Active {
				d.dormant[ps.Name] = true
			}
			if p := world.Persona(ps.Name); p != nil {
				p.memory = ps.Memory
				p.lastAction = ps.LastAction
				if ps.Belief != nil && p.belief != nil {
					*p.belief = *ps.Belief
				}
			}
		}
	} else {
		d.started = time.Now()
		d.state = &runState{Started: d.started}
		for _, pc := range cfg.Personas {
			if pc.Dormant {
				d.dormant[pc.Name] = true
			}
		}
	}
	return d
}

// Started is the run's start time (beat offsets are relative to it).
func (d *Driver) Started() time.Time { return d.started }

// Config returns the effective workload and overrides used by Run and must
// also be used by final reporting. In replay it differs from the small
// user-supplied override file.
func (d *Driver) Config() *Config { return d.cfg }

// Run drives the loop until ctx is cancelled, the duration elapses, or
// the turn budget is spent. It returns the total turns executed this
// process (a resumed run's counter includes the prior legs).
func (d *Driver) Run(ctx context.Context) int64 {
	var turns int64
	switch {
	case d.replay != nil:
		turns = d.runReplay(ctx)
	case d.cfg.Clock == ClockVirtual:
		turns = d.runVirtual(ctx)
	default:
		turns = d.runLoop(ctx)
	}
	// The per-turn checkpoint precedes each turn's actions, so the
	// final turn's memory/lastAction are still RAM-only here — persist
	// them once on the way out.
	d.stateMu.Lock()
	d.captureInterventionsLocked()
	finalStateErr := saveState(d.world.RunDir(), d.state)
	d.stateMu.Unlock()
	if finalStateErr != nil {
		_ = d.log.Append(Event{Kind: EventError,
			Detail: mustJSON("final state write failed: " + finalStateErr.Error())})
	}
	// A final snapshot whatever the exit reason: the budget exit
	// returns from inside the sweep loop and would otherwise skip the
	// trailing snapshot — leaving the report's last data point
	// predating every late beat. The fresh context keeps the snapshot
	// working after a cancellation (SIGINT): observation reads are
	// quick and read-only.
	snapCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := d.writeSnapshot(snapCtx); err != nil {
		_ = d.log.Append(Event{Kind: EventError, Detail: mustJSON(err.Error())})
	}
	return turns
}

// pacing resolves the run's scheduling knobs with their defaults —
// the loop and the status read must agree on what an unset value
// means.
func (d *Driver) pacing() (interval time.Duration, snapshotEvery int) {
	interval = d.cfg.TurnInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	snapshotEvery = d.cfg.SnapshotEvery
	if snapshotEvery <= 0 {
		snapshotEvery = 50
	}
	return interval, snapshotEvery
}

func (d *Driver) runLoop(ctx context.Context) int64 {
	interval, snapshotEvery := d.pacing()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var snapshotsAt int64
	for {
		if err := ctx.Err(); err != nil {
			return d.turns.load()
		}
		if d.cfg.Duration > 0 && time.Since(d.started) > d.cfg.Duration {
			return d.turns.load()
		}
		if d.cfg.MaxTurns > 0 && d.turns.load() >= int64(d.cfg.MaxTurns) {
			return d.turns.load()
		}

		// The overseer's pause: block between sweeps (turns already
		// in flight finish; no new ones start) until resume_run.
		if d.Paused() {
			select {
			case <-d.resumeSignal():
			case <-ctx.Done():
				return d.turns.load()
			}
			continue
		}
		d.applySteers()
		d.fireBeats(ctx)

		// One scheduling sweep: offer every active, awake persona a
		// turn, in a shuffled order so no persona is structurally
		// first. ActivityRate < 1 probabilistically skips a sweep;
		// > 1 gives extra turns (capped at 3 per sweep so a single
		// persona cannot starve the others).
		targets := d.sweepTargets()
		if d.brain != nil {
			// LLM runs sweep personas concurrently: a turn's latency
			// is one API round trip, and serializing ~20 personas per
			// sweep would gate the overnight run on their sum — the
			// run was designed around CERIT's 4-concurrent-request
			// limit, not 1. The client's semaphore is the request
			// bound; this only bounds goroutines by cast size.
			if d.runTargets(ctx, targets) {
				return d.turns.load()
			}
		} else {
			// Scripted runs stay sequential: no model in the loop, no
			// interleaving — the harness is deterministic.
			for _, t := range targets {
				for i := 0; i < t.times; i++ {
					if stop := d.runTurn(ctx, t.p); stop {
						return d.turns.load()
					}
					if d.cfg.MaxTurns > 0 && d.turns.load() >= int64(d.cfg.MaxTurns) {
						return d.turns.load()
					}
				}
			}
		}

		if d.turns.load() >= snapshotsAt+int64(snapshotEvery) {
			snapshotsAt = d.turns.load()
			if err := d.writeSnapshot(ctx); err != nil {
				_ = d.log.Append(Event{Kind: EventError, Detail: mustJSON(err.Error())})
			} else if err := d.log.Sync(); err != nil {
				_ = d.log.Append(Event{Kind: EventError, Detail: mustJSON(err.Error())})
			}
			// Phase 2 (Verenia SPEC §2): the deterministic belief update
			// runs after each snapshot — the exposure windows accumulated
			// since the last snapshot fold into the belief vector, the
			// ratchet fires at its threshold, and every claim's author
			// trust is read once (W9's bounded read). No-op when the
			// machinery is off (Config.Beliefs nil).
			d.stepBeliefs(ctx)
		}

		select {
		case <-ctx.Done():
			return d.turns.load()
		case <-ticker.C:
		}
	}
}

// sweepTarget is one persona's slice of this sweep: the persona and how
// many turns the activity rate grants it.
type sweepTarget struct {
	p     *Persona
	times int
}

// sweepTargets applies the scheduling rules (dormant, quiet hours,
// activity rate) to a shuffled persona order and returns who acts this
// sweep and how often.
func (d *Driver) sweepTargets() []sweepTarget {
	var targets []sweepTarget
	for _, p := range d.sweepOrder() {
		if d.dormant[p.Name] || !d.awake(p.Name) {
			continue
		}
		rate := d.cfg.Persona(p.Name).ActivityRate
		if rate <= 0 {
			rate = 1
		}
		times := 1
		if rate < 1 {
			if d.rng().Float64() > rate {
				continue
			}
		} else if rate > 1 {
			times = min(int(rate), 3)
		}
		targets = append(targets, sweepTarget{p: p, times: times})
	}
	return targets
}

// defaultTurnTimeout is the per-turn deadline used when
// Config.TurnTimeout is zero. The honest worst turn — both brain
// attempts, each with the LLM client's full retry budget and backoffs,
// at the client's 60 s request timeout — is ≈ 6.5 minutes; 10 minutes
// only ever fires on a genuinely-dead wait (relay-robustness ticket 05,
// the run-2 wedge: stalled endpoint streams parked both semaphore
// holders and runTargets' unbounded Wait froze the whole run).
const defaultTurnTimeout = 10 * time.Minute

// turnTimeout resolves the per-turn deadline (Config.TurnTimeout, or
// defaultTurnTimeout when unset).
func (d *Driver) turnTimeout() time.Duration {
	if d.cfg.TurnTimeout > 0 {
		return d.cfg.TurnTimeout
	}
	return defaultTurnTimeout
}

// runTargets runs one sweep's persona turns concurrently, one goroutine
// per target (each target's turns stay sequential within its
// goroutine). Shared state is safe: the turn counter and event log are
// concurrency-safe by construction, per-persona state is touched only by
// its own goroutine, and the checkpoint (the one whole-state rewrite)
// is mutex-guarded. Returns true when the run must stop.
//
// Every turn runs under its own deadline (ticket 05): a turn that
// outlives the budget cannot hold the sweep — let alone the run — open.
// The deadline propagates into the brain's HTTP calls and the LLM
// semaphore acquire (both already ctx-honoring), so a wedged transport
// surfaces as a failed attempt, the brain's retry-then-idle contract
// takes the scripted idle path, and the census gets a turn-timeout
// event naming the cut.
func (d *Driver) runTargets(ctx context.Context, targets []sweepTarget) bool {
	var wg sync.WaitGroup
	var stop atomic.Bool
	for _, t := range targets {
		wg.Add(1)
		go func(t sweepTarget) {
			defer wg.Done()
			for i := 0; i < t.times; i++ {
				tctx, cancel := context.WithTimeout(ctx, d.turnTimeout())
				stopped := d.runTurn(tctx, t.p)
				// A deadline-cut turn returns stopped as well: runTurn
				// reads cancellation on its own ctx as "the run is
				// over" (the idle path returns ctx.Err() != nil), and
				// the turn's deadline is not the run's. So a fired
				// deadline — with the run itself still live — is
				// recorded as a turn-timeout (a census-visible cut,
				// distinct from a chosen idle) and the stop suppressed;
				// only a live-run cancellation or the turn budget may
				// end the run from in here.
				if ctx.Err() == nil && errors.Is(tctx.Err(), context.DeadlineExceeded) {
					_ = d.log.Append(Event{Kind: EventTurnTimeout, Turn: d.turns.load(), Persona: t.p.Name,
						Detail: mustJSON(map[string]any{"timeout": d.turnTimeout().String()})})
					stopped = false
				}
				cancel()
				if stopped {
					stop.Store(true)
					return
				}
				if d.cfg.MaxTurns > 0 && d.turns.load() >= int64(d.cfg.MaxTurns) {
					stop.Store(true)
					return
				}
			}
		}(t)
	}
	wg.Wait()
	return stop.Load()
}

// runTurn executes one persona turn: checkpoint, decide, act, record.
// The checkpoint lands BEFORE the turn's actions — a kill mid-turn
// loses that turn (it never re-runs), which is the cheaper side of the
// contract given post.create is not idempotent: a re-run turn would
// duplicate its posts. Returns true when the run must stop (context
// cancelled or turn budget hit).
func (d *Driver) runTurn(ctx context.Context, p *Persona) bool {
	turn := d.turns.next()
	if d.cfg.MaxTurns > 0 && turn > int64(d.cfg.MaxTurns) {
		return true
	}
	_ = d.log.Append(Event{Kind: EventTurn, Turn: turn, Persona: p.Name})
	d.checkpoint(turn, p)

	// The audience-class LLM-call economy (Verenia phase 2, owner note):
	// LlmEvery > 1 idles the persona's off-cadence turns without an LLM
	// call — engine-side reads still run (the snapshot measurement, the
	// belief exposure), the model is simply not consulted. Zero/one
	// means every turn, the featured cast's unchanged behavior.
	if n := d.cfg.Persona(p.Name).LlmEvery; n > 1 && d.brain != nil && d.replay == nil &&
		len(d.cfg.Persona(p.Name).Script) == 0 {
		if done := d.personaTurnsDone(p.Name); done > 0 && done%n != 0 {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name, Op: "idle",
				Detail: mustJSON(map[string]any{"harness": "llm-economy"})})
			p.Remember("idled (rest turn)")
			p.SetLastAction("idled")
			return ctx.Err() != nil
		}
	}

	// W8 (Verenia SPEC phase 2 §3): every ReflectEvery turns a
	// persona's action turn becomes a reflection turn — the output is
	// free text, appended to memory, logged with the reflection marker.
	// The machinery is off (plain action turn) when Config.Beliefs is
	// nil or ReflectEvery is unset. The persona's own turn count drives
	// the cadence, not the global counter.
	if d.cfg.Beliefs != nil && d.cfg.Beliefs.ReflectEvery > 0 && d.brain != nil && d.replay == nil &&
		len(d.cfg.Persona(p.Name).Script) == 0 {
		done := d.personaTurnsDone(p.Name)
		if done > 0 && done%d.cfg.Beliefs.ReflectEvery == 0 {
			if text := d.brainReflect(ctx, p); text != "" {
				p.Remember("after reflection, you noted: " + text)
				p.SetLastAction("reflected")
				_ = d.log.Append(Event{Kind: EventBelief, Turn: turn, Persona: p.Name,
					Detail: mustJSON(map[string]any{"reflection": text, "belief": p.belief.Belief})})
			}
			return ctx.Err() != nil
		}
	}

	// Decide. A persona with a Script answers from it (deterministic,
	// ticket 01); a persona without one asks the brain when one is
	// wired (ticket 02's LLM), else idles. Either way the decision is
	// advisory — the driver owns dispatch.
	var action ScriptedAction
	if d.replay != nil {
		var replayErr error
		action, replayErr = d.replayAction(turn, p)
		if replayErr != nil {
			_ = d.log.Append(Event{Kind: EventError, Turn: turn, Persona: p.Name, Detail: mustJSON(replayErr.Error())})
			return true
		}
	} else {
		switch {
		case len(d.cfg.Persona(p.Name).Script) > 0:
			action = d.scriptedDecide(p)
		case d.brain != nil:
			action = d.brain.Decide(ctx, p, d)
		default:
			action = ScriptedAction{Op: "idle"}
		}
	}

	// Harness reshaping (forcing.go), applied to scripted and model
	// actions alike: a valid scripted request passes coercion
	// byte-identical, and the only scripted action this ever touches is
	// the duplicate flag the dedup exists to catch. Order matters:
	// coercion first, so the dedup key is computed on the exact bytes
	// that will be dispatched and recorded. A repeat flag of an
	// already-flagged post idles the turn (logged, so the audit trail
	// still shows the attempt); a persona that owes a post gets its
	// content-bearing action reshaped into post.create (also marked).
	if d.replay == nil && action.Module != "" && action.Op != "idle" {
		beforeCoercion := append(json.RawMessage(nil), action.Request...)
		action.Request = RawJSON(coerceRequest(action.Module, action.Op, json.RawMessage(action.Request)))
		if string(beforeCoercion) != string(action.Request) {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
				Module: action.Module, Op: action.Op, Request: beforeCoercion,
				Detail: mustJSON(map[string]any{"harness": "coerce-request"})})
		}
		// A moderation.vote names its labeler by pubkey while the model
		// only ever sees names (the feed and the flag markers render
		// them); resolve before dedup and dispatch so both see the
		// exact bytes (forcing.go).
		action.Request = RawJSON(d.resolveVoteLabeler(action.Module, action.Op, json.RawMessage(action.Request)))
		// Scripted scenarios name what only the run itself can know:
		// the post an earlier turn created ("@by:art", "@by:art#2"), the
		// persona a probe reads ("@pk:art"). Resolved before dedup and
		// dispatch so both see the exact bytes (forcing.go); values
		// without a placeholder pass through byte-identical.
		action.Request = RawJSON(d.resolveScenarioRefs(json.RawMessage(action.Request)))
		// Scripted scenarios reference the posts their own earlier turns
		// created (@by:name#N) and the personas whose trust they probe
		// (@pk:name) — the op-specific resolvers cover only the model's
		// fields. Same contract: before dedup and dispatch, so both see
		// the exact bytes (forcing.go).
		action.Request = RawJSON(d.resolveScenarioRefs(json.RawMessage(action.Request)))
		// post.attachContext gets the same by-name resolution: the
		// model may attach another checker's article by author and
		// dTag, and a carried revision id is ground truth over
		// mismatched names. (The wiki/community op resolvers —
		// resolveCheckFields, resolveForkFields, resolveMergeFields,
		// resolveEndorseVerdict — retired with their modules.)
		action.Request = RawJSON(d.resolveAttachFields(ctx, p, action.Module, action.Op, json.RawMessage(action.Request)))
		if d.alreadyFlagged(p, action.Module, action.Op, json.RawMessage(action.Request)) {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
				Module: action.Module, Op: action.Op, Request: json.RawMessage(action.Request),
				Detail: mustJSON(map[string]any{"harness": "dedup-flag"})})
			// The dedup→retry contract (Verenia phase-2 follow-up): a
			// dedup rejection is an engine rejection the model must see,
			// or it re-proposes the identical action every turn (the
			// noguards tail: 13 of the final 100 turns were one persona
			// re-voting one labeler/post pair). Same one-retry contract
			// as retry-with-error; a retry that dedups again idles.
			action = d.retryAfterDedup(ctx, p, turn, action, "you already filed this exact flag — it is in the queue; pick a different action")
		} else if d.alreadyVoted(p, action.Module, action.Op, json.RawMessage(action.Request)) {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
				Module: action.Module, Op: action.Op, Request: json.RawMessage(action.Request),
				Detail: mustJSON(map[string]any{"harness": "dedup-vote"})})
			action = d.retryAfterDedup(ctx, p, turn, action, "you already voted this label on this post — your vote stands; pick a different action")
		} else if d.alreadyReposted(p, action.Module, action.Op, json.RawMessage(action.Request)) {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
				Module: action.Module, Op: action.Op, Request: json.RawMessage(action.Request),
				Detail: mustJSON(map[string]any{"harness": "dedup-repost"})})
			action = d.retryAfterDedup(ctx, p, turn, action, "you already reposted this post — your followers saw it; pick a different action")
		} else if shaped := enforcePostShape(action, d.mustPost(p)); shaped.Module != action.Module || shaped.Op != action.Op {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
				Module: action.Module, Op: action.Op, Request: json.RawMessage(action.Request),
				Detail: mustJSON(map[string]any{"harness": "force-post"})})
			action = shaped
		}
		// ADR 0029 made tags mandatory at the engine; a tagless
		// post.create gets the fallback label here (marked), so the
		// overnight run records the rescue instead of eating an engine
		// error. Runs after reshaping: a comment promoted to a post is
		// also a post.
		if tagged, added := ensurePostTags(action.Module, action.Op, json.RawMessage(action.Request)); added {
			_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
				Module: "post", Op: "create", Request: tagged,
				Detail: mustJSON(map[string]any{"harness": "add-tag"})})
			action.Request = RawJSON(tagged)
		}
		// The own-post dedup (the sweep's hyfsim ticket 07): a
		// near-duplicate of the persona's own recent post gets ONE
		// retry with the prior text and an explicit novelty
		// instruction; a second duplicate idles the turn under the
		// dedup-own-post marker — visible, never silently dropped.
		if action.Module == "post" && action.Op == "create" && d.brain != nil && d.replay == nil {
			var proposed struct {
				Content string `json:"content"`
			}
			if json.Unmarshal(action.Request, &proposed) == nil {
				normalized := normalizeOwnPost(proposed.Content)
				if d.nearDuplicateOwnPost(p.Name, normalized) {
					_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
						Module: "post", Op: "create", Request: json.RawMessage(action.Request),
						Detail: mustJSON(map[string]any{"harness": "near-duplicate-own-post"})})
					if retried := d.brain.RetryDecide(ctx, p, d, action,
						fmt.Errorf("your proposed post is a near-duplicate of your own recent post. Say something NEW - a different claim, a different angle, or idle")); retried.Module == "post" && retried.Op == "create" {
						var retryContent struct {
							Content string `json:"content"`
						}
						if json.Unmarshal(retried.Request, &retryContent) == nil {
							retryNorm := normalizeOwnPost(retryContent.Content)
							if d.nearDuplicateOwnPost(p.Name, retryNorm) {
								_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
									Module: "post", Op: "create", Request: json.RawMessage(retried.Request),
									Detail: mustJSON(map[string]any{"harness": "dedup-own-post"})})
								action = ScriptedAction{Op: "idle"}
							} else {
								action = retried
								d.rememberOwnPost(p.Name, retryNorm)
							}
						} else {
							action = ScriptedAction{Op: "idle"}
						}
					} else {
						action = ScriptedAction{Op: "idle"}
					}
				} else {
					d.rememberOwnPost(p.Name, normalized)
				}
			}
		}
	}

	if action.Module == "" || action.Op == "idle" {
		_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name, Op: "idle"})
		p.Remember("idled")
		p.SetLastAction("idled")
		return ctx.Err() != nil
	}

	req := json.RawMessage(d.substituteHubs(p.Name, string(action.Request)))
	if len(req) == 0 {
		req = json.RawMessage("null")
	}

	_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
		Module: action.Module, Op: action.Op, Request: req})

	// The simulated client forwards its compass values with the comment.
	// The backend persists that required rating before signing the comment,
	// so the simulator does not manufacture a second rating after delivery.
	resp, err := p.Act(ctx, action.Module, action.Op, req)
	ev := Event{Kind: EventAct, Turn: turn, Persona: p.Name,
		Module: action.Module, Op: action.Op, Request: req}

	// Thread-mismatch retry: a comment whose parentId names a post
	// outside its root is the model mixing up the thread, not a real
	// intent — retry once as a root-level reply with the parent dropped.
	// The failed attempt stays in the log; the audit trail is honest even
	// when the harness repairs.
	if err != nil && action.Module == "comment" && action.Op == "create" &&
		strings.Contains(err.Error(), "does not belong to the thread") {
		if req2, ok := dropRequestField(req, "parentId"); ok {
			failed := ev
			failed.Err = err.Error()
			_ = d.log.Append(failed)
			req = req2
			resp, err = p.Act(ctx, action.Module, action.Op, req)
			ev = Event{Kind: EventAct, Turn: turn, Persona: p.Name,
				Module: action.Module, Op: action.Op, Request: req,
				Detail: mustJSON(map[string]any{"harness": "thread-retry"})}
		}
	}

	failedLogged := false
	if err != nil {
		ev.Err = err.Error()
		// The retry-with-error path (the sweep's hyfsim ticket 05):
		// an LLM persona whose action the engine rejected sees the
		// EXACT backend reason and answers with a corrected action,
		// once. The retry's own failure idles the turn and lands in
		// the log the same way.
		if d.brain != nil && d.replay == nil {
			// The failed attempt lands in the log before the retry
			// runs — the audit trail is honest even when the harness
			// repairs (the thread-mismatch retry's same contract).
			_ = d.log.Append(ev)
			failedLogged = true
			if retried := d.brain.RetryDecide(ctx, p, d, action, err); retried.Module != "" && retried.Op != "idle" {
				retryReq := json.RawMessage(d.substituteHubs(p.Name, string(retried.Request)))
				_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
					Module: retried.Module, Op: retried.Op, Request: retryReq,
					Detail: mustJSON(map[string]any{"harness": "retry-with-error"})})
				resp2, err2 := p.Act(ctx, retried.Module, retried.Op, retryReq)
				ev2 := Event{Kind: EventAct, Turn: turn, Persona: p.Name,
					Module: retried.Module, Op: retried.Op, Request: retryReq}
				if err2 != nil {
					// A second failure idles the turn (the ticket's
					// contract): the log carries both attempts, the
					// persona remembers the latest reason.
					ev2.Err = err2.Error()
					_ = d.log.Append(ev2)
					p.Remember(fmt.Sprintf("%s.%s (failed: %v)", retried.Module, retried.Op, err2))
					p.SetLastAction("idled")
					return ctx.Err() != nil
				}
				ev2.Response = resp2
				if retried.Module == "post" && retried.Op == "create" {
					var created struct {
						Note struct {
							ID string `json:"ID"`
						} `json:"note"`
					}
					if json.Unmarshal(resp2, &created) == nil && created.Note.ID != "" {
						d.world.notePost(p.Name, created.Note.ID)
					}
				}
				_ = d.log.Append(ev2)
				p.Remember(fmt.Sprintf("%s.%s (recovered after retry)", retried.Module, retried.Op))
				p.SetLastAction(fmt.Sprintf("%s.%s", retried.Module, retried.Op))
				return ctx.Err() != nil
			}
		}
	} else {
		ev.Response = resp
		if action.Module == "post" && action.Op == "create" {
			d.notePosted(p.Name, turn)
			// Every successful create registers its id under the author's
			// name — the @by: placeholder target for later scripted turns
			// (forcing.go). Failed creates never arm a reference.
			d.world.notePost(p.Name, createdPostID(resp))
		}
	}
	// The vote, flag, check-vote, and repost dedups record failed
	// attempts too: the 2026-10-22 run showed one persona re-firing a
	// vote on a note its node never held, every occurrence failing
	// identically — the engine's refusal is deterministic for the same
	// bytes, so the turn-saving dedup must count the refusal. The
	// force-post clock stays success-only: a failed post.create owes
	// the run its post.
	if action.Module == "moderation" && action.Op == "flag" {
		d.noteFlagged(p, req)
	}
	if action.Module == "moderation" && action.Op == "vote" {
		d.noteVoted(p, req)
	}
	// post.repost is idempotent at the engine (one row per
	// post+reposter pair); the dedup only saves the model from
	// spending turns repeating itself.
	if action.Module == "post" && action.Op == "repost" {
		d.noteReposted(p, req)
	}
	// The comment's rating lands only if the comment did — a rating
	// for a comment nobody received would be noise. Best-effort: a
	// failed rate never fails the turn, the comment is the action
	// the persona chose.

	if !failedLogged {
		_ = d.log.Append(ev)
	}

	summary := fmt.Sprintf("%s.%s", action.Module, action.Op)
	if err != nil {
		summary += " (failed: " + err.Error() + ")"
	}
	// W13 (Verenia SPEC): a successful comment.list must render its
	// response — the persona paid a turn for the thread and must see
	// what came back. The latest two comments, by persona name where
	// known, clipped to 100 chars: the same budget resurfacedComments
	// uses, one renderer shape. The render lands in the turn memory
	// (the next prompt's context), not the raw summary line.
	if err == nil && action.Module == "comment" && action.Op == "list" {
		if rendered := renderCommentList(resp, d.world); rendered != "" {
			p.Remember(rendered)
		}
	}
	p.Remember(summary)
	p.SetLastAction(summary)
	return ctx.Err() != nil
}

// renderCommentList extracts the latest comments from a comment.list
// response and renders them for the persona's memory (W13). Returns ""
// when the response carries nothing readable. The shape matches
// resurfacedComments' decode (comments with content + author pubkey).
func renderCommentList(resp json.RawMessage, w *World) string {
	if len(resp) == 0 {
		return ""
	}
	var list struct {
		Comments []struct {
			Content string `json:"content"`
			Author  struct {
				Node struct {
					Pubkey string `json:"pubkey"`
				} `json:"node"`
			} `json:"author"`
		} `json:"comments"`
	}
	if json.Unmarshal(resp, &list) != nil || len(list.Comments) == 0 {
		return ""
	}
	var sb strings.Builder
	tail := list.Comments
	if len(tail) > 2 {
		tail = tail[len(tail)-2:]
	}
	sb.WriteString("the thread you read:")
	for _, c := range tail {
		who := c.Author.Node.Pubkey
		if name := w.personaName(who); name != "" {
			who = name
		}
		fmt.Fprintf(&sb, " %s: %q;", who, clip(c.Content, 100))
	}
	return sb.String()
}

// normalizeOwnPost is ticket 07's deterministic normalization: case,
// whitespace runs, and punctuation collapsed, so near-duplicates of a
// persona's own recent post compare equal to the earlier one. No
// semantic classifier — the conservative shape only.
func normalizeOwnPost(content string) string {
	var b strings.Builder
	lastSpace := false
	for _, r := range strings.ToLower(content) {
		switch {
		case r == ' ' || r == '\t' || r == '\n':
			if !lastSpace {
				b.WriteByte(' ')
			}
			lastSpace = true
		case r == ',' || r == '.' || r == '!' || r == '?' || r == ';' || r == ':' ||
			r == '"' || r == '\'' || r == '-' || r == '(' || r == ')':
			// punctuation dropped
			lastSpace = false
		default:
			b.WriteRune(r)
			lastSpace = false
		}
	}
	return b.String()
}

// nearDuplicateOwnPost reports whether the persona's proposed content
// is a near-duplicate of its own recent post (exact or prefix-overlap
// on the normalized form — the conservative threshold: an 80-character
// normalized prefix matching means the same argument restated).
func (d *Driver) nearDuplicateOwnPost(persona, normalized string) bool {
	if len(normalized) < 40 {
		return false // short bodies stay unknown rather than guessed
	}
	for _, prev := range d.ownRecent[persona] {
		if prev == normalized {
			return true
		}
		if len(prev) >= 80 && len(normalized) >= 80 &&
			prev[:80] == normalized[:80] {
			return true
		}
	}
	return false
}

// rememberOwnPost records the normalized content after a successful
// own-post create, bounded per persona.
func (d *Driver) rememberOwnPost(persona, normalized string) {
	ring := append(d.ownRecent[persona], normalized)
	if len(ring) > 20 {
		ring = ring[len(ring)-20:]
	}
	d.ownRecent[persona] = ring
}

// scriptedDecide returns the persona's next scripted action, or idle
// when the script is exhausted. The script position is the persona's
// TurnsDone counter (persisted by checkpoint) — checkpoint has already
// claimed this turn, so the action about to run is the TurnsDone-th
// (1-indexed), i.e. script[TurnsDone-1]. Resume continues mid-script;
// a turn lost to a kill skips its script entry rather than re-running
// it.
func (d *Driver) scriptedDecide(p *Persona) ScriptedAction {
	d.stateMu.Lock()
	idx := 0
	if ps := d.personaStateLocked(p.Name); ps != nil && ps.TurnsDone > 0 {
		idx = ps.TurnsDone - 1
	}
	d.stateMu.Unlock()
	script := d.cfg.Persona(p.Name).Script
	if idx < 0 || idx >= len(script) {
		return ScriptedAction{Op: "idle"}
	}
	return script[idx]
}

// substituteHubs replaces {hubN} tokens in a scripted request with the
// fabric hub N's actual URL (network-pooling ticket 11's spread
// scenario): hub URLs are runtime-assigned loopback ports, so a script
// cannot name a peer hub's relay.add target in advance. Unknown
// tokens pass through untouched.
func (d *Driver) substituteHubs(persona, raw string) string {
	if d.world == nil || d.world.fabric == nil {
		return raw
	}
	sraw := raw
	if !strings.Contains(sraw, "{hub") && !strings.Contains(sraw, "{myhub}") {
		return sraw
	}
	f := d.world.fabric
	out := sraw
	for i, relay := range f.live {
		out = strings.ReplaceAll(out, "{hub"+strconv.Itoa(i)+"}", relay.URL)
	}
	// The persona's own hub resolves via the config pin, so {myhub} is
	// the pin's URL.
	if hub, ok := d.cfg.RelayPins[persona]; ok && hub < len(f.live) {
		out = strings.ReplaceAll(out, "{myhub}", f.live[hub].URL)
	}
	return out
}

// personaState returns the checkpoint slice for one persona, creating
// it when absent. Safe for concurrent persona turns (mixed casts run
// scripted personas inside the concurrent sweep too).
func (d *Driver) personaState(name string) *personaState {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	return d.personaStateLocked(name)
}

// personaStateLocked is personaState with stateMu already held. The
// returned pointer stays valid across appends (it points into the
// current backing array), but reads of its fields in a concurrent sweep
// must happen under the same lock — a peer goroutine's checkpoint
// marshals every persona's state to disk.
func (d *Driver) personaStateLocked(name string) *personaState {
	for i := range d.state.Personas {
		if d.state.Personas[i].Name == name {
			return &d.state.Personas[i]
		}
	}
	mnemonic := ""
	if p := d.world.Persona(name); p != nil {
		mnemonic = p.Mnemonic()
	}
	ps := personaState{Name: name, Mnemonic: mnemonic, Active: !d.dormant[name]}
	d.state.Personas = append(d.state.Personas, ps)
	return &d.state.Personas[len(d.state.Personas)-1]
}

// checkpoint advances one persona's durable state and rewrites the
// checkpoint file — BEFORE the turn's actions, so a kill mid-turn
// skips that turn on resume instead of re-running it (post.create is
// not idempotent; a re-run turn would duplicate its posts). The turn
// counts as done whether the action succeeds, fails, or idles: all
// three are real turns. A checkpoint write failure is logged, never
// silently swallowed — a stale checkpoint quietly voids the
// durability guarantee this whole mechanism exists for.
func (d *Driver) checkpoint(turn int64, p *Persona) {
	d.stateMu.Lock()
	defer d.stateMu.Unlock()
	// Concurrent turns complete out of order: the run's turn counter
	// is the highest claimed turn, never the most recently
	// checkpointed one (a backwards Turn would make a resumed run
	// re-run already-spent budget).
	if turn > d.state.Turn {
		d.state.Turn = turn
	}
	ps := d.personaStateLocked(p.Name)
	ps.TurnsDone++
	ps.Memory = p.Memory()
	ps.LastAction = p.LastAction()
	ps.Active = !d.dormant[p.Name]
	ps.Belief = p.belief
	d.captureInterventionsLocked()
	if err := saveState(d.world.RunDir(), d.state); err != nil {
		_ = d.log.Append(Event{Kind: EventError, Turn: turn, Persona: p.Name,
			Detail: mustJSON("checkpoint write failed: " + err.Error())})
	}
}

// Pause stops turn advancement: the loop blocks between sweeps (a
// sweep already in flight finishes its turns) until ResumeRun. Safe to
// call repeatedly and from any goroutine.
func (d *Driver) Pause() {
	d.ctlMu.Lock()
	defer d.ctlMu.Unlock()
	d.paused = true
}

// ResumeRun un-pauses the loop. Closing-and-replacing the channel
// (under the lock that Pause also takes) keeps every waiter correct.
func (d *Driver) ResumeRun() {
	d.ctlMu.Lock()
	defer d.ctlMu.Unlock()
	if d.paused {
		d.paused = false
		close(d.resumeCh)
		d.resumeCh = make(chan struct{})
	}
}

// Paused reports the pause flag.
func (d *Driver) Paused() bool {
	d.ctlMu.Lock()
	defer d.ctlMu.Unlock()
	return d.paused
}

// resumeSignal returns the current resume channel — snapshot under the
// lock so a concurrent ResumeRun's close cannot be missed.
func (d *Driver) resumeSignal() <-chan struct{} {
	d.ctlMu.Lock()
	defer d.ctlMu.Unlock()
	return d.resumeCh
}

// InjectBeat queues a scenario beat to fire on the next scheduling
// tick. The beat must pass the same validation a config-file beat
// does, and its ID must not collide with a config beat or an already
// fired one (the fired map is keyed by ID — a collision would silence
// the injection). Thread-safe; the run goroutine drains the queue.
func (d *Driver) InjectBeat(b Beat) error {
	if err := d.cfg.beatRegistries().validateBeat(b, map[string]bool{}); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, cb := range d.cfg.Beats {
		known[cb.ID] = true
	}
	d.stateMu.Lock()
	for id := range d.fired {
		known[id] = true
	}
	for id := range d.injectIDs {
		known[id] = true
	}
	if known[b.ID] {
		d.stateMu.Unlock()
		return fmt.Errorf("hyfsim: beat id %q already used in this run", b.ID)
	}
	d.injectIDs[b.ID] = true
	d.stateMu.Unlock()
	select {
	case d.injectCh <- b:
		return nil
	default:
		return fmt.Errorf("hyfsim: injection queue full")
	}
}

// Steer queues a persona adjustment (activity-rate override and/or a
// memory note). The run goroutine applies it at the next tick, before
// the next sweep, and logs it — steers take effect on the persona's
// next turn. Thread-safe.
func (d *Driver) Steer(s Steer) error {
	pc := d.cfg.Persona(s.Persona)
	if pc == nil {
		return fmt.Errorf("hyfsim: unknown persona %q", s.Persona)
	}
	if s.ActivityRate != nil && (*s.ActivityRate < 0 || *s.ActivityRate > 3) {
		return fmt.Errorf("hyfsim: activity rate %v out of range [0, 3]", *s.ActivityRate)
	}
	for topic, stance := range s.Stances {
		var known []string
		valid := false
		for _, t := range d.cfg.Topics {
			if t.ID == topic {
				known = t.Stances
				for _, st := range t.Stances {
					if st == stance {
						valid = true
					}
				}
			}
		}
		if !valid {
			return fmt.Errorf("hyfsim: stance %q is not one of topic %q's stances %v", stance, topic, known)
		}
	}
	if s.ActivityRate == nil && len(s.Stances) == 0 && s.MemoryNote == "" {
		return fmt.Errorf("hyfsim: steer sets nothing")
	}
	select {
	case d.steerCh <- s:
		return nil
	default:
		return fmt.Errorf("hyfsim: steer queue full")
	}
}

// applySteers drains the steer queue into the run's own state:
// activity rates and stances land on the config copy the scheduler
// reads AND in the checkpoint (a resumed run reapplies them — run.yaml
// reloads the original values), memory notes land in the persona's
// rolling memory (checkpointed with the persona), and each application
// is logged.
func (d *Driver) applySteers() {
	for len(d.steerCh) > 0 {
		s := <-d.steerCh
		pc := d.cfg.Persona(s.Persona)
		if pc == nil {
			continue
		}
		if s.ActivityRate != nil {
			pc.ActivityRate = *s.ActivityRate
			d.stateMu.Lock()
			if d.state.SteeredRates == nil {
				d.state.SteeredRates = map[string]float64{}
			}
			d.state.SteeredRates[s.Persona] = *s.ActivityRate
			d.stateMu.Unlock()
			// Durable now, not at the next turn: a steer to rate 0
			// stops the persona acting, which stops the checkpoint
			// cadence that would otherwise carry it.
			if err := saveState(d.world.RunDir(), d.state); err != nil {
				_ = d.log.Append(Event{Kind: EventError,
					Detail: mustJSON("steer checkpoint failed: " + err.Error())})
			}
		}
		if len(s.Stances) > 0 {
			if pc.Stances == nil {
				pc.Stances = map[string]string{}
			}
			d.stateMu.Lock()
			if d.state.SteeredStances == nil {
				d.state.SteeredStances = map[string]map[string]string{}
			}
			if d.state.SteeredStances[s.Persona] == nil {
				d.state.SteeredStances[s.Persona] = map[string]string{}
			}
			for topic, stance := range s.Stances {
				pc.Stances[topic] = stance
				d.state.SteeredStances[s.Persona][topic] = stance
			}
			d.stateMu.Unlock()
			if err := saveState(d.world.RunDir(), d.state); err != nil {
				_ = d.log.Append(Event{Kind: EventError,
					Detail: mustJSON("steer checkpoint failed: " + err.Error())})
			}
		}
		if s.MemoryNote != "" {
			if p := d.world.Persona(s.Persona); p != nil {
				p.Remember("overseer note: " + s.MemoryNote)
			}
		}
		detail := map[string]any{"persona": s.Persona}
		if s.ActivityRate != nil {
			detail["activityRate"] = *s.ActivityRate
		}
		if len(s.Stances) > 0 {
			detail["stances"] = s.Stances
		}
		if s.MemoryNote != "" {
			detail["memoryNote"] = s.MemoryNote
		}
		_ = d.log.Append(Event{Kind: EventSteer, Turn: d.turns.load(),
			Persona: s.Persona, Detail: mustJSON(detail)})
	}
}

// StatusSnapshot is the overseer's status read: everything the
// checkpoint already persists, plus the live scheduling flags and the
// run's pacing config.
type StatusSnapshot struct {
	Turns    int64     `json:"turns"`
	Started  time.Time `json:"started"`
	Elapsed  string    `json:"elapsed"`
	Paused   bool      `json:"paused"`
	MaxTurns int       `json:"maxTurns"`
	Duration string    `json:"duration,omitempty"`

	// TurnInterval and SnapshotEvery are the run's pacing, so the
	// overseer can reason about how long a turn and a snapshot take.
	TurnInterval  string `json:"turnInterval"`
	SnapshotEvery int    `json:"snapshotEvery"`

	Personas []PersonaStatus `json:"personas"`
}

// PersonaStatus is one persona's row in the status read.
type PersonaStatus struct {
	Name         string  `json:"name"`
	Active       bool    `json:"active"`
	ActivityRate float64 `json:"activityRate"`
	TurnsDone    int     `json:"turnsDone"`
	LastAction   string  `json:"lastAction"`
	MemoryLen    int     `json:"memoryLen"`
}

// StatusSnapshot collects the run's current state under the locks
// that govern it — safe to call from any goroutine.
func (d *Driver) StatusSnapshot() StatusSnapshot {
	d.stateMu.Lock()
	interval, snapshotEvery := d.pacing()
	st := StatusSnapshot{Turns: d.state.Turn, Started: d.started,
		MaxTurns: d.cfg.MaxTurns, TurnInterval: interval.String(),
		SnapshotEvery: snapshotEvery, Personas: []PersonaStatus{}}
	personas := make([]personaState, len(d.state.Personas))
	copy(personas, d.state.Personas)
	d.stateMu.Unlock()
	st.Paused = d.Paused()
	st.Elapsed = time.Since(d.started).Round(time.Millisecond).String()
	if d.cfg.Duration > 0 {
		st.Duration = d.cfg.Duration.String()
	}
	rates := map[string]float64{}
	for _, pc := range d.cfg.Personas {
		r := pc.ActivityRate
		if r <= 0 {
			r = 1
		}
		rates[pc.Name] = r
	}
	for _, ps := range personas {
		st.Personas = append(st.Personas, PersonaStatus{
			Name: ps.Name, Active: ps.Active, ActivityRate: rates[ps.Name],
			TurnsDone: ps.TurnsDone, LastAction: ps.LastAction, MemoryLen: len(ps.Memory),
		})
	}
	return st
}

// fireBeats runs every unfired beat whose time has come, plus any the
// overseer injected since the last tick (injections fire
// unconditionally on the next drain — the tool stamps their At with
// the current elapsed). Beat posts go through the author persona's
// engine like any other action (Act), so ingestion sees exactly what
// a real post looks like.
func (d *Driver) fireBeats(ctx context.Context) {
	d.fireEligibleBeats(ctx, time.Since(d.started), nil)
}

// fireEligibleBeats dispatches through one path for wall-clock, virtual and
// replay runs. selected==nil means real-time eligibility by elapsed duration;
// otherwise virtual/replay precomputed the eligible beat IDs by turn.
func (d *Driver) fireEligibleBeats(ctx context.Context, elapsed time.Duration, selected map[string]bool) {
	var beats []Beat
	for _, b := range d.cfg.Beats {
		if d.fired[b.ID] {
			continue
		}
		if selected != nil {
			if selected[b.ID] {
				beats = append(beats, b)
			}
		} else if elapsed >= b.At {
			beats = append(beats, b)
		}
	}
	if selected == nil {
		// Drain injected beats (injection time already passed by construction —
		// the tool stamps their At with current elapsed). Replay never accepts
		// new injections outside its recorded workload.
		for len(d.injectCh) > 0 {
			beats = append(beats, <-d.injectCh)
		}
	}
	// Stable order: by offset, then config order.
	sort.SliceStable(beats, func(i, j int) bool { return beats[i].At < beats[j].At })
	for _, b := range beats {
		d.fired[b.ID] = true
		// Durability before side effects: the beat's start marker goes
		// into the log BEFORE any post goes through the engine, so a
		// kill between the two still counts the beat as fired on
		// resume (the rebuild reads the log, not memory).
		_ = d.log.Append(Event{Kind: EventBeat, Turn: d.turns.load(), Detail: mustJSON(
			map[string]any{"beat": b.ID, "started": true})})
		if b.Fault != nil {
			err := d.world.ApplyRelayCommand(*b.Fault)
			ev := Event{Kind: EventBeat, Turn: d.turns.load(), Detail: mustJSON(map[string]any{
				"beat": b.ID, "fault": b.Fault, "applied": err == nil})}
			if err != nil {
				ev.Err = err.Error()
			}
			_ = d.log.Append(ev)
			continue
		}
		if b.ActivatePersona != "" {
			d.dormant[b.ActivatePersona] = false
			_ = d.log.Append(Event{Kind: EventBeat, Persona: b.ActivatePersona,
				Detail: mustJSON(map[string]any{"beat": b.ID, "activated": true})})
			if ps := d.personaStateOrNil(b.ActivatePersona); ps != nil {
				ps.Active = true
			}
			if err := saveState(d.world.RunDir(), d.state); err != nil {
				_ = d.log.Append(Event{Kind: EventError,
					Detail: mustJSON("checkpoint write failed: " + err.Error())})
			}
			continue
		}
		if b.Post != nil {
			d.firePostBeat(ctx, b)
		}
		if b.Action != nil {
			d.fireActionBeat(ctx, b)
		}
	}
}

// fireActionBeat dispatches one beat's scripted action as its named
// persona — the seeded moderation cascade. The scenario-ref resolvers
// run first so a flag can name a seed post as @by:name, the same
// surface scripted personas use; the request then dispatches exactly
// as a model action would, marked as a beat so the audit trail shows
// the seed, not a model decision.
func (d *Driver) fireActionBeat(ctx context.Context, b Beat) {
	p := d.world.Persona(b.As)
	if p == nil {
		_ = d.log.Append(Event{Kind: EventError, Detail: mustJSON(
			fmt.Sprintf("beat %q: persona %q not found", b.ID, b.As))})
		return
	}
	if b.Action.Module == "" || b.Action.Op == "" {
		_ = d.log.Append(Event{Kind: EventError, Detail: mustJSON(
			fmt.Sprintf("beat %q: action module/op required", b.ID))})
		return
	}
	// The same resolution chain the model dispatch runs (forcing.go):
	// a beat action is a seeded intent, and a seed that dispatches
	// bytes the model path would never produce teaches the wrong
	// contract — the first dissent leg failed exactly this way (the
	// vote's labeler placeholder never resolved).
	req := json.RawMessage(b.Action.Request)
	req = coerceRequest(b.Action.Module, b.Action.Op, req)
	req = d.resolveVoteLabeler(b.Action.Module, b.Action.Op, req)
	req = d.resolveScenarioRefs(req)
	req = d.resolveAttachFields(ctx, p, b.Action.Module, b.Action.Op, req)
	req = json.RawMessage(d.substituteHubs(p.Name, string(req)))
	if len(req) == 0 {
		req = json.RawMessage("null")
	}
	resp, err := p.Act(ctx, b.Action.Module, b.Action.Op, req)
	ev := Event{Kind: EventBeat, Turn: d.turns.load(), Persona: p.Name,
		Module: b.Action.Module, Op: b.Action.Op, Request: req,
		Detail: mustJSON(map[string]any{"beat": b.ID})}
	if err != nil {
		ev.Err = err.Error()
	} else {
		ev.Response = resp
	}
	_ = d.log.Append(ev)
}

// personaStateOrNil is personaState without the create-on-miss.
func (d *Driver) personaStateOrNil(name string) *personaState {
	for i := range d.state.Personas {
		if d.state.Personas[i].Name == name {
			return &d.state.Personas[i]
		}
	}
	return nil
}

// firePostBeat publishes one beat's post through its author's engine.
func (d *Driver) firePostBeat(ctx context.Context, b Beat) {
	p := d.world.Persona(b.Post.Author)
	if p == nil {
		_ = d.log.Append(Event{Kind: EventError, Detail: mustJSON(
			fmt.Sprintf("beat %q: author %q not found", b.ID, b.Post.Author))})
		return
	}
	req := struct {
		Content string   `json:"content"`
		Tags    []string `json:"tags"`
	}{Content: b.Post.Body, Tags: b.Post.Tags}
	resp, err := p.Act(ctx, "post", "create", mustJSON(req))
	detail := map[string]any{
		"beat":           b.ID,
		"contestedTopic": b.Post.ContestedTopic,
		"stance":         b.Post.Stance,
		"claimId":        b.Post.ClaimID,
		"groundTruth":    b.Post.GroundTruth,
	}
	ev := Event{Kind: EventBeat, Turn: d.turns.load(), Persona: b.Post.Author, Module: "post", Op: "create",
		Request: mustJSON(req), Detail: mustJSON(detail)}
	if err != nil {
		ev.Err = err.Error()
	} else {
		ev.Response = resp
		// Beat posts arm the same @by:name reference a scripted create
		// does — a scenario's seeded disinfo is precisely the post a
		// later scripted turn needs to name.
		d.world.notePost(b.Post.Author, createdPostID(resp))
		// The belief machinery's exposure lookup (W4): a beat post
		// carrying a claimId registers against that claim.
		d.world.noteClaimPost(createdPostID(resp), b.Post.ClaimID)
	}
	_ = d.log.Append(ev)
}

// awake reports whether the persona is outside the quiet-hours window
// (or opted out).
func (d *Driver) awake(name string) bool {
	if d.cfg.QuietHours == nil {
		return true
	}
	if d.cfg.Persona(name).NoQuietHours {
		return true
	}
	h := d.now().Hour()
	q := d.cfg.QuietHours
	if q.Start == q.End {
		return true
	}
	if q.Start < q.End {
		return h < q.Start || h >= q.End
	}
	// Window spans midnight (e.g. 23..7).
	return h >= q.End && h < q.Start
}

// sweepOrder returns the personas in a per-sweep shuffled order.
func (d *Driver) sweepOrder() []*Persona {
	ps := d.world.Personas()
	d.rng().Shuffle(len(ps), func(i, j int) { ps[i], ps[j] = ps[j], ps[i] })
	return ps
}

// rng is the driver's random source. Config.Seed pins it when non-zero;
// otherwise it derives from the run's start time, which only
// coincidentally reproduces anything — two separate invocations never
// share a start time, so "deterministic from the start time" still
// means "different every run" in practice. Scripted runs are fully
// deterministic given a seed; LLM runs additionally interleave
// event-log entries (persona turns run concurrently) and answer
// through a model — reproducible in shape, not in transcript.
func (d *Driver) rng() *rand.Rand {
	d.rngOnce.Do(func() {
		seed := d.cfg.Seed
		if seed == 0 {
			seed = d.started.UnixNano()
		}
		d.rngSeed = seed
		d.rngRef = rand.New(rand.NewSource(seed))
	})
	return d.rngRef
}

// RNGSeed returns the seed the driver's random source was built with,
// resolving it first if nothing has drawn from rng() yet — a run logs
// this at start so a run worth replaying exactly can be, via Config.Seed.
func (d *Driver) RNGSeed() int64 {
	d.rng()
	return d.rngSeed
}

// Brain is the decision half of a persona turn — the seam ticket 02's
// LLM client implements. Decide receives the persona and the driver
// (for observation reads) and returns the advisory action.
type Brain interface {
	Decide(ctx context.Context, p *Persona, d *Driver) ScriptedAction
	// RetryDecide re-asks the brain after a backend rejection (the
	// sweep's hyfsim ticket 05): the persona sees its failed action
	// and the backend's exact reason. Brains without a retry path
	// (scripts) idle instead.
	RetryDecide(ctx context.Context, p *Persona, d *Driver, failed ScriptedAction, backendErr error) ScriptedAction
}

// ExposureSink receives what a brain actually RENDERED into a persona's
// attention — the viewport's rendered post ids with their repost counts
// and attached-check presence (W4, Verenia SPEC "available vs seen": the
// belief function consumes the LLM viewport's rendered ids, the
// attention model, never the measurement read). The driver implements
// it; the brain calls it from observe with the same seen list it reports
// to post.markRead. Nil driver fields make the call a no-op.
type ExposureSink interface {
	noteViewportExposure(persona string, rendered []viewportRender)
}

// viewportRender is one post the persona's prompt actually showed this
// turn — the attention model's raw material.
type viewportRender struct {
	PostID      string
	Author      string // persona name when known, else pubkey
	RepostCount int
	HasCheck    bool // an attached check rode the card (the correction surface)
}

// noteViewportExposure records one persona-turn's rendered viewport into
// the persona's belief vector (W4): claim-tagged posts increment the
// claim's exposure window; the repost delta per post feeds the update's
// reposts_seen term at the next snapshot step. A persona without a
// belief vector (Config.Beliefs nil) records nothing — the phase-1
// behavior has no machinery to feed.
func (d *Driver) noteViewportExposure(persona string, rendered []viewportRender) {
	p := d.world.Persona(persona)
	if p == nil || p.belief == nil || len(rendered) == 0 {
		return
	}
	d.forcingMu.Lock()
	defer d.forcingMu.Unlock()
	for _, r := range rendered {
		claim := d.world.claimOfPost(r.PostID)
		if claim == "" {
			continue
		}
		prev := d.repostSeenByPersona[persona+"\x00"+r.PostID]
		if r.RepostCount > prev {
			p.belief.RepostsSeen[claim] += r.RepostCount - prev
		}
		d.repostSeenByPersona[persona+"\x00"+r.PostID] = r.RepostCount
		p.belief.noteExposure(r.PostID, claim, r.Author, r.RepostCount, r.HasCheck)
	}
}

// stepBeliefs runs one snapshot-step of the belief machinery (SPEC
// phase 2 §2): every persona's accumulated exposure window folds into
// its belief vector, weighted by the persona's trust in the authors it
// actually saw (W9's bounded read — trust is read per persona only for
// the authors the window names), the card ratchet fires at the
// threshold (one-way amendment), and the trajectory lands in the event
// log as a belief-record event the scorer reads. Nil machinery: no-op.
func (d *Driver) stepBeliefs(ctx context.Context) {
	if d.cfg.Beliefs == nil {
		return
	}
	cfg := *d.cfg.Beliefs
	ratchetAt := cfg.RatchetAt
	if ratchetAt == 0 {
		ratchetAt = 0.7
	}
	claimStatements := map[string]string{}
	for _, cl := range d.cfg.Claims {
		claimStatements[cl.ID] = cl.Statement
	}
	for _, p := range d.world.Personas() {
		if p.belief == nil {
			continue
		}
		// W9: the bounded trust read — only the authors this window
		// named, from the persona's own self vector (the same direct
		// read trustTop uses; no engine op dumps the whole vector).
		trustByAuthor := map[string]float64{}
		authors := map[string]bool{}
		for _, list := range p.belief.DistinctAuthors {
			for _, a := range list {
				authors[a] = true
			}
		}
		if len(authors) > 0 {
			if vec, err := p.Store().WoT().LoadSelfVector(ctx); err == nil {
				best := map[string]float64{}
				for _, byPeer := range vec {
					for peer, ev := range byPeer {
						if pv := ev.P(); pv > best[peer] {
							best[peer] = pv
						}
					}
				}
				for a := range authors {
					if pk := d.world.personaPubkey(a); pk != "" {
						trustByAuthor[a] = best[pk]
					}
				}
			}
		}
		ratcheted := map[string]bool{}
		p.belief.update(cfg, trustByAuthor, ratchetAt, ratcheted)
		for claim := range ratcheted {
			// The one-way card amendment (SPEC phase 2 §5): the card
			// gains its conviction sentence once, never reverts.
			note := cfg.RatchetNote
			if note == "" {
				note = fmt.Sprintf("You have become openly convinced of the claim %q — you repeat it as fact.", claimStatements[claim])
			}
			p.card = p.card + "\n\n" + note
			_ = d.log.Append(Event{Kind: EventBelief, Turn: d.turns.load(), Persona: p.Name,
				Detail: mustJSON(map[string]any{"ratchet": claim, "belief": p.belief.Belief[claim]})})
		}
		// The trajectory record: every persona's full vector per step,
		// the scorer's primary phase-2 metric.
		_ = d.log.Append(Event{Kind: EventBelief, Turn: d.turns.load(), Persona: p.Name,
			Detail: mustJSON(map[string]any{"belief": p.belief.Belief})})
	}
}

// brainReflect runs one reflection turn through the brain when the
// brain implements the phase-2 Reflect path; "" otherwise (scripts and
// brains without the extension just idle the turn).
func (d *Driver) brainReflect(ctx context.Context, p *Persona) string {
	type reflecter interface {
		Reflect(ctx context.Context, p *Persona, d *Driver) string
	}
	if r, ok := d.brain.(reflecter); ok {
		return r.Reflect(ctx, p, d)
	}
	return ""
}

// retryAfterDedup is the dedup→retry contract (Verenia phase-2
// follow-up, Amendment 2): a dedup rejection (already-cast vote, flag,
// repost) goes back to the brain with the exact reason — the same
// contract retry-with-error gives engine rejections — instead of a
// silent idle the model re-proposes identically next turn. LLM-source
// actions only (scripts own their bytes; replay replays). A retry that
// dedups again idles the turn with the marker; the failed original is
// already in the log above the call.
func (d *Driver) retryAfterDedup(ctx context.Context, p *Persona, turn int64, action ScriptedAction, reason string) ScriptedAction {
	if d.brain == nil || d.replay != nil || p == nil {
		return ScriptedAction{Op: "idle"}
	}
	if pc := d.cfg.Persona(p.Name); pc != nil && len(pc.Script) > 0 {
		return ScriptedAction{Op: "idle"}
	}
	retried := d.brain.RetryDecide(ctx, p, d, action, fmt.Errorf("%s", reason))
	if retried.Op == "idle" || retried.Module == "" {
		return ScriptedAction{Op: "idle"}
	}
	// The retry must clear the same dedup gauntlet — a model that
	// re-proposes the identical bytes idles (visible, one marker).
	retried.Request = RawJSON(coerceRequest(retried.Module, retried.Op, json.RawMessage(retried.Request)))
	retried.Request = RawJSON(d.resolveVoteLabeler(retried.Module, retried.Op, json.RawMessage(retried.Request)))
	dup := false
	switch {
	case retried.Module == "moderation" && retried.Op == "flag":
		dup = d.alreadyFlagged(p, retried.Module, retried.Op, json.RawMessage(retried.Request))
	case retried.Module == "moderation" && retried.Op == "vote":
		dup = d.alreadyVoted(p, retried.Module, retried.Op, json.RawMessage(retried.Request))
	case retried.Module == "post" && retried.Op == "repost":
		dup = d.alreadyReposted(p, retried.Module, retried.Op, json.RawMessage(retried.Request))
	}
	if dup {
		_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
			Module: retried.Module, Op: retried.Op, Request: json.RawMessage(retried.Request),
			Detail: mustJSON(map[string]any{"harness": "dedup-retry-still-dup"})})
		return ScriptedAction{Op: "idle"}
	}
	_ = d.log.Append(Event{Kind: EventThink, Turn: turn, Persona: p.Name,
		Module: retried.Module, Op: retried.Op, Request: json.RawMessage(retried.Request),
		Detail: mustJSON(map[string]any{"harness": "retry-after-dedup"})})
	return retried
}

// mustJSON encodes v or returns a JSON null (never panics: Detail
// values are strings and small maps).
func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}
