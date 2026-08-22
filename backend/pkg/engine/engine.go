// Package engine is the transport-neutral core of the backend. It owns the
// database, the module router, the relay stack, and the push-event fan-out, and
// exposes them through a small API (New / Handle / Subscribe / Shutdown) that any
// frontend transport can drive — the CGo/FFI shim in cmd/hyfae_ffi and the HTTP
// server in cmd/httpapi are both thin wrappers over an *Engine.
package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/bazaar"
	uchat "nod3zer0/hyfae-v2/backend/pkg/chat"
	"nod3zer0/hyfae-v2/backend/pkg/comment"
	"nod3zer0/hyfae-v2/backend/pkg/core"
	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/market"
	"nod3zer0/hyfae-v2/backend/pkg/media"
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/reddit"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/router"
	"nod3zer0/hyfae-v2/backend/pkg/stories"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

// Config controls engine startup.
type Config struct {
	// DataDir is where the SQLite database lives. Empty means the current
	// working directory ("local.db").
	DataDir string
}

// EngineRequest is the wire envelope for an inbound request. Transports that
// need request/response correlation (e.g. the FFI shim) carry RequestID; the
// engine itself only cares about Module/Operation/Payload.
type EngineRequest struct {
	RequestID int             `json:"requestId"`
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

// EngineEvent is the wire envelope for anything the engine emits — both
// request/response results (built by transports) and module-initiated push
// events (built by emit and delivered through Subscribe).
type EngineEvent struct {
	Type      string          `json:"type"`
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	RequestID int             `json:"requestId"`
	JobID     *int            `json:"jobId"`
	Payload   json.RawMessage `json:"payload"`
}

// managerAware is implemented by modules that need the live relay Manager wired
// in once relay startup finishes (it happens asynchronously after registration).
type managerAware interface {
	SetManager(*relay.Manager)
}

// Engine is one instance of the backend core. Construct with New; it is safe for
// concurrent use.
type Engine struct {
	db     *store.DB
	router *router.EngineRouter

	ctx    context.Context
	cancel context.CancelFunc

	relayMu  sync.Mutex
	relayMgr *relay.Manager

	// modules registered during New, used for the SetManager fan-out.
	modules []router.Module

	subMu sync.RWMutex
	subs  map[int]func(EngineEvent)
	subID int
}

// New builds and starts an Engine: it opens the database, registers every
// module, wires relay subscriptions, and kicks off relay connection in the
// background. It returns once registration is complete; relay connectivity and
// the rendezvous module come up asynchronously afterwards.
func New(cfg Config) (*Engine, error) {
	dbPath := "local.db"
	if cfg.DataDir != "" {
		dbPath = filepath.Join(cfg.DataDir, "hyfae.db")
	}
	log.Printf("Opening database at: %s", dbPath)

	db, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("engine: open database: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	e := &Engine{
		db:     db,
		router: router.NewEngineRouter(),
		ctx:    ctx,
		cancel: cancel,
		subs:   make(map[int]func(EngineEvent)),
	}

	// Create the relay pool and subscription registry BEFORE module
	// registration: the pool is used immediately by some modules' historical
	// backfill goroutines, and the registry accumulates subscriptions that
	// StartupSync reads once all modules have registered.
	relayPool := relay.InitPool(ctx)
	relayRegistry := relay.NewRegistry()

	// Create network service once and reuse it (avoid duplicate instances).
	netSvc := network.NewService(db)

	// register wraps router.Register + tracks the module for the SetManager
	// fan-out, and records the first registration error so New can abort.
	var regErr error
	register := func(name string, m router.Module) {
		if regErr != nil {
			return
		}
		if err := e.router.Register(name, m); err != nil {
			regErr = fmt.Errorf("engine: register %q: %w", name, err)
			return
		}
		e.modules = append(e.modules, m)
	}

	// Core modules.
	register("core", core.NewService(db))
	register("network", netSvc)
	relaySvc := relay.NewService(db)
	register("relay", relaySvc)
	identitySvc := identity.NewService(db)
	register("identity", identitySvc)

	// Feature modules.
	register("media", media.NewService(db, cfg.DataDir))
	swarmSvc := swarm.NewService(db, cfg.DataDir)
	register("swarm", swarmSvc)
	register("twitter", twitter.NewService(db))
	register("reddit", reddit.NewService(db))
	register("wiki", wiki.NewService(db))
	register("comment", comment.NewService(db))
	register("stories", stories.NewService(db))

	// Marketplace + messaging modules (need the emit closure).
	register("market", market.NewService(db))
	register("bazaar", bazaar.NewService(db))
	chatSvc := uchat.NewService(db, e.emit)
	register("chat", chatSvc)
	friendshipSvc := friendship.NewService(db, e.emit)
	register("friendship", friendshipSvc)

	if regErr != nil {
		cancel()
		db.Close()
		return nil, regErr
	}

	chatSvc.SetPool(relayPool)

	// Each module registers its own Nostr subscription before the pool starts.
	uchat.RegisterSync(ctx, db, relayRegistry, relayPool, e.emit)
	twitter.RegisterSync(ctx, db, relayRegistry, relayPool, e.emit)
	network.RegisterSync(ctx, db, relayRegistry)
	rendezvous.RegisterSync(ctx, db, relayRegistry)
	rendezvous.RegisterWantlistSync(ctx, db, relayRegistry, e.emit)
	rendezvous.RegisterFulfillmentSync(ctx, db, relayRegistry)
	friendship.RegisterSync(ctx, db, relayRegistry, e.emit)
	swarm.RegisterSync(ctx, db, relayRegistry, e.emit)
	wiki.RegisterSync(ctx, db, relayRegistry, e.emit)
	comment.RegisterSync(ctx, db, relayRegistry, e.emit)

	identitySvc.OnRestore = func() {
		before := relayRegistry.Count()
		log.Printf("[identity] OnRestore: re-registering subscriptions (existing=%d)", before)
		friendship.RegisterSync(ctx, db, relayRegistry, e.emit)
		network.RegisterSync(ctx, db, relayRegistry)
		rendezvous.RegisterSync(ctx, db, relayRegistry)
		rendezvous.RegisterWantlistSync(ctx, db, relayRegistry, e.emit)
		rendezvous.RegisterFulfillmentSync(ctx, db, relayRegistry)
		swarm.RegisterSync(ctx, db, relayRegistry, e.emit)
		wiki.RegisterSync(ctx, db, relayRegistry, e.emit)
		newSubs := relayRegistry.Since(before)
		log.Printf("[identity] OnRestore: %d new subscription(s) registered", len(newSubs))
		if mgr := e.RelayManager(); mgr != nil && len(newSubs) > 0 {
			mgr.AddLateSubscriptions(newSubs)
			log.Printf("[identity] OnRestore: late subscriptions added to relay manager")
		} else if mgr == nil {
			log.Printf("[identity] OnRestore: WARNING relay manager not ready, subscriptions not added")
		}
	}

	// Run relay connections in the background so New doesn't block the caller.
	go func() {
		mgr := relay.StartupSync(ctx, db, relayPool, relayRegistry)
		e.setRelayManager(mgr)

		// Wire the live manager into every module that wants it.
		for _, m := range e.modules {
			if ma, ok := m.(managerAware); ok {
				ma.SetManager(mgr)
			}
		}

		rendezvousSvc := rendezvous.NewService(db, mgr)
		if err := e.router.Register("rendezvous", rendezvousSvc); err != nil {
			log.Printf("[engine] rendezvous registration failed: %v", err)
		}

		rendezvousSvc.StartEvaluator(ctx, e.emit)
		log.Println("Backend relay sync started")

		enabled, err := db.Q.GetConfig(ctx, "swarm.enabled")
		if err != nil || enabled != "false" {
			if _, err := swarmSvc.Handle("start", nil); err != nil {
				log.Printf("[engine] Swarm auto-start failed: %v", err)
			} else {
				log.Println("[engine] Swarm auto-started")
			}
		}
	}()

	return e, nil
}

// Handle dispatches a request to a module synchronously and returns its raw
// JSON response (or nil for command-style operations that only ack).
func (e *Engine) Handle(module, operation string, payload json.RawMessage) (json.RawMessage, error) {
	return e.router.Handle(module, operation, payload)
}

// Subscribe registers fn to receive every push event the engine emits. It
// returns an unsubscribe function; call it to stop receiving events.
func (e *Engine) Subscribe(fn func(EngineEvent)) (unsubscribe func()) {
	e.subMu.Lock()
	id := e.subID
	e.subID++
	e.subs[id] = fn
	e.subMu.Unlock()
	return func() {
		e.subMu.Lock()
		delete(e.subs, id)
		e.subMu.Unlock()
	}
}

// emit is the module-facing event sink (matches the EmitFunc signature modules
// expect). It builds an EngineEvent and fans it out to all subscribers.
func (e *Engine) emit(typ, mod, op string, payload []byte) {
	evt := EngineEvent{Type: typ, Module: mod, Operation: op, Payload: payload}
	e.subMu.RLock()
	fns := make([]func(EngineEvent), 0, len(e.subs))
	for _, fn := range e.subs {
		fns = append(fns, fn)
	}
	e.subMu.RUnlock()
	for _, fn := range fns {
		fn(evt)
	}
}

// DB returns the engine's database handle.
func (e *Engine) DB() *store.DB { return e.db }

// RelayManager returns the live relay Manager, or nil until relay startup has
// finished connecting.
func (e *Engine) RelayManager() *relay.Manager {
	e.relayMu.Lock()
	defer e.relayMu.Unlock()
	return e.relayMgr
}

func (e *Engine) setRelayManager(m *relay.Manager) {
	e.relayMu.Lock()
	e.relayMgr = m
	e.relayMu.Unlock()
}

// Shutdown cancels the engine context and closes the database.
func (e *Engine) Shutdown() {
	if e.cancel != nil {
		e.cancel()
	}
	if e.db != nil {
		e.db.Close()
	}
}
