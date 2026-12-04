package main

// Dead-fleet restand tests (live-app-fixes ticket 06): a pump stand whose
// every relay dial fails — the browser tier's cold boot before the network
// is up — used to sit poll-only until the next app restart, because the
// liveness re-stand only covers subscriptions that STOOD and every replan
// trigger needs a live relay to fire. These tests pin the retry: a dead
// stand arms one replan on pumpRestandPeriod, the chain recovers once the
// fleet heals, a superseding replan disarms the pending retry, and a
// healthy stand arms nothing.

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// countingFeedConn is fakeFeedConn with a Subscribe tally the test polls:
// the wire's eye view of the pump coming alive.
type countingFeedConn struct {
	feed chan network.Note
	subs atomic.Int32
}

func (c *countingFeedConn) Healthy() bool { return true }
func (c *countingFeedConn) Endpoint() network.Endpoint {
	return network.Endpoint{Relay: network.Relay{ID: "feed-1"}}
}

func (c *countingFeedConn) Publish(network.Note) error                   { return nil }
func (c *countingFeedConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (c *countingFeedConn) Close() error                                 { return nil }

func (c *countingFeedConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	c.subs.Add(1)
	return c.feed, func() {}, nil
}

// flakyDialer dials the in-test conn, or fails every dial while its switch
// is off — the dead fleet.
type flakyDialer struct {
	conn *countingFeedConn
	fail atomic.Bool
}

func (d *flakyDialer) Transport() network.Transport { return network.TransportWSS }

func (d *flakyDialer) Dial(network.Address) (network.Conn, error) {
	if d.fail.Load() {
		return nil, errors.New("relay dial failed")
	}
	return d.conn, nil
}

// restandHarness is standPump's dead-fleet path with the package-level
// seams pointed at the test: a shortened retry period, a replan seam that
// re-stands the harness pump exactly as replanNetPump would (teardown and
// gen claim included), and the pump handles torn down at cleanup.
type restandHarness struct {
	conn        *countingFeedConn
	dialer      *flakyDialer
	eng         *engine.Engine
	mgr         *network.ConnectionManager
	pubkey      string
	kinds       []int
	done        chan struct{}
	replanCalls atomic.Int32
}

func newRestandHarness(t *testing.T) *restandHarness {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &countingFeedConn{feed: make(chan network.Note, 16)}
	dialer := &flakyDialer{conn: conn}
	dialer.fail.Store(true)
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(dialer)

	eng, err := engine.New(
		map[string]module.ModuleInfo{"notifier": notifierModule{localPubkey: id.Signer.Pubkey()}.HyfaeModule()},
		engine.WithSigner(id.Signer),
		engine.WithNotifier(sinkNotifier{localPubkey: id.Signer.Pubkey()}),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	h := &restandHarness{
		conn:   conn,
		dialer: dialer,
		eng:    eng,
		mgr:    mgr,
		pubkey: id.Signer.Pubkey(),
		done:   make(chan struct{}),
	}
	h.kinds = eng.SubscriptionFilters()

	// Point the seams at the harness. The replan seam replicates
	// replanNetPump's shape on the harness's own handles: teardown claims
	// the next gen (which is also what disarms any older pending retry),
	// then the new stand goes through the same standPump.
	prevPeriod := pumpRestandPeriod
	pumpRestandPeriod = 50 * time.Millisecond
	prevReplan := pumpRestandReplan
	pumpRestandReplan = func() {
		h.replanCalls.Add(1)
		h.stand(h.claimGen())
	}

	pumpMu.Lock()
	savedStop, savedDone := stopNetPump, netPumpDone
	pumpMu.Unlock()

	t.Cleanup(func() {
		close(h.done) // disarm every pending retry first
		h.claimGen()  // then tear down whatever pump is live
		pumpMu.Lock()
		stopNetPump, netPumpDone = savedStop, savedDone
		pumpMu.Unlock()
		pumpRestandPeriod = prevPeriod
		pumpRestandReplan = prevReplan
		eng.Shutdown(t.Context())
	})
	return h
}

// claimGen mirrors replanNetPump's synchronous teardown: the gen claim
// every replan makes, which supersedes older stands and their retries.
func (h *restandHarness) claimGen() uint64 {
	pumpMu.Lock()
	defer pumpMu.Unlock()
	pumpGen++
	gen := pumpGen
	if stopNetPump != nil {
		stopNetPump()
		stopNetPump = nil
	}
	if netPumpDone != nil {
		<-netPumpDone
		netPumpDone = nil
	}
	return gen
}

func (h *restandHarness) stand(gen uint64) {
	standPump(gen, h.done, h.eng, h.mgr, h.kinds, h.pubkey, nil, nil, nil, nil, nil, nil)
}

func waitForCalls(c *atomic.Int32, want int32, what string) error {
	deadline := time.Now().Add(5 * time.Second)
	for c.Load() < want {
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for " + what)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func TestStandPump_DeadFleetRetriesUntilTheFleetHeals(t *testing.T) {
	h := newRestandHarness(t)

	// Boot against the dead fleet: zero subscriptions stand, and the
	// failure path arms the retry.
	h.stand(h.claimGen())
	if err := waitForCalls(&h.replanCalls, 1, "the first dead-fleet replan"); err != nil {
		t.Fatal(err)
	}

	// The replanned stand dies the same way and chains its own retry —
	// this is the poll-only-until-restart session healing itself.
	if err := waitForCalls(&h.replanCalls, 2, "the chained replan"); err != nil {
		t.Fatal(err)
	}

	// The fleet heals; the next chained replan stands the pump for real.
	h.dialer.fail.Store(false)
	if err := waitForCalls(&h.conn.subs, 1, "a live subscription after the fleet healed"); err != nil {
		t.Fatal(err)
	}
}

func TestStandPump_SupersedingReplanDisarmsTheRetry(t *testing.T) {
	h := newRestandHarness(t)

	h.stand(h.claimGen())
	// A user pin/follow/convergence replan lands before the timer: its
	// gen claim supersedes the pending retry, which must NOT fire another
	// replan on top (that would tear the fresh stand right back down).
	h.claimGen()

	calls := h.replanCalls.Load()
	time.Sleep(3*pumpRestandPeriod + 50*time.Millisecond)
	if got := h.replanCalls.Load(); got != calls {
		t.Fatalf("superseded retry fired %d replan(s), want none", got-calls)
	}
}

func TestStandPump_HealthyStandArmsNoRetry(t *testing.T) {
	h := newRestandHarness(t)
	h.dialer.fail.Store(false)

	h.stand(h.claimGen())
	if err := waitForCalls(&h.conn.subs, 1, "the first stand's subscription"); err != nil {
		t.Fatal(err)
	}

	time.Sleep(3*pumpRestandPeriod + 50*time.Millisecond)
	if got := h.replanCalls.Load(); got != 0 {
		t.Fatalf("a healthy stand armed %d replan(s), want none", got)
	}
}
