package rendezvous_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// hangingPublisher is the dead relay the DeliveryQueue's contract names:
// every publish blocks until the test releases it, having first reported
// that a call is genuinely in flight (a test that merely assumed a
// publication was hanging would pass vacuously on a module that published
// nothing at all).
type hangingPublisher struct {
	release chan struct{}
	called  chan struct{}
	once    sync.Once
	mu      sync.Mutex
	calls   int
}

func (p *hangingPublisher) publish(network.Note) error {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	p.once.Do(func() { close(p.called) })
	<-p.release
	return context.DeadlineExceeded
}

func (p *hangingPublisher) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// TestPublishDelivery_ShutdownDoesNotWaitForAHungRelay pins the invariant
// deliverAsync exists for: a state-event publication blocked on an
// unreachable relay must not become the user's logout latency. The module's
// own goroutines are all on Shutdown's path — Run waits for the relay-list
// leg to return, engine.Shutdown waits for Run — so a publish that runs on
// any of them turns a dead relay into a spinner the user watches.
//
// The engine stands over a queue whose publish never returns, waits until a
// publication is genuinely in flight on that dead wire, and then requires
// Shutdown to come back. Without the handoff, the boot relay list blocks
// runRelayListLeg at Enqueue, Run blocks at <-relayListsDone, and this
// assertion's timeout is what the user would feel at logout.
func TestPublishDelivery_ShutdownDoesNotWaitForAHungRelay(t *testing.T) {
	id, err := identity.Generate()
	require.NoError(t, err)

	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	// One real pin so the boot relay list has something to advertise: with
	// an empty set relayListChangedSinceQueue rules "silence is not a
	// revocation" and no publication is ever attempted, which would let the
	// invariant below pass against a module that never called the queue.
	require.NoError(t, store.Relay().Upsert(context.Background(), repository.RelayConfig{
		URL: "wss://hung.example", RelayType: network.RelayOutbox,
	}))

	pub := &hangingPublisher{release: make(chan struct{}), called: make(chan struct{})}
	// Release only after Shutdown has been observed: the assertion needs the
	// publish still blocked while Shutdown runs.
	t.Cleanup(func() { close(pub.release) })

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(fakeDialer{})
	h := &host{
		view:    view,
		conn:    conn,
		follows: social.NewFollowGraph(),
		queue:   network.NewDeliveryQueueFunc(pub.publish),
	}
	mod := &rendezvous.Rendezvous{}
	info := mod.HyfaeModule()
	info.New = func() module.Module { return mod }
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":  h.HyfaeModule(),
		"rendezvous": info,
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	require.NoError(t, err)

	// A publication must be blocked on the wire before Shutdown is asked to
	// ignore it — otherwise the assertion below measures nothing.
	select {
	case <-pub.called:
	case <-time.After(5 * time.Second):
		t.Fatal("no publication was ever attempted; the test measured nothing")
	}
	require.Positive(t, pub.callCount())

	shutdown := make(chan struct{})
	go func() {
		defer close(shutdown)
		_ = e.Shutdown(context.Background())
	}()
	select {
	case <-shutdown:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown is waiting on a publish that will never return: a dead relay became the user's logout latency")
	}

	// The handoff's own rule, stated in deliverAsync: nothing new is started
	// once the cycle is gone.
	started := pub.callCount()
	assert.Never(t, func() bool {
		return pub.callCount() != started
	}, 200*time.Millisecond, 10*time.Millisecond, "a publication started after Shutdown returned")
}
