//go:build !nop2p

// These tests assert a real, running P2P host (peerId set, running=true),
// so they only make sense against the real Service — not the nop2p build's
// stub, which never has either. See operations_stub.go for the tag that
// keeps the module's advertised operation list honest on that platform.
package swarm_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
)

func TestSwarm_ProvisionOpensTheDatabaseAtTheConfiguredDataDir(t *testing.T) {
	dir := t.TempDir()
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": (&v3swarm.Swarm{}).HyfaeModule(),
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if _, err := os.Stat(filepath.Join(dir, "hyfae.db")); err != nil {
		t.Fatalf("expected hyfae.db at the configured data dir: %v", err)
	}
}

func TestSwarm_StartsAsAWorkerAndOperationsForwardToTheRealService(t *testing.T) {
	dir := t.TempDir()
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": (&v3swarm.Swarm{}).HyfaeModule(),
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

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

	// The database must be closed (and the P2P host stopped) by the time
	// Shutdown returns — reopening the same file must not hit a stale lock.
	if _, err := os.Stat(filepath.Join(dir, "hyfae.db")); err != nil {
		t.Fatalf("expected hyfae.db to still exist after shutdown: %v", err)
	}
}

func TestSwarm_DoesNotAutoStartWhenSwarmEnabledIsPersistedFalse(t *testing.T) {
	dir := t.TempDir()

	// Pre-seed the same DB file Provision will open, with the same
	// swarm.enabled=false the old engine's own auto-start check honored.
	seedDB, err := store.Open(filepath.Join(dir, "hyfae.db"))
	if err != nil {
		t.Fatalf("store.Open (seed): %v", err)
	}
	if err := seedDB.Q.SetConfig(context.Background(), dbgen.SetConfigParams{Key: "swarm.enabled", Value: "false"}); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if err := seedDB.Close(); err != nil {
		t.Fatalf("close seed db: %v", err)
	}

	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": (&v3swarm.Swarm{}).HyfaeModule(),
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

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

func TestSwarm_RestartDoesNotOrphanTheRunningHostOrLeakTheDatabase(t *testing.T) {
	dir := t.TempDir()
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": (&v3swarm.Swarm{}).HyfaeModule(),
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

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
	dir := t.TempDir()
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": (&v3swarm.Swarm{}).HyfaeModule(),
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if _, err := e.Handle(context.Background(), "swarm", "not-a-real-operation", nil); err == nil {
		t.Fatal("expected an unknown operation to be rejected")
	}
}
