//go:build !nop2p

// Package swarm carries the existing P2P layer (pkg/swarm: Yggdrasil
// transport, libp2p, Bitswap content exchange) into the new module
// contract (ticket 15). This is integration, not a rewrite: every
// operation is forwarded verbatim to the existing *oldswarm.Service, whose
// internal behavior — Yggdrasil, libp2p, Bitswap, CID handling — is
// untouched. What changes is only how the subsystem plugs into the host:
// P2P start/stop now follows the module contract's own lifecycle (Worker,
// CleanerUpper) instead of the old engine's bespoke
// "call swarmSvc.Handle(\"start\", nil) from a boot goroutine" path.
package swarm

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	oldswarm "nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func init() {
	module.Register(&Swarm{})
}

// Swarm is the module. It owns a dedicated *store.DB — the existing P2P
// schema (peers, blocks, routes, reputation, config) has no equivalent in
// the new repository.Store yet, and carrying it over unchanged is exactly
// this ticket's point, not a schema migration to fold in.
//
// dbPath is deliberately "DataDir/hyfae.db" — the exact path the pre-v3
// engine already uses, so an existing installation's P2P data (peers,
// reputation, routes) keeps working unmodified after moving to this
// module. This is a real, currently-inert collision risk: if a future
// ticket ever points a repository.Store's SQLite DSN at the same
// "DataDir/hyfae.db" file, pkg/store.Open's own schema-version check would
// see a mismatch and silently reset whichever file it opens second. Not
// fixable by renaming this file without breaking that same migration
// continuity, so: whoever wires that up next must pick a different path
// for repository.Store, not rename this one.
type Swarm struct {
	mu  sync.RWMutex
	db  *store.DB
	svc *oldswarm.Service
	// onHostChanged holds the registered host-lifecycle hooks; see
	// OnHostChanged. Guarded by mu.
	onHostChanged []func(host *oldswarm.SwarmHost)
}

func (*Swarm) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "swarm",
		New: func() module.Module { return &Swarm{} },
	}
}

var (
	_ module.Provisioner  = (*Swarm)(nil)
	_ module.Handler      = (*Swarm)(nil)
	_ module.Worker       = (*Swarm)(nil)
	_ module.CleanerUpper = (*Swarm)(nil)
)

// Provision opens the P2P subsystem's own database and constructs the
// existing Service around it, the first time it's called. No P2P
// connection is made here — that's Run's job, so a bad Provision can still
// abort boot cleanly (per the Provisioner contract) before anything is
// listening.
//
// A later re-Provision (Restart, e.g. after an identity change) is a
// no-op: DataDir is fixed at boot the same way Store is, so there is
// nothing to redo, and Restart never touches Workers — the original Run
// goroutine keeps running against this same *Swarm regardless. Opening a
// second database and replacing the running Service here would instead
// orphan the original P2P host (its sockets and goroutines) and leak the
// original DB handle, since nothing would ever stop or close them again.
func (s *Swarm) Provision(ctx module.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.svc != nil {
		return nil
	}

	dbPath := "local.db"
	if ctx.DataDir != "" {
		dbPath = filepath.Join(ctx.DataDir, "hyfae.db")
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("swarm: open database: %w", err)
	}

	s.db = db
	s.svc = oldswarm.NewService(db, ctx.DataDir)
	// Forward the service's host transitions to this module's
	// OnHostChanged hooks — the bridge that lets the composition root
	// wire dependents (the media module's Bitswap source) to the live
	// host the moment the old Service stands one up. Safe locking-wise
	// because Handle (where start/stop run) never holds this module's mu
	// across the call, and the forwarder below only ever RLocks it.
	s.svc.OnHostChanged(func(h *oldswarm.SwarmHost) { s.fireHostChangedFor(h) })
	return nil
}

// service returns the current Service, safe to call concurrently with
// Provision.
func (s *Swarm) service() *oldswarm.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.svc
}

// SetManager wires the old-style relay Manager into the underlying Service,
// once one exists, so the existing address-announcement mechanism
// (StartAnnouncer, unchanged) actually reaches relays rather than only
// signing an event nothing sends. Nothing in the current substrate
// constructs a relay.Manager yet — that bridge is a later ticket's job —
// so a Swarm module composed today runs with no manager, exactly like a
// fresh install of the old engine before its own relay startup completes.
//
// (Sibling seam, now wired: OnHostChanged below is the same
// "resource exists only after Run starts it" problem, and lvp-finishing
// ticket 05 resolved it for the media Bitswap source by pushing the
// host through that hook from the composition root. The relay Manager
// bridge remains the pattern's remaining not-yet-wired instance.)
func (s *Swarm) SetManager(m *relay.Manager) {
	if svc := s.service(); svc != nil {
		svc.SetManager(m)
	}
}

// OnHostChanged registers fn to run whenever the underlying P2P host
// comes up (Run's start) or goes away (stop), with nil meaning "no live
// host". This is the lifecycle seam that used to be recorded here as
// not-yet-wired (lvp-finishing ticket 05): the composition root uses it
// to wire the media module's Bitswap source to the live host, exactly
// the way SetManager wires the relay bridge — same problem (a resource
// the module owns but that only exists once Run has started it), same
// answer (push it to whoever needs it the moment it appears, rather
// than making them poll).
//
// If the host is already up when fn is registered (the Worker's
// auto-start raced ahead of the composition root's registration), fn
// fires immediately with the live host — a registered hook never
// misses a host that exists.
func (s *Swarm) OnHostChanged(fn func(host *oldswarm.SwarmHost)) {
	s.mu.Lock()
	s.onHostChanged = append(s.onHostChanged, fn)
	svc := s.svc
	s.mu.Unlock()
	if svc != nil {
		if host := svc.Host(); host != nil {
			fn(host)
		}
	}
}

// fireHostChangedFor invokes every registered hook with the given host
// state. Called with no lock of this module held (the hooks live in the
// composition root and may touch the engine, media, or anything else —
// holding mu across them would be a deadlock invitation), so the host
// snapshot each hook sees is advisory, not a guarantee the host is
// still running when the hook acts on it. Every consumer must treat a
// non-nil host as "try it" and a nil as "clear it", never as a lease.
func (s *Swarm) fireHostChangedFor(host *oldswarm.SwarmHost) {
	s.mu.RLock()
	hooks := append([]func(*oldswarm.SwarmHost){}, s.onHostChanged...)
	s.mu.RUnlock()
	for _, fn := range hooks {
		fn(host)
	}
}

func (s *Swarm) Operations() []module.Operation {
	ops := make([]module.Operation, len(operations))
	for i, name := range operations {
		name := name
		ops[i] = module.Operation{
			Name: name,
			Invoke: func(_ context.Context, payload json.RawMessage) (json.RawMessage, error) {
				return s.service().Handle(name, payload)
			},
		}
	}
	return ops
}

// Run starts the P2P subsystem exactly the way the old engine's boot
// goroutine did — svc.Handle("start", nil), skipped if the user has
// persisted swarm.enabled=false (the same config key and semantics the old
// engine's own auto-start check used) — then blocks until told to stop,
// then stops whichever Service instance it itself started (captured once,
// not re-read later, so a Restart replacing s.svc — which Provision
// guards against anyway — could never cause this to stop the wrong
// instance). A start failure is reported through the Worker contract's own
// error-logging path instead of a bare log.Printf, but is otherwise
// non-fatal, matching the old engine's behavior of continuing to boot
// regardless. A caller may still invoke "start"/"stop" operations manually
// at any time — Service's own idempotency guards (`already_running` /
// `not_running`) make that safe either way.
func (s *Swarm) Run(ctx context.Context) error {
	s.mu.RLock()
	svc, db := s.svc, s.db
	s.mu.RUnlock()

	if enabled, err := db.Q.GetConfig(ctx, "swarm.enabled"); err == nil && enabled == "false" {
		<-ctx.Done()
		return nil
	}

	if _, err := svc.Handle("start", nil); err != nil {
		return fmt.Errorf("swarm: start: %w", err)
	}
	<-ctx.Done()
	if _, err := svc.Handle("stop", nil); err != nil {
		return fmt.Errorf("swarm: stop: %w", err)
	}
	return nil
}

// Cleanup closes the P2P subsystem's own database. Run has already
// stopped the host by the time Cleanup runs (Run blocks until stop
// completes before returning, and the host guarantees Cleanup only runs
// after every Worker has returned).
func (s *Swarm) Cleanup() error {
	s.mu.RLock()
	db := s.db
	s.mu.RUnlock()
	if db == nil {
		return nil
	}
	return db.Close()
}
