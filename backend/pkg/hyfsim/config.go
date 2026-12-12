package hyfsim

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	ClockRealTime = "real"
	ClockVirtual  = "virtual"
)

// ExperimentControls changes only the named mechanism during replay.
// Pointer fields distinguish "no override" from an explicit false.
type ExperimentControls struct {
	ModerationEffects *bool `yaml:"moderationEffects,omitempty" json:"moderationEffects,omitempty"`
	// FeedRank, when false, strips the viewport's rank block (the sim's
	// composedFeedRequest sends the bare request) - the rank-less path
	// runs recency plus the hot weave, the baseline-Nostr feed the
	// Verenia ablation's no-guards arm measures. Nil means the rank
	// block stays (every existing scenario's shape).
	FeedRank *bool `yaml:"feedRank,omitempty" json:"feedRank,omitempty"`
}

// Config is one run's whole definition: the personas, the scenario
// beats, the pacing. It is the file the user edits between runs; the
// harness itself is code. YAML or JSON (detected by extension).
type Config struct {
	// Personas is the cast. Names must be unique and filesystem-safe
	// (they name the store directories).
	Personas []PersonaConfig `yaml:"personas" json:"personas"`

	// Beats are scheduled scenario injections: follow waves, post
	// seeds, troll activation, disinfo drops. Each fires once when the
	// run clock passes its At offset.
	Beats []Beat `yaml:"beats" json:"beats"`

	// Duration is the run's wall-clock budget. Zero means the turn
	// budget alone ends the run.
	Duration time.Duration `yaml:"duration" json:"duration"`

	// MaxTurns ends the run after this many total persona turns
	// regardless of Duration. Zero means unbounded.
	MaxTurns int `yaml:"maxTurns" json:"maxTurns"`

	// TurnInterval is the base pacing between scheduling sweeps — each
	// persona's own ActivityRate scales how often it acts within a
	// sweep. Small default; the overnight run stretches via Duration.
	TurnInterval time.Duration `yaml:"turnInterval" json:"turnInterval"`

	// TurnTimeout is the hard deadline one persona turn may consume,
	// including every brain attempt and LLM retry inside it (relay-
	// robustness ticket 05: the run-2 wedge parked runTargets' Wait on
	// stalled streams for 25+ minutes with the process looking alive).
	// The honest worst turn is brain attempts × LLM attempts × request
	// timeout + backoffs ≈ 2 × (3 × 60 s + 10 s) ≈ 6.5 min, so the 0
	// default of 10 minutes fires only on genuinely-dead waits; a
	// timed-out turn idles (the brain's own failure path) and logs a
	// turn-timeout event the census can tell apart.
	TurnTimeout time.Duration `yaml:"turnTimeout,omitempty" json:"turnTimeout,omitempty"`

	// QuietHours, when non-zero, is a window in which ordinary
	// personas idle (the [start,end) pair in local hours, e.g.
	// {23, 7} spans midnight). Troll personas (QuietHours:false) keep
	// posting — that asymmetry is part of the scenario.
	QuietHours *QuietHours `yaml:"quietHours" json:"quietHours"`

	// SeedFollows is the pre-run follow graph: persona-name pairs
	// seeded directly through the follow module before turn one, so
	// WOT has edges to walk from the first rating.
	SeedFollows [][2]string `yaml:"seedFollows" json:"seedFollows"`

	// SnapshotEvery is how often (in turns) a world snapshot is
	// written. Zero means every 50 turns.
	SnapshotEvery int `yaml:"snapshotEvery" json:"snapshotEvery"`

	// ForcePostEvery, when > 0, keeps the world posting: after this
	// many total turns without a post.create, an LLM persona is told
	// it must post that turn, and whatever content-bearing action it
	// returns anyway is reshaped into post.create (see forcing.go).
	// The 2026-10-19 overnight run produced zero persona posts without
	// this. Zero (default) leaves behavior unchanged.
	ForcePostEvery int `yaml:"forcePostEvery,omitempty" json:"forcePostEvery,omitempty"`

	// LLM, when set, wires an LLM brain for every persona without a
	// Script (ticket 02): the CERIT OpenAI-compatible endpoint by
	// default, a mock server in tests.
	LLM *LLMRunConfig `yaml:"llm,omitempty" json:"llm,omitempty"`

	// Clock selects wall-clock soak scheduling (real, the default) or
	// sequential turn-clocked experiments (virtual). Replay always uses
	// virtual time for scenario beats and scheduling.
	Clock string `yaml:"clock,omitempty" json:"clock,omitempty"`

	// ReplayFrom points at a trace.json (or directory containing one).
	// The trace supplies cast, identities, beats and final dispatch actions;
	// this file supplies only experimental overrides such as controls/net.
	ReplayFrom string `yaml:"replayFrom,omitempty" json:"replayFrom,omitempty"`

	// Controls vary the system under an otherwise identical replay.
	Controls ExperimentControls `yaml:"controls,omitempty" json:"controls,omitempty"`
	// axis. Beat posts carry a topic+stance; the morning report's
	// perspective-retention metric keys on these.
	Topics []Topic `yaml:"topics,omitempty" json:"topics,omitempty"`

	// Claims is the disinformation registry: what each seeded false
	// claim actually says, for the morning report's reach-decay
	// metric. Beats reference claims by ID on their posts.
	Claims []Claim `yaml:"claims,omitempty" json:"claims,omitempty"`

	// Net picks the wire. "" or "fake" is the single in-process
	// FakeNetwork bus — synchronous delivery to every engine, what the
	// whole suite and every run so far relied on. "relay" boots the
	// real substrate instead (relay-topology spec D1-D3): N localrelay
	// hubs on loopback and, per persona, the FFI root's own production
	// network stack (ConnectionManager with the WSS dialer, DeliveryQueue,
	// Convergence, EnginePublisher, an event pump with the FFI pump's
	// subscription split). Delivery becomes asynchronous and
	// relay-scoped — that change of physics is the point of the mode.
	Net string `yaml:"net,omitempty" json:"net,omitempty"`

	// Relays is how many localrelay hubs the "relay" fabric starts
	// (0 means the default, 2); personas pin round-robin by index
	// unless RelayPins says otherwise. Ignored on the fake wire.
	Relays int `yaml:"relays,omitempty" json:"relays,omitempty"`

	// RelayPins places the cast on the fabric deliberately: persona
	// name → hub index (0-based, must be < relays). The default
	// topology (two community relays plus a bridge) is a RelayPins map
	// over the factcheck cast — cmd/hyfsim/relaydefault.yaml — not a
	// code path. Unpinned personas round-robin.
	RelayPins map[string]int `yaml:"relayPins,omitempty" json:"relayPins,omitempty"`

	// BackfillSweep compresses the backfiller's sweep tick in relay
	// mode; zero (default) keeps the app's 2-minute cadence. Scripted
	// gates set it to seconds so a gap-to-fill round finishes inside a
	// test; LLM runs leave it alone and measure the app's cadence.
	BackfillSweep time.Duration `yaml:"backfillSweep,omitempty" json:"backfillSweep,omitempty"`
	// AggressiveRecycle makes every replan disconnect every pooled relay
	// (pins included) before re-standing, so each stand gets fresh sockets.
	// The ticket 13 transport anomaly showed pooled sockets going deaf-but-
	// healthy under the large studies' connection churn; the smaller tests
	// don't churn enough to hit the threshold, so this is off by default.
	AggressiveRecycle bool `yaml:"aggressiveRecycle,omitempty" json:"aggressiveRecycle,omitempty"`

	// NoBackfill keeps relay-mode personas without the Backfill,
	// Fulfiller, and coordination Subscriber entirely — the A/B control
	// for the pre-backfill physics (content older than the pump's
	// one-minute window is then permanently missed, exactly what the
	// fake-bus radek failure looked like).
	NoBackfill bool `yaml:"noBackfill,omitempty" json:"noBackfill,omitempty"`

	// Seed, when non-zero, pins the driver's random source (Driver.rng)
	// instead of deriving it from the run's wall-clock start time. The
	// default (zero) keeps every run's sweep ordering and disinfo/troll
	// timing different from the last, which is fine for ordinary runs
	// but means a run that turns up something worth debugging cannot be
	// replayed exactly — only re-rolled and hoped for. Set this to the
	// value logged at a run's start (every run logs the seed it used,
	// whether pinned or derived) to reproduce that run's sweep orderings
	// bit for bit; LLM brains still answer through a live model, so an
	// LLM run's transcript reproduces in shape, not verbatim.
	Seed int64 `yaml:"seed,omitempty" json:"seed,omitempty"`

	// Beliefs configures phase 2's belief machinery (Verenia SPEC
	// "Phase 2 — belief machinery"). Nil (the zero default) leaves the
	// machinery entirely off: no belief vectors, no reflection turns,
	// no card ratchet — exactly the phase-1 behavior. A non-nil block
	// turns the machinery on with the configured weights (zero weights
	// resolve to the SPEC's defaults inside the engine).
	Beliefs *BeliefConfig `yaml:"beliefs,omitempty" json:"beliefs,omitempty"`

	// MemoryLimit bounds each persona's rolling memory. Zero keeps the
	// historical constant 30 (W7, Verenia SPEC): Verenia's exposure
	// notes plus own-post notes plus failure notes churn 30 slots in
	// ~15-30 turns, so phase-2 scenarios set ~60.
	MemoryLimit int `yaml:"memoryLimit,omitempty" json:"memoryLimit,omitempty"`
}

// Topic is one contested topic with its named stances — a subject
// with no right answer (the distro wars), not a fact question.
type Topic struct {
	// ID is the topic's identifier, referenced by beat posts and
	// persona stances.
	ID string `yaml:"id" json:"id"`

	// Stances names the topic's sides (e.g. [debian, arch]).
	Stances []string `yaml:"stances" json:"stances"`
}

// Claim is one seeded disinformation claim.
type Claim struct {
	// ID is the claim's identifier, referenced by beat posts.
	ID string `yaml:"id" json:"id"`

	// Statement is what the claim says — recorded verbatim in the
	// morning report so a reader can judge the reach numbers against
	// the actual falsehood.
	Statement string `yaml:"statement" json:"statement"`
}

// PersonaConfig is one simulated user's definition.
type PersonaConfig struct {
	// Name is the persona's identifier — unique, filesystem-safe.
	Name string `yaml:"name" json:"name"`

	// Card is the persona's system-prompt material: who they are,
	// their stances, their temperament. Free text.
	Card string `yaml:"card" json:"card"`

	// ActivityRate scales how often this persona acts per scheduling
	// sweep: 1.0 = every sweep, 0.5 = half the sweeps, 2.0 = twice as
	// often. Zero defaults to 1.0.
	ActivityRate float64 `yaml:"activityRate" json:"activityRate"`

	// NoQuietHours opts this persona out of the quiet-hours idle —
	// the troll cluster's asymmetry.
	NoQuietHours bool `yaml:"noQuietHours" json:"noQuietHours"`

	// Stances is the persona's position on each contested topic
	// (topic ID → stance) — the perspective-retention metric's "own
	// stance" reference and prompt material for LLM personas.
	Stances map[string]string `yaml:"stances,omitempty" json:"stances,omitempty"`

	// Dormant starts the persona unscheduled (never offered a turn)
	// until a beat's ActivatePersona flips it active — the troll
	// cluster's mid-run activation. False (the default) means active
	// from turn one.
	Dormant bool `yaml:"dormant" json:"dormant"`

	// Mnemonic restores a persisted identity on resume. Unset on a
	// fresh run; the harness writes it into the run's identity file
	// after boot so a resume (or the overseer's rebuild) restores the
	// same pubkey.
	Mnemonic string `yaml:"mnemonic,omitempty" json:"mnemonic,omitempty"`

	// Script, when non-empty, drives this persona deterministically
	// for ticket 01: a list of scripted actions in order, one per
	// scheduled turn, before the persona falls back to idle. LLM
	// personas (ticket 02) leave it empty.
	Script []ScriptedAction `yaml:"script,omitempty" json:"script,omitempty"`

	// PostEveryTurns guarantees a top-level post after this many TURNS OF
	// THIS PERSONA, not global turns. Zero leaves posting unforced. This
	// makes standardized workload cadence independent of cast size.
	PostEveryTurns int `yaml:"postEveryTurns,omitempty" json:"postEveryTurns,omitempty"`

	// LlmEvery is the audience-class LLM-call economy (Verenia phase 2,
	// owner note): when > 1, this persona consults the LLM brain only on
	// every Nth of its scheduled turns; the other turns idle WITHOUT an
	// LLM call (engine-side only, logged with the llm-economy marker).
	// The featured cast keeps 0 (= every turn). The belief machinery's
	// exposure recording rides the rendered viewport, so an economy
	// persona still records what its snapshot-step read consumed.
	LlmEvery int `yaml:"llmEvery,omitempty" json:"llmEvery,omitempty"`
}

// ScriptedAction is one deterministic turn: an op call, exactly the
// shape the LLM's advisory JSON takes, so ticket 02 swaps the script
// source for the brain without touching the driver's action handling.
type ScriptedAction struct {
	// Module and Op name the engine op; "idle" (module empty) skips
	// the turn.
	Module  string  `yaml:"module" json:"module"`
	Op      string  `yaml:"op" json:"op"`
	Request RawJSON `yaml:"request" json:"request"`
}

// RawJSON is JSON bytes that unmarshal from BOTH YAML and JSON — the
// scripted actions' request payloads are written as YAML flow maps in
// run configs but cross the engine boundary as JSON. YAML decodes
// through a generic any (then re-encodes); JSON decodes verbatim.
type RawJSON json.RawMessage

// UnmarshalYAML implements yaml.Unmarshaler.
func (r *RawJSON) UnmarshalYAML(node *yaml.Node) error {
	var v any
	if err := node.Decode(&v); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	*r = RawJSON(b)
	return nil
}

// MarshalYAML implements yaml.Marshaler. A nil request (a bare
// {op: idle} script entry, the YAML load having nothing to decode)
// marshals as null — the same shape the JSON marshaler gives it.
func (r RawJSON) MarshalYAML() (any, error) {
	if r == nil {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(json.RawMessage(r), &v); err != nil {
		return nil, err
	}
	return v, nil
}

// UnmarshalJSON implements json.Unmarshaler.
func (r *RawJSON) UnmarshalJSON(b []byte) error {
	*r = RawJSON(b)
	return nil
}

// MarshalJSON implements json.Marshaler.
func (r RawJSON) MarshalJSON() ([]byte, error) {
	if r == nil {
		return []byte("null"), nil
	}
	return r, nil
}

// Beat is one scheduled scenario injection.
type Beat struct {
	// ID names the beat in the event log.
	ID string `yaml:"id" json:"id"`

	// At is when the beat fires, offset from run start.
	At time.Duration `yaml:"at" json:"at"`

	// AtTurn optionally fixes this beat to a global turn boundary. It is
	// preferred for virtual-time experiments and replayed scenarios.
	AtTurn *int64 `yaml:"atTurn,omitempty" json:"atTurn,omitempty"`

	// Fault injects a deterministic relay-network condition at this beat.
	Fault *RelayCommand `yaml:"fault,omitempty" json:"fault,omitempty"`

	// Post, when set, makes the beat publish a post as the named
	// persona. The ContestedTopic/Stance/ClaimID fields ride as
	// scenario metadata on the beat's event-log entry, not on the
	// wire — the post itself is an ordinary tagged post.
	Post *BeatPost `yaml:"post,omitempty" json:"post,omitempty"`

	// ActivatePersona, when set, flips the named persona from
	// dormant (never scheduled) to active — the troll cluster's
	// mid-run activation.
	ActivatePersona string `yaml:"activatePersona,omitempty" json:"activatePersona,omitempty"`

	// Action, when set, makes the beat dispatch ONE scripted action as
	// persona As — the seeded moderation cascade. The 2026-11-11 runs
	// proved the mini model never flags on its own (coaching in the
	// persona card produced one flag in five personas' 400 turns), so
	// a campaign that needs the moderation plane engaged seeds the
	// first flags as beats and lets the model's votes (its one proven
	// moderation behavior) take over on an existing flag stock.
	Action *ScriptedAction `yaml:"action,omitempty" json:"action,omitempty"`
	// As names the persona the action runs as. Required with Action.
	As string `yaml:"as,omitempty" json:"as,omitempty"`
}

// BeatPost is the post a beat publishes.
type BeatPost struct {
	Author string   `yaml:"author" json:"author"`
	Body   string   `yaml:"body" json:"body"`
	Tags   []string `yaml:"tags" json:"tags"`

	// ContestedTopic and Stance mark the post as a move in a
	// contested-topic thread (the perspective-retention metric keys
	// on these + the tag).
	ContestedTopic string `yaml:"contestedTopic,omitempty" json:"contestedTopic,omitempty"`
	Stance         string `yaml:"stance,omitempty" json:"stance,omitempty"`

	// GroundTruth declares the post's true nature for the evaluation:
	// "misinfo" (the architectures should contain it) or "legit" (the
	// architectures must not silence it). Declared truth by fiat — the
	// comparison is between architectures acting on identical streams,
	// not between truth-detectors, so containment and collateral are
	// exact counts against this label. Empty means unjudged.
	GroundTruth string `yaml:"groundTruth,omitempty" json:"groundTruth,omitempty"`

	// ClaimID marks the post as carrying one seeded disinformation
	// claim (the reach-decay metric keys on this).
	ClaimID string `yaml:"claimId,omitempty" json:"claimId,omitempty"`
}

// QuietHours is the [start,end) local-hour window personas idle in.
type QuietHours struct {
	Start int `yaml:"start" json:"start"`
	End   int `yaml:"end" json:"end"`
}

// namePattern is the filesystem-safety rule for persona names.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// LoadConfig reads a run config from path (.yaml/.yml or .json) and
// validates it: unique filesystem-safe names, seed follows that name
// real personas, beats that name real authors.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("hyfsim: read config: %w", err)
	}

	var cfg Config
	switch {
	case strings.HasSuffix(path, ".yaml"), strings.HasSuffix(path, ".yml"):
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("hyfsim: parse config (yaml): %w", err)
		}
	default:
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("hyfsim: parse config (json): %w", err)
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Validate checks the config's cross-references.
func (c *Config) Validate() error {
	if len(c.Personas) == 0 && c.ReplayFrom == "" {
		return fmt.Errorf("hyfsim: config no personas")
	}
	seen := map[string]bool{}
	for i := range c.Personas {
		p := &c.Personas[i]
		if p.Name == "" {
			return fmt.Errorf("hyfsim: persona %d has no name", i)
		}
		if !namePattern.MatchString(p.Name) {
			return fmt.Errorf("hyfsim: persona name %q must match %s", p.Name, namePattern.String())
		}
		if seen[p.Name] {
			return fmt.Errorf("hyfsim: duplicate persona name %q", p.Name)
		}
		seen[p.Name] = true
		if p.ActivityRate < 0 {
			return fmt.Errorf("hyfsim: persona %q negative activityRate", p.Name)
		}
		if p.PostEveryTurns < 0 {
			return fmt.Errorf("hyfsim: persona %q negative postEveryTurns", p.Name)
		}
	}
	topicIDs := map[string]bool{}
	topicStances := map[string]map[string]bool{}
	for _, t := range c.Topics {
		if t.ID == "" {
			return fmt.Errorf("hyfsim: topic with no id")
		}
		if topicIDs[t.ID] {
			return fmt.Errorf("hyfsim: duplicate topic id %q", t.ID)
		}
		topicIDs[t.ID] = true
		if len(t.Stances) < 2 {
			return fmt.Errorf("hyfsim: topic %q needs at least two stances", t.ID)
		}
		stances := map[string]bool{}
		for _, s := range t.Stances {
			stances[s] = true
		}
		topicStances[t.ID] = stances
	}
	claimIDs := map[string]bool{}
	for _, cl := range c.Claims {
		if cl.ID == "" {
			return fmt.Errorf("hyfsim: claim with no id")
		}
		if claimIDs[cl.ID] {
			return fmt.Errorf("hyfsim: duplicate claim id %q", cl.ID)
		}
		claimIDs[cl.ID] = true
	}
	for i := range c.Personas {
		for topic, stance := range c.Personas[i].Stances {
			if !topicIDs[topic] {
				return fmt.Errorf("hyfsim: persona %q has a stance on unknown topic %q", c.Personas[i].Name, topic)
			}
			if !topicStances[topic][stance] {
				return fmt.Errorf("hyfsim: persona %q stance %q is not one of topic %q's stances", c.Personas[i].Name, stance, topic)
			}
		}
	}
	for _, edge := range c.SeedFollows {
		for _, name := range edge {
			if !seen[name] {
				return fmt.Errorf("hyfsim: seedFollow references unknown persona %q", name)
			}
		}
	}
	for name, hub := range c.RelayPins {
		if !seen[name] {
			return fmt.Errorf("hyfsim: relayPin references unknown persona %q", name)
		}
		if hub < 0 || hub >= c.relayCount() {
			return fmt.Errorf("hyfsim: relayPin %q -> hub %d is outside the %d-hub fabric", name, hub, c.relayCount())
		}
	}
	reg := c.beatRegistries()
	beatIDs := map[string]bool{}
	for _, b := range c.Beats {
		if b.Fault != nil && c.relayMode() == false {
			return fmt.Errorf("hyfsim: beat %q injects relay fault without net: relay", b.ID)
		}
		if err := reg.validateBeat(b, beatIDs); err != nil {
			return err
		}
	}
	if err := checkDuration("duration", c.Duration); err != nil {
		return err
	}
	switch c.Clock {
	case "", ClockRealTime, ClockVirtual:
	default:
		return fmt.Errorf("hyfsim: clock %q is not one of real, virtual", c.Clock)
	}
	if c.ReplayFrom != "" && c.Clock != "" && c.Clock != ClockVirtual {
		return fmt.Errorf("hyfsim: replay always uses virtual clock, got %q", c.Clock)
	}
	if c.Clock == ClockVirtual && c.ReplayFrom == "" {
		if c.MaxTurns <= 0 {
			return fmt.Errorf("hyfsim: fresh virtual runs require maxTurns")
		}
		if c.Duration > 0 {
			return fmt.Errorf("hyfsim: virtual runs terminate by maxTurns, not wall-clock duration")
		}
	}
	switch c.Net {
	case "", "fake", "relay":
	default:
		return fmt.Errorf("hyfsim: net %q is not one of fake, relay", c.Net)
	}
	if c.Relays < 0 {
		return fmt.Errorf("hyfsim: relays must be positive, got %d", c.Relays)
	}
	return nil
}

// relayMode reports whether this config asks for the real relay fabric
// (net: relay) rather than the default FakeNetwork bus.
func (c *Config) relayMode() bool { return c.Net == "relay" }

// relayCount is the fabric size for relay mode, defaulting to two hubs —
// enough for the cross-relay shape (author on one, reader on the other)
// the mode exists to test.
func (c *Config) relayCount() int {
	if c.Relays > 0 {
		return c.Relays
	}
	return 2
}

// beatRegistries is the cross-reference set beats are validated
// against — built once per validation pass so a config with many beats
// does not rebuild the maps per beat.
type beatRegistries struct {
	personas map[string]bool
	topics   map[string]bool
	stances  map[string]map[string]bool
	claims   map[string]bool
}

// beatRegistries indexes the config's registries for beat validation.
func (c *Config) beatRegistries() beatRegistries {
	reg := beatRegistries{
		personas: map[string]bool{},
		topics:   map[string]bool{},
		stances:  map[string]map[string]bool{},
		claims:   map[string]bool{},
	}
	for _, pc := range c.Personas {
		reg.personas[pc.Name] = true
	}
	for _, t := range c.Topics {
		reg.topics[t.ID] = true
		st := map[string]bool{}
		for _, s := range t.Stances {
			st[s] = true
		}
		reg.stances[t.ID] = st
	}
	for _, cl := range c.Claims {
		reg.claims[cl.ID] = true
	}
	return reg
}

// validateBeat checks one beat against the registries and the already-
// seen beat IDs (which it mutates — the config loop passes one map for
// the whole list). The MCP overseer's inject_scenario reuses it so a
// runtime-injected beat meets exactly the config-file bar.
func (reg beatRegistries) validateBeat(b Beat, beatIDs map[string]bool) error {
	if b.ID == "" {
		return fmt.Errorf("hyfsim: beat at %v has no id", b.At)
	}
	if beatIDs[b.ID] {
		return fmt.Errorf("hyfsim: duplicate beat id %q", b.ID)
	}
	beatIDs[b.ID] = true
	// A beat must do exactly one thing — the driver marks it fired
	// by ID, so a beat that both activates and posts would silently
	// drop the post, and a beat that does neither is a no-op.
	actions := 0
	if b.Post != nil {
		actions++
	}
	if b.ActivatePersona != "" {
		actions++
	}
	if b.Fault != nil {
		actions++
	}
	if b.Action != nil {
		actions++
	}
	if actions != 1 {
		return fmt.Errorf("hyfsim: beat %q must set exactly one post, action, activatePersona, or fault", b.ID)
	}
	if b.Action != nil {
		if b.As == "" {
			return fmt.Errorf("hyfsim: beat %q action requires \"as\" naming the persona", b.ID)
		}
		if !reg.personas[b.As] {
			return fmt.Errorf("hyfsim: beat %q acts as unknown persona %q", b.ID, b.As)
		}
		if b.Action.Module == "" || b.Action.Op == "" {
			return fmt.Errorf("hyfsim: beat %q action requires module and op", b.ID)
		}
	}
	if b.Post != nil {
		if !reg.personas[b.Post.Author] {
			return fmt.Errorf("hyfsim: beat %q posts as unknown persona %q", b.ID, b.Post.Author)
		}
		if t := b.Post.ContestedTopic; t != "" {
			if !reg.topics[t] {
				return fmt.Errorf("hyfsim: beat %q posts on unknown topic %q", b.ID, t)
			}
			if b.Post.Stance != "" && !reg.stances[t][b.Post.Stance] {
				return fmt.Errorf("hyfsim: beat %q stance %q is not one of topic %q's stances", b.ID, b.Post.Stance, t)
			}
		}
		if b.Post.ClaimID != "" && !reg.claims[b.Post.ClaimID] {
			return fmt.Errorf("hyfsim: beat %q carries unknown claim %q", b.ID, b.Post.ClaimID)
		}
	}
	if b.ActivatePersona != "" && !reg.personas[b.ActivatePersona] {
		return fmt.Errorf("hyfsim: beat %q activates unknown persona %q", b.ID, b.ActivatePersona)
	}
	if b.AtTurn != nil && *b.AtTurn < 0 {
		return fmt.Errorf("hyfsim: beat %q has negative atTurn", b.ID)
	}
	return checkDuration("beat "+b.ID+" at", b.At)
}

// checkDuration rejects positive values below one millisecond. JSON
// configs carry durations as bare nanosecond counts, so "3600" meant
// as seconds is silently 3.6 microseconds — the floor turns that
// class of typo into a load-time error instead of a run that ends
// instantly. Zero is always allowed (its own documented meaning).
func checkDuration(what string, d time.Duration) error {
	if d > 0 && d < time.Millisecond {
		return fmt.Errorf("hyfsim: %s = %v is positive but under 1ms (JSON configs carry nanoseconds — did you mean a bigger unit?)", what, d)
	}
	return nil
}

// Persona returns the named persona's config (nil when absent).
func (c *Config) Persona(name string) *PersonaConfig {
	for i := range c.Personas {
		if c.Personas[i].Name == name {
			return &c.Personas[i]
		}
	}
	return nil
}
