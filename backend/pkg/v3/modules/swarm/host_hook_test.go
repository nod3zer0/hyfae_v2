//go:build !nop2p

package swarm_test

import (
	"context"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	oldswarm "nod3zer0/hyfae-v2/backend/pkg/swarm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	v3swarm "nod3zer0/hyfae-v2/backend/pkg/v3/modules/swarm"
)

// pickFreePort reserves a socket to find a free TCP port and releases it
// — start's gateway binds port+1, so keeping both far from the
// production 4001/4002 pair makes these tests hermetic against a
// running desktop app (the environmental clash the rest of this
// package's suite documents).
func pickFreePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// The host-lifecycle seam lvp-finishing ticket 05 wired: OnHostChanged
// fires with a live host once Run's start completes, and with nil after
// a stop — the composition root's media Bitswap wiring depends on both
// edges. The up-edge is asserted by the Worker's auto-start within a
// short deadline (start does real yggdrasil + libp2p bring-up).
func TestSwarm_OnHostChangedFiresOnStartAndStop(t *testing.T) {
	dir := t.TempDir()
	sw := &v3swarm.Swarm{}
	info := sw.HyfaeModule()
	info.New = func() module.Module { return sw }
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": info,
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	var mu sync.Mutex
	var up, down int
	ready := make(chan struct{}, 2)

	sw.OnHostChanged(func(host *oldswarm.SwarmHost) {
		mu.Lock()
		defer mu.Unlock()
		if host != nil {
			up++
		} else {
			down++
		}
		ready <- struct{}{}
	})

	// Run is a Worker, but its auto-start binds the production 4001/4002
	// pair; on a dev machine with the desktop app running that start
	// fails (environmental, documented elsewhere in this suite) and would
	// take the hook with it. Drive start explicitly on a free port pair
	// instead, which is the same path the hook fires on either way.
	portPayload, _ := json.Marshal(map[string]int{"port": pickFreePort(t)})
	if _, err := e.Handle(context.Background(), "swarm", "start", portPayload); err != nil {
		t.Fatalf("Handle(start): %v", err)
	}

	// The up-edge.
	select {
	case <-ready:
	case <-time.After(20 * time.Second):
		t.Fatal("OnHostChanged never fired for the started host")
	}

	// Stop the host through the module's own op surface, then expect the
	// down-edge.
	if _, err := e.Handle(context.Background(), "swarm", "stop", nil); err != nil {
		t.Fatalf("Handle(stop): %v", err)
	}
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("OnHostChanged never fired nil after stop")
	}

	mu.Lock()
	defer mu.Unlock()
	if up < 1 || down < 1 {
		t.Fatalf("hook edges: up=%d down=%d, want at least one each", up, down)
	}
}

// Registration after the host is already up still delivers the live
// host immediately — the race the hook's doc comment promises it never
// loses.
func TestSwarm_OnHostChangedLateRegistrationStillSeesTheHost(t *testing.T) {
	dir := t.TempDir()
	sw := &v3swarm.Swarm{}
	info := sw.HyfaeModule()
	info.New = func() module.Module { return sw }
	e, err := engine.New(map[string]module.ModuleInfo{
		"swarm": info,
	}, engine.WithDataDir(dir))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	// Ensure the host is up before registering (free port pair — see
	// the first test's note on hermeticity).
	portPayload, _ := json.Marshal(map[string]int{"port": pickFreePort(t)})
	if _, err := e.Handle(context.Background(), "swarm", "start", portPayload); err != nil {
		t.Fatalf("Handle(start): %v", err)
	}

	got := make(chan *oldswarm.SwarmHost, 1)
	sw.OnHostChanged(func(host *oldswarm.SwarmHost) {
		if host != nil {
			select {
			case got <- host:
			default:
			}
		}
	})
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("late-registered hook never saw the live host")
	}
}
