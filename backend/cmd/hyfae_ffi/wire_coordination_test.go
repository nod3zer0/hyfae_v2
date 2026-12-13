package main

// The composition-root half of relays-as-trackers ticket 01.
//
// pkg/v3/modules/rendezvous proves the mechanism — a changed pin set becomes
// one signed kind-10002 — but it stands a fake host and calls the hook
// itself, so nothing there fails if this binary never registers the hook. A
// feature whose wiring is untested is a feature that is off. This file boots
// the real engine through the real request path and checks that pinning a
// relay ends up on the wire.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// latestRelayListFor returns the newest recorded publication of the
// relay-list kind that advertises a given relay URL.
//
// The URL is part of the lookup rather than an assertion afterwards because
// the recording sink is a package global shared by every test in this file
// (engine.go's publisher appends to one slice, and setupTestEngine swaps the
// event sink but not the recording): "the newest 10002" is whichever test
// published last, which is a different test's fact. Keying on the relay each
// test pins makes each one read its own traffic.
func latestRelayListFor(url string) (network.Note, bool) {
	notes := publishedNotes()
	for i := len(notes) - 1; i >= 0; i-- {
		if notes[i].Kind != rendezvous.KindRelayList {
			continue
		}
		if strings.Contains(string(notes[i].Raw), url) {
			return notes[i], true
		}
	}
	return network.Note{}, false
}

// TestNetState_OpReportsWhatTheNodeDid is the ticket-08 acceptance read on a
// running node: after a pin, net.state says the relay is pinned, says we
// published a list naming it, and counts that publication. The same figures
// the simulation asserts on, from the same object.
func TestNetState_OpReportsWhatTheNodeDid(t *testing.T) {
	restore := rendezvous.RelayListPublishDebounce
	rendezvous.RelayListPublishDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rendezvous.RelayListPublishDebounce = restore })
	// The delivery queue's emission meter is out of scope: the test's
	// counters read what the node DID, and the meter's production pacing
	// would leave the edition's publish in the paced-retry queue past
	// the read.
	ps, burst := network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst
	retry, tick := network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick
	network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst = 100000, 100000
	network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick = time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() {
		network.BudgetDeliveryPublishPerSecond, network.BudgetDeliveryPublishBurst = ps, burst
		network.BudgetDeliveryPublishPacedRetry, network.BudgetDeliveryQueueTick = retry, tick
	})

	publishedMu.Lock()
	published = nil
	publishedMu.Unlock()
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	// Let the day-zero edition publish before the pin. Otherwise the
	// debounce correctly coalesces boot and pin into one edition and this
	// test cannot prove that both states were reported.
	require.Eventually(t, func() bool {
		_, ok := latestRelayListFor(network.DefaultBootstrapRelays[0].ID)
		return ok
	}, 5*time.Second, 20*time.Millisecond, "the bootstrap edition must precede the pin")

	bootReq := EngineRequest{RequestID: 4714, Module: "net", Operation: "state", Type: "query", Payload: json.RawMessage(`{}`)}
	bootRaw, err := json.Marshal(bootReq)
	require.NoError(t, err)
	EnqueueRequest(string(bootRaw))
	bootEvt := waitForRequest(t, ch, 4714, 5*time.Second)
	var bootSnap network.CoordSnapshot
	require.NoError(t, json.Unmarshal(bootEvt.Payload, &bootSnap))
	require.Equal(t, 1, bootSnap.Counters.Emitted.RelayLists, "the boot edition must be counted before the pin")

	// A node with no pins advertises the enabled bootstrap seeds (the
	// owner's day-zero decision: the node lives on the fleet, and a
	// kind:10002 that says nothing while the node reads and writes the
	// fleet is a lie by omission), so the state this read reports has to
	// be produced first: pin, wait for the edition, read. The pin moves
	// the edition off the seeds - the effective set changed, the
	// reconcile republishes - which is why the edition counter below
	// reads two.
	pin := EngineRequest{RequestID: 4713, Module: "relay", Operation: "add", Type: "command",
		Payload: json.RawMessage(`{"url":"wss://state-read.example"}`)}
	pinRaw, err := json.Marshal(pin)
	require.NoError(t, err)
	EnqueueRequest(string(pinRaw))
	waitForRequest(t, ch, 4713, 5*time.Second)
	require.Eventually(t, func() bool {
		_, ok := latestRelayListFor("wss://state-read.example")
		return ok
	}, 5*time.Second, 20*time.Millisecond, "the pin must have reached our advertised list before the snapshot is read")

	req := EngineRequest{RequestID: 4712, Module: "net", Operation: "state", Type: "query",
		Payload: json.RawMessage(`{}`)}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	EnqueueRequest(string(raw))
	evt := waitForRequest(t, ch, 4712, 5*time.Second)

	var snap network.CoordSnapshot
	require.NoError(t, json.Unmarshal(evt.Payload, &snap), "the op answers the same struct the sim exports")

	assert.True(t, snap.Indexing.OwnList.Published, "our own 10002 is part of what we know")
	assert.Contains(t, snap.Indexing.OwnList.Relays, "wss://state-read.example")
	assert.False(t, snap.Indexing.OwnList.PublishedAt.IsZero(), "the screen needs an age, not just a yes")

	var pinned []string
	for _, relay := range snap.Reading.Relays {
		if relay.Pinned {
			pinned = append(pinned, relay.ID)
		}
	}
	assert.Contains(t, pinned, "wss://state-read.example",
		"the relay the user pinned is listed, connected or not — the failing row is the interesting one")
	assert.Equal(t, 2, snap.Counters.Emitted.RelayLists,
		"two editions: the boot's seeds edition, then the pin's edition moving off it - both counted once")
	assert.Zero(t, snap.Indexing.NewestListAgeSeconds+1,
		"staleness the store cannot answer yet reads as -1 (unknown), never as zero (fresh)")
}

// bootEngineWith is setupTestEngine with one extra config key, for the cases
// where the config section itself is what is under test — a mistyped json tag on a
// new field boots a perfectly green engine that never reads it, and no unit test
// over the Go struct can see that.
func bootEngineWith(t *testing.T, extra map[string]any) chan []byte {
	t.Helper()
	dir := t.TempDir()
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	spec := map[string]any{"dataDir": dir, "createAccount": true, "password": testPassphrase}
	for k, v := range extra {
		spec[k] = v
	}
	config, err := json.Marshal(spec)
	require.NoError(t, err)
	require.NoError(t, InitEngine(string(config)), "setup: InitEngine")
	return ch
}

// coordSnapshot asks the running engine for its coordination snapshot, over the same
// request envelope a screen would use.
func coordSnapshot(t *testing.T, ch chan []byte, id int) network.CoordSnapshot {
	t.Helper()
	raw, err := json.Marshal(EngineRequest{RequestID: id, Module: "net", Operation: "state", Type: "query",
		Payload: json.RawMessage(`{}`)})
	require.NoError(t, err)
	EnqueueRequest(string(raw))
	var snap network.CoordSnapshot
	require.NoError(t, json.Unmarshal(waitForRequest(t, ch, id, 5*time.Second).Payload, &snap))
	return snap
}

// TestServingGateStandsOnARealBoot is the wiring proof for the gate's install site
// (startBackfill → wireServePolicy): nothing in wire_serve_policy_test.go fails if
// engine.go stops calling it, because those tests call it themselves. This one
// boots the binary the way the app does and reads the answer off net.state.
//
// The observable is the welcome panel's presence, which is why that field carries
// no omitempty: a gate installed and idle reports [] and a node running with no
// policy reports no key. Merging the two would make the panel useless for exactly
// the question it exists to answer, and this test untestable.
func TestServingGateStandsOnARealBoot(t *testing.T) {
	t.Run("default config gates", func(t *testing.T) {
		ch := bootEngineWith(t, nil)
		defer ShutdownEngine()

		snap := coordSnapshot(t, ch, 4720)
		assert.NotNil(t, snap.Providing.Welcome,
			"a fresh node runs the gate: the panel is there, empty because no stranger has asked yet")
		assert.Empty(t, snap.Providing.Declined[network.ReasonTrustGate],
			"and the legacy decline string is gone, which is how a snapshot tells the migrated from the off")
	})

	t.Run("enabled false serves everyone", func(t *testing.T) {
		ch := bootEngineWith(t, map[string]any{"trustGating": map[string]any{"enabled": false}})
		defer ShutdownEngine()

		snap := coordSnapshot(t, ch, 4721)
		assert.Nil(t, snap.Providing.Welcome, "no meter installed: the key is absent, not empty")
	})
}

// TestWireOwnRelayList_PinReachesTheWire is the wiring proof: relay.add
// through hy_send_json's envelope ends as a signed kind-10002 naming the
// relay, with no test-side call into the rendezvous module.
func TestWireOwnRelayList_PinReachesTheWire(t *testing.T) {
	restore := rendezvous.RelayListPublishDebounce
	rendezvous.RelayListPublishDebounce = 20 * time.Millisecond
	t.Cleanup(func() { rendezvous.RelayListPublishDebounce = restore })

	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{
		RequestID: 4711,
		Module:    "relay",
		Operation: "add",
		Type:      "command",
		Payload:   json.RawMessage(`{"url":"wss://pin-wiring.example"}`),
	}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	EnqueueRequest(string(raw))
	// The answer is not the assertion — the publish is — but waiting for it
	// removes the race in which the debounce leg fires before the row exists.
	waitForRequest(t, ch, 4711, 5*time.Second)

	var note network.Note
	require.Eventually(t, func() bool {
		var ok bool
		note, ok = latestRelayListFor("wss://pin-wiring.example")
		return ok
	}, 5*time.Second, 20*time.Millisecond, "pinning a relay must publish our NIP-65 list")
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt), "the publish path refuses a note without its wire bytes (ADR 0002)")
	ok, err := evt.CheckSignature()
	require.NoError(t, err)
	assert.True(t, ok, "an unsigned coordination event dies at the relay")

	markers := map[string]string{}
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "r" {
			markers[tag[1]] = ""
			if len(tag) >= 3 {
				markers[tag[1]] = tag[2]
			}
		}
	}
	assert.Contains(t, markers, "wss://pin-wiring.example",
		"the relay the user just pinned is what we advertise")
}
