package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/topic"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Network-pooling ticket 11: the day-zero network-map backfill — one
// query on the fallback fleet for the knowledge kinds strangers
// published, delivered through the engine's dispatch. Real relays (the
// localrelay tier hyfsim uses), because the acceptance is about the
// wire: a fresh node with zero follows learns the wider relay landscape
// before any follow exists.

// seedEvent publishes one event to a relay over the real wire path.
func seedEvent(t *testing.T, url string, evt *nostr.Event) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	relay, err := nostr.RelayConnect(ctx, url)
	require.NoError(t, err)
	require.NoError(t, relay.Publish(ctx, *evt))
}

func TestBootNetworkBackfill_GrowsTheMapBeyondTheSeeds(t *testing.T) {
	// Two relays stand in for the fallback fleet: the same knowledge
	// events seeded on both, because the fleet overlaps and the dedup is
	// half of what this proves.
	relayA, err := localrelay.Start("127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = relayA.Stop() }()
	relayB, err := localrelay.Start("127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = relayB.Stop() }()

	// A stranger's relay list: two relays we have never heard of.
	relayList := &nostr.Event{
		Kind:      rendezvous.KindRelayList,
		PubKey:    "stranger0000000000000000000000000000000000000000000000000",
		CreatedAt: nostr.Now(),
		Content:   "",
		Tags: nostr.Tags{
			nostr.Tag{"r", "wss://stranger-outbox.example/", "write"},
			nostr.Tag{"r", "wss://stranger-inbox.example/", "read"},
		},
	}
	require.NoError(t, relayList.Sign("0000000000000000000000000000000000000000000000000000000000000001"))

	// A monitor's report: a relay known only through NIP-66.
	monitor := &nostr.Event{
		Kind:      network.KindRelayDiscovery,
		PubKey:    "monitor000000000000000000000000000000000000000000000000000",
		CreatedAt: nostr.Now(),
		Content:   "",
		Tags: nostr.Tags{
			nostr.Tag{"d", "wss://monitor-relay.example/"},
			nostr.Tag{"t", "mycology"},
		},
	}
	require.NoError(t, monitor.Sign("0000000000000000000000000000000000000000000000000000000000000002"))

	// A hyfae peer's topic→relay signal: the fresh node inherits the
	// pooled tag-routing knowledge.
	signal := &nostr.Event{
		Kind:      topic.KindSignal,
		PubKey:    "hyfaepeer0000000000000000000000000000000000000000000000000",
		CreatedAt: nostr.Now(),
		Content:   "",
		Tags: nostr.Tags{
			nostr.Tag{"d", "mycology"},
			nostr.Tag{"t", "mycology"},
			nostr.Tag{"r", "wss://topic-hub.example/"},
		},
	}
	require.NoError(t, signal.Sign("0000000000000000000000000000000000000000000000000000000000000003"))

	// Same events on both fleet relays: the overlap the dedup exists for.
	for _, url := range []string{relayA.URL, relayB.URL} {
		seedEvent(t, url, relayList)
		seedEvent(t, url, monitor)
		seedEvent(t, url, signal)
	}

	// The fresh node: no follows, no pins, no relay lists — only the
	// fallback fleet, swapped for the two local relays.
	originalFleet := network.DefaultBootstrapRelays
	network.DefaultBootstrapRelays = []network.Relay{
		{ID: relayA.URL, Addresses: []network.Address{{Transport: network.TransportWSS, Addr: relayA.URL}}, Type: network.RelayTemp},
		{ID: relayB.URL, Addresses: []network.Address{{Transport: network.TransportWSS, Addr: relayB.URL}}, Type: network.RelayTemp},
	}
	t.Cleanup(func() { network.DefaultBootstrapRelays = originalFleet })

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&network.WSSDialer{})

	// The deliver target is a real minimal engine — relayhost plus the
	// rendezvous module — so DeliverEvent dispatches into the module's
	// standing subscription handlers, exactly as production boot does:
	// the ingest path is proven, not simulated by a collector.
	host := &testHost{view: view, conn: conn, queue: network.NewDeliveryQueue(conn)}
	eng, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":  host.HyfaeModule(),
		"rendezvous": (&rendezvous.Rendezvous{}).HyfaeModule(),
	}, engine.WithSigner(signerFor(t)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = eng.Shutdown(context.Background()) })

	// A counting tap beside the engine: the dedup's proof needs the raw
	// delivery count, not just the handler effects.
	var mu sync.Mutex
	delivered := map[string]int{}
	tap := func(evt *nostr.Event) {
		mu.Lock()
		delivered[evt.ID]++
		mu.Unlock()
		eng.DeliverEvent(evt)
	}
	bootNetworkBackfill(conn, tap)

	mu.Lock()
	defer mu.Unlock()
	// Three distinct events (the dedup's proof: the same three were
	// seeded on both fleet relays, so six wire answers, three deliveries).
	require.Len(t, delivered, 3, "three distinct knowledge events delivered, the fleet overlap deduped")
	for _, n := range delivered {
		assert.Equal(t, 1, n, "each event delivered exactly once")
	}

	// And the map grows through the real handler path: the stranger's
	// relay list was ingested by the rendezvous module's subscription.
	// Delivered synchronously by tap, so the handler ran (or refused)
	// before bootNetworkBackfill returned: assert directly. NOTE the
	// lookup key: ingestRelayList normalizes URLs, and NormalizeURL
	// strips the trailing slash the seeded r-tag carried.
	require.True(t, len(delivered) == 3, "raw delivery count checked above")
	_, ok := view.RelayByID("wss://stranger-outbox.example")
	assert.True(t, ok, "the stranger's outbox relay entered the registry through the module's ingest")
}

// TestBootNetworkBackfill_FailureIsSilent: an unreachable fallback fleet
// degrades to today's live-only learning — the function returns, the
// deliver collector sees nothing, nothing panics.
func TestBootNetworkBackfill_FailureIsSilent(t *testing.T) {
	originalFleet := network.DefaultBootstrapRelays
	// A port nobody serves: the whole fleet down, the night-long outage.
	network.DefaultBootstrapRelays = []network.Relay{
		{ID: "wss://down.example/", Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "ws://127.0.0.1:1"}}, Type: network.RelayTemp},
	}
	t.Cleanup(func() { network.DefaultBootstrapRelays = originalFleet })

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", social.NewFollowGraph()), view)
	conn.RegisterDialer(&network.WSSDialer{})

	var mu sync.Mutex
	delivered := 0
	bootNetworkBackfill(conn, func(*nostr.Event) {
		mu.Lock()
		delivered++
		mu.Unlock()
	})
	mu.Lock()
	defer mu.Unlock()
	assert.Zero(t, delivered, "a dead fleet delivers nothing and fails the boot never")
}

// testHost is the root's relayHost for one test's own view/conn pair —
// the production host reads package globals that InitEngine assigns,
// which a test must not touch.
type testHost struct {
	view  *network.NetworkView
	conn  *network.ConnectionManager
	queue *network.DeliveryQueue
}

func (h *testHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *testHost) View() *network.NetworkView       { return h.view }
func (h *testHost) Conn() *network.ConnectionManager { return h.conn }
func (h *testHost) Follows() *social.FollowGraph     { return social.NewFollowGraph() }
func (h *testHost) Queue() *network.DeliveryQueue    { return h.queue }

// testHost must satisfy what the rendezvous module resolves: the Host
// seam is structural, and the queue is the same delivery queue
// production's composition root builds over the connection manager.
var _ interface {
	View() *network.NetworkView
	Conn() *network.ConnectionManager
	Follows() *social.FollowGraph
	Queue() *network.DeliveryQueue
} = (*testHost)(nil)

// signerFor builds one throwaway identity for the minimal engine.
func signerFor(t *testing.T) identity.Signer {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	return id.Signer
}
