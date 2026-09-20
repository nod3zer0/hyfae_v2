package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	v3engine "nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/media"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	_ "nod3zer0/hyfae-v2/backend/pkg/v3/modules/standard"
)

// This file is transport glue over *v3engine.Engine (ticket 17: the
// module system had never been driven by a real frontend transport
// before). The C ABI is inherently a process singleton, so keeping one
// package-level engine instance here is fine — the singleton is the
// shim, not the core. main.go's cgo exports call only InitEngine/
// EnqueueRequest/ShutdownEngine below and never touch the engine package
// directly, so this file is the only thing that changed to repoint the
// FFI shim from the old pkg/engine to pkg/v3/engine.

// EngineRequest/EngineEvent are this shim's own wire envelope — kept
// byte-for-byte identical to the pre-cutover pkg/engine ones (same field
// names/JSON tags) so the transport-level contract with the Dart side is
// unchanged even though the module/operation vocabulary carried inside
// Payload is now pkg/v3's, not the old engine's.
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

// lifecycleMu serializes InitEngine/ShutdownEngine and guards every
// package-level field below: the C ABI is a process singleton, but
// nothing stops hy_init/hy_shutdown being invoked more than once (a
// duplicate lifecycle callback from the Dart side, or — as here — a test
// suite running many Init/Shutdown cycles in one process), and every
// field is nilled out once torn down so a second call is a safe no-op
// (Shutdown) or a clean re-init (Init) rather than a double-close panic
// or a silently leaked previous instance.
var lifecycleMu sync.Mutex

var (
	eng         *v3engine.Engine
	store       *sqlstore.SQLStore
	netView     *network.NetworkView
	netConn     *network.ConnectionManager
	netFollows  *social.FollowGraph
	netNotes    *network.NoteStore
	netQueue    *network.DeliveryQueue
	netBackfill *network.Backfill
	convergence *network.Convergence
	reqQueue    chan string
	done        chan struct{}
)

// relayHost is the sibling pseudo-module the relay and rendezvous modules
// resolve during Provision. It is not a real module — no operations, only
// the host handles those modules need that the module.Context contract
// does not carry. Registered under `relay.HostID` ("relayhost").
type relayHost struct{}

func (relayHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return relayHost{} }}
}

// View/Conn/Follows/Queue always read the package-level pointers, which
// newNetworkPublisher assigns fresh on every InitEngine call. Provisioning
// happens after that assignment (engine.New runs after newNetworkPublisher
// in InitEngine), so the modules see this init cycle's handles, never a
// stale pair from a previous Init.
func (relayHost) View() *network.NetworkView       { return netView }
func (relayHost) Conn() *network.ConnectionManager { return netConn }
func (relayHost) Follows() *social.FollowGraph     { return netFollows }
func (relayHost) Queue() *network.DeliveryQueue    { return netQueue }

var _ interface {
	View() *network.NetworkView
	Conn() *network.ConnectionManager
	Follows() *social.FollowGraph
	Queue() *network.DeliveryQueue
} = relayHost{}

// eventSink delivers serialized events. In production main.go sets this to the
// CGo callback path; tests replace it with a channel-based collector.
var eventSink func([]byte)

// peerDialer is injectable so tests never make real outbound network
// connections: newNetworkPublisher registers whatever this returns as
// the relay dialer, and Convergence's own initial reconciliation pass
// dials real relays (network.DefaultBootstrapRelays) the moment it
// starts. Defaults to the real network.WSSDialer; test code in this
// package overrides it before calling InitEngine.
var peerDialer func() network.Dialer = func() network.Dialer { return &network.WSSDialer{} }

func InitEngine(configJSON string) {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	if eng != nil {
		// A second hy_init before hy_shutdown must not silently orphan
		// the previous engine's store handle, network connections, and
		// goroutines — tear it down first.
		shutdownLocked()
	}

	var config struct {
		DataDir string `json:"dataDir"`
	}
	_ = json.Unmarshal([]byte(configJSON), &config)

	id, err := loadOrGenerateIdentity(config.DataDir)
	if err != nil {
		log.Fatalf("Failed to load or generate identity: %v\n", err)
	}

	s, err := sqlstore.NewStore(filepath.Join(config.DataDir, "hyfae_v3.db"))
	if err != nil {
		log.Fatalf("Failed to open store: %v\n", err)
	}
	store = s

	// The in-memory note cache the backfill lands fetched notes in; built
	// before newNetworkPublisher so startBackfill (called below, once the
	// store it bridges is live) sees it.
	netNotes = network.NewNoteStore(0)

	publisher := newNetworkPublisher(id.Signer.Pubkey())

	// Historical fetch: gaps detected over the merged repo+cache source,
	// requests published through the delivery queue, as this node's identity.
	netBackfill = startBackfill(
		social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")},
		store,
	)

	// The relay module resolves its NetworkView/ConnectionManager from a
	// sibling module registered under "relayhost" — see relayHost above.
	// Registering it replaces (not adds to) the standard manifest's entry:
	// module.Registered()'s map is keyed by ID and the per-instance host
	// below is what holds the live pointers for this Init cycle.
	modules := module.Registered()
	modules["relayhost"] = relayHost{}.HyfaeModule()

	// The media module's source chain is a composition decision, not a
	// module-internal default: replacing the standard manifest's entry
	// with one whose New() pre-adds the real strategies is how the fixed
	// priority gets wired without the module knowing about any concrete
	// source. Today only the HTTP tier (the imeta url/fallback hints —
	// Blossom and mirrors) is real; the Bitswap tier joins when the
	// swarm host's lifecycle is reachable here, which is the same
	// not-yet-wired state SetManager's doc comment records for the
	// swarm module's own relay bridge.
	mediaMod := &media.Media{}
	mediaMod.AddSource(media.HTTPSource{})
	mediaInfo := mediaMod.HyfaeModule()
	mediaInfo.New = func() module.Module { return mediaMod }
	modules["media"] = mediaInfo

	e, err := v3engine.New(modules,
		v3engine.WithSigner(id.Signer),
		v3engine.WithPublisher(publisher),
		v3engine.WithStore(store),
		v3engine.WithDataDir(config.DataDir),
	)
	if err != nil {
		log.Fatalf("Failed to initialize engine: %v\n", err)
	}
	eng = e

	reqQueue = make(chan string, 100)
	done = make(chan struct{})

	// Module-initiated push events have no delivery mechanism yet —
	// module.MemoryNotifier (the engine's default) is explicitly "a
	// reasonable default before persistence/push delivery lands with a
	// later ticket" per its own doc comment. This shim forwards
	// request/response results only, matching what the new engine
	// currently offers; wiring push delivery is future work, not a
	// regression introduced here.

	// Passed as parameters, not read from the package-level vars inside
	// the loop: shutdownLocked nils reqQueue/done once torn down, and a
	// goroutine reading those package vars directly would race against
	// that reassignment. Parameters are copied once at this call, so this
	// goroutine keeps its own private reference to the exact channels it
	// was launched with, immune to whatever the package-level vars are
	// reassigned to afterward (by a Shutdown, or a subsequent Init).
	go eventLoop(reqQueue, done)
}

// loadOrGenerateIdentity loads a persisted identity's mnemonic from
// <dataDir>/identity.mnemonic, generating and saving a fresh one on
// first run. pkg/v3/identity deliberately carries no storage of its own
// ("persisting it is a caller's concern, not this package's" — its own
// doc comment) — this composition root is that caller. The mnemonic is,
// in effect, this identity's master secret: the file is written 0600 and
// its parent directory 0700, and neither is ever widened afterward.
func loadOrGenerateIdentity(dataDir string) (*identity.Identity, error) {
	path := filepath.Join(dataDir, "identity.mnemonic")
	if raw, err := os.ReadFile(path); err == nil {
		return identity.RestoreMnemonic(strings.TrimSpace(string(raw)))
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	id, err := identity.Generate()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(id.Mnemonic), 0o600); err != nil {
		return nil, err
	}
	return id, nil
}

// newNetworkPublisher builds the real relay-connected messaging.Publisher
// every module's Context.Publish/Seal sends through: a day-zero
// ConnectionManager that converges toward better-coverage relays as it
// learns which relays followed people use, starting from
// network.DefaultBootstrapRelays — exactly ticket 04's own established
// construction, reused here rather than re-invented. The
// ConnectionManager and Convergence are stored in package-level
// variables so ShutdownEngine can tear both down; without that, every
// InitEngine call (including in tests) would leak Convergence's
// goroutine and every relay connection it opened indefinitely.
//
// Convergence.Start() cannot currently fail (it only ever returns nil —
// see its own implementation), so the error check below is a defensive
// no-op today, kept so a future Start that can genuinely fail doesn't
// silently pass unnoticed here.
func newNetworkPublisher(self string) network.EnginePublisher {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)

	// The live follow graph — the audience coverage selection, convergence,
	// and the rendezvous module's coverage.get all read. Ticket 25 (follow
	// module) will populate it over the wire; today it starts empty, which
	// every consumer already handles (nil was the pre-24 state).
	follows := social.NewFollowGraph()

	conn := network.NewConnectionManager(network.NewRendezvous(view, self, follows), view)
	conn.RegisterDialer(peerDialer())
	netView = view
	netConn = conn
	netFollows = follows

	// The single outbound publish path with retry (DeliveryQueue's own
	// contract) that the rendezvous module's wantlist.broadcast sends
	// through, and the backfill's peer fetches re-use.
	queue := network.NewDeliveryQueue(conn)
	netQueue = queue
	if err := queue.Start(); err != nil {
		log.Printf("Failed to start delivery queue: %v\n", err)
	}

	convergence = network.NewConvergence(conn, view, self, follows)
	if err := convergence.Start(); err != nil {
		log.Printf("Failed to start relay convergence: %v\n", err)
	}

	return network.EnginePublisher{Conn: conn}
}

// startBackfill builds and starts the historical-fetch machinery over the
// live network handles (ticket 24: it existed and was tested in
// pkg/v3/network, but nothing in this composition root ever instantiated
// it, so archive-mode backfill never fired). store/sink layering follows
// NewBackfill's own contract: gap detection and held-content checks see
// the merged view (repository first — its copy is the canonical one), while
// relay-fetched notes land in the in-memory cache only, keeping a bare
// Note's write out of the module system's domain storage.
func startBackfill(self social.Contact, store repository.Store) *network.Backfill {
	source := network.NewMultiSource(repobridge.New(store), netNotes)
	b := network.NewBackfill(netConn, source, netNotes, self, netQueue)
	if err := b.Start(); err != nil {
		log.Printf("Failed to start backfill: %v\n", err)
	}
	return b
}

func EnqueueRequest(reqJSON string) {
	// Snapshot reqQueue under lifecycleMu rather than reading the
	// package-level var directly: shutdownLocked can reassign it to nil
	// (and a later InitEngine to a fresh channel) concurrently, and the
	// channel op itself never needs the lock held (it's a non-blocking
	// select on a buffered channel).
	lifecycleMu.Lock()
	q := reqQueue
	lifecycleMu.Unlock()

	if q != nil {
		select {
		case q <- reqJSON:
		default:
			log.Println("Request queue full, dropping request")
		}
	}
}

func ShutdownEngine() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	shutdownLocked()
}

// shutdownLocked tears down every resource InitEngine started and nils
// each field afterward, so a second call (double hy_shutdown, or
// InitEngine re-entering before a prior shutdown) is a safe no-op rather
// than a double-close panic. Callers must hold lifecycleMu.
func shutdownLocked() {
	if done != nil {
		close(done)
		done = nil
	}
	if netBackfill != nil {
		netBackfill.Stop()
		netBackfill = nil
	}
	if netQueue != nil {
		netQueue.Stop()
		netQueue = nil
	}
	if convergence != nil {
		convergence.Stop()
		convergence = nil
	}
	if netConn != nil {
		netConn.DisconnectAll()
		netConn = nil
	}
	netView = nil
	netFollows = nil
	netNotes = nil
	if eng != nil {
		eng.Shutdown(context.Background())
		eng = nil
	}
	if store != nil {
		store.Close()
		store = nil
	}
	reqQueue = nil
}

func eventLoop(reqQueue chan string, done chan struct{}) {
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

// handleRequest dispatches one request and emits the FFI-specific
// result/ack/error correlation event keyed by RequestID.
func handleRequest(req EngineRequest) {
	respPayload, err := eng.Handle(context.Background(), req.Module, req.Operation, req.Payload)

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

		if evtBytes, err := json.Marshal(evt); err == nil {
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
