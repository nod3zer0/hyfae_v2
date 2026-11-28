// relays-as-trackers ticket 01: publishing our own kind-10002.
//
// The proofs the spec's doctrine asks for, in the order it names them:
// the wire sequence (a pin set becomes one signed replaceable event), the
// answer's conformance (a peer — here a second engine running this same
// package's parser — ingests exactly the set we believe we advertised),
// and the amplification bound (a burst of relay-set changes costs at most
// one publish, counted, never timed).
package rendezvous_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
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

// relayListEnv is watermarkEnv's shape plus the live module instance:
// RelayListChanged is the composition root's hook (engine.go registers it
// on relay.OnPinsChanged), so the burst test has to reach the module, not
// just the wire.
type relayListEnv struct {
	e    *engine.Engine
	mod  *rendezvous.Rendezvous
	h    *host
	pub  *recordingPublisher
	id   *identity.Identity
	self string

	// store is the engine's own: the tests change relay rows through it
	// (the shape relay.set_type / relay.remove persist), which is the
	// change the publisher is supposed to notice.
	store repository.Store
}

// The production timing, snapshotted before any test can touch the
// package-level vars, so cleanup restores what the binary would have used
// rather than whatever the previous test left behind. (Capturing inside
// setup is too late: a test that sets the timing before calling setup would
// have its override recorded as the "default" and re-installed for every
// later test in the package.)
var (
	relayListDefaultDebounce  = rendezvous.RelayListPublishDebounce
	relayListDefaultReconcile = rendezvous.RelayListReconcileCadence
)

// relayListTiming is the leg's two clocks, passed in rather than set on the
// package first: Run reads both once when the leg starts, so a test that
// wants a particular window has to have it installed before engine.New, and a
// setup helper that overwrote whatever the caller configured would silently
// run the test on a different clock than it claims.
type relayListTiming struct {
	debounce  time.Duration
	reconcile time.Duration // zero means "do not reconcile"
}

// relayListSetup is the common case: a short debounce a test can wait on,
// no reconcile tick.
func relayListSetup(t *testing.T, pins []repository.RelayConfig) *relayListEnv {
	t.Helper()
	return relayListSetupTiming(t, pins, relayListTiming{debounce: 20 * time.Millisecond})
}

// relayListSetupTiming stands one engine over an in-memory store pre-seeded
// with the given relay rows, on the given publish timing.
//
// The relay module is deliberately NOT registered: the rows are the
// durable truth the publisher reads, and standing the relay module too
// would add a dial race and a provisioning-order dependency (engine.New
// walks its module map in map order) to a test about what we advertise.
func relayListSetupTiming(t *testing.T, pins []repository.RelayConfig, timing relayListTiming) *relayListEnv {
	t.Helper()
	t.Cleanup(func() {
		rendezvous.RelayListPublishDebounce = relayListDefaultDebounce
		rendezvous.RelayListReconcileCadence = relayListDefaultReconcile
	})
	rendezvous.RelayListPublishDebounce = timing.debounce
	rendezvous.RelayListReconcileCadence = timing.reconcile

	id, err := identity.Generate()
	require.NoError(t, err)
	self := id.Signer.Pubkey()

	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()
	for _, pin := range pins {
		if pin.UserDisabled {
			// The persisted shape of "off" is the row's flag, which
			// SetDisabled writes; Upsert alone does not carry it.
			require.NoError(t, store.Relay().Upsert(ctx, repository.RelayConfig{URL: pin.URL, RelayType: pin.RelayType}))
			require.NoError(t, store.Relay().SetDisabled(ctx, pin.URL, true))
			continue
		}
		require.NoError(t, store.Relay().Upsert(ctx, pin))
	}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, nil), view)
	conn.RegisterDialer(fakeDialer{})
	pub := &recordingPublisher{}
	queue := network.NewDeliveryQueueFunc(pub.publish)

	h := &host{view: view, conn: conn, follows: social.NewFollowGraph(), queue: queue, pub: pub}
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
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return &relayListEnv{e: e, mod: mod, h: h, pub: pub, id: id, self: self, store: store}
}

// relayListNote waits for the newest kind-10002 the node published and
// decodes its wire event, so assertions read the bytes that would reach a
// relay rather than the Go value that produced them.
func relayListNote(t *testing.T, env *relayListEnv, atLeast int) (network.Note, nostr.Event) {
	t.Helper()
	// The wait is on the kind we are about to read, not on total
	// publications: the engine's other legs (watermark, profile) record
	// notes too, and a watermark tick that lands first would let a
	// count-based wait return before our own event exists.
	assert.Eventually(t, func() bool {
		return countOfKind(env.pub, rendezvous.KindRelayList) >= atLeast
	}, 2*time.Second, 5*time.Millisecond, "expected at least %d kind-10002 publish(es)", atLeast)
	note, ok := latestOfKind(env.pub, rendezvous.KindRelayList)
	require.True(t, ok, "no kind-10002 was published")
	var evt nostr.Event
	require.NoError(t, json.Unmarshal(note.Raw, &evt))
	return note, evt
}

// latestOfKind returns the newest recorded note of a kind (the Run
// worker's watermark leg records alongside ours, so "latest" is not
// "last recorded").
func latestOfKind(pub *recordingPublisher, kind int) (network.Note, bool) {
	pub.mu.Lock()
	defer pub.mu.Unlock()
	for i := len(pub.notes) - 1; i >= 0; i-- {
		if pub.notes[i].Kind == kind {
			return pub.notes[i], true
		}
	}
	return network.Note{}, false
}

// countOfKind counts recorded notes of a kind — the doctrine-3 instrument:
// every amplification assertion below reads a counter, never a clock.
func countOfKind(pub *recordingPublisher, kind int) int {
	pub.mu.Lock()
	defer pub.mu.Unlock()
	n := 0
	for _, note := range pub.notes {
		if note.Kind == kind {
			n++
		}
	}
	return n
}

// advertisedTags projects a wire event's r tags onto "url|marker" strings
// for readable assertions.
func advertisedTags(evt nostr.Event) []string {
	out := make([]string, 0, len(evt.Tags))
	for _, tag := range evt.Tags {
		if len(tag) < 2 || tag[0] != "r" {
			continue
		}
		marker := ""
		if len(tag) >= 3 {
			marker = tag[2]
		}
		out = append(out, tag[1]+"|"+marker)
	}
	return out
}

// TestRelayListPublish_AdvertisesEffectiveSet is the wire-sequence proof:
// the pins the user owns, each carrying the marker its classification
// implies, nothing else, signed, with the content left empty because
// NIP-65's relays live in the tags.
func TestRelayListPublish_AdvertisesEffectiveSet(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
		{URL: "wss://read.example", RelayType: network.RelayInbox},
		{URL: "wss://general.example", RelayType: network.RelayUnknown},
		{URL: "wss://off.example", RelayType: network.RelayOutbox, UserDisabled: true},
	})

	note, evt := relayListNote(t, env, 1)

	assert.Equal(t, rendezvous.KindRelayList, note.Kind)
	assert.Equal(t, env.self, evt.PubKey)
	assert.Empty(t, evt.Content, "NIP-65 carries its relays in r tags; a content payload would be our dialect, not the standard's")
	assert.Equal(t, []string{
		"wss://general.example|write", // unclassified pins claim the write role (relayListRoleForType)
		"wss://read.example|read",
		"wss://write.example|write",
	}, advertisedTags(evt), "the effective set is the pins, minus the disabled one")

	ok, err := evt.CheckSignature()
	require.NoError(t, err)
	assert.True(t, ok, "an unsigned coordination event dies at wssConn.Publish (ADR 0002: carry, don't transcode)")
}

// TestRelayListPublish_SeedsOwnOutboxIntoView is the cold-corner closure
// the ticket names: GetPublishRelays' "always: the author's own outbox"
// leg had nothing to add in production, because the view's self entry has
// exactly one writer and that writer never wrote.
func TestRelayListPublish_SeedsOwnOutboxIntoView(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
	})
	assert.Eventually(t, func() bool {
		return len(env.h.view.OutboxRelays(env.self)) == 1
	}, 2*time.Second, 5*time.Millisecond, "the local relay config must reach the view as self's relay list")
}

// TestRelayListPublish_RoundTripsThroughPeerIngest is the conformance
// proof, run end to end rather than on a hand-built event: a second engine
// (a different identity, so it is a peer and not self-echo) ingests
// exactly what this node published, and stores exactly the set this node
// believes it owns.
func TestRelayListPublish_RoundTripsThroughPeerIngest(t *testing.T) {
	author := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
		{URL: "wss://read.example", RelayType: network.RelayInbox},
	})
	_, evt := relayListNote(t, author, 1)

	peer := relayListSetup(t, nil)
	peer.e.DeliverEvent(&evt)

	relays, err := peer.store.NodeRelayLists().List(context.Background(), author.self)
	require.NoError(t, err)
	got := make([]string, 0, len(relays))
	for _, row := range relays {
		got = append(got, string(row.Role)+"|"+row.RelayID)
	}
	assert.Equal(t, []string{"inbox|wss://read.example", "outbox|wss://write.example"}, got,
		"what we publish must be a shape our own parser accepts and stores")

	// And the peer's planner can now name our archive's home — the whole
	// point of the directory for relay-list discovery.
	assert.Equal(t, []string{"wss://write.example"}, relayIDs(peer.h.view.OutboxRelays(author.self)))
}

// TestRelayListPublish_DedupesUnchangedSet: the boot publish and a manual
// publish of the same set are one event, not two — the dedupe is on the
// set's canonical body.
func TestRelayListPublish_DedupesUnchangedSet(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
	})
	relayListNote(t, env, 1)

	resp := struct {
		Published bool     `json:"published"`
		Relays    []string `json:"relays"`
	}{}
	require.NoError(t, json.Unmarshal(invoke(t, env.e, "relayList.publish", struct{}{}), &resp))
	assert.False(t, resp.Published, "the set is already queued; publishing it again would only move the timestamp")
	assert.Equal(t, []string{"wss://write.example"}, resp.Relays)

	assert.Equal(t, 1, countOfKind(env.pub, rendezvous.KindRelayList))
}

// TestRelayListPublish_OpPublishesARealChange is the other half of the op's
// contract: after a change the node has not advertised yet, an explicit
// publish says it published and moves the set onto the wire — and only that
// one extra event, since the debounce leg that follows reads the same set and
// the dedupe swallows it.
func TestRelayListPublish_OpPublishesARealChange(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://first.example", RelayType: network.RelayOutbox},
	})
	relayListNote(t, env, 1)

	require.NoError(t, env.store.Relay().Upsert(context.Background(), repository.RelayConfig{
		URL: "wss://second.example", RelayType: network.RelayOutbox,
	}))

	resp := struct {
		Published bool     `json:"published"`
		Relays    []string `json:"relays"`
	}{}
	require.NoError(t, json.Unmarshal(invoke(t, env.e, "relayList.publish", struct{}{}), &resp))
	assert.True(t, resp.Published, "an unadvertised change is exactly what the op is for")
	assert.Equal(t, []string{"wss://first.example", "wss://second.example"}, resp.Relays)

	_, wire := relayListNote(t, env, 2)
	assert.Equal(t, []string{"wss://first.example|write", "wss://second.example|write"}, advertisedTags(wire))
	assert.Never(t, func() bool {
		return countOfKind(env.pub, rendezvous.KindRelayList) > 2
	}, 5*rendezvous.RelayListPublishDebounce+50*time.Millisecond, 5*time.Millisecond,
		"the leg's own pass over the set the op just published is a no-op")
}

// TestRelayListPublish_BurstCollapsesToOnePublish is the doctrine-3
// assertion the ticket names: M relay toggles inside the debounce window
// produce at most two publishes (the boot one and the coalesced one).
func TestRelayListPublish_BurstCollapsesToOnePublish(t *testing.T) {
	// A window long enough that the loop below cannot outrun it, handed to
	// the fixture rather than set on the package before it, and with the
	// assertion on the counter, not on timing luck.
	const window = 250 * time.Millisecond
	env := relayListSetupTiming(t, []repository.RelayConfig{
		{URL: "wss://first.example", RelayType: network.RelayOutbox},
	}, relayListTiming{debounce: window})
	relayListNote(t, env, 1)

	// A real set change behind the signals — without one the dedupe
	// swallows the burst, which is the correct answer but not the storm
	// this test is about.
	require.NoError(t, env.store.Relay().Upsert(context.Background(), repository.RelayConfig{
		URL: "wss://second.example", RelayType: network.RelayOutbox,
	}))
	for i := 0; i < 20; i++ {
		env.mod.RelayListChanged()
	}

	// Exactly two, not merely at most two: an upper bound alone is
	// satisfied by a mechanism that published once and then lost the
	// change, which is the failure this test exists to catch.
	require.Eventually(t, func() bool { return countOfKind(env.pub, rendezvous.KindRelayList) == 2 },
		2*time.Second, 10*time.Millisecond,
		"twenty signals for one set change is one publish (plus the boot one)")
	// And it stays two after the window has closed twice over: the burst's
	// surplus signals coalesced, they did not queue up behind it. Polling
	// for "a third appeared" rather than sleeping and then comparing — same
	// evidence, and it names the surplus publish the moment it lands
	// instead of after the whole window.
	assert.Never(t, func() bool {
		return countOfKind(env.pub, rendezvous.KindRelayList) > 2
	}, 2*window+50*time.Millisecond, 10*time.Millisecond,
		"the burst's surplus signals must coalesce into the one publish, not queue behind it")

	_, wire := relayListNote(t, env, 2)
	assert.Equal(t, []string{"wss://first.example|write", "wss://second.example|write"}, advertisedTags(wire))
}

// TestRelayListPublish_NoPinsPublishesNothing: silence, not an empty list.
// A node with no pins owns no relay to promise, and an empty kind-10002
// from a node that never advertised would read as "this person is
// nowhere".
// TestRelayListPublish_NoPinsAdvertisesTheSeeds: a node that owns no relay
// of its own still reads and writes the bootstrap seeds, so its first
// edition names them (unmarked - NIP-65's "both"). The view's own list
// stays empty: the serve-read gate treats self's own inbox list as
// firehose territory, and the fleet must never become one.
func TestRelayListPublish_NoPinsAdvertisesTheSeeds(t *testing.T) {
	env := relayListSetup(t, nil)

	_, err := env.e.Handle(context.Background(), "rendezvous", "relayList.publish", []byte(`{}`))
	require.NoError(t, err, "the day-zero edition is the seeds, not an empty promise")
	_, evt := relayListNote(t, env, 1)
	assert.NotEmpty(t, advertisedTags(evt), "the seeds are named in the day-zero edition")

	// Several debounce windows' worth of "no further edition", polled on
	// the counter so a late publish is reported rather than missed.
	assert.Never(t, func() bool {
		return countOfKind(env.pub, rendezvous.KindRelayList) > 1
	}, 5*rendezvous.RelayListPublishDebounce+50*time.Millisecond, 5*time.Millisecond,
		"the day-zero edition is published once; the set does not change on its own")
	assert.Empty(t, env.h.view.OutboxRelays(env.self),
		"the view's own list stays empty: the seeds are the fallback fleet, not pins")
}

// TestRelayListPublish_EmptySetRevokesOnce covers the one case a string
// compare gets wrong: the user's last pin went away, and peers still hold
// the list that points at it. That is a change, and it publishes —
// exactly once.
func TestRelayListPublish_EmptySetRevokesOnce(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
	})
	relayListNote(t, env, 1)

	require.NoError(t, env.store.Relay().Delete(context.Background(), "wss://write.example"))
	env.mod.RelayListChanged() // the signal relay.remove fires
	_, evt := relayListNote(t, env, 2)
	tags := advertisedTags(evt)
	assert.NotEmpty(t, tags,
		"the departed pin's edition still says where we live: the seeds are the operative fallback now")
	assert.Contains(t, tags, "wss://relay.damus.io|",
		"an enabled bootstrap seed is named in the moved edition")

	// Self's view entry follows the wire, or the revocation is half-made:
	// the network is told we publish nowhere while GetPublishRelays'
	// "always: the author's own outbox" leg keeps naming the deleted relay.
	assert.Eventually(t, func() bool { return len(env.h.view.OutboxRelays(env.self)) == 0 },
		2*time.Second, 10*time.Millisecond,
		"a departed pin must leave self's view as well as the advertised list")

	// The moved edition (pin gone, seeds in) is itself the change; asking
	// again changes nothing further, so no third edition appears.
	assert.Never(t, func() bool {
		return countOfKind(env.pub, rendezvous.KindRelayList) > 2
	}, 5*rendezvous.RelayListPublishDebounce+50*time.Millisecond, 5*time.Millisecond,
		"the moved edition is published once; asking twice must not produce a third edition")
}

// TestRelayListPublish_SkipsViewDisabledRelay covers the second of the two
// off-verdicts ownAdvertisedRelays reads. The fixture's first test covers the
// row's own flag (what relay.SetDisabled persists); this is the in-memory
// verdict (what relay.set_enabled sets), which the persisted row does not
// necessarily carry yet — and a relay the user switched off must not be
// advertised as somewhere we live either way.
func TestRelayListPublish_SkipsViewDisabledRelay(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
		{URL: "wss://quiet.example", RelayType: network.RelayOutbox},
	})
	relayListNote(t, env, 1)

	env.h.view.SetUserDisabled("wss://quiet.example", true)
	env.mod.RelayListChanged()

	_, wire := relayListNote(t, env, 2)
	assert.Equal(t, []string{"wss://write.example|write"}, advertisedTags(wire),
		"the view's off-verdict is as binding on what we advertise as the row's flag")
}

// TestRelayListPublish_SeededOutboxIsDialable guards the shape of the view
// entry rather than its content. rankEndpoints hands each candidate to
// bestEndpoint — which accepts a relay only if it carries an address on a
// usable transport — and marks the ID seen *before* that check, so a self
// list built from bare IDs, the way ingestRelayList builds a peer's, does
// not merely fail to plan from the entry: it also shadows every later copy of
// the same relay and takes the user's own relay out of every plan.
//
// The relay module is deliberately absent from this fixture, so the seeded
// entry is the plan's only candidate and the assertion is about it alone.
// This is a measured regression, not a hypothetical: the first version of the
// seed wrote bare IDs and produced exactly the empty plan asserted against
// here.
func TestRelayListPublish_SeededOutboxIsDialable(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
	})
	relayListNote(t, env, 1) // the boot publish implies Run's view seed ran

	planner := network.NewRendezvous(env.h.view, env.self, nil)
	plan := planIDs(planner.GetPublishRelays(network.Note{ID: "day-zero-post"}))
	assert.Equal(t, []string{"wss://write.example"}, plan,
		"a day-zero post must still be planned onto the user's own relay")
}

// TestRelayListPublish_InboxPinIsStillOurOwnArchive covers the one place the
// view and the wire part company: a RelayType has no "both" bucket, so a
// single inbox-classified pin entered as Inbox alone left
// GetHistoricalRelays' author leg — which reads OutboxRelays(author) — unable
// to name our own archive. The seed therefore holds both buckets locally and
// keeps the user's `read` marker on the wire, and the registry keeps the
// user's classification rather than the copy we added for recall.
func TestRelayListPublish_InboxPinIsStillOurOwnArchive(t *testing.T) {
	env := relayListSetup(t, []repository.RelayConfig{
		{URL: "wss://in.example", RelayType: network.RelayInbox},
	})
	_, wire := relayListNote(t, env, 1)

	assert.Equal(t, []string{"wss://in.example|read"}, advertisedTags(wire),
		"the user said read; advertising write would be a claim about them, not about us")

	// Both buckets locally …
	assert.Equal(t, []string{"wss://in.example"}, relayIDs(env.h.view.InboxRelays(env.self)))
	assert.Equal(t, []string{"wss://in.example"}, relayIDs(env.h.view.OutboxRelays(env.self)),
		"the read-only classification must not blind our own archive lookup")
	// … with the user's verdict still the one the registry reports.
	known, ok := env.h.view.RelayByID("wss://in.example")
	require.True(t, ok)
	assert.Equal(t, network.RelayInbox, known.Type,
		"the extra write-side copy is for our own recall, not a reclassification")

	planner := network.NewRendezvous(env.h.view, env.self, nil)
	assert.Equal(t, []string{"wss://in.example"},
		planIDs(planner.GetHistoricalRelays(network.Filter{Authors: []string{env.self}})),
		"asking where our own posts live must name the relay the user pinned")
}

// TestRelayListPublish_ReconcileCatchesWhatTheHookMisses is why the leg
// re-reads the set at all: the hook covers add, remove and set_enabled, but
// not a relay.set_type role flip (no fire) nor an add whose dial failed
// (handleAdd returns before it), so a node wired only to the signal the host
// offers would publish a list that is quietly wrong until the next pin.
func TestRelayListPublish_ReconcileCatchesWhatTheHookMisses(t *testing.T) {
	env := relayListSetupTiming(t, []repository.RelayConfig{
		{URL: "wss://write.example", RelayType: network.RelayOutbox},
	}, relayListTiming{debounce: 20 * time.Millisecond, reconcile: 20 * time.Millisecond})
	relayListNote(t, env, 1)

	// A role flip through the store — the shape relay.set_type persists —
	// and no listener call at all.
	require.NoError(t, env.store.Relay().Upsert(context.Background(), repository.RelayConfig{
		URL: "wss://write.example", RelayType: network.RelayInbox,
	}))

	assert.Eventually(t, func() bool {
		note, ok := latestOfKind(env.pub, rendezvous.KindRelayList)
		if !ok {
			return false
		}
		var wire nostr.Event
		if err := json.Unmarshal(note.Raw, &wire); err != nil {
			return false
		}
		return countOfKind(env.pub, rendezvous.KindRelayList) >= 2 &&
			equalStrings(advertisedTags(wire), []string{"wss://write.example|read"})
	}, 2*time.Second, 10*time.Millisecond,
		"the reconcile pass must catch the change the pin hook does not report")
}

// relayIDs projects view relays onto IDs.
func relayIDs(relays []network.Relay) []string {
	out := make([]string, 0, len(relays))
	for _, r := range relays {
		out = append(out, r.ID)
	}
	return out
}

// planIDs projects a planner's endpoints onto relay IDs, in plan order.
func planIDs(endpoints []network.Endpoint) []string {
	out := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		out = append(out, ep.Relay.ID)
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestIngestRelayList_ClipsToFourLearnedRoutesPerPeer (relays-as-trackers
// ticket 03): the learned-route cap. A peer's kind:10002 claiming more
// than four relays enters the view with the outbox roles kept first —
// reads are what a route exists to serve — and the tail dropped, so the
// route table stays bounded against a pathological edition.
func TestIngestRelayList_ClipsToFourLearnedRoutesPerPeer(t *testing.T) {
	h, e, _ := newSetup(t)
	_ = h

	relays := []string{
		"wss://inbox-a.example", "wss://inbox-b.example",
		"wss://outbox-a.example", "wss://inbox-c.example",
		"wss://outbox-b.example", "wss://inbox-d.example",
	}
	tags := nostr.Tags{}
	for _, u := range relays {
		tags = append(tags, nostr.Tag{"r", u, "read"})
	}
	tags = append(tags, nostr.Tag{"r", "wss://outbox-a.example", "write"}, nostr.Tag{"r", "wss://outbox-b.example", "write"})
	evt := &nostr.Event{
		Kind:      rendezvous.KindRelayList,
		PubKey:    "peer-huge-list",
		CreatedAt: nostr.Timestamp(time.Now().Unix()),
		Tags:      tags,
	}
	e.DeliverEvent(evt)

	got := h.view.PeerListRelays("")
	require.Len(t, got, 4, "four learned routes per peer, not six")
	outbox := 0
	for _, r := range got {
		if r.Type == network.RelayOutbox {
			outbox++
		}
	}
	assert.Equal(t, 2, outbox, "outbox roles survive the clip first")
}

// ─── automatic advertisement merge (relays-as-trackers ticket 04) ─────────────

// TestOwnRelayList_MergesAutomaticRoutesAndDropsDemoted pins the ticket-04
// edition rules: a promoted fallback relay joins the published edition under
// the role the node actually uses it for, a demoted pin leaves it for the
// window while its row stays put, and the wire shape stays NIP-65-plain —
// the promoted route with no directional evidence carries an unmarked r
// tag, which is what a generic NIP-65 client reads as "both".
func TestOwnRelayList_MergesAutomaticRoutesAndDropsDemoted(t *testing.T) {
	env := relayListSetupTiming(t,
		[]repository.RelayConfig{{URL: "wss://home.example", RelayType: network.RelayOutbox}},
		relayListTiming{debounce: 10 * time.Millisecond, reconcile: time.Hour})

	// The stable-automatic set: one promoted fallback with no directional
	// evidence (unmarked both), later removed by the rollback rule.
	env.mod.SetAutomaticRelays(func(ctx context.Context) []network.StableRoute {
		return []network.StableRoute{{RelayID: "wss://earned.example", Role: network.RelayUnknown}}
	})

	got := env.mod.AdvertisedRelayIDs(context.Background())
	assert.ElementsMatch(t, []string{"wss://home.example", "wss://earned.example"}, got,
		"the promoted fallback rides beside the pins")

	// The wire edition: the promoted route is an unmarked r tag — the
	// shape a generic NIP-65 client reads as "both".
	_, evt := relayListNote(t, env, 1)
	found := false
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[1] == "wss://earned.example" {
			found = true
			assert.Len(t, tag, 2, "no directional evidence advertises unmarked")
		}
	}
	assert.True(t, found, "the promoted relay is in the published edition")

	// The rollback: the promoted route leaves the set, and the demoted
	// home pin leaves it too — while its row stays put, so the next boot
	// starts from the user's config, not the migration's aftermath.
	env.mod.SetAutomaticRelays(func(ctx context.Context) []network.StableRoute {
		return nil
	})
	env.h.view.SetDemoted("wss://home.example", time.Now().Add(time.Hour))

	got = env.mod.AdvertisedRelayIDs(context.Background())
	assert.NotContains(t, got, "wss://home.example",
		"a demoted pin leaves the edition for its window")
	// With every own relay out, the day-zero fallback names the seeds -
	// the node's operative read/write path while it owns nothing else.
	assert.NotEmpty(t, got, "the edition still says where the node lives")

	// Expiry restores it: the window ends, the user's pin is what the
	// edition says again.
	env.h.view.SetDemoted("wss://home.example", time.Time{})
	got = env.mod.AdvertisedRelayIDs(context.Background())
	assert.Equal(t, []string{"wss://home.example"}, got)
}
