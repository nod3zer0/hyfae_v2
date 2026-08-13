package rendezvous

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// Relay bridging (Pulse Mode): when this node receives a new post from a followed
// author, it republishes the exact signed event to its own topic relays where that
// author isn't already a direct NIP-65 publisher. This is the real-time delivery path
// — no new event kind, no round trip. See features/09-Data-Routing-Sync-Architecture.md
// and the plan in .claude/plans for the full design rationale.
const (
	bridgeCooldown  = 45 * time.Second // per-(author, relay): coalesce a burst of posts
	bridgeDedupTTL  = 60 * time.Second // per-(event, relay): skip if recently bridged
)

// Bridger holds the manager/evaluator references bridging needs, both of which only
// become available after RegisterSync has already registered the subscription (the
// manager doesn't exist until relay.StartupSync runs, and the evaluator doesn't exist
// until StartEvaluator runs) — mirrors the SetManager pattern used by every other
// service in this codebase (e.g. pkg/twitter's Service.SetManager) for the same
// "constructed early, wired later" ordering constraint.
type Bridger struct {
	db *store.DB

	mu        sync.Mutex
	mgr       *relay.Manager
	evaluator *Evaluator

	cooldownMu sync.Mutex
	cooldowns  map[string]time.Time // key: author+"|"+relayURL

	dedupMu sync.Mutex
	dedup   map[string]time.Time // key: eventID+"|"+relayURL
}

func newBridger(db *store.DB) *Bridger {
	return &Bridger{
		db:        db,
		cooldowns: make(map[string]time.Time),
		dedup:     make(map[string]time.Time),
	}
}

var (
	bridgerMu sync.Mutex
	bridgers  = make(map[*store.DB]*Bridger)
)

// getOrCreateBridger returns one Bridger per *store.DB (i.e. per engine/process
// instance), keyed by the db pointer, so RegisterSync (called early, possibly more
// than once via identity.OnRestore) and StartEvaluator (called later, once the
// manager/evaluator exist) always operate on the same Bridger instance for a given
// engine — without needing to be wired together explicitly by
// cmd/hyfae_ffi/engine.go. A single process-wide singleton would be wrong here: the
// testbench (and any other multi-engine-per-process context) creates several
// independent engines, each with its own *store.DB and *relay.Manager, in the same
// process — a shared instance would leak one engine's manager into another's.
func getOrCreateBridger(db *store.DB) *Bridger {
	bridgerMu.Lock()
	defer bridgerMu.Unlock()
	if b, ok := bridgers[db]; ok {
		return b
	}
	b := newBridger(db)
	bridgers[db] = b
	return b
}

func (b *Bridger) SetManager(mgr *relay.Manager) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.mgr = mgr
}

func (b *Bridger) SetEvaluator(e *Evaluator) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.evaluator = e
}

// handleNewPost is the relay.Subscription handler for Kind 1 events from followed
// authors. It decides which of this node's topic relays should receive a bridged copy
// of the post and republishes the exact signed event to each.
func (b *Bridger) handleNewPost(ctx context.Context, ev *nostr.Event) {
	b.mu.Lock()
	mgr := b.mgr
	evaluator := b.evaluator
	b.mu.Unlock()

	if mgr == nil || evaluator == nil {
		return // not wired up yet (still starting up) — nothing to bridge to
	}

	selection := evaluator.GetCurrentSelection()
	if selection == nil || len(selection.TopicRelays) == 0 {
		return
	}

	outboxRelays, err := b.db.Q.GetUserOutboxRelays(ctx, ev.PubKey)
	if err != nil {
		log.Printf("[rendezvous] bridge: failed to load outbox relays for %s: %v", short(ev.PubKey), err)
		return
	}
	directOutbox := make(map[string]bool, len(outboxRelays))
	for _, url := range outboxRelays {
		directOutbox[nostr.NormalizeURL(url)] = true
	}

	var targets []string
	for _, relayURL := range bridgeCandidates(selection.TopicRelays, directOutbox) {
		if !b.shouldBridge(ev.PubKey, ev.ID, nostr.NormalizeURL(relayURL)) {
			continue
		}
		targets = append(targets, relayURL)
	}

	if len(targets) == 0 {
		return
	}

	mgr.PublishToURLs(ctx, *ev, targets)
	log.Printf("[rendezvous] bridged post %s from %s to %d topic relay(s)", short(ev.ID), short(ev.PubKey), len(targets))
}

// shouldBridge applies the per-(author,relay) cooldown and the per-(event,relay) dedup
// cache, recording both on a positive decision so the caller doesn't need to.
func (b *Bridger) shouldBridge(authorPub, eventID, relayURL string) bool {
	now := time.Now()

	cooldownKey := authorPub + "|" + relayURL
	b.cooldownMu.Lock()
	if last, ok := b.cooldowns[cooldownKey]; ok && now.Sub(last) < bridgeCooldown {
		b.cooldownMu.Unlock()
		return false
	}
	b.cooldownMu.Unlock()

	dedupKey := eventID + "|" + relayURL
	b.dedupMu.Lock()
	if last, ok := b.dedup[dedupKey]; ok && now.Sub(last) < bridgeDedupTTL {
		b.dedupMu.Unlock()
		return false
	}
	b.dedup[dedupKey] = now
	b.dedupMu.Unlock()

	b.cooldownMu.Lock()
	b.cooldowns[cooldownKey] = now
	b.cooldownMu.Unlock()

	return true
}

// bridgeCandidates returns the subset of topicRelays that don't already have the
// author as a direct NIP-65 outbox publisher — a pure function so the targeting
// decision is testable without a live db/manager/evaluator. directOutbox keys must
// already be normalized (nostr.NormalizeURL).
func bridgeCandidates(topicRelays []string, directOutbox map[string]bool) []string {
	var candidates []string
	for _, relayURL := range topicRelays {
		if directOutbox[nostr.NormalizeURL(relayURL)] {
			continue // author already publishes here directly — bridging would be redundant
		}
		candidates = append(candidates, relayURL)
	}
	return candidates
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}
