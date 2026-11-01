// relays-as-trackers ticket 04d: publishing our own kind-11003.
//
// Same doctrine as relaylist_publish_test.go, same instruments: the wire
// sequence (a standing peer plane becomes one signed replaceable event),
// conformance (a peer parses what we believe we said — here through
// network.ParsePeerCapability, the ingest side's own function), and the
// amplification bound read off a counter rather than a clock.
//
// They sit in a second file because the kind is a different promise: the relay
// list says where our posts live, this says that a stranger may dial us. That
// difference is why one of the proofs below is about NOT publishing.
package rendezvous_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// pinInView writes the relay the way relay.handleAdd does — an entry whose ID is
// the URL and which carries a WSS address derived from it — because this fixture
// runs without the relay module (relayListSetupTiming says why) and Run's own
// seed reaches only self's relay-list buckets, not the pinned set.
//
// The distinction is the one the two kinds live on: kind 10002 is published from
// the store's rows, while the 11003's listen set is the SUBSCRIPTION plan, which
// reads the view. A test that seeded only rows would therefore be announcing the
// bootstrap fallback and calling it the user's home relay.
func pinInView(env *relayListEnv, url string, rt network.RelayType) {
	env.h.view.PinRelay(network.Relay{
		ID:        url,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: url}},
		Type:      rt,
	})
}

// capabilityNote waits for the newest kind-11003 and decodes both the wire event
// and its payload, so every assertion below reads the bytes a relay would see and
// the claim a peer's ingest would build from them — not the Go value that produced
// either.
func capabilityNote(t *testing.T, env *relayListEnv, atLeast int) (nostr.Event, network.PeerCapability) {
	t.Helper()
	// Waited on by kind, as relayListNote does: the watermark leg records notes
	// on its own cadence, and a total-count wait could return before our own
	// event exists.
	assert.Eventually(t, func() bool {
		return countOfKind(env.pub, network.KindPeerCapability) >= atLeast
	}, 2*time.Second, 5*time.Millisecond, "expected at least %d kind-11003 publish(es)", atLeast)
	note, ok := latestOfKind(env.pub, network.KindPeerCapability)
	require.True(t, ok, "no kind-11003 was published")
	require.NotEmpty(t, note.Raw, "a Raw-less note is refused by the wss publish path, so the announcement would never reach a relay")

	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt))
	var payload network.PeerCapability
	require.NoError(t, json.Unmarshal([]byte(evt.Content), &payload))
	return evt, payload
}

// TestPeerCapabilityPublish_AnnouncesThePlanItWouldDial is the wire-sequence
// proof, with the conformance half built in: the payload a peer's parser reads is
// the plan this node would itself dial, so the announcement cannot describe a
// subscription that does not exist.
func TestPeerCapabilityPublish_AnnouncesThePlanItWouldDial(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://home.example", RelayType: network.RelayOutbox},
	})
	require.NotEmpty(t, env.self)
	pinInView(env, "wss://home.example", network.RelayOutbox)

	// The switch arrives from the composition root, and the announcement follows
	// the next change rather than the switch itself: installing a setting is not
	// an event worth a publish, and the pin hook a real boot fires (relay.add →
	// OnPinsChanged → RelayListChanged) brings it out inside one debounce window.
	env.mod.SetPeerPlaneEnabled(func() bool { return true })
	env.mod.RelayListChanged()

	evt, payload := capabilityNote(t, env, 1)
	assert.Equal(t, network.KindPeerCapability, evt.Kind)
	valid, err := evt.CheckSignature()
	require.NoError(t, err)
	assert.True(t, valid, "an announcement whose signature does not check is refused by every relay: the kind would exist and never arrive")
	assert.True(t, evt.CheckID(), "the raw bytes do not hash to the ID the note carries")
	assert.Equal(t, env.self, evt.PubKey)

	// The From invariant, checked on the wire: the payload carries the signer,
	// and ingest overwrites it from the signature regardless.
	assert.Equal(t, env.self, payload.From)
	assert.Equal(t, network.PeerCapabilityVersion, payload.Version)

	// The load-bearing equality: what we say is the plan, in the plan's order.
	// Not "a subset of relays we know about" — a peer that dialled the extras
	// would spend its hop budget on a host we never meant to name.
	plan := env.h.conn.StandRelays(network.SignalFilter(env.self, network.KindMediaSignal, network.KindPeerSignal))
	require.NotEmpty(t, plan, "with a pinned relay the plan must not fall back to the bootstrap seeds")
	assert.Equal(t, plan, payload.Listen,
		"the announcement must be exactly the relays this node would itself subscribe on")

	// The round trip the ingest side performs, on the bytes that went out.
	ingested, ok := network.ParsePeerCapability(network.Note{
		Kind:    evt.Kind,
		Content: evt.Content,
		Author:  social.Contact{Node: social.NewNode(env.self, "")},
	})
	require.True(t, ok, "a peer running this tree's own parser cannot read our announcement")
	assert.Equal(t, payload.Listen, ingested.Listen)
}

// TestPeerCapabilityPublish_ListenIsCappedAtTheBudget is the amplification bound
// read off what actually leaves the node.
//
// What it does NOT do is prove which line enforces the cap, and a mutation run
// said so: deleting ownPeerCapability's own NormalizeListen call changes nothing,
// because ToNote normalizes the list on its way to the payload. That is the end —
// one function owns the number and every encoder passes through it — but it means
// the assertion here is the integration half, "a node with seven relays in its
// plan advertises three", and the line itself is guarded in the network package
// (TestNormalizeListenIsOneNumberInBothDirections).
//
// The prefix matters as much as the length: NormalizeListen keeps order and the
// plan arrives ranked, so the three that survive are the best three. A cut that
// dropped an arbitrary three would let a heavily-pinned node advertise its worst
// relay.
func TestPeerCapabilityPublish_ListenIsCappedAtTheBudget(t *testing.T) {
	var pins []repository.RelayConfig
	for i := 0; i < network.BudgetCapabilityRelays+4; i++ {
		url := fmt.Sprintf("wss://pin%d.example", i)
		pins = append(pins, repository.RelayConfig{URL: url, RelayType: network.RelayOutbox})
	}
	env := relayListSetup(t, pins)
	for _, pin := range pins {
		pinInView(env, pin.URL, network.RelayOutbox)
	}

	env.mod.SetPeerPlaneEnabled(func() bool { return true })
	env.mod.RelayListChanged()

	_, payload := capabilityNote(t, env, 1)
	plan := env.h.conn.StandRelays(network.SignalFilter(env.self, network.KindMediaSignal, network.KindPeerSignal))
	require.Greater(t, len(plan), network.BudgetCapabilityRelays,
		"the fixture must actually overflow the budget, or this test proves nothing about the cut")
	require.Len(t, payload.Listen, network.BudgetCapabilityRelays,
		"a published listen set longer than the budget is us asking peers for a patience we do not extend")
	assert.Equal(t, plan[:network.BudgetCapabilityRelays], payload.Listen,
		"the cut keeps the head of a ranked plan; an unordered cut would advertise the worst of a user's relays")
}

// TestPeerCapabilityPublish_SilentWhileThePlaneIsDown is the disclosure proof, and
// the reason the switch is a precondition rather than a filter: a node that will
// not answer a dial must not invite one. The relay list going out in the same
// round is what makes the absence meaningful — the leg fired, this kind declined.
func TestPeerCapabilityPublish_SilentWhileThePlaneIsDown(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://home.example", RelayType: network.RelayOutbox},
	})

	// No SetPeerPlaneEnabled call at all: the shape a host that never stands the
	// peer plane has, which is every host until ticket 04d's composition-root
	// wiring lands — and, afterwards, every user who switches the sub-flag off.
	relayNote, _ := relayListNote(t, env, 1)
	require.NotEmpty(t, relayNote.ID, "the relay list must still publish on its own")

	// Past the debounce window rather than immediately, so this counts "no
	// announcement" and not "no announcement yet".
	assert.Never(t, func() bool {
		return countOfKind(env.pub, network.KindPeerCapability) > 0
	}, 5*rendezvous.RelayListPublishDebounce+50*time.Millisecond, 5*time.Millisecond,
		"the capability leg published while the plane it describes is not stood")

	// And the redelivery hook answers the same way, or a wiped-relay re-seed
	// would publish what the leg just declined to.
	_, ok := env.mod.CurrentPeerCapability()
	assert.False(t, ok, "the re-push path announces a peer plane the switch says is not stood")

	listen, published, at := env.mod.OwnCapabilityState()
	assert.Nil(t, listen)
	assert.False(t, published, "the panel must not claim an announcement is out there")
	assert.True(t, at.IsZero())
}

// TestPeerCapabilityPublish_NoPinsStillAnnounces covers the other half of why the
// two kinds are staged as independent decisions at the leg's deadline: a node with
// no pins publishes no relay list (TestRelayListPublish_NoPinsPublishesNothing) and
// must still announce that it answers direct asks, because such a node's peer plane
// reads on the bootstrap fallback and `listen` is optional exactly so that this case
// can speak. One decision covering both kinds would lose the announcement here —
// which is what the mutation run for this test showed.
func TestPeerCapabilityPublish_NoPinsStillAnnounces(t *testing.T) {
	env := relayListSetup(t, nil)
	env.mod.SetPeerPlaneEnabled(func() bool { return true })
	env.mod.RelayListChanged()

	evt, payload := capabilityNote(t, env, 1)
	assert.Equal(t, network.KindPeerCapability, evt.Kind)
	assert.Equal(t, env.self, evt.PubKey)

	// An empty listen set would still be an honest announcement, but it is not
	// what happens: a pin-less plan falls back to the seeds, and the seeds are
	// relays this node really is listening on.
	plan := env.h.conn.StandRelays(network.SignalFilter(env.self, network.KindMediaSignal, network.KindPeerSignal))
	require.GreaterOrEqual(t, len(plan), network.BudgetCapabilityRelays)
	assert.Equal(t, plan[:network.BudgetCapabilityRelays], payload.Listen,
		"a pin-less node announces the fallback it actually reads on")

	assert.Never(t, func() bool {
		return countOfKind(env.pub, rendezvous.KindRelayList) > 0
	}, 5*rendezvous.RelayListPublishDebounce+50*time.Millisecond, 5*time.Millisecond,
		"the announcement's independence must not drag an empty relay list out with it")
}

// TestPeerCapabilityPublish_QuietOnceTheSetIsKnown is the doctrine-3 bound on the
// other axis: churn that lands back on the same plan costs nothing. Counted, not
// timed — the burst is the input, the counter is the assertion.
func TestPeerCapabilityPublish_QuietOnceTheSetIsKnown(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://home.example", RelayType: network.RelayOutbox},
	})
	pinInView(env, "wss://home.example", network.RelayOutbox)
	env.mod.SetPeerPlaneEnabled(func() bool { return true })
	env.mod.RelayListChanged()
	capabilityNote(t, env, 1)

	// Five more signals, one plan. The two kinds share the leg, so one burst
	// covers both: if either dedupe were missing, its own counter moves.
	for i := 0; i < 5; i++ {
		env.mod.RelayListChanged()
	}
	assert.Never(t, func() bool {
		return countOfKind(env.pub, network.KindPeerCapability) > 1 ||
			countOfKind(env.pub, rendezvous.KindRelayList) > 1
	}, 5*rendezvous.RelayListPublishDebounce+50*time.Millisecond, 5*time.Millisecond,
		"a burst of unchanged signals produced a second edition")
}

// TestPeerCapabilityPublish_ReconcileCatchesAnUnsignalledPlanChange is why the
// announcement rides the reconcile pass instead of only the pin hook: the listen
// set is the read plan, and the plan moves for reasons the host never reports —
// here a relay that joined the view with no OnPinsChanged fire, the same gap
// RelayListReconcileCadence documents for the list itself (relay.set_type and an
// add whose dial failed).
func TestPeerCapabilityPublish_ReconcileCatchesAnUnsignalledPlanChange(t *testing.T) {
	env := relayListSetupTiming(t,
		[]repository.RelayConfig{{URL: "wss://home.example", RelayType: network.RelayOutbox}},
		relayListTiming{debounce: 20 * time.Millisecond, reconcile: 20 * time.Millisecond})
	pinInView(env, "wss://home.example", network.RelayOutbox)
	env.mod.SetPeerPlaneEnabled(func() bool { return true })

	_, first := capabilityNote(t, env, 1)
	require.NotContains(t, first.Listen, "wss://later.example")

	// The plan moves with no host signal: a direct view write, which is what a
	// relay that arrived through discovery or a retried dial looks like to this
	// module. Note the store is untouched, so the relay list's own reconcile
	// predicate stays false — the assertion below can only pass through the
	// capability half of that OR.
	pinInView(env, "wss://later.example", network.RelayOutbox)

	_, second := capabilityNote(t, env, 2)
	assert.Contains(t, second.Listen, "wss://later.example",
		"the reconcile pass did not notice a plan change no signal reported")
	assert.Equal(t, 1, countOfKind(env.pub, rendezvous.KindRelayList),
		"a plan move that did not change the advertised set must not republish the relay list")
}

// TestPeerCapabilityPublish_CurrentEditionIsTheCurrentPlan is the redelivery
// guarantee the healer depends on: the re-push signs afresh, so a wiped relay gets
// today's listen set and not the one the relay forgot.
func TestPeerCapabilityPublish_CurrentEditionIsTheCurrentPlan(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://home.example", RelayType: network.RelayOutbox},
	})
	pinInView(env, "wss://home.example", network.RelayOutbox)
	env.mod.SetPeerPlaneEnabled(func() bool { return true })

	note, ok := env.mod.CurrentPeerCapability()
	require.True(t, ok)
	require.Equal(t, network.KindPeerCapability, note.Kind)
	var before network.PeerCapability
	require.NoError(t, json.Unmarshal([]byte(note.Content), &before))
	require.Equal(t, []string{"wss://home.example"}, before.Listen)

	// A second relay joins the plan. A removal is deliberately not modelled here:
	// unpinning leaves the relay in self's outbox bucket (Run's boot seed put it
	// there from the store row, and only the publish path's own
	// syncOwnRelayListView re-seeds it), so GetOptimalRelays would still name it —
	// correctly, since we are still readable there. What the healer must not do is
	// hand back the edition that went out before the plan moved, and an addition
	// shows that without arguing about what a departure means.
	pinInView(env, "wss://second.example", network.RelayOutbox)

	refreshed, ok := env.mod.CurrentPeerCapability()
	require.True(t, ok)
	var after network.PeerCapability
	require.NoError(t, json.Unmarshal([]byte(refreshed.Content), &after))

	assert.Equal(t, []string{"wss://home.example", "wss://second.example"}, after.Listen,
		"the builder handed the healer a stale edition — the reason it signs rather than replays")
	assert.NotEqual(t, before.Listen, after.Listen)
	assert.NotEqual(t, note.ID, refreshed.ID, "a re-pushed edition must be a fresh signed event, not the stored one")
}
