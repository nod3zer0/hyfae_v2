// Package engine is the composition root — the host that constructs
// modules, hands each one its Context, dispatches operations to them, and
// delivers matching events to their declared subscriptions.
//
// Adding a module never requires a change to this package: New accepts a
// plain map of module.ModuleInfo, typically module.Registered() at process
// startup, but any map works — which is what lets tests construct an
// engine around a module declared entirely in the test file.
package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"os"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/acceptedgroup"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// installedSubscription is a module's subscription plus the module.Context
// it was collected against, so re-evaluating Filter and calling Handle on
// delivery sees the same substrate the module itself was provisioned with.
type installedSubscription struct {
	moduleID string
	sub      module.Subscription
	modCtx   module.Context
}

// Engine is the running composition root. The zero value is not usable —
// construct one with New.
type Engine struct {
	mu sync.RWMutex

	instances map[string]module.Module
	infos     map[string]module.ModuleInfo
	ops       map[string]map[string]module.Operation      // moduleID -> opName -> Operation
	subs      map[string]map[string]installedSubscription // moduleID -> subName -> subscription

	signer    identity.Signer
	publisher messaging.Publisher
	store     repository.Store
	dataDir   string
	notifier  module.Notifier
	logger    *slog.Logger
	// now is module.Context's clock. nil means time.Now (the zero
	// Option never assigns). Overridable only so a test can make
	// same-second timestamp collisions deterministic — every other
	// caller takes the real clock.
	now func() time.Time

	ctx    context.Context
	cancel context.CancelFunc

	// workers tracks running module.Worker goroutines; Shutdown waits for
	// it before Cleanup runs.
	workers sync.WaitGroup
	// inFlight tracks calls currently executing inside Handle or
	// DeliverEvent, so Shutdown cannot run Cleanup concurrently with a
	// module's own handler still using whatever Cleanup releases.
	inFlight sync.WaitGroup

	shutdownMu   sync.Mutex
	shutdown     bool
	shutdownOnce sync.Once
	shutdownDone chan struct{}
	shutdownErr  error
}

// Option configures an Engine at construction.
type Option func(*Engine)

// WithNotifier overrides the engine's default notifier.
func WithNotifier(n module.Notifier) Option {
	return func(e *Engine) { e.notifier = n }
}

// WithSigner configures the identity every module's Context.Identity
// resolves to. Without it, or with a nil signer, Context.Identity is
// nil — an engine boots fine with no identity yet (e.g. before one has
// been generated or restored); modules that need to sign are responsible
// for checking ctx.Identity != nil. A typed-nil signer (e.g. a nil
// *identity.LocalSigner obtained from a zero-value Identity that hasn't
// been populated yet) is normalized to a true nil, so that check works
// regardless of which concrete Signer type produced the nil.
func WithSigner(s identity.Signer) Option {
	return func(e *Engine) { e.signer = normalizeNilable(s) }
}

// SetSigner updates the identity every module's Context.Identity
// resolves to from this point on. An identity restore calls this and
// then Restart on every module that needs to see it — Restart alone
// re-runs Provision/Validate but reads whatever signer is currently
// configured, so SetSigner is what actually changes it.
func (e *Engine) SetSigner(s identity.Signer) {
	e.mu.Lock()
	e.signer = normalizeNilable(s)
	e.mu.Unlock()
}

// WithPublisher configures the transport every module's Context.Seal
// publishes through. Without one, or with a nil publisher, Context.Seal
// is nil — a module that needs to send an encrypted message is
// responsible for checking. Normalized the same way WithSigner
// normalizes a typed-nil Signer, for the same reason.
func WithPublisher(p messaging.Publisher) Option {
	return func(e *Engine) { e.publisher = normalizeNilable(p) }
}

// SetPublisher updates the transport every module's Context.Seal
// publishes through from this point on — the Publisher equivalent of
// SetSigner, for when a real transport becomes available only after
// boot (e.g. relay connections established asynchronously).
func (e *Engine) SetPublisher(p messaging.Publisher) {
	e.mu.Lock()
	e.publisher = normalizeNilable(p)
	e.mu.Unlock()
}

// WithStore configures the persistent storage every module's Context.Store
// resolves to. Without one, or with a nil store, Context.Store is nil — a
// module that needs storage is expected to fail its own Validate rather
// than nil-dereference on first use. Fixed at boot: unlike the signer and
// publisher, nothing in this codebase yet needs to swap the store out from
// under a running engine, so there is no SetStore.
func WithStore(s repository.Store) Option {
	return func(e *Engine) { e.store = normalizeNilable(s) }
}

// WithDataDir configures the filesystem path every module's Context.DataDir
// resolves to. Empty (the default) means unset — a module that needs a
// data directory decides for itself what that means, matching how an empty
// DataDir has always meant "current working directory" for the pre-v3
// engine. Fixed at boot, like WithStore.
func WithDataDir(dir string) Option {
	return func(e *Engine) { e.dataDir = dir }
}

// normalizeNilable collapses a nil pointer boxed in a non-nil interface
// value down to a true nil interface, so callers can rely on a plain
// "!= nil" check regardless of the concrete type that produced the nil.
func normalizeNilable[T any](v T) T {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr && rv.IsNil() {
		var zero T
		return zero
	}
	return v
}

// WithLogger overrides the engine's default logger.
func WithLogger(l *slog.Logger) Option {
	return func(e *Engine) { e.logger = l }
}

// WithNow overrides the clock module.Context hands modules. Production
// never passes it; a test that needs two writes to land on strictly
// different timestamps (DM ordering, last-write-wins assertions) uses
// it to step the clock deterministically instead of sleeping.
func WithNow(now func() time.Time) Option {
	return func(e *Engine) { e.now = now }
}

// New boots every module in infos through five phases, applied to every
// module before the next phase starts for any of them:
//
//  1. construct — every module's New() runs, so Context.Module can
//     resolve any sibling by ID regardless of registration order. A
//     resolved sibling is guaranteed to exist; it is not yet guaranteed
//     to be provisioned or validated if resolved during another module's
//     own Provision.
//  2. provision — Provision runs for every module that implements it.
//  3. validate — Validate runs for every module that implements it. A
//     failure here aborts before any module's background work has
//     started, matching Validator's documented guarantee.
//  4. collect — Operations and Subscriptions are read from every module.
//  5. run — Worker.Run starts, in a supervised goroutine, for every
//     module that implements it.
//
// If provisioning or validation fails for any module, every module
// already provisioned is cancelled, waited on, and cleaned up in reverse
// order, and New returns the failure.
func New(infos map[string]module.ModuleInfo, opts ...Option) (*Engine, error) {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		instances:    make(map[string]module.Module, len(infos)),
		infos:        make(map[string]module.ModuleInfo, len(infos)),
		ops:          make(map[string]map[string]module.Operation, len(infos)),
		subs:         make(map[string]map[string]installedSubscription, len(infos)),
		notifier:     &module.MemoryNotifier{},
		logger:       slog.Default(),
		ctx:          ctx,
		cancel:       cancel,
		shutdownDone: make(chan struct{}),
	}
	for _, opt := range opts {
		opt(e)
	}

	order := make([]string, 0, len(infos))
	for id, info := range infos {
		e.infos[id] = info
		e.instances[id] = info.New()
		order = append(order, id)
	}

	abort := func(bootErr error, provisioned []string) (*Engine, error) {
		cancel()
		e.workers.Wait()
		for i := len(provisioned) - 1; i >= 0; i-- {
			if cu, ok := e.instances[provisioned[i]].(module.CleanerUpper); ok {
				if err := cu.Cleanup(); err != nil {
					e.logger.Error("cleanup after failed boot", "module", provisioned[i], "error", err)
				}
			}
		}
		return nil, bootErr
	}

	var provisioned []string
	for _, id := range order {
		if p, ok := e.instances[id].(module.Provisioner); ok {
			if err := p.Provision(e.contextFor(id)); err != nil {
				return abort(fmt.Errorf("provision %q: %w", id, err), provisioned)
			}
		}
		provisioned = append(provisioned, id)
	}

	e.wireAcceptedGroupStorage()

	for _, id := range order {
		if v, ok := e.instances[id].(module.Validator); ok {
			if err := v.Validate(); err != nil {
				return abort(fmt.Errorf("validate %q: %w", id, err), provisioned)
			}
		}
	}

	for _, id := range order {
		e.collect(id, e.instances[id])
	}

	for _, id := range order {
		if w, ok := e.instances[id].(module.Worker); ok {
			e.runWorker(id, w)
		}
	}

	return e, nil
}

// wireAcceptedGroupStorage is the only rating-to-storage integration point.
// Modules remain independently testable and lightweight fixtures omitting one
// side retain literal-tag behavior.
func (e *Engine) wireAcceptedGroupStorage() {
	resolver, ok := e.instances["rating"].(acceptedgroup.Resolver)
	if !ok {
		return
	}
	if target, ok := e.instances["storage"].(interface{ SetAliasGroupResolver(acceptedgroup.Resolver) }); ok {
		target.SetAliasGroupResolver(resolver)
	}
	if target, ok := e.instances["retention"].(interface{ SetAliasGroupResolver(acceptedgroup.Resolver) }); ok {
		target.SetAliasGroupResolver(resolver)
		if reconciler, ok := target.(interface {
			AcceptedAliasGroupsChanged(context.Context, [][]string, [][]string) error
		}); ok {
			if source, ok := e.instances["rating"].(interface {
				SetAliasGroupChangeHook(func(context.Context, [][]string, [][]string) error)
			}); ok {
				source.SetAliasGroupChangeHook(reconciler.AcceptedAliasGroupsChanged)
			}
		}
	}
}

// contextFor builds the module.Context handed to a specific module. A
// module resolved via ctx.Module is guaranteed to have been constructed
// (phase 1 runs for every module before phase 2 begins for any of them),
// but during another module's own Provision it is not yet guaranteed to
// have been provisioned or validated itself — only Operations,
// Subscriptions, and Run are guaranteed to see every module fully booted.
func (e *Engine) contextFor(id string) module.Context {
	e.mu.RLock()
	signer := e.signer
	publisher := e.publisher
	store := e.store
	dataDir := e.dataDir
	e.mu.RUnlock()

	var seal messaging.Sealer
	if signer != nil && publisher != nil {
		seal = messaging.NewSealer(signer, publisher)
	}

	now := e.now
	if now == nil {
		now = time.Now
	}

	return module.NewContext(module.ContextParams{
		Parent:   e.ctx,
		Identity: signer,
		Seal:     seal,
		Publish:  publisher,
		Store:    store,
		DataDir:  dataDir,
		Notify:   boundNotifier{moduleID: id, next: e.notifier},
		Log:      e.logger.With("module", id),
		Now:      now,
		Resolve: func(target string) (any, error) {
			e.mu.RLock()
			defer e.mu.RUnlock()
			inst, ok := e.instances[target]
			if !ok {
				return nil, fmt.Errorf("engine: unknown module %q (forgotten import?)", target)
			}
			return inst, nil
		},
	})
}

// collect reads a module's Operations and Subscriptions and installs
// them, overwriting any prior entries for the same module rather than
// appending — this is what makes Restart idempotent instead of
// duplicating.
func (e *Engine) collect(id string, inst module.Module) {
	// contextFor takes e.mu itself (to read the current signer), so it
	// must run before this function takes its own lock below — otherwise
	// a module with a Subscriber capability self-deadlocks the moment it
	// has any subscriptions at all.
	var modCtx module.Context
	sub, isSubscriber := inst.(module.Subscriber)
	if isSubscriber {
		modCtx = e.contextFor(id)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if h, ok := inst.(module.Handler); ok {
		opMap := make(map[string]module.Operation)
		for _, op := range h.Operations() {
			opMap[op.Name] = op
		}
		e.ops[id] = opMap
	}

	if isSubscriber {
		subMap := make(map[string]installedSubscription, len(e.subs[id]))
		for _, s := range sub.Subscriptions() {
			subMap[s.Name] = installedSubscription{moduleID: id, sub: s, modCtx: modCtx}
		}
		e.subs[id] = subMap
	}
}

// runWorker starts a module's background work in a supervised goroutine:
// panics are recovered and logged rather than crashing the process, and
// Shutdown waits for every worker to return before running Cleanup.
func (e *Engine) runWorker(id string, w module.Worker) {
	e.workers.Add(1)
	go func() {
		defer e.workers.Done()
		defer func() {
			if r := recover(); r != nil {
				e.logger.Error("worker panicked", "module", id, "panic", r)
			}
		}()
		if err := w.Run(e.ctx); err != nil && e.ctx.Err() == nil {
			e.logger.Error("worker exited with error", "module", id, "error", err)
		}
	}()
}

// beginCall admits one Handle/DeliverEvent call, unless the engine is
// shutting down, in which case it refuses. Admission and the shutdown
// flag are checked under the same lock so a call can never start after
// Shutdown has begun waiting for in-flight calls to finish.
func (e *Engine) beginCall() bool {
	e.shutdownMu.Lock()
	defer e.shutdownMu.Unlock()
	if e.shutdown {
		return false
	}
	e.inFlight.Add(1)
	return true
}

// Handle dispatches an operation call to the named module and operation.
func (e *Engine) Handle(ctx context.Context, moduleID, operation string, payload []byte) ([]byte, error) {
	if !e.beginCall() {
		return nil, fmt.Errorf("engine: shutting down")
	}
	defer e.inFlight.Done()

	e.mu.RLock()
	_, exists := e.instances[moduleID]
	opMap, hasOps := e.ops[moduleID]
	e.mu.RUnlock()
	if !exists {
		return nil, fmt.Errorf("engine: unknown module %q (forgotten import?)", moduleID)
	}
	if !hasOps {
		return nil, fmt.Errorf("engine: module %q exposes no operations", moduleID)
	}
	op, ok := opMap[operation]
	if !ok {
		return nil, fmt.Errorf("engine: unknown operation %q on module %q", operation, moduleID)
	}
	return op.Invoke(ctx, payload)
}

// maxIngestEventSize bounds one event's serialized size at the engine
// ingest seam (the sweep's security H3). Emission budgets count events,
// never bytes: without a byte bound, five 32 MiB revisions per hour per
// key is within every per-kind budget while writing ~320 MiB/hour of
// durable rows (content plus raw_event, stored twice). 256 KiB covers
// every kind this engine carries now that wiki and community no longer
// boot (their large revisions were the only legitimate oversized kind).
const maxIngestEventSize = 256 << 10

// DeliverEvent hands an event to every installed subscription whose
// filter matches it. This is the seam a real transport (relays, direct
// peer sessions) delivers into — for now it is called directly, by tests
// and eventually by whatever ticket wires up live connections.
//
// The size cap (the sweep's security H3) holds here: an event whose
// serialized form exceeds maxIngestEventSize is dropped before any
// module handler — and any store write — sees it. Emission budgets
// count events, never bytes; the serialized size is the honest measure
// because tag inflation and content bulk both count, and a rejected
// event costs one JSON serialization against the DB writes it would
// otherwise drive.
//
// No engine lock is held while calling a module's Filter or Handle:
// both are module-supplied closures that may legitimately call
// Context.Module, which itself takes the same lock, and holding it across
// a re-entrant call is a documented deadlock hazard for sync.RWMutex once
// a writer is queued.
func (e *Engine) DeliverEvent(evt *nostr.Event) {
	if evt != nil && len(evt.Serialize()) > maxIngestEventSize {
		e.logger.Error("event exceeds the ingest size cap", "kind", evt.Kind, "pubkey", evt.PubKey, "bytes", len(evt.Serialize()))
		return
	}
	if !e.beginCall() {
		return
	}
	defer e.inFlight.Done()

	e.mu.RLock()
	candidates := make([]installedSubscription, 0)
	for _, subMap := range e.subs {
		for _, inst := range subMap {
			candidates = append(candidates, inst)
		}
	}
	e.mu.RUnlock()

	for _, inst := range candidates {
		matched := inst.sub.Filter(inst.modCtx).Matches(evt)
		if os.Getenv("HYFSIM_NOTICE_TRACE") != "" && evt.Kind == 1 {
			log.Printf("dispatch-trace: evt=%.8s module=%s sub=%s matched=%v", evt.ID[:8], inst.moduleID, inst.sub.Name, matched)
		}
		if !matched {
			continue
		}
		if err := inst.sub.Handle(inst.modCtx, evt); err != nil {
			e.logger.Error("subscription handler error", "module", inst.moduleID, "subscription", inst.sub.Name, "error", err)
		}
	}
}

// DeliverWireEvent is the ingest seam for untrusted bytes (the sweep's
// security M6). DeliverEvent's dispatch assumes the caller checked the
// event's authenticity — true of today's go-nostr relay loop, which
// verifies before delivery, but an invariant held only by convention
// until this method existed. A wire transport that forgot its check
// would have handed the engine attacker-chosen rows with no trace; the
// check here fails closed instead. The event id hash is checked first
// (cheap sha256) and the signature second (one secp256k1 verify per
// delivered event — negligible against the DB writes it guards).
func (e *Engine) DeliverWireEvent(evt *nostr.Event) bool {
	if evt == nil {
		return false
	}
	if !evt.CheckID() {
		e.logger.Error("wire event failed the id check", "kind", evt.Kind, "pubkey", evt.PubKey)
		return false
	}
	ok, err := evt.CheckSignature()
	if err != nil || !ok {
		e.logger.Error("wire event failed the signature check", "kind", evt.Kind, "pubkey", evt.PubKey, "error", err)
		return false
	}
	e.DeliverEvent(evt)
	return true
}

// SubscriptionFilters evaluates every installed subscription's Filter and
// returns the union of their kinds, sorted and deduplicated. A transport
// standing up one wire subscription to feed DeliverEvent asks this for
// the kinds it needs on the wire — over-matching on purpose, because each
// module's own Filter stays authoritative for what actually dispatches.
// An engine whose modules declare no subscriptions at all (or only
// author/p-tag-scoped ones with no kinds) yields nil: the caller decides
// what that means for it, not the engine.
func (e *Engine) SubscriptionFilters() []int {
	e.mu.RLock()
	kinds := make(map[int]struct{}, len(e.subs))
	for _, subMap := range e.subs {
		for _, inst := range subMap {
			for _, k := range inst.sub.Filter(inst.modCtx).Kinds {
				kinds[k] = struct{}{}
			}
		}
	}
	e.mu.RUnlock()

	if len(kinds) == 0 {
		return nil
	}
	out := make([]int, 0, len(kinds))
	for k := range kinds {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// SubscriptionTagFilters returns the declared single-letter tag constraints
// by kind, for transports that combine module subscriptions into wire REQs.
// Multiple tag maps for one kind are alternatives (separate REQs, ORed by the
// relay); values inside one tag map retain the Filter's ordinary AND-between-
// letters semantics. A kind absent from the map has no declared subscription;
// an empty tag map represents an untagged, deliberately broad subscription.
// The transport must still subscribe to every SubscriptionFilters kind and
// must keep DeliverEvent's local Filter checks: this method carries the
// narrowing information that was previously lost by the kinds union.
func (e *Engine) SubscriptionTagFilters() map[int][]nostr.TagMap {
	e.mu.RLock()
	defer e.mu.RUnlock()

	out := make(map[int][]nostr.TagMap)
	seen := make(map[string]struct{})
	for _, subMap := range e.subs {
		for _, inst := range subMap {
			filter := inst.sub.Filter(inst.modCtx)
			// TagMap contains strings only; encoding/json sorts its keys,
			// making this a stable deduplication and ordering token.
			wire, _ := json.Marshal(filter.Tags)
			for _, kind := range filter.Kinds {
				if len(filter.Tags) == 0 {
					out[kind] = []nostr.TagMap{{}}
					continue // one untagged consumer makes further constraints redundant
				}
				if len(out[kind]) == 1 && len(out[kind][0]) == 0 {
					continue
				}
				alternatives := e.expandAcceptedTagFilters(filter.Tags)
				for _, tags := range alternatives {
					wire, _ = json.Marshal(tags)
					key := fmt.Sprintf("%d/%s", kind, wire)
					if _, duplicate := seen[key]; duplicate {
						continue
					}
					seen[key] = struct{}{}
					out[kind] = append(out[kind], tags)
				}
			}
		}
	}
	for kind := range out {
		sort.Slice(out[kind], func(i, j int) bool {
			a, _ := json.Marshal(out[kind][i])
			b, _ := json.Marshal(out[kind][j])
			return string(a) < string(b)
		})
	}
	return out
}

// Restart re-runs a module's Provision and Validate (whichever it
// implements) and re-collects its subscriptions and operations, replacing
// its previous entries rather than adding to them. This is what an
// identity restore triggers — the old design's equivalent produced
// duplicate subscriptions on every restore because registration was
// additive; here it cannot be, because collect always overwrites by
// (module, name) key. Validate runs again for the same reason it runs
// during New: Provision alone does not guarantee the module is in a
// state it would accept.
func (e *Engine) Restart(ctx context.Context, moduleID string) error {
	e.mu.RLock()
	inst, ok := e.instances[moduleID]
	e.mu.RUnlock()
	if !ok {
		return fmt.Errorf("engine: unknown module %q (forgotten import?)", moduleID)
	}

	if p, ok := inst.(module.Provisioner); ok {
		if err := p.Provision(e.contextFor(moduleID)); err != nil {
			return fmt.Errorf("restart %q: provision: %w", moduleID, err)
		}
	}
	if v, ok := inst.(module.Validator); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("restart %q: validate: %w", moduleID, err)
		}
	}
	e.collect(moduleID, inst)
	return nil
}

// Shutdown stops admitting new Handle/DeliverEvent calls immediately,
// then — exactly once, regardless of how many times or with how many
// different contexts Shutdown is called — cancels every worker's
// context, waits for workers and any already-in-flight call to finish,
// and calls Cleanup on every module that implements it, in reverse
// registration order.
//
// If ctx expires before that work finishes, Shutdown returns ctx.Err(),
// but the work keeps running in the background and does complete: a
// later call to Shutdown (even after a prior one timed out) waits on the
// same result rather than repeating or skipping the work.
func (e *Engine) Shutdown(ctx context.Context) error {
	e.shutdownOnce.Do(func() {
		e.shutdownMu.Lock()
		e.shutdown = true
		e.shutdownMu.Unlock()
		e.cancel()

		go func() {
			e.workers.Wait()
			e.inFlight.Wait()

			e.mu.RLock()
			ids := make([]string, 0, len(e.instances))
			for id := range e.instances {
				ids = append(ids, id)
			}
			e.mu.RUnlock()

			var firstErr error
			for i := len(ids) - 1; i >= 0; i-- {
				if cu, ok := e.instances[ids[i]].(module.CleanerUpper); ok {
					if err := cu.Cleanup(); err != nil && firstErr == nil {
						firstErr = fmt.Errorf("cleanup %q: %w", ids[i], err)
					}
				}
			}
			e.shutdownErr = firstErr
			close(e.shutdownDone)
		}()
	})

	select {
	case <-e.shutdownDone:
		return e.shutdownErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

// boundNotifier fills in Notification.Module from the owning module's ID,
// so a module can never notify as another module.
type boundNotifier struct {
	moduleID string
	next     module.Notifier
}

func (b boundNotifier) Notify(ctx context.Context, n module.Notification) error {
	n.Module = b.moduleID
	return b.next.Notify(ctx, n)
}
