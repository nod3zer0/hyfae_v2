// Package topic implements topic→relay discovery (ticket 10) over
// kind:30002 signaling, per ADR 0013: a client that finds a relay useful
// for a tag says so as an ordinary, signed, parameterized-replaceable
// Nostr event, and readers weigh those signals by their own trust in the
// signaler — never by an unweighted count. The payload is exactly the
// pair (relay URL, tag): the tag rides as the `d` coordinate (one event
// per signaler+tag, so re-issuing replaces rather than appends — that is
// the retraction convention) and as a `t` tag, each endorsed relay as an
// `r` tag. Issuing a signal is deliberately not a statement that the
// signaler *reads* the tag — the meaning is "this relay serves this tag
// well", nothing about what anyone reads.
//
// Composition contract with ticket 04's convergence (the ticket's fourth
// criterion): convergence stays the sole decider of *coverage* — nothing
// here touches SelectByCoverageOutbox or the relay set it picks.
// Discovery only ADDs relays to the connected set for a tag: adopted
// relays are recorded in NetworkView as discovered per-tag candidates
// (what ticket 20's routing reads) and connected immediately, so a client
// can reach a relay it wasn't previously using for a tag it cares about —
// alongside, never instead of, the coverage selection.
//
// The spec named the network package as this component's home; it lives
// here instead because the same spec mandates subscribing to kind:30002
// "through the engine's normal subscription machinery," and
// module.Subscriber is a module-only capability — nothing in the network
// package can hold an engine subscription. The relay-coordination state
// the spec wanted kept beside the signaler (the adopted per-tag relay
// set) does live in the network package: NetworkView's discovered-relay
// surface, written only by this module.
//
// Known, accepted gap in the per-read recompute: adoption is re-run on
// every candidates read and every signal ingest, but Convergence's own
// ticks read the adopted set without recomputing weights — a relay
// adopted while its signaler was trusted stays connected until that tag
// is next read or signalled. Bounded by maxAdoptedRelays per tag, and
// the candidates answer itself is always honest. Fixing it would require
// Convergence calling back into this module, inverting the composition
// contract above.
//
// Trust model (ADR 0008/0009): the weight is the reader's per-tag trust
// in the signaler, consumed at exactly one hop — reader's trust in
// signaler, full stop. A signal never creates trust and never propagates
// through the trust vector. There is no persistent signal store for v1:
// signals are held in memory for the session and the weight is recomputed
// from the trust graph on each read, so a stale signal from a
// since-departed friend carries no weight. Self-signaling needs no trust
// edge — you always trust yourself.
package topic

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// KindSignal is Nostr's relay-list kind, reused per ADR 0011's
// reuse-by-default policy — a topic signal is a one-entry relay list
// annotated with a tag. Listed on ADR 0023's reused-but-loaded table.
const KindSignal = 30002

// maxAdoptedRelays caps how many signal-endorsed relays are adopted per
// tag, matching the network layer's BudgetTagRelays intent: a handful
// of well-chosen relays per topic, not everyone's suggestion. It stays a
// topic-layer const on purpose: this bounds what the signal STORE will
// hold per tag (ticket 20), while the network symbol bounds what one plan
// may fan out to — the two are cousins by intent, not one number, and the
// ratchet only moves numbers that share a reader.
const maxAdoptedRelays = 2

// HostID names the sibling pseudo-module the topic module resolves at
// Provision for the composition root's NetworkView/ConnectionManager —
// the same host the relay and rendezvous modules use.
const HostID = "relayhost"

// Host is what the composition root (or a test) registers under HostID.
type Host interface {
	View() *network.NetworkView
	Conn() *network.ConnectionManager
}

// Topic is the v3 module.
type Topic struct {
	mu  sync.RWMutex
	st  state
	sig map[string]map[string]signalSet // signaler pubkey -> tag -> latest edition
	// editionMu serializes this node's own edition publishes
	// (build-sign-publish-commit) independently of mu: mu cannot be
	// held across Publish because the publish fan-out re-enters the
	// module synchronously (ingestSignal takes mu), and without ANY
	// lock two concurrent self-editions would both build on the same
	// pre-edition set and the second commit would drop the first's
	// relay. editionMu closes that window without the deadlock.
	editionMu sync.Mutex

	// Auto-signal state (network-pooling ticket 03). autoMu guards the
	// interest set alone — the own-posts handler writes it per delivered
	// note, a different cadence than every other field. autoEnabled is the
	// quiet-mode switch: OFF by default, the privacy-conservative reading
	// of the spec's open question (opt-in first — publishing tag routing
	// advice reveals reading interest, and the gate only ever covers tags
	// already public through own posts).
	autoMu       sync.Mutex
	autoInterest map[string]time.Time // tag -> when last posted under it
	autoEnabled  bool
}

// state is the module's substrate, snapshotted under mu — the same
// pattern rating uses. Everything Provision captured.
type state struct {
	self     string
	view     *network.NetworkView
	conn     *network.ConnectionManager
	wotStore repository.WoTRepository
	// wotCache backs signalerWeight's read (ticket 16): the per-call
	// Rehydrate behind every candidate scoring is now one rehydrate
	// per (trust-write epoch, UTC day). The doc's "revoking trust
	// takes effect on the very next read" claim holds through the
	// write-counter epoch — a revoke bumps it, the next read rebuilds.
	wotCache *wot.CachedEngine
	signer   identity.Signer
	publish  messaging.Publisher
}

// signalSet is one signaler's latest edition for one tag: the relays it
// currently endorses, replaced wholesale by each newer edition.
type signalSet struct {
	relays    []string
	updatedAt int64
}

func init() {
	module.Register(&Topic{})
}

// HyfaeModule identifies the module to the registry.
func (*Topic) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "topic",
		New: func() module.Module { return &Topic{} },
	}
}

var (
	_ module.Provisioner = (*Topic)(nil)
	_ module.Validator   = (*Topic)(nil)
	_ module.Handler     = (*Topic)(nil)
	_ module.Subscriber  = (*Topic)(nil)
)

// Provision pulls the host's NetworkView and ConnectionManager from the
// sibling relayhost pseudo-module. The WoT store is captured when one is
// configured — trust weights are re-read from it on every candidates
// call, never cached, so a direct-trust change takes effect immediately.
func (t *Topic) Provision(ctx module.Context) error {
	anyMod, err := ctx.Module(HostID)
	if err != nil {
		return fmt.Errorf("topic: %q not registered: %w", HostID, err)
	}
	host, ok := anyMod.(Host)
	if !ok {
		return fmt.Errorf("topic: %q does not satisfy topic.Host", HostID)
	}

	var st state
	st.view = host.View()
	st.conn = host.Conn()
	if ctx.Store != nil {
		st.wotStore = ctx.Store.WoT()
	}
	st.wotCache = wot.NewCachedEngine()
	if ctx.Identity != nil {
		st.self = ctx.Identity.Pubkey()
		st.signer = ctx.Identity
	}
	st.publish = ctx.Publish
	t.mu.Lock()
	t.st = st
	t.mu.Unlock()
	t.autoMu.Lock()
	if t.autoInterest == nil {
		t.autoInterest = map[string]time.Time{}
	}
	t.autoMu.Unlock()
	return nil
}

// Validate rejects an engine whose composition root forgot the host
// module — the module would nil-dereference on first use otherwise.
func (t *Topic) Validate() error {
	st := t.snapshot()
	if st.view == nil || st.conn == nil {
		return fmt.Errorf("topic: no NetworkView/ConnectionManager (is %q registered?)", HostID)
	}
	return nil
}

func (t *Topic) snapshot() state {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.st
}

// Operations exposes the module's wire surface.
func (t *Topic) Operations() []module.Operation {
	return []module.Operation{
		module.Op("signal", t.handleSignal),
		module.Op("retract", t.handleRetract),
		module.Op("autoSignals", t.handleAutoSignals),
		module.Op("candidates", t.handleCandidates),
	}
}

// SignalRequest asks the client to signal that relay is useful for tag.
type SignalRequest struct {
	Tag   string `json:"tag"`
	Relay string `json:"relay"`
}

// SignalResponse reports the signed edition that went out.
type SignalResponse struct {
	Tag       string   `json:"tag"`
	Relays    []string `json:"relays"`
	Published bool     `json:"published"`
}

// RetractRequest withdraws the signal for (tag, relay).
type RetractRequest struct {
	Tag   string `json:"tag"`
	Relay string `json:"relay"`
}

// RetractResponse reports the signed edition that went out.
type RetractResponse struct {
	Tag       string   `json:"tag"`
	Relays    []string `json:"relays"`
	Published bool     `json:"published"`
}

// CandidatesRequest asks for the relay candidates known for tag, ordered
// by WoT weight, most trusted first. Max <= 0 means no cap.
type CandidatesRequest struct {
	Tag string `json:"tag"`
	Max int    `json:"max,omitempty"`
}

// Candidate is one relay one or more trusted peers signalled for a tag,
// with the reader's combined weight behind it.
type Candidate struct {
	Relay     string   `json:"relay"`
	Weight    float64  `json:"weight"`
	Signalers []string `json:"signalers"`
}

// CandidatesResponse carries the per-tag candidates.
type CandidatesResponse struct {
	Tag        string      `json:"tag"`
	Candidates []Candidate `json:"candidates"`
}

func (t *Topic) handleSignal(ctx context.Context, req SignalRequest) (SignalResponse, error) {
	tag, relay := normalizeTag(req.Tag), strings.TrimSpace(req.Relay)
	if tag == "" {
		return SignalResponse{}, fmt.Errorf("topic: tag is required")
	}
	if relay == "" {
		return SignalResponse{}, fmt.Errorf("topic: relay is required")
	}
	resp, err := t.publishEdition(ctx, tag, func(existing []string) []string {
		return appendUnique(existing, relay)
	})
	if err != nil {
		return SignalResponse{}, err
	}
	// Adopt immediately: ticket 20's feed routing reads the discovered
	// surface, and a caller that signals and then reads a tag feed in the
	// same breath must not need a candidates call in between for its own
	// signal to be in effect (self-signals carry implicit full trust, so
	// nothing about the adoption is uncertain).
	st := t.snapshot()
	if st.view != nil {
		t.adoptFor(st, tag)
	}
	return resp, nil
}

func (t *Topic) handleRetract(ctx context.Context, req RetractRequest) (RetractResponse, error) {
	tag, relay := normalizeTag(req.Tag), strings.TrimSpace(req.Relay)
	if tag == "" {
		return RetractResponse{}, fmt.Errorf("topic: tag is required")
	}
	if relay == "" {
		return RetractResponse{}, fmt.Errorf("topic: relay is required")
	}
	resp, err := t.publishEdition(ctx, tag, func(existing []string) []string {
		out := make([]string, 0, len(existing))
		for _, r := range existing {
			if r != relay {
				out = append(out, r)
			}
		}
		return out
	})
	if err != nil {
		return RetractResponse{}, err
	}
	// Re-adopt after a retraction too: the edition shrank, and ticket
	// 20's routing must see the shrunken set (or, if this was the last
	// relay, the cleared tag) on the very next read.
	st := t.snapshot()
	if st.view != nil {
		t.adoptFor(st, tag)
	}
	return RetractResponse{Tag: resp.Tag, Relays: resp.Relays, Published: resp.Published}, nil
}

// publishEdition signs and publishes the node's current kind:30002
// edition for tag, after applying mutate to the previous edition's relay
// set (read from the in-memory index, which also holds this node's own
// editions — self-signaling is allowed and encouraged, and the reader's
// own signal set must be as durable as anyone else's for the session).
// One event per signaler+tag: the replaceable coordinate is the tag, so
// an edition replaces rather than appends — that is the retraction
// convention.
//
// The index mutates only AFTER the event is signed and published (a
// failed sign or publish leaves the previous edition authoritative in
// memory — a failed retract must not leave the relay still signalled
// locally, and a failed signal must not claim an edition that never
// went out). editionMu holds the whole build-sign-publish-commit
// sequence, so a concurrent self-edition always builds on the first's
// committed set, not a stale read.
func (t *Topic) publishEdition(ctx context.Context, tag string, mutate func(existing []string) []string) (SignalResponse, error) {
	t.editionMu.Lock()
	defer t.editionMu.Unlock()
	st := t.snapshot()

	t.mu.RLock()
	existing := append([]string(nil), t.sig[st.self][tag].relays...)
	t.mu.RUnlock()
	updated := mutate(existing)

	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindSignal,
		CreatedAt: nostr.Now(),
	}
	evt.Tags = append(evt.Tags, nostr.Tag{"d", tag}, nostr.Tag{"t", tag})
	for _, relay := range updated {
		evt.Tags = append(evt.Tags, nostr.Tag{"r", relay})
	}
	if st.signer == nil {
		return SignalResponse{}, fmt.Errorf("topic: no identity configured")
	}
	if err := st.signer.Sign(&evt); err != nil {
		return SignalResponse{}, fmt.Errorf("topic: sign: %w", err)
	}

	published := true
	if st.publish != nil {
		if err := st.publish.Publish(ctx, evt); err != nil {
			published = false
		}
	}

	// Commit only on a real publish (published=false means the edition
	// never went out; the previous edition stays authoritative in
	// memory, so a retry rebuilds from it rather than double-counting,
	// and a retracted-but-failed relay keeps its old signal). A nil
	// publisher (storeless tests) commits: there is no wire to fail.
	if published || st.publish == nil {
		t.mu.Lock()
		t.sig = ensureSignalMap(t.sig, st.self)
		t.sig[st.self][tag] = signalSet{relays: updated, updatedAt: nowUnix()}
		t.mu.Unlock()
	}
	return SignalResponse{Tag: tag, Relays: updated, Published: published}, nil
}

// Subscriptions ingests other parties' kind:30002 signals — the
// public-relay baseline per the spec's implementation decisions. Each
// new edition replaces the signaler's previous one for its tag
// wholesale (that is what parameterized-replaceable means), guarded by
// created_at so a stale edition arriving late cannot resurrect a
// retracted relay.
func (t *Topic) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "signals",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{KindSignal}}
			},
			Handle: t.ingestSignal,
		},
		{
			// Network-pooling ticket 02: NIP-66 relay-discovery events —
			// third-party monitors' tag→relay knowledge, ingested as
			// monitor-keyed signals (same adoption machinery, unknown
			// monitor weighs zero). Read-only: this leg never emits.
			Name: "relay-monitors",
			Filter: func(module.Context) nostr.Filter {
				return nostr.Filter{Kinds: []int{network.KindRelayDiscovery}}
			},
			Handle: t.ingestMonitorSignal,
		},
		{
			// Network-pooling ticket 03: this node's own kind:1 posts —
			// the interest gate's evidence. The tags of a node's own posts
			// are already public (the post is on the wire); recording them
			// here is what lets the auto-signal leg publish routing advice
			// only for tags whose interest is already disclosed.
			Name: "own-posts",
			Filter: func(mctx module.Context) nostr.Filter {
				self := ""
				if mctx.Identity != nil {
					self = mctx.Identity.Pubkey()
				}
				// A nil identity (an engine built without one) leaves an
				// empty author: matches nothing, never everything.
				return nostr.Filter{Kinds: []int{1}, Authors: []string{self}}
			},
			Handle: t.ingestOwnPost,
		},
	}
}

func (t *Topic) ingestSignal(ctx module.Context, evt *nostr.Event) error {
	dTag, tTag := evt.Tags.Find("d"), evt.Tags.Find("t")
	if len(dTag) < 2 || normalizeTag(dTag[1]) == "" {
		ctx.Log.Debug("malformed topic signal: no d coordinate", "pubkey", evt.PubKey)
		return nil
	}
	tag := normalizeTag(dTag[1])
	// The spec's payload is a relay-address tag PLUS a t tag; an edition
	// missing either half of the pair is not a topic signal.
	if len(tTag) < 2 || normalizeTag(tTag[1]) != tag {
		ctx.Log.Debug("malformed topic signal: t tag missing or inconsistent with d coordinate",
			"pubkey", evt.PubKey, "tag", tag)
		return nil
	}

	var relays []string
	for _, tg := range evt.Tags {
		if len(tg) >= 2 && tg[0] == "r" && strings.TrimSpace(tg[1]) != "" {
			relays = append(relays, strings.TrimSpace(tg[1]))
		}
	}

	t.mu.Lock()
	// Strictly older only: two editions inside the same second are not
	// ordered by created_at, and parameterized-replaceable semantics leave
	// same-timestamp arrival order undefined — last arrived wins.
	if set, ok := t.sig[evt.PubKey][tag]; ok && int64(evt.CreatedAt) < set.updatedAt {
		t.mu.Unlock()
		return nil // stale edition, not this signaler's latest word
	}
	t.sig = ensureSignalMap(t.sig, evt.PubKey)
	t.sig[evt.PubKey][tag] = signalSet{relays: relays, updatedAt: int64(evt.CreatedAt)}
	t.mu.Unlock()

	if st := t.snapshot(); st.view != nil {
		t.adoptFor(st, tag)
	}
	return nil
}

// adoptFor recomputes the adopted relay set for tag from the current
// signal index, weighted by the live trust graph, and records the
// winners into NetworkView as discovered relays (the per-tag candidates
// ticket 20's routing reads) and connects them. Signals from this node
// itself count with implicit self-trust; every other signaler needs
// positive weight — no trust, no effect.
func (t *Topic) adoptFor(st state, tag string) {
	candidates := t.computeCandidates(st, tag, maxAdoptedRelays)

	adopted := make([]network.Relay, 0, len(candidates))
	for _, c := range candidates {
		// A user-disabled relay never adopts, even when every trusted
		// peer signals it: the off-verdict outranks the tag's routing
		// (the convergence plan's own rule, IsUserDisabled skips there
		// too). Registering or dialing it here would silently re-enable
		// what the user turned off — the verdict must hold against
		// peer pressure, not just against the plan.
		if st.view.IsUserDisabled(c.Relay) {
			continue
		}
		adopted = append(adopted, network.Relay{
			ID:        c.Relay,
			Addresses: []network.Address{{Transport: network.TransportWSS, Addr: c.Relay}},
			Type:      network.RelayTemp,
		})
	}
	st.view.SetDiscoveredRelays(tag, adopted)

	for _, rel := range adopted {
		_ = st.conn.Connect(rel)
	}
}

// computeCandidates turns the signal index into weighted candidates for
// tag: each relay's weight is the sum of the reader's per-tag trust in
// each signaler currently endorsing it, self-signals counting full
// weight. Result ordered most-trusted first, ties broken by relay for
// determinism.
func (t *Topic) computeCandidates(st state, tag string, max int) []Candidate {
	// Deep-copy the signalers that have an edition for tag while holding
	// the read lock: the iteration and the per-signaler trust lookups run
	// after release, and ingestSignal/publishEdition write into these
	// same inner maps concurrently under the write lock — iterating a
	// live reference is a concurrent-map crash, not just a tear.
	type endorsement struct {
		signaler string
		relays   []string
	}
	t.mu.RLock()
	var sets []endorsement
	for signaler, tags := range t.sig {
		if set, ok := tags[tag]; ok {
			sets = append(sets, endorsement{
				signaler: signaler,
				relays:   append([]string(nil), set.relays...),
			})
		}
	}
	t.mu.RUnlock()

	scores := make(map[string]float64)
	signalers := make(map[string][]string)
	for _, set := range sets {
		w := 0.0
		if set.signaler == st.self {
			w = 1.0
		} else if st.wotStore != nil {
			w = t.signalerWeight(st, tag, set.signaler)
		}
		if w <= 0 {
			continue // no trust in the signaler: no effect, not a count
		}
		for _, relay := range set.relays {
			scores[relay] += w
			signalers[relay] = append(signalers[relay], set.signaler)
		}
	}

	out := make([]Candidate, 0, len(scores))
	for relay, weight := range scores {
		sorted := append([]string(nil), signalers[relay]...)
		sort.Strings(sorted)
		out = append(out, Candidate{Relay: relay, Weight: weight, Signalers: sorted})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Weight != out[j].Weight {
			return out[i].Weight > out[j].Weight
		}
		return out[i].Relay < out[j].Relay
	})
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

// signalerWeight returns the reader's own current trust in signaler
// under tag — per-tag where the trust graph has tag granularity, falling
// back to overall trust otherwise. Served from the shared cached engine
// (ticket 16): recomputed when the store's trust-write epoch moves (so
// revoking trust takes effect on the very next read — a revoke bumps the
// counter) or the UTC day rolls (so decay is served at current-time
// exactness), never per call.
func (t *Topic) signalerWeight(st state, tag, signaler string) float64 {
	engine, err := st.wotCache.Get(context.Background(), st.wotStore)
	if err != nil {
		return 0
	}
	if score, found := engine.GetScore(tag, signaler); found {
		return score
	}
	return engine.OverallScore(signaler)
}

// handleCandidates reports the weighted relay candidates for a tag.
// Re-running adoption here is what makes the per-read trust recompute
// observable in the adopted set, not just in the response: a relay whose
// every signaler's trust was revoked since the last ingest stops being
// adopted the moment anyone asks.
func (t *Topic) handleCandidates(_ context.Context, req CandidatesRequest) (CandidatesResponse, error) {
	tag := normalizeTag(req.Tag)
	if tag == "" {
		return CandidatesResponse{}, fmt.Errorf("topic: tag is required")
	}
	st := t.snapshot()
	if st.view != nil {
		t.adoptFor(st, tag)
	}
	return CandidatesResponse{Tag: tag, Candidates: t.computeCandidates(st, tag, req.Max)}, nil
}

// ensureSignalMap guarantees the signaler and tag levels of m exist.
func ensureSignalMap(m map[string]map[string]signalSet, signaler string) map[string]map[string]signalSet {
	if m == nil {
		m = make(map[string]map[string]signalSet)
	}
	if m[signaler] == nil {
		m[signaler] = make(map[string]signalSet)
	}
	return m
}

// appendUnique appends s if not already present.
func appendUnique(list []string, s string) []string {
	for _, existing := range list {
		if existing == s {
			return list
		}
	}
	return append(list, s)
}

// normalizeTag applies the same basic normalization every module uses
// (ADR 0010): trim + lowercase, nothing more.
func normalizeTag(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func nowUnix() int64 {
	return nostr.Now().Time().Unix()
}
