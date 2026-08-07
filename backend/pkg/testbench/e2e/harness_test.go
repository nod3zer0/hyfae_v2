package e2e

import (
	"net"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/engine"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/users"
)

// pickFreePort finds an OS-assigned ephemeral port on loopback, then
// releases it immediately for reuse by the caller's own listener.
func pickFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// e2eUser bundles a full real Engine + identity, connected to a shared
// in-process relay via a real relay.Manager — used to test genuine
// cross-user Nostr event propagation, not simulated/faked delivery.
type e2eUser struct {
	eng      *engine.Engine
	userMgr  *users.Manager
	testUser *users.TestUser
	mgr      *relay.Manager
}

// newE2EUser creates the engine, identity, and relay config, but does NOT
// start relay sync — tests that need to seed local state (e.g. a follow
// relationship) before subscriptions are registered call startSync
// themselves once that setup is done. Uses an in-memory DB; tests that
// need real on-disk state (e.g. starting a real swarm host, which writes
// block files under the engine's data dir) should use newE2EUserWithDB
// with a t.TempDir()-based path instead, to avoid polluting the repo.
func newE2EUser(t *testing.T, relayURL, nickname string) *e2eUser {
	t.Helper()
	return newE2EUserWithDB(t, relayURL, nickname, ":memory:")
}

func newE2EUserWithDB(t *testing.T, relayURL, nickname, dbPath string) *e2eUser {
	t.Helper()

	eng, err := engine.NewEngine(dbPath)
	if err != nil {
		t.Fatalf("new engine for %s: %v", nickname, err)
	}
	t.Cleanup(func() { eng.Close() })

	userMgr := users.NewManager(eng.DB(), eng.IdentityService())
	testUser, err := userMgr.CreateUser(nickname, users.ArchetypeRegular)
	if err != nil {
		t.Fatalf("create user %s: %v", nickname, err)
	}

	if err := eng.ConfigureRelay(relayURL, "general"); err != nil {
		t.Fatalf("configure relay for %s: %v", nickname, err)
	}

	return &e2eUser{eng: eng, userMgr: userMgr, testUser: testUser}
}

// startSync begins live relay subscriptions for this user. Split out from
// newE2EUser so tests can seed local DB state (follows, known nodes) first.
func (u *e2eUser) startSync(t *testing.T) {
	t.Helper()
	noopEmit := func(typ, mod, op string, payload []byte) {}
	u.mgr = u.eng.StartRelaySync(noopEmit)
}

// startLocalRelay starts a fresh in-process (khatru-based) relay for one
// test and registers its shutdown.
func startLocalRelay(t *testing.T) *localrelay.LocalRelay {
	t.Helper()
	lr, err := localrelay.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("start local relay: %v", err)
	}
	t.Cleanup(func() { lr.Stop() })
	return lr
}

// waitFor polls fn until it returns true or the timeout elapses, failing
// the test if it never succeeds. Real relay propagation is asynchronous
// (a genuine WebSocket round-trip), so tests must poll rather than assert
// immediately after triggering an action.
func waitFor(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !fn() {
		t.Fatalf("condition not met within %s", timeout)
	}
}
