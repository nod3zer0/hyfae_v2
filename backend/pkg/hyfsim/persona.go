package hyfsim

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Persona is one simulated user: a name, the identity it signs with,
// its engine, its store, and the small live state the driver keeps
// between turns (rolling memory, follow graph handle for seeding).
type Persona struct {
	Name string

	// feedRank is the Verenia ablation's arm switch (ExperimentControls.
	// FeedRank): false strips the viewport's rank block — the sim's
	// composedFeedRequest sends the bare request and the module's
	// rank-less path (recency plus the hot weave) answers, the
	// baseline-Nostr feed. True (every existing scenario's default)
	// keeps the rank block and the trust-guarded composition.
	feedRank bool

	identity *identity.Identity
	eng      *engine.Engine
	store    *sqlstore.SQLStore
	closed   *atomic.Bool
	follows  *social.FollowGraph

	// media is the persona's own media module instance — exposed
	// because the serve half of the WebRTC tier stands on it
	// (OpenServe), and webrtcSrc is that tier's rung, installed in the
	// ladder before HTTP for every relay-fabric persona in production
	// order. Both stay nil on the fake wire. An installed-but-unstood
	// webrtcSrc is inert by construction: unwired it declines with
	// os.ErrNotExist, and the ladder walks exactly as it did before
	// the rung existed — which is what lets the fabric tests opt in
	// per persona (relayleg.Stand) without reshaping every other run.
	media     *media.Media
	webrtcSrc *media.WebRTCSource

	// Relay-fabric fields (net: relay): the persona's production
	// network stack, its pinned home hub, and the teardown handle that
	// stops the pump and stack before engine shutdown. All zero on the
	// FakeNetwork wire.
	stack   *relayStack
	home    network.Relay
	stopNet func()

	// netState is this persona's coordination recorder and snapshot source
	// (relays-as-trackers ticket 08): the same object the sim's Backfill and
	// Fulfiller report into, exported per snapshot to netstate.jsonl so a
	// budget assertion reads a field instead of re-counting the wire. Nil on
	// the fake wire and for --no-backfill, where the legs never stood.
	netState *network.NetState

	// catchup is the persona's Backfill/Fulfiller pair (relay fabric only,
	// absent under --no-backfill). It uses the relay want-list protocol for all
	// event discovery and retrieval.
	catchup *simCatchup

	// card is the persona's system-prompt material (traits, stances),
	// fixed at config load.
	card string

	// memory is the persona's rolling event memory — bounded, appended
	// by the driver after each turn, and persisted with the run state
	// so a resumed run continues with its history intact.
	memory []string

	// lastAction summarizes the persona's previous turn for the next
	// prompt (empty before the first turn).
	lastAction string

	// memoryLimit is this persona's rolling-memory bound, resolved from
	// the run config at boot (W7, Verenia SPEC). Zero (unwired persona,
	// tests) keeps the historical constant via Remember's guard.
	memoryLimit int

	// belief is phase 2's durable per-claim belief state (Verenia SPEC
	// "Phase 2 — belief machinery"). Nil when Config.Beliefs is nil —
	// the phase-1 behavior, no machinery at all.
	belief *beliefVector
}

// Pubkey is the persona's identity on the wire.
func (p *Persona) Pubkey() string { return p.identity.Signer.Pubkey() }

// Mnemonic is the persona's persisted identity material — the resume
// path stores it in the run's identity file; the run state never holds
// private keys in any other form.
func (p *Persona) Mnemonic() string { return p.identity.Mnemonic }

// Engine exposes the persona's engine for read paths (snapshots, MCP
// tools). Write paths go through Act so the event log sees them all.
func (p *Persona) Engine() *engine.Engine { return p.eng }

// Store exposes the persona's store for read-only inspection (metrics,
// snapshots) and the seeded state the driver writes before turn one.
func (p *Persona) Store() *sqlstore.SQLStore { return p.store }

// NetState exposes the persona's coordination snapshot source — the
// diagnostics read the scenarios' per-plane health assertions use
// (subscription-liveness ticket 06's measurement model). Nil under
// --no-backfill.
func (p *Persona) NetState() *network.NetState {
	if p.catchup == nil {
		return nil
	}
	return p.catchup.netState
}

// Follows exposes the follow graph handle for seed-time edge writes —
// the same graph the relayhost sibling handed the modules.
func (p *Persona) Follows() *social.FollowGraph { return p.follows }

// Card is the persona's prompt card.
func (p *Persona) Card() string { return p.card }

// Memory returns a copy of the persona's rolling memory.
func (p *Persona) Memory() []string {
	out := make([]string, len(p.memory))
	copy(out, p.memory)
	return out
}

// Remember appends one memory entry, bounded to memoryLimit entries
// (oldest dropped) — the persona prompt carries the recent past, not
// the whole run.
func (p *Persona) Remember(entry string) {
	limit := p.memoryLimit
	if limit <= 0 {
		limit = memoryLimit
	}
	p.memory = append(p.memory, entry)
	if len(p.memory) > limit {
		p.memory = p.memory[len(p.memory)-limit:]
	}
}

// LastAction is what the persona did on its previous turn.
func (p *Persona) LastAction() string { return p.lastAction }

// SetLastAction records the turn summary for the next prompt.
func (p *Persona) SetLastAction(s string) { p.lastAction = s }

// memoryLimit is the default bound on the rolling memory a persona
// prompt carries (W7, Verenia SPEC): MemoryLimit in the run config
// overrides it per run; zero keeps the historical 30.
const memoryLimit = 30

// memoryLimitFor resolves the persona's memory bound: the run config's
// MemoryLimit when set, else the historical constant.
func memoryLimitFor(cfg *Config) int {
	if cfg != nil && cfg.MemoryLimit > 0 {
		return cfg.MemoryLimit
	}
	return memoryLimit
}

// Act dispatches one op through the persona's engine — the single
// write path every simulated action takes, so the event log can wrap
// it and nothing bypasses engine.Handle.
func (p *Persona) Act(ctx context.Context, moduleID, operation string, payload []byte) ([]byte, error) {
	return p.eng.Handle(ctx, moduleID, operation, payload)
}

// ActJSON is Act with marshaling: req may be any JSON-marshalable value
// (nil for no payload), resp (if non-nil) is unmarshaled into.
func (p *Persona) ActJSON(ctx context.Context, moduleID, operation string, req, resp any) error {
	var payload []byte
	if req != nil {
		b, err := json.Marshal(req)
		if err != nil {
			return fmt.Errorf("hyfsim: marshal %s.%s request: %w", moduleID, operation, err)
		}
		payload = b
	}
	out, err := p.Act(ctx, moduleID, operation, payload)
	if err != nil {
		return err
	}
	if resp != nil && len(out) > 0 {
		if err := json.Unmarshal(out, resp); err != nil {
			return fmt.Errorf("hyfsim: unmarshal %s.%s response: %w", moduleID, operation, err)
		}
	}
	return nil
}

// close tears the persona down: engine first (Shutdown drains workers
// and in-flight calls), then the store. Called by World.Shutdown in
// reverse order; idempotent by engine.Shutdown's own contract, and the
// store close is guarded by the engine being the only concurrent user.
func (p *Persona) close() {
	if p.closed != nil {
		p.closed.Store(true)
	}
	if p.stopNet != nil {
		// Subscriptions first, then the stack's services: a pump
		// delivering into a closed store would only log, but a pump
		// delivering after engine.Shutdown races the engine's own
		// drain, so the network half dies before the engine's.
		p.stopNet()
	}
	_ = p.eng.Shutdown(context.Background())
	_ = p.store.Close()
}

// seedOutbox records on this persona's view the fact a real client
// would only hold after a NIP-65 introduction: that target publishes on
// target's home hub (the follow module never fetches relay lists, and
// the 10002 carrying that fact has no path to this node before it is
// connected to the target's relay — the chicken-and-egg the relay
// topology spec leaves to ticket 03 to measure, not to dodge). The
// harness knows the whole topology because it built it; seeding the
// fact deterministically keeps every downstream mechanism — coverage
// selection, the follow-replan's authors-scoped REQ dialing the target
// hub, convergence's target set — the real thing under test. No-op on
// the fake wire.
//
// Callers seed before the follow.add op so the OnFollowsChanged pump
// replan the op fires plans with the fact already in the view.
func (p *Persona) seedOutbox(target *Persona) {
	if p.stack == nil || target.home.ID == "" {
		return
	}
	p.stack.view.SetRelayList(target.Pubkey(),
		[]network.Relay{withRelayType(target.home, network.RelayOutbox)})
	// The live coverage pass, not the five-minute tick: a followed
	// author's relay should join this node's connection pool now.
	p.stack.convergence.Kick()
}

// seedOutboxByID is seedOutbox for an arbitrary pubkey — the scale
// gate's static population (signed identities without engines) whose
// NIP-65 rows the follower's view must learn for the posts leg and the
// maintenance queries to plan their hubs.
func (p *Persona) seedOutboxByID(pubkey string, home network.Relay) {
	if p.stack == nil || home.ID == "" {
		return
	}
	p.stack.view.SetRelayList(pubkey,
		[]network.Relay{withRelayType(home, network.RelayOutbox), withRelayType(home, network.RelayInbox)})
}

// strongestTag returns the persona's strongest interest tag: the modal
// tag over their own rating history — the tags of the posts they chose
// to engage with, the same history the composed feed's stance model
// learns from — falling back to the modal tag over their own posts,
// "" when the persona has neither yet. Ties break alphabetically so
// the same store always composes the same feed. A failed read is no
// tag, never a failed turn: the viewport falls back to the default
// recency feed.
func (p *Persona) strongestTag(ctx context.Context) string {
	counts := map[string]int{}
	rated, err := p.store.Ratings().ListByRater(ctx, p.Pubkey(), "", 1000)
	switch {
	case err == nil && len(rated) > 0:
		for _, r := range rated {
			for _, tag := range r.Tags {
				counts[tag]++
			}
		}
	default:
		// No ratings to learn from (or the read failed): what the
		// persona posts about is the remaining interest signal.
		notes, err := p.store.Notes().ListByAuthor(ctx, p.Pubkey())
		if err != nil {
			return ""
		}
		for _, n := range notes {
			if n.Kind != 1 {
				continue // a comment rides its root's tags; interests are posts
			}
			for _, tag := range n.Tags {
				counts[tag]++
			}
		}
	}
	best, bestN := "", 0
	for tag, n := range counts {
		if n > bestN || (n == bestN && tag < best) {
			best, bestN = tag, n
		}
	}
	return best
}

// subscribedTags reads the persona's persisted exact-tag subscriptions
// (retention.subscription.set / interest.set) — W1's fix: the viewport
// must route through what the persona subscribed to, not just what they
// rated. Sorted for determinism; empty when nothing is subscribed.
func (p *Persona) subscribedTags(ctx context.Context) []string {
	rows, err := p.store.Retention().ListActiveInterests(ctx)
	if err != nil {
		return nil // a read failure surfaces nothing; strongestTag remains the fallback
	}
	tags := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Kind == "exact-tag" && row.Subscribed && row.Value != "" {
			tags = append(tags, row.Value)
		}
	}
	sort.Strings(tags)
	return tags
}

// composedFeedRequest is the viewport's post.feed request (ADR 0033's
// measurement half): over the persona's strongest interest tag with
// rank params left at every default — the defaults are exactly what a
// run must exercise — or the bare recency feed when the persona has no
// tag history yet. The returned tag names what was composed ("" for
// the default feed) so the prompt header and the snapshot can say it.
//
// W1 (Verenia SPEC): when the persona holds persisted tag
// subscriptions, the viewport routes through them — `tags: [...]`
// (any-of), the multitab set field — because a subscription that never
// moves the feed is a subscription that influences nothing. The
// strongest-rating tag remains the fallback when the subscription set
// is empty (a persona who has never subscribed keeps today's shape).
func (p *Persona) composedFeedRequest(ctx context.Context, limit int) (map[string]any, string) {
	req := map[string]any{"limit": limit}
	// The arm switch: a rank-less viewport omits the rank key entirely —
	// the module's Rank==nil branch answers with recency plus the hot
	// weave, the baseline the ablation's no-guards arm measures. The
	// subscription routing (W1) is unaffected: a plain Nostr client's
	// tag feeds exist in every arm.
	if p.feedRank {
		if subs := p.subscribedTags(ctx); len(subs) > 0 {
			req["tags"] = subs
			req["rank"] = map[string]any{}
			return req, strings.Join(subs, ",")
		}
	} else {
		if subs := p.subscribedTags(ctx); len(subs) > 0 {
			req["tags"] = subs
			return req, strings.Join(subs, ",")
		}
	}
	tag := p.strongestTag(ctx)
	if tag == "" {
		// No tag history (no ratings, no posts, no subscriptions): the
		// viewport composes over the followed authors — the social graph
		// is the remaining interest signal, and the author path is a
		// first-class feed request (an unscoped all-tags read is a caller
		// error, never a fallback). No follows either: the request stays
		// bare and the read fails honestly ("a feed request needs a tag,
		// a tag set, or an author set") — a persona who follows nobody
		// and reads nothing has no feed, and the prompt says so.
		if follows := p.follows.Following(p.Pubkey()); len(follows) > 0 {
			sort.Strings(follows)
			req["authors"] = follows
			if p.feedRank {
				req["rank"] = map[string]any{}
			}
			return req, strings.Join(follows, ",")
		}
		return req, ""
	}
	req["tag"] = tag
	if p.feedRank {
		req["rank"] = map[string]any{}
	}
	return req, tag
}

// ComposedFeedRequestForTest exposes composedFeedRequest to the
// external test package (composed_viewport_test.go lives in hyfsim_test):
// the request map and the composed tag name, exactly the internals.
func (p *Persona) ComposedFeedRequestForTest(ctx context.Context) (map[string]any, string) {
	return p.composedFeedRequest(ctx, 10)
}
