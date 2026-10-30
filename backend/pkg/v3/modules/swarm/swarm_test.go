//go:build !nop2p

// These tests assert a real, running P2P host (peerId set, running=true),
// so they only make sense against the real Service — not the nop2p build's
// stub, which never has either. See operations_stub.go for the tag that
// keeps the module's advertised operation list honest on that platform.
//
// Post-v2-retirement (ticket 03) the module owns no database of its own:
// the host hands it a repository.Store and an identity.Signer through
// WithStore/WithSigner exactly like the real composition root, so every
// test here boots a one-module engine over an in-memory store.
package swarm_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// newSwarmStore opens an in-memory v3 store for the engine under test.
// The caller closes it (or bootSwarm's cleanup does).
func newSwarmStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	return store
}

// bootSwarm assembles a one-module swarm engine over the given store and a
// fresh identity — the same wiring the real composition root applies, so
// Provision exercises its production module.Context path rather than a
// test-only shim. The module instance is shared with the returned engine
// (the engine would otherwise construct a second one via New), because the
// host-lifecycle hook tests must register on the very module the engine
// drives. Cleanup shuts the engine down (idempotently) and closes the
// store with the test.
func bootSwarm(t *testing.T, dir string, store *sqlstore.SQLStore, extra ...engine.Option) (*engine.Engine, *v3swarm.Swarm) {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	sw := &v3swarm.Swarm{}
	info := sw.HyfaeModule()
	info.New = func() module.Module { return sw }
	opts := append([]engine.Option{
		engine.WithDataDir(dir),
		engine.WithStore(store),
		engine.WithSigner(id.Signer),
	}, extra...)
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": info,
	}, opts...)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() {
		e.Shutdown(context.Background())
		store.Close()
	})
	return e, sw
}

// Ticket 03 retired the module's private hyfae.db: Provision must wire the
// host's store and never open a database file at the data dir. The stat is
// the regression guard — if a future refactor reintroduces a module-owned
// database, this fails before the dual-schema drift does.
func TestSwarm_ProvisionOpensNoDatabaseOfItsOwn(t *testing.T) {
	dir := t.TempDir()
	e, _ := bootSwarm(t, dir, newSwarmStore(t))

	// The module is live on the host's store even before any start: a
	// status call must round-trip (running=false, no host).
	if _, err := e.Handle(context.Background(), "swarm", "status", nil); err != nil {
		t.Fatalf("Handle(status): %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "hyfae.db")); !os.IsNotExist(err) {
		t.Fatalf("the module must not open hyfae.db at the data dir anymore (stat err=%v)", err)
	}
}

func TestSwarm_StartsAsAWorkerAndOperationsForwardToTheRealService(t *testing.T) {
	dir := t.TempDir()
	store := newSwarmStore(t)
	e, _ := bootSwarm(t, dir, store)

	// Deterministically ensure the host is up, regardless of whether the
	// Worker's own auto-start goroutine has gotten there yet — Service's
	// own "start" is idempotent either way (already_running vs. actually
	// starting it here), so this races safely with Run's own start call.
	if _, err := e.Handle(context.Background(), "swarm", "start", nil); err != nil {
		t.Fatalf("Handle(start): %v", err)
	}

	out, err := e.Handle(context.Background(), "swarm", "status", nil)
	if err != nil {
		t.Fatalf("Handle(status): %v", err)
	}
	var status struct {
		Running bool   `json:"running"`
		PeerID  string `json:"peerId"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if !status.Running {
		t.Fatalf("status = %s, want running=true", out)
	}
	if status.PeerID == "" {
		t.Fatal("status has no peerId — the P2P host did not actually start")
	}

	if err := e.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// The store's lifecycle is the host's, not the module's: Shutdown must
	// stop the P2P host but leave the store open and usable.
	if _, err := store.P2P().CountBlocks(context.Background()); err != nil {
		t.Fatalf("store unusable after module shutdown — its lifecycle is the host's, not the module's: %v", err)
	}
}

func TestSwarm_DoesNotAutoStartWhenSwarmEnabledIsPersistedFalse(t *testing.T) {
	dir := t.TempDir()
	store := newSwarmStore(t)

	// The same swarm.enabled=false the old engine's own auto-start check
	// honored, now in the host's settings instead of the module's own DB.
	if err := store.Settings().Save(context.Background(), "swarm.enabled", "false"); err != nil {
		t.Fatalf("seed swarm.enabled: %v", err)
	}

	e, _ := bootSwarm(t, dir, store)

	out, err := e.Handle(context.Background(), "swarm", "status", nil)
	if err != nil {
		t.Fatalf("Handle(status): %v", err)
	}
	var status struct {
		Running bool `json:"running"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if status.Running {
		t.Fatal("expected the P2P host not to auto-start when swarm.enabled is persisted false")
	}
}

func TestSwarm_RestartDoesNotOrphanTheRunningHostOrCloseTheHostsStore(t *testing.T) {
	dir := t.TempDir()
	store := newSwarmStore(t)
	e, _ := bootSwarm(t, dir, store)

	if _, err := e.Handle(context.Background(), "swarm", "start", nil); err != nil {
		t.Fatalf("Handle(start): %v", err)
	}
	before, err := e.Handle(context.Background(), "swarm", "status", nil)
	if err != nil {
		t.Fatalf("Handle(status) before restart: %v", err)
	}
	var beforeStatus struct {
		PeerID string `json:"peerId"`
	}
	if err := json.Unmarshal(before, &beforeStatus); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if beforeStatus.PeerID == "" {
		t.Fatal("expected a running host with a peerId before restart")
	}

	if err := e.Restart(context.Background(), "swarm"); err != nil {
		t.Fatalf("Restart: %v", err)
	}

	after, err := e.Handle(context.Background(), "swarm", "status", nil)
	if err != nil {
		t.Fatalf("Handle(status) after restart: %v", err)
	}
	var afterStatus struct {
		Running bool   `json:"running"`
		PeerID  string `json:"peerId"`
	}
	if err := json.Unmarshal(after, &afterStatus); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !afterStatus.Running || afterStatus.PeerID != beforeStatus.PeerID {
		t.Fatalf("after Restart, status = %+v, want the same still-running instance (peerId=%q) — a re-Provision must not replace the running Service and orphan it",
			afterStatus, beforeStatus.PeerID)
	}
}

func TestSwarm_UnknownOperationIsRejectedLikeAnyOtherModule(t *testing.T) {
	e, _ := bootSwarm(t, t.TempDir(), newSwarmStore(t))

	if _, err := e.Handle(context.Background(), "swarm", "not-a-real-operation", nil); err == nil {
		t.Fatal("expected an unknown operation to be rejected")
	}
}
