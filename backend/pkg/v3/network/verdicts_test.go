package network

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Network-pooling ticket 04: relay verdict notices — wire shape, the K=2
// activation rule, plan consumption (wiped skips publish targets, dead
// demotes ranking), TTL expiry, the one-hit clear, and the healer's
// once-per-gate emission.

func verdictNote(from, relayID, verdict string, since time.Time) Note {
	return RelayVerdict{RelayID: relayID, Verdict: verdict, Since: since}.ToNote(contact(from))
}

func TestRelayVerdict_WireRoundTrip(t *testing.T) {
	since := time.Unix(1730000000, 0)
	note := verdictNote("reporter-1", "r-x", VerdictWipedContent, since)
	require.Equal(t, KindRelayVerdict, note.Kind)

	got, ok := ParseRelayVerdict(note)
	require.True(t, ok)
	assert.Equal(t, "reporter-1", got.From, "From is taken from the signature, not the payload")
	assert.Equal(t, "r-x", got.RelayID)
	assert.Equal(t, VerdictWipedContent, got.Verdict)
	assert.Equal(t, since.Unix(), got.Since.Unix())

	// The vocabulary is closed: a misspelled verdict is dropped whole, and
	// so is a verdict with no relay — consensus needs comparable words.
	_, ok = ParseRelayVerdict(verdictNote("r", "r-x", "slow", since))
	assert.False(t, ok)
	_, ok = ParseRelayVerdict(verdictNote("r", "", VerdictDead, since))
	assert.False(t, ok)
	_, ok = ParseRelayVerdict(Note{Kind: KindRelayCongestion, Content: "{}"})
	assert.False(t, ok)
}

func TestRelayVerdict_OneReporterChangesNothing(t *testing.T) {
	v := NewNetworkView()
	v.SetTransportUsable(TransportWSS, true)
	v.SetRelayList("self", []Relay{relayA("r-x", RelayOutbox)})

	require.True(t, v.RecordRelayVerdict(RelayVerdict{
		From: "reporter-1", RelayID: "r-x", Verdict: VerdictWipedContent,
	}))

	assert.False(t, v.RelayVerdictActive("r-x", VerdictWipedContent),
		"one reporter is an anecdote, not a verdict")
	r := NewRendezvous(v, "self", nil)
	got := endpointIDs(r.GetPublishRelays(Note{Kind: 1, Author: contact("self")}))
	assert.Equal(t, []string{"r-x"}, got, "a single report changes no plan")
}

func TestRelayVerdict_TwoReportersSkipPublishAndDemoteRank(t *testing.T) {
	v := NewNetworkView()
	v.SetTransportUsable(TransportWSS, true)
	// The three relays arrive through the tag atlas, the way a plan meets
	// a relay it did not choose itself — own-outbox relays are exempt from
	// peer verdicts by design (the local canary owns that verdict instead).
	v.SetRelayList("owner", []Relay{
		relayA("r-wiped", RelayOutbox),
		relayA("r-dead", RelayOutbox),
		relayA("r-fine", RelayOutbox),
	})
	for range 3 {
		v.RecordTagActivity("go", "r-wiped")
		v.RecordTagActivity("go", "r-dead")
		v.RecordTagActivity("go", "r-fine")
	}

	// Two independent reporters agree on each verdict.
	for _, reporter := range []string{"reporter-1", "reporter-2"} {
		require.True(t, v.RecordRelayVerdict(RelayVerdict{From: reporter, RelayID: "r-wiped", Verdict: VerdictWipedContent}))
		require.True(t, v.RecordRelayVerdict(RelayVerdict{From: reporter, RelayID: "r-dead", Verdict: VerdictDead}))
	}

	assert.True(t, v.RelayVerdictActive("r-wiped", VerdictWipedContent))
	assert.True(t, v.RelayVerdictActive("r-dead", VerdictDead))

	r := NewRendezvous(v, "self", nil)
	tagged := Note{Kind: 1, Author: contact("self"), Tags: []string{"go"}}

	// Publish plan: the wiped relay is skipped (bad place to store), and
	// the dead one drops out of the ranked plan (fallback tier, exactly the
	// congestion semantic — rankEndpoints applies it uniformly).
	got := endpointIDs(r.GetPublishRelays(tagged))
	assert.Equal(t, []string{"r-fine"}, got,
		"wipped skipped at the publish filter, dead demoted by ranking")

	// Read plan: same ranking demotion — reading is steered away from the
	// dead relay while a healthier source exists.
	got = endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}}))
	assert.Equal(t, []string{"r-fine"}, got,
		"dead demotes to the fallback tier: excluded while healthy sources exist")

	// With nothing healthier, the dead relay is still returned — a demotion,
	// never a removal.
	v2 := NewNetworkView()
	v2.SetTransportUsable(TransportWSS, true)
	v2.SetRelayList("owner", []Relay{relayA("r-dead", RelayOutbox)})
	for range 3 {
		v2.RecordTagActivity("go", "r-dead")
	}
	for _, reporter := range []string{"reporter-1", "reporter-2"} {
		require.True(t, v2.RecordRelayVerdict(RelayVerdict{From: reporter, RelayID: "r-dead", Verdict: VerdictDead}))
	}
	r2 := NewRendezvous(v2, "self", nil)
	assert.Equal(t, []string{"r-dead"},
		endpointIDs(r2.GetOptimalRelays(Filter{Tags: []string{"go"}})),
		"fallback tier still carries the dead relay when nothing healthier exists")
}

func TestRelayVerdict_UntrustedReportersAreDropped(t *testing.T) {
	v := NewNetworkView()
	// An oracle with nobody trusted in it — both reporters fall under
	// minTrust, so their verdicts never even get stored.
	v.SetTrustOracle(staticOracle{}, 0.6)

	assert.False(t, v.RecordRelayVerdict(RelayVerdict{From: "reporter-1", RelayID: "r-x", Verdict: VerdictDead}))
	assert.False(t, v.RecordRelayVerdict(RelayVerdict{From: "reporter-2", RelayID: "r-x", Verdict: VerdictDead}))
	assert.False(t, v.RelayVerdictActive("r-x", VerdictDead))
}

func TestRelayVerdict_ExpiresAndClears(t *testing.T) {
	v, clock := newDecayView()
	v.SetTransportUsable(TransportWSS, true)
	v.SetRelayList("self", []Relay{relayA("r-x", RelayOutbox)})

	for _, reporter := range []string{"reporter-1", "reporter-2"} {
		require.True(t, v.RecordRelayVerdict(RelayVerdict{From: reporter, RelayID: "r-x", Verdict: VerdictDead}))
	}
	require.True(t, v.RelayVerdictActive("r-x", VerdictDead))

	// Reports expire on their own: past the TTL the relay is eligible
	// again with no clearing event.
	clock.tick(RelayVerdictTTL + time.Minute)
	assert.False(t, v.RelayVerdictActive("r-x", VerdictDead))

	// Re-report, then a single healthy observation clears everything.
	for _, reporter := range []string{"reporter-1", "reporter-2"} {
		require.True(t, v.RecordRelayVerdict(RelayVerdict{From: reporter, RelayID: "r-x", Verdict: VerdictDead}))
	}
	require.True(t, v.RelayVerdictActive("r-x", VerdictDead))
	v.ClearRelayVerdict("r-x")
	assert.False(t, v.RelayVerdictActive("r-x", VerdictDead), "one hit cures all — the canary discipline")
}

// TestRelayVerdict_CanaryConvictionPublishesOncePerGate: the canary's
// fresh wipe conviction publishes a kind-21008 notice through the healer's
// queue — exactly one within the gate window, however often the canary
// re-convicts.
func TestRelayVerdict_CanaryConvictionPublishesOncePerGate(t *testing.T) {
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := hub.relay("wss://r-1")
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

	var mu sync.Mutex
	var published []Note
	queue := NewDeliveryQueueFunc(func(n Note) error {
		mu.Lock()
		published = append(published, n)
		mu.Unlock()
		return nil
	})
	h := NewHealer(conn, social.Contact{Node: social.NewNode("self", "")}, queue)

	// Three consecutive wipe ticks convict the relay.
	for range CanaryMissThreshold {
		relay.mu.Lock()
		relay.log = nil // the relay lost our note
		relay.mu.Unlock()
		h.TickCanary()
	}
	// Two more misses after the verdict: the gate must hold.
	for range CanaryMissThreshold {
		relay.mu.Lock()
		relay.log = nil
		relay.mu.Unlock()
		h.TickCanary()
	}

	mu.Lock()
	defer mu.Unlock()
	var verdicts []RelayVerdict
	for _, n := range published {
		if n.Kind == KindRelayVerdict {
			v, ok := ParseRelayVerdict(n)
			require.True(t, ok)
			verdicts = append(verdicts, v)
		}
	}
	require.Len(t, verdicts, 1, "exactly one verdict notice within the gate, however many re-convictions")
	assert.Equal(t, "r-1", verdicts[0].RelayID)
	assert.Equal(t, VerdictWipedContent, verdicts[0].Verdict)
	assert.Equal(t, "self", verdicts[0].From, "the notice is signed by the reporter's identity")
}

// TestRelayVerdict_DeadDialAccumulationPublishesAfterThreshold: a pooled
// relay that once answered but has not answered in three days publishes a
// dead verdict through the heal pass — once, gate-bounded; a young relay
// with no successes on record stays silent.
func TestRelayVerdict_DeadDialAccumulationPublishesAfterThreshold(t *testing.T) {
	hub := newMemNet()
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	conn := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(hub.dialer())
	require.NoError(t, conn.Connect(Relay{
		ID: "r-old", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-old"}},
	}))
	require.NoError(t, conn.Connect(Relay{
		ID: "r-young", Type: RelayOutbox,
		Addresses: []Address{{Transport: TransportWSS, Addr: "wss://r-young"}},
	}))

	var mu sync.Mutex
	var published []Note
	queue := NewDeliveryQueueFunc(func(n Note) error {
		mu.Lock()
		published = append(published, n)
		mu.Unlock()
		return nil
	})
	h := NewHealer(conn, social.Contact{Node: social.NewNode("self", "")}, queue)

	// r-old answered once, four days ago; r-young never has.
	view.mu.Lock()
	old := view.liveness["r-old"]
	old.Alive, old.LastAlive = true, time.Now().Add(-4*24*time.Hour)
	view.liveness["r-old"] = old
	view.mu.Unlock()

	// Both relays now fail every probe.
	for _, relayID := range []string{"r-old", "r-young"} {
		for _, c := range conn.pooledByRelay() {
			if mc, ok := c.(*memConn); ok {
				mc.queryErr = assert.AnError
			}
		}
		_ = relayID
		break
	}
	for _, c := range conn.pooledByRelay() {
		if mc, ok := c.(*memConn); ok {
			mc.queryErr = assert.AnError
		}
	}

	h.heal()

	mu.Lock()
	defer mu.Unlock()
	dead := map[string]bool{}
	for _, n := range published {
		if n.Kind != KindRelayVerdict {
			continue
		}
		v, ok := ParseRelayVerdict(n)
		require.True(t, ok)
		if v.Verdict == VerdictDead {
			dead[v.RelayID] = true
		}
	}
	assert.True(t, dead["r-old"], "the three-days-silent relay is reported dead")
	assert.False(t, dead["r-young"], "a relay with no successes on record is not reported dead — youth is not death")
}
