package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// canaryHarness builds a Healer over one memRelay carrying exactly one
// of our notes, with the latency probe's congestion rerouting disabled
// (nil queue, zero-contact self — the canary is the behavior under
// test, not congestion reaction).
func canaryHarness(t *testing.T) (*Healer, *memRelay, *NetworkView, *ConnectionManager) {
	t.Helper()
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := hub.relay("wss://r-1")
	// The relay carries one note of ours the canary can re-request.
	relay.publish(Note{
		ID: "n-own", Kind: 1, Author: contact("self"),
		Content: "mine", Raw: []byte("signed-n-own"), Timestamp: time.Now(),
	})
	view.RecordPublishTarget("r-1", "n-own", time.Now())

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-1", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-1"}},
	}))

	h := NewHealer(conn, social.Contact{}, nil)
	return h, relay, view, conn
}

// TestCanary_WipedAfterThreeConsecutiveMisses proves the ticket's core
// verdict: three consecutive probe misses mark the relay wiped in the
// view and fire the verdict hook exactly once (edge-triggered, not
// once per subsequent tick), while the miss counter keeps counting.
func TestCanary_WipedAfterThreeConsecutiveMisses(t *testing.T) {
	h, relay, view, _ := canaryHarness(t)

	verdicts := make(chan string, 4)
	h.SetWipedCallback(func(relayID string) { verdicts <- relayID })

	// Tick 1 and 2: miss, no verdict yet.
	relay.mu.Lock()
	relay.log = nil // the relay lost our content
	relay.mu.Unlock()
	h.TickCanary()
	h.TickCanary()
	_, wiped := view.WipedAt("r-1")
	assert.False(t, wiped, "two misses must not wipe")

	// Tick 3: verdict.
	h.TickCanary()
	_, wiped = view.WipedAt("r-1")
	assert.True(t, wiped, "three consecutive misses wipe")
	select {
	case id := <-verdicts:
		assert.Equal(t, "r-1", id)
	default:
		t.Fatal("the verdict hook must fire on the wiping tick")
	}

	// Tick 4: still wiped, but no second verdict — edge-triggered. The
	// verdict consumed the counter, so this miss is a fresh miss #1
	// (not another verdict).
	h.TickCanary()
	_, wiped = view.WipedAt("r-1")
	assert.True(t, wiped)
	select {
	case id := <-verdicts:
		t.Fatalf("verdict hook fired twice (relay %s)", id)
	default:
	}
	assert.Equal(t, 1, h.CanaryMisses("r-1"), "the verdict consumed the counter, so the next miss restarts at one")
}

// TestCanary_SingleHitResets proves a hit clears the verdict and the
// counter: one successful re-request is enough to declare the relay
// healthy again, no matter how many misses came before.
func TestCanary_SingleHitResets(t *testing.T) {
	h, relay, view, _ := canaryHarness(t)

	fired := 0
	h.SetWipedCallback(func(string) { fired++ })

	lose := func() {
		relay.mu.Lock()
		relay.log = nil
		relay.mu.Unlock()
	}
	regain := func() {
		relay.mu.Lock()
		relay.log = []Note{{
			ID: "n-own", Kind: 1, Author: contact("self"),
			Content: "mine", Raw: []byte("signed-n-own"), Timestamp: time.Now(),
		}}
		relay.mu.Unlock()
	}

	// The relay still has our note: every tick is a hit.
	h.TickCanary()
	h.TickCanary()
	h.TickCanary()
	h.TickCanary()
	_, wiped := view.WipedAt("r-1")
	assert.False(t, wiped, "hits never wipe")
	assert.Equal(t, 0, h.CanaryMisses("r-1"))

	// Two misses, then a hit: the counter resets, not climbs to three
	// on the next miss.
	lose()
	h.TickCanary()
	h.TickCanary()
	regain()
	h.TickCanary()
	assert.Equal(t, 0, h.CanaryMisses("r-1"))
	lose()
	h.TickCanary()
	_, wiped = view.WipedAt("r-1")
	assert.False(t, wiped, "a hit reset the counter, so one more miss is miss #1, not #3")
	assert.Equal(t, 0, fired)
}

// TestCanary_IgnoresRelaysWithoutOwnContent proves the canary's scope:
// a relay we published nothing to is not canary-checked — there is
// nothing to re-request, so an empty-but-healthy relay is never
// falsely convicted of wiping us.
func TestCanary_IgnoresRelaysWithoutOwnContent(t *testing.T) {
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	// r-empty carries nothing of ours, but is pooled.
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-empty", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-empty"}},
	}))

	h := NewHealer(conn, social.Contact{}, nil)
	fired := 0
	h.SetWipedCallback(func(string) { fired++ })

	for i := 0; i < 5; i++ {
		h.TickCanary()
	}
	_, wiped := view.WipedAt("r-empty")
	assert.False(t, wiped, "a relay with no own-content target is never wiped")
	assert.Equal(t, 0, fired)
}

// TestCanary_DoesNotDoubleCountLatencyProbes proves the canary rides
// the same tick as the latency probe without conflating the two: a
// relay that answers the latency probe (empty result, no error) but
// lacks our note still counts as a canary miss — reachable and wiped
// are different observations.
func TestCanary_DoesNotDoubleCountLatencyProbes(t *testing.T) {
	h, relay, view, _ := canaryHarness(t)
	relay.mu.Lock()
	relay.log = nil
	relay.mu.Unlock()

	h.TickCanary() // latency probe succeeds (no error), canary misses

	assert.Equal(t, 1, h.CanaryMisses("r-1"), "an answered-but-empty relay is one canary miss")
	assert.True(t, view.Health("r-1").Alive, "the latency probe still sees the relay alive")
}

// TestCanary_QueryErrorIsNotAMiss proves the canary's three-way probe
// result: a query error (an unreachable-but-pooled relay) moves the
// miss counter in neither direction — reachability is the Healer's
// latency probe's business, and conflating it with content loss would
// let a flaky connection accumulate wiped verdicts.
func TestCanary_QueryErrorIsNotAMiss(t *testing.T) {
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := hub.relay("wss://r-flaky")
	relay.publish(Note{
		ID: "n-own", Kind: 1, Author: contact("self"),
		Content: "mine", Raw: []byte("signed-n-own"), Timestamp: time.Now(),
	})
	view.RecordPublishTarget("r-flaky", "n-own", time.Now())

	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-flaky", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-flaky"}},
	}))

	h := NewHealer(conn, social.Contact{}, nil)
	// Every pooled Query now errors — the connection is up (pooled)
	// but the relay answers nothing.
	for _, c := range conn.pooledByRelay() {
		if mc, ok := c.(*memConn); ok {
			mc.queryErr = assert.AnError
		}
	}
	for i := 0; i < CanaryMissThreshold+1; i++ {
		h.TickCanary()
	}
	assert.Equal(t, 0, h.CanaryMisses("r-flaky"),
		"a query error is indeterminate, never a content miss")
	_, wiped := view.WipedAt("r-flaky")
	assert.False(t, wiped, "an erroring relay is never convicted of wiping")
}

// TestCanary_WipedVerdictSinksRelayRank proves the verdict is consumed:
// a wiped relay's publish score drops below even a never-probed relay's
// (the "routing around" half of the verdict, alongside Redeliverer's
// re-seeding half).
func TestCanary_WipedVerdictSinksRelayRank(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	r := NewRendezvous(view, "self", nil)

	before := r.score("r-x")
	require.True(t, before >= 0, "an unprobed relay scores neutral-or-better, got %v", before)

	view.MarkWiped("r-x")
	after := r.score("r-x")
	assert.Less(t, after, 0.0, "a wiped relay scores below neutral")
	assert.Less(t, after, before, "the verdict sinks the score, not just stops boosting it")

	view.ClearWiped("r-x")
	assert.InDelta(t, before, r.score("r-x"), 1e-9, "a cleared verdict restores the score")
}

// TestCanary_IdentityKindWipedIndependentlyOfGeneralNote proves ticket 17's
// core case: a relay that still serves the author's newest ordinary note
// (so the general loop sees nothing wrong) but has silently dropped a
// profile, follow-list, relay-list, or peer-capability event still fires
// the verdict hook, once per kind, independent of the general note target.
func TestCanary_IdentityKindWipedIndependentlyOfGeneralNote(t *testing.T) {
	for _, kind := range CanaryIdentityKinds {
		t.Run(kindLabel(kind), func(t *testing.T) {
			h, relay, view, _ := canaryHarness(t)

			// The relay also carries one identity-critical event of this
			// kind, recorded as its own dedicated target.
			relay.publish(Note{
				ID: "n-identity", Kind: kind, Author: contact("self"),
				Content: "identity", Raw: []byte("signed-n-identity"), Timestamp: time.Now(),
			})
			view.RecordIdentityTarget("r-1", kind, "n-identity", time.Now())

			verdicts := make(chan string, 4)
			h.SetWipedCallback(func(relayID string) { verdicts <- relayID })

			// The relay loses ONLY the identity event; the general note
			// ("n-own", from canaryHarness) stays.
			relay.mu.Lock()
			kept := relay.log[:0]
			for _, n := range relay.log {
				if n.ID != "n-identity" {
					kept = append(kept, n)
				}
			}
			relay.log = kept
			relay.mu.Unlock()

			h.TickCanary()
			select {
			case <-verdicts:
				t.Fatal("must not verdict before the miss threshold")
			default:
			}
			h.TickCanary()
			select {
			case <-verdicts:
				t.Fatal("must not verdict before the miss threshold")
			default:
			}

			// Third miss: the general loop still hits (n-own is present)
			// and would clear any general wipe mark, but the identity
			// loop fires its own verdict regardless.
			h.TickCanary()
			select {
			case id := <-verdicts:
				assert.Equal(t, "r-1", id)
			default:
				t.Fatalf("kind %d: verdict hook must fire on the wiping tick", kind)
			}

			// The general per-relay wipe mark is untouched by an
			// identity-only loss — that flag keeps meaning exactly what
			// it already meant (the general note target is missing).
			_, generalWiped := view.WipedAt("r-1")
			assert.False(t, generalWiped, "an identity-only miss must not set the general WipedForMe flag")
		})
	}
}

// TestCanary_IdentityKindHitResetsItsOwnCounter proves a hit on the
// identity target clears only that kind's own miss counter, independent of
// the general loop.
func TestCanary_IdentityKindHitResetsItsOwnCounter(t *testing.T) {
	h, relay, view, _ := canaryHarness(t)
	relay.publish(Note{
		ID: "n-profile", Kind: 0, Author: contact("self"),
		Content: "profile", Raw: []byte("signed-n-profile"), Timestamp: time.Now(),
	})
	view.RecordIdentityTarget("r-1", 0, "n-profile", time.Now())

	// Two misses, then the profile reappears (e.g. a slow-propagating
	// relay catches up) before the third tick.
	relay.mu.Lock()
	kept := relay.log[:0]
	for _, n := range relay.log {
		if n.ID != "n-profile" {
			kept = append(kept, n)
		}
	}
	relay.log = kept
	relay.mu.Unlock()
	h.TickCanary()
	h.TickCanary()

	relay.publish(Note{
		ID: "n-profile", Kind: 0, Author: contact("self"),
		Content: "profile", Raw: []byte("signed-n-profile"), Timestamp: time.Now(),
	})

	verdicts := make(chan string, 4)
	h.SetWipedCallback(func(relayID string) { verdicts <- relayID })
	h.TickCanary()
	select {
	case id := <-verdicts:
		t.Fatalf("a hit must reset the counter, not verdict (relay %s)", id)
	default:
	}
}

// kindLabel names a kind for subtest output.
func kindLabel(kind int) string {
	switch kind {
	case 0:
		return "profile"
	case 3:
		return "follow-list"
	case 10002:
		return "relay-list"
	case 11003:
		return "peer-capability"
	default:
		return "unknown"
	}
}
