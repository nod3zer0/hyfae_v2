package main

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/comment"
	"nod3zer0/hyfae-v2/backend/pkg/core"
	"nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/market"
	"nod3zer0/hyfae-v2/backend/pkg/media"
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/reddit"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/router"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/stories"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
	uchat "nod3zer0/hyfae-v2/backend/pkg/chat"
	"nod3zer0/hyfae-v2/backend/pkg/bazaar"
)

type EngineRequest struct {
	RequestID int             `json:"requestId"`
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type EngineEvent struct {
	Type      string          `json:"type"`
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	RequestID int             `json:"requestId"`
	JobID     *int            `json:"jobId"`
	Payload   json.RawMessage `json:"payload"`
}

var reqQueue chan string
var done chan struct{}
var db *store.DB
var reqRouter *router.EngineRouter
var globalCtx context.Context
var globalCancel context.CancelFunc

// eventSink is called to deliver events. In production, main.go sets this to
// the CGo callback path. Tests replace it with a channel-based collector.
var eventSink func([]byte)

// relayMgrMu guards relayMgr, which is set once the background relay startup
// goroutine finishes connecting and read later by identitySvc.OnRestore.
var relayMgrMu sync.Mutex
var relayMgr *relay.Manager

func setRelayManager(m *relay.Manager) {
	relayMgrMu.Lock()
	defer relayMgrMu.Unlock()
	relayMgr = m
}

func currentRelayManager() *relay.Manager {
	relayMgrMu.Lock()
	defer relayMgrMu.Unlock()
	return relayMgr
}

func InitEngine(configJSON string) {
	var config struct {
		DataDir string `json:"dataDir"`
	}
	_ = json.Unmarshal([]byte(configJSON), &config)

	dbPath := "local.db"
	if config.DataDir != "" {
		dbPath = filepath.Join(config.DataDir, "hyfae.db")
	}
	log.Printf("Opening database at: %s", dbPath)

	var err error
	db, err = store.Open(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v\n", err)
	}

	reqRouter = router.NewEngineRouter()

	reqQueue = make(chan string, 100)
	done = make(chan struct{})

	globalCtx, globalCancel = context.WithCancel(context.Background())

	// Create the relay pool and subscription registry BEFORE module
	// registration: the pool is used immediately by some modules' historical
	// backfill goroutines, and the registry accumulates subscriptions that
	// StartupSync reads once all modules have registered.
	relayPool := relay.InitPool(globalCtx)
	relayRegistry := relay.NewRegistry()

	// Create network service once and reuse it (avoid duplicate instances)
	netSvc := network.NewService(db)

	// Register Core Modules
	reqRouter.Register("core", core.NewService(db))
	reqRouter.Register("network", netSvc)  // Use the same instance
	relaySvc := relay.NewService(db)
	reqRouter.Register("relay", relaySvc)
	identitySvc := identity.NewService(db)
	reqRouter.Register("identity", identitySvc)

	// Register Feature Modules with trust service for WoT scores
	reqRouter.Register("media", media.NewService(db, config.DataDir))
	swarmSvc := swarm.NewService(db, config.DataDir)
	reqRouter.Register("swarm", swarmSvc)
	twitterSvc := twitter.NewService(db, netSvc)
	reqRouter.Register("twitter", twitterSvc)
	reqRouter.Register("reddit", reddit.NewService(db, netSvc))
	wikiSvc := wiki.NewService(db, netSvc)
	reqRouter.Register("wiki", wikiSvc)
	commentSvc := comment.NewService(db)
	reqRouter.Register("comment", commentSvc)
	reqRouter.Register("stories", stories.NewService(db))

	// Shared emitter: converts backend events to EngineEvents sent to Flutter.
	emitToUI := func(typ, mod, op string, payload []byte) {
		evt := EngineEvent{
			Type:      typ,
			Module:    mod,
			Operation: op,
			Payload:   payload,
		}
		evtBytes, err := json.Marshal(evt)
		if err == nil {
			sinkEvent(evtBytes)
		}
	}

	// Register Marketplace Modules — after emitToUI is defined.
	reqRouter.Register("market", market.NewService(db))
	reqRouter.Register("bazaar", bazaar.NewService(db))
	chatSvc := uchat.NewService(db, emitToUI)
	reqRouter.Register("chat", chatSvc)
	friendshipSvc := friendship.NewService(db, emitToUI)
	reqRouter.Register("friendship", friendshipSvc)

	chatSvc.SetPool(relayPool)

	// Each module registers its own Nostr subscription before the pool starts.
	uchat.RegisterSync(globalCtx, db, relayRegistry, relayPool, emitToUI)
	twitter.RegisterSync(globalCtx, db, relayRegistry, relayPool, emitToUI)
	network.RegisterSync(globalCtx, db, relayRegistry)
	rendezvous.RegisterSync(globalCtx, db, relayRegistry)
	rendezvous.RegisterWantlistSync(globalCtx, db, relayRegistry, emitToUI)
	rendezvous.RegisterFulfillmentSync(globalCtx, db, relayRegistry)
	friendship.RegisterSync(globalCtx, db, relayRegistry, emitToUI)
	swarm.RegisterSync(globalCtx, db, relayRegistry, emitToUI)
	wiki.RegisterSync(globalCtx, db, relayRegistry, emitToUI)
	comment.RegisterSync(globalCtx, db, relayRegistry, emitToUI)

	identitySvc.OnRestore = func() {
		before := relayRegistry.Count()
		log.Printf("[identity] OnRestore: re-registering subscriptions (existing=%d)", before)
		friendship.RegisterSync(globalCtx, db, relayRegistry, emitToUI)
		network.RegisterSync(globalCtx, db, relayRegistry)
		rendezvous.RegisterSync(globalCtx, db, relayRegistry)
		rendezvous.RegisterWantlistSync(globalCtx, db, relayRegistry, emitToUI)
		rendezvous.RegisterFulfillmentSync(globalCtx, db, relayRegistry)
		swarm.RegisterSync(globalCtx, db, relayRegistry, emitToUI)
		wiki.RegisterSync(globalCtx, db, relayRegistry, emitToUI)
		newSubs := relayRegistry.Since(before)
		log.Printf("[identity] OnRestore: %d new subscription(s) registered", len(newSubs))
		if mgr := currentRelayManager(); mgr != nil && len(newSubs) > 0 {
			mgr.AddLateSubscriptions(newSubs)
			log.Printf("[identity] OnRestore: late subscriptions added to relay manager")
		} else if mgr == nil {
			log.Printf("[identity] OnRestore: WARNING relay manager not ready, subscriptions not added")
		}
	}

	go eventLoop()

	// Run relay connections in background to avoid blocking the FFI caller's main thread
	go func() {
		mgr := relay.StartupSync(globalCtx, db, relayPool, relayRegistry)
		setRelayManager(mgr)

		relaySvc.SetManager(mgr)
		twitterSvc.SetManager(mgr)
		netSvc.SetManager(mgr)
		friendshipSvc.SetManager(mgr)
		swarmSvc.SetManager(mgr)
		wikiSvc.SetManager(mgr)
		commentSvc.SetManager(mgr)

		rendezvousSvc := rendezvous.NewService(db, mgr)
		reqRouter.Register("rendezvous", rendezvousSvc)

		rendezvousSvc.StartEvaluator(globalCtx, emitToUI)
		log.Println("Backend relay sync started")

		enabled, err := db.Q.GetConfig(globalCtx, "swarm.enabled")
		if err != nil || enabled != "false" {
			if _, err := swarmSvc.Handle("start", nil); err != nil {
				log.Printf("[engine] Swarm auto-start failed: %v", err)
			} else {
				log.Println("[engine] Swarm auto-started")
			}
		}
	}()
}

func EnqueueRequest(reqJSON string) {
	if reqQueue != nil {
		select {
		case reqQueue <- reqJSON:
		default:
			log.Println("Request queue full, dropping request")
		}
	}
}

func ShutdownEngine() {
	if globalCancel != nil {
		globalCancel()
	}
	if done != nil {
		close(done)
	}
	if db != nil {
		db.Close()
	}
}

func eventLoop() {
	for {
		select {
		case <-done:
			return
		case reqRaw := <-reqQueue:
			var req EngineRequest
			if err := json.Unmarshal([]byte(reqRaw), &req); err != nil {
				log.Printf("Failed to parse request: %v\n", err)
				continue
			}

			go handleRequest(req)
		}
	}
}

func handleRequest(req EngineRequest) {
	respPayload, err := reqRouter.Handle(req.Module, req.Operation, req.Payload)

	if err != nil {
		emitError(req, err.Error())
		return
	}

	if respPayload != nil {
		evt := EngineEvent{
			Type:      "result",
			Module:    req.Module,
			Operation: req.Operation,
			RequestID: req.RequestID,
			Payload:   respPayload,
		}

		evtBytes, err := json.Marshal(evt)
		if err == nil {
			sinkEvent(evtBytes)
		} else {
			emitError(req, "Failed to encode response JSON")
		}
	} else if req.Type == "command" {
		evt := EngineEvent{
			Type:      "ack",
			Module:    req.Module,
			Operation: req.Operation,
			RequestID: req.RequestID,
		}
		evtBytes, _ := json.Marshal(evt)
		sinkEvent(evtBytes)
	}
}

func sinkEvent(jsonBytes []byte) {
	if eventSink != nil {
		eventSink(jsonBytes)
	}
}

func emitError(req EngineRequest, msg string) {
	errPayload, _ := json.Marshal(map[string]string{"message": msg})
	evt := EngineEvent{
		Type:      "error",
		Module:    req.Module,
		Operation: req.Operation,
		RequestID: req.RequestID,
		Payload:   errPayload,
	}
	evtBytes, _ := json.Marshal(evt)
	sinkEvent(evtBytes)
}
