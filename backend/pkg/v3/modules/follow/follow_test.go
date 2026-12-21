// Package follow_test exercises the follow module (ticket 25) against
// real engines with a FakeNetwork standing in for relays — the same
// shape every module suite here uses. The wire representation (kind-3
// replaceable events carrying the complete follow list) is asserted
// via a RecordingNet, so the NIP-02 contract is observable without any
// network at all.
package follow_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/follow"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	syncmod "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sync"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// graphHost is the pseudo-module the composition root registers: it
// owns the live FollowGraph convergence and rendezvous read, which the
// follow module resolves as a sibling at Provision.
type graphHost struct {
	graph *social.FollowGraph
}

func (h *graphHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *graphHost) Follows() *social.FollowGraph { return h.graph }

type outboxProbe struct {
	raw  []string
	seen map[string]bool
}

func (p *outboxProbe) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "sync", New: func() module.Module { return p }}
}
func (p *outboxProbe) RecordOutbox(_ context.Context, raw string) error {
	var event nostr.Event
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		return err
	}
	if p.seen == nil {
		p.seen = map[string]bool{}
	}
	if p.seen[event.ID] {
		return nil
	}
	p.seen[event.ID] = true
	p.raw = append(p.raw, raw)
	return nil
}

// user bundles one identity's engine, store, and the live graph its
// module writes through.
type user struct {
	id     *identity.Identity
	graph  *social.FollowGraph
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

func newUser(t *testing.T, net interface {
	Publish(context.Context, nostr.Event) error
	Register(*engine.Engine)
}, opts ...engine.Option) *user {
	return newUserWithModules(t, net, nil, opts...)
}

func newUserWithModules(t *testing.T, net interface {
	Publish(context.Context, nostr.Event) error
	Register(*engine.Engine)
}, extra map[string]module.ModuleInfo, opts ...engine.Option) *user {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	graph := social.NewFollowGraph()
	host := &graphHost{graph: graph}
	mods := map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"follow":    (&follow.Follow{}).HyfaeModule(),
	}
	for id, info := range extra {
		mods[id] = info
	}
	e, err := engine.New(mods,
		append([]engine.Option{
			engine.WithSigner(id.Signer),
			engine.WithPublisher(net),
			engine.WithStore(store),
		}, opts...)...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)
	return &user{id: id, graph: graph, store: store, engine: e}
}

func (u *user) handle(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	require.NoError(t, err)
	out, err := u.engine.Handle(context.Background(), "follow", op, payload)
	require.NoError(t, err, "Handle(follow/%s)", op)
	if resp != nil {
		require.NoError(t, json.Unmarshal(out, resp))
	}
}

func (u *user) list(t *testing.T) []string {
	t.Helper()
	var resp struct {
		Pubkeys []string `json:"pubkeys"`
	}
	u.handle(t, "list", struct{}{}, &resp)
	return resp.Pubkeys
}

func (u *user) add(t *testing.T, pubkey string) {
	t.Helper()
	u.handle(t, "add", map[string]string{"pubkey": pubkey}, nil)
}

func TestFollow_AddRecordsOutbox(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	probe := &outboxProbe{}
	alice := newUserWithModules(t, net, map[string]module.ModuleInfo{"sync": probe.HyfaeModule()})
	target := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	alice.add(t, target)
	require.Eventually(t, func() bool { return len(probe.raw) == 1 }, time.Second, 10*time.Millisecond)
	var event nostr.Event
	require.NoError(t, json.Unmarshal([]byte(probe.raw[0]), &event))
	require.Equal(t, 3, event.Kind)
	require.Equal(t, target, event.Tags[0][1])
}

func TestFollow_BootReplayWaitsForSyncProvision(t *testing.T) {
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	target := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	require.NoError(t, store.Follows().ReplaceAll(context.Background(), id.Signer.Pubkey(), []string{target}, 100))
	net := enginetest.NewRecordingNet()
	host := &graphHost{graph: social.NewFollowGraph()}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"follow":    (&follow.Follow{}).HyfaeModule(),
		"sync":      (&syncmod.Sync{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)
	require.Eventually(t, func() bool { return len(net.OfKind(nostr.KindGiftWrap)) == 1 }, 2*time.Second, 10*time.Millisecond)
}

func TestFollow_ProfileAndFollowConvergeBetweenAccountDevices(t *testing.T) {
	id, err := identity.Generate()
	require.NoError(t, err)
	net := enginetest.NewRecordingNet()
	net.ArmBootBuffer()
	newDevice := func() (*engine.Engine, *sqlstore.SQLStore) {
		t.Helper()
		store, err := sqlstore.NewStore(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { _ = store.Close() })
		host := &graphHost{graph: social.NewFollowGraph()}
		e, err := engine.New(map[string]module.ModuleInfo{
			"relayhost": host.HyfaeModule(),
			"follow":    (&follow.Follow{}).HyfaeModule(),
			"profile":   (&profile.Profile{}).HyfaeModule(),
			"sync":      (&syncmod.Sync{}).HyfaeModule(),
		}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
		require.NoError(t, err)
		t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
		net.Register(e)
		return e, store
	}
	alice, _ := newDevice()
	bob, bobStore := newDevice()
	_, err = alice.Handle(context.Background(), "profile", "set", []byte(`{"name":"from-alice","about":"synced description"}`))
	require.NoError(t, err)
	target := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	_, err = alice.Handle(context.Background(), "follow", "add", []byte(`{"pubkey":"`+target+`"}`))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return len(net.OfKind(3)) > 0 }, 2*time.Second, 5*time.Millisecond)
	net.ReleaseBoot()

	profilePayload, err := bob.Handle(context.Background(), "profile", "get", []byte(`{"pubkey":"`+id.Signer.Pubkey()+`"}`))
	require.NoError(t, err)
	var profileResponse profile.GetResponse
	require.NoError(t, json.Unmarshal(profilePayload, &profileResponse))
	require.Equal(t, "from-alice", profileResponse.Name)
	require.Equal(t, "synced description", profileResponse.About)
	storedList, listErr := bobStore.Follows().List(context.Background(), id.Signer.Pubkey())
	storedVersion, versionErr := bobStore.Follows().Version(context.Background(), id.Signer.Pubkey())
	t.Logf("receiver store list=%v err=%v version=%d err=%v kind3=%+v", storedList, listErr, storedVersion, versionErr, net.OfKind(3))
	followPayload, err := bob.Handle(context.Background(), "follow", "list", []byte(`{}`))
	require.NoError(t, err)
	var followResponse follow.ListResponse
	require.NoError(t, json.Unmarshal(followPayload, &followResponse))
	require.Equal(t, []string{target}, followResponse.Pubkeys)
}

func TestFollow_SelfEditionFromOtherDeviceAppliesOnlyWhenNewer(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newUser(t, net)
	first := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	second := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	u.add(t, first)
	stale := nostr.Event{PubKey: u.id.Signer.Pubkey(), Kind: 3, CreatedAt: 1, Tags: nostr.Tags{{"p", second}}}
	require.NoError(t, u.id.Signer.Sign(&stale))
	u.engine.DeliverEvent(&stale)
	require.Equal(t, []string{first}, u.list(t))

	newer := nostr.Event{PubKey: u.id.Signer.Pubkey(), Kind: 3, CreatedAt: nostr.Timestamp(time.Now().Add(time.Hour).Unix()), Tags: nostr.Tags{{"p", second}}}
	require.NoError(t, u.id.Signer.Sign(&newer))
	u.engine.DeliverEvent(&newer)
	require.Equal(t, []string{second}, u.list(t))
}

func TestFollow_PersonListsBothDirectionsSorted(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	target := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bob := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	carol := "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	dave := "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"

	alice.graph.Follow(target, carol)
	alice.graph.Follow(target, bob)
	alice.graph.Follow(dave, target)
	alice.graph.Follow(carol, target)

	var resp follow.PersonResponse
	alice.handle(t, "person", follow.PersonRequest{Pubkey: target}, &resp)
	assert.Equal(t, []string{bob, carol}, resp.Following)
	assert.Equal(t, []string{carol, dave}, resp.Followers)

	alice.handle(t, "person", follow.PersonRequest{Pubkey: bob}, &resp)
	assert.NotNil(t, resp.Following)
	assert.NotNil(t, resp.Followers)
	assert.Empty(t, resp.Following)
	assert.Equal(t, []string{target}, resp.Followers)
}

// TestFollow_AddListRemoveRoundTrip pins the core ops surface: add puts
// the target in list, list is sorted, remove takes it back out, and an
// empty list is a plain empty array on the wire.
func TestFollow_AddListRemoveRoundTrip(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bobPK := "bob0000000000000000000000000000000000000000000000000000000"
	carolPK := "carol0000000000000000000000000000000000000000000000000000"

	alice.add(t, carolPK)
	alice.add(t, bobPK)
	assert.Equal(t, []string{bobPK, carolPK}, alice.list(t))

	alice.handle(t, "remove", map[string]string{"pubkey": carolPK}, nil)
	assert.Equal(t, []string{bobPK}, alice.list(t))

	alice.handle(t, "remove", map[string]string{"pubkey": bobPK}, nil)
	assert.Empty(t, alice.list(t))
}

// TestFollow_AddPublishesKind3 proves the wire representation: every
// add emits one kind-3 carrying the complete new list as p tags — one
// edition per change, the NIP-02 model, not one event per edge.
func TestFollow_AddPublishesKind3(t *testing.T) {
	net := &enginetest.RecordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bobPK := "bob0000000000000000000000000000000000000000000000000000000"
	carolPK := "carol0000000000000000000000000000000000000000000000000000"

	alice.add(t, bobPK)
	alice.add(t, carolPK)

	// The publishes run on separate goroutines (handleAdd), so arrival
	// order is not the add order — wait until the two-key edition (the
	// second add's) lands, then assert its shape.
	require.Eventually(t, func() bool {
		for _, evt := range net.OfKind(nostrKindFollowList) {
			if len(evt.Tags) == 2 {
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "the whole-list edition must land")

	events := net.OfKind(nostrKindFollowList)
	require.Len(t, events, 2, "one kind-3 per add")
	var ps []string
	whole := events[0]
	if len(whole.Tags) < 2 {
		whole = events[1]
	}
	for _, tag := range whole.Tags {
		if len(tag) >= 2 && tag[0] == "p" {
			ps = append(ps, tag[1])
		}
	}
	assert.ElementsMatch(t, []string{bobPK, carolPK}, ps)
	assert.Equal(t, alice.id.Signer.Pubkey(), whole.PubKey)
}

// TestFollow_RemovePublishesWholeList pins that a remove is a full-list
// edition too: the unfollowed key is absent from the wire event. The
// add and remove publishes run on separate goroutines (see handleAdd),
// so arrival order is not guaranteed — wait until some edition without
// bob lands, then assert it.
func TestFollow_RemovePublishesWholeList(t *testing.T) {
	net := &enginetest.RecordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bobPK := "bob0000000000000000000000000000000000000000000000000000000"

	alice.add(t, bobPK)
	alice.handle(t, "remove", map[string]string{"pubkey": bobPK}, nil)

	require.Eventually(t, func() bool {
		for _, evt := range net.OfKind(nostrKindFollowList) {
			hasBob := false
			for _, tag := range evt.Tags {
				if len(tag) >= 2 && tag[0] == "p" && tag[1] == bobPK {
					hasBob = true
				}
			}
			if !hasBob {
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "a post-remove edition without the unfollowed key must land")
}

// TestFollow_ListSurvivesEngineRestart pins the persistence half: a
// fresh engine over the same store (a restart) rebuilds the graph from
// the table before list answers — the graph the composition root
// creates is empty at boot, so the module has to seed it.
func TestFollow_ListSurvivesEngineRestart(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	dir := t.TempDir()

	// Boot one, follow, shut down — and capture the identity so the
	// second engine is the same node, not a stranger reading someone
	// else's table.
	id, err := identity.Generate()
	require.NoError(t, err)
	dsn := "file:" + dir + "/follow.db?mode=rwc"
	{
		store, err := sqlstore.NewStore(dsn)
		require.NoError(t, err)
		graph := social.NewFollowGraph()
		host := &graphHost{graph: graph}
		e, err := engine.New(map[string]module.ModuleInfo{
			"relayhost": host.HyfaeModule(),
			"follow":    (&follow.Follow{}).HyfaeModule(),
		},
			engine.WithSigner(id.Signer),
			engine.WithPublisher(net),
			engine.WithStore(store),
		)
		require.NoError(t, err)
		out, err := e.Handle(context.Background(), "follow", "add",
			[]byte(`{"pubkey":"bob0000000000000000000000000000000000000000000000000000000"}`))
		require.NoError(t, err)
		_ = out
		require.NoError(t, e.Shutdown(context.Background()))
		require.NoError(t, store.Close())
	}

	{
		store, err := sqlstore.NewStore(dsn)
		require.NoError(t, err)
		graph := social.NewFollowGraph()
		host := &graphHost{graph: graph}
		e, err := engine.New(map[string]module.ModuleInfo{
			"relayhost": host.HyfaeModule(),
			"follow":    (&follow.Follow{}).HyfaeModule(),
		},
			engine.WithSigner(id.Signer),
			engine.WithPublisher(net),
			engine.WithStore(store),
		)
		require.NoError(t, err)
		t.Cleanup(func() { _ = e.Shutdown(context.Background()) })

		// The restart seed runs in Provision, before Handle is
		// reachable, so by the time an op answers, the graph already
		// holds the persisted list.
		var resp struct {
			Pubkeys []string `json:"pubkeys"`
		}
		payload, err := json.Marshal(struct{}{})
		require.NoError(t, err)
		out, err := e.Handle(context.Background(), "follow", "list", payload)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(out, &resp))
		assert.Equal(t, []string{"bob0000000000000000000000000000000000000000000000000000000"}, resp.Pubkeys)
	}
}

// TestFollow_PeerEditionIngests proves the subscription half: another
// party's kind-3 lands in both the local table and the live graph —
// the reverse index (who follows me) that relay coverage needs.
func TestFollow_PeerEditionIngests(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// bob follows alice — published through the shared fake relay, so
	// alice's subscription ingests the edition. The publish is off the
	// request path (handleAdd), so wait for it to land before asserting
	// on what alice ingested.
	alicePK := alice.id.Signer.Pubkey()
	bob.add(t, alicePK)
	require.Eventually(t, func() bool {
		return alice.graph.IsFollowing(bob.id.Signer.Pubkey(), alicePK)
	}, 2*time.Second, 5*time.Millisecond, "ingested edition must land in the live graph's reverse index")

	stored, err := alice.store.Follows().List(context.Background(), bob.id.Signer.Pubkey())
	require.NoError(t, err)
	assert.Equal(t, []string{alicePK}, stored)
}

// TestFollow_StalePeerEditionDoesNotResurrect pins the timestamp guard
// end-to-end: a replayed older kind-3 cannot re-add an edge a newer
// edition removed.
func TestFollow_StalePeerEditionDoesNotResurrect(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	bobPK := bob.id.Signer.Pubkey()

	// alice currently follows bob (edition 2, "now").
	alice.add(t, bobPK)

	// A stale edition claiming alice followed bob at t=1... is actually
	// indistinguishable from a legitimate one in same-second tests, so
	// prove the guard at the layer that owns it: a backdated edition
	// cannot resurrect a removed edge. Remove first.
	alice.handle(t, "remove", map[string]string{"pubkey": bobPK}, nil)
	require.False(t, alice.graph.IsFollowing(alice.id.Signer.Pubkey(), bobPK))

	// Build a backdated kind-3 from bob's signer claiming alice follows
	// bob long ago. It is signed by alice's key to be a well-formed
	// edition of alice's list.
	evt := signedEvent(t, alice.id, []string{bobPK}, 1)
	net.Publish(context.Background(), *evt)

	assert.False(t, alice.graph.IsFollowing(alice.id.Signer.Pubkey(), bobPK),
		"a stale edition must not resurrect a removed edge")
}

// TestFollow_SameSecondEditionsSurviveReversedDelivery pins the reorder
// hazard two rapid follows create: each add commits and publishes its
// whole-list kind-3 on its own goroutine, so a receiver (or a relay)
// can be handed the second edition before the first. The commit path
// stamps a same-second successor strictly past its predecessor, which
// is what lets the receiver's staleness guard reject a late-arriving
// older edition instead of treating it as an equal-stamp replacement
// and silently unfollowing whoever the newer list had added — the
// failure the demo seeder's two day-0 follows hit.
func TestFollow_SameSecondEditionsSurviveReversedDelivery(t *testing.T) {
	// The clock never moves: both adds commit inside one wall second.
	pinned := time.Unix(1_700_000_000, 0)
	now := func() time.Time { return pinned }

	src := &enginetest.RecordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, src, engine.WithNow(now))
	bobPK := "bob0000000000000000000000000000000000000000000000000000000"
	carolPK := "carol0000000000000000000000000000000000000000000000000000"

	alice.add(t, bobPK)
	alice.add(t, carolPK)

	// Wait for the two-key edition (the second add's publish runs off
	// the request path), then pin the sender-side contract: the edition
	// carrying the longer list is stamped strictly later even though
	// the module clock never moved.
	require.Eventually(t, func() bool {
		for _, evt := range src.OfKind(nostrKindFollowList) {
			if len(evt.Tags) == 2 {
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "the two-key edition must land")
	events := src.OfKind(nostrKindFollowList)
	require.Len(t, events, 2, "one kind-3 per add")
	short, whole := events[0], events[1]
	if len(short.Tags) == 2 {
		short, whole = whole, short
	}
	require.Len(t, whole.Tags, 2, "the second add's edition carries both keys")
	require.Len(t, short.Tags, 1, "the first add's edition carries one key")
	assert.Greater(t, whole.CreatedAt, short.CreatedAt,
		"a same-second successor edition must be stamped strictly past its predecessor")

	// The receiver half: a fresh node ingests the two editions with
	// the newer one first — the order a racing publish-goroutine pair
	// (or a relay replaying history) can hand them over in. The stale
	// one-key edition must lose at the staleness guard.
	sink := &enginetest.FakeNetwork{}
	ingester := newUser(t, sink)
	require.NoError(t, sink.Publish(context.Background(), whole))
	require.NoError(t, sink.Publish(context.Background(), short))

	alicePK := alice.id.Signer.Pubkey()
	assert.True(t, ingester.graph.IsFollowing(alicePK, bobPK))
	assert.True(t, ingester.graph.IsFollowing(alicePK, carolPK),
		"a late-arriving stale edition must not unfollow the newer list's addition")
}

// nostrKindFollowList mirrors nostr.KindFollowList without importing
// the library here (the module package owns the canonical constant).
const nostrKindFollowList = 3

func signedEvent(t *testing.T, id *identity.Identity, followed []string, createdAt int64) *nostr.Event {
	t.Helper()
	evt := nostr.Event{
		PubKey:    id.Signer.Pubkey(),
		Kind:      nostrKindFollowList,
		CreatedAt: nostr.Timestamp(createdAt),
	}
	for _, pk := range followed {
		evt.Tags = append(evt.Tags, nostr.Tag{"p", pk})
	}
	require.NoError(t, id.Signer.Sign(&evt))
	return &evt
}

// TestFollow_AddAcceptsNpub pins the accept-both idiom: the modal asks
// for an npub, the graph keys on hex, so an npub target decodes to the
// same edge a hex target would have produced.
func TestFollow_AddAcceptsNpub(t *testing.T) {
	net := &enginetest.RecordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)
	bobPK := bob.id.Signer.Pubkey()
	npub, err := nip19.EncodePublicKey(bobPK)
	require.NoError(t, err)

	alice.add(t, npub)

	var listed struct {
		Pubkeys []string `json:"pubkeys"`
	}
	alice.handle(t, "list", map[string]string{}, &listed)
	assert.Equal(t, []string{bobPK}, listed.Pubkeys)
}

// TestFollow_AddRefusesSelf pins the self-follow guard: self is not a
// followable target. The user report behind it — "it follows me" — was
// the profile screen copying the LOCAL identity's npub on other users'
// profiles, so pasting it back into the follow modal followed yourself.
// The frontend half is fixed separately (the card now renders the viewed
// author's key); this is the backend's own backstop for any client that
// still sends it.
func TestFollow_AddRefusesSelf(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	payload, err := json.Marshal(map[string]string{"pubkey": alice.id.Signer.Pubkey()})
	require.NoError(t, err)
	_, err = alice.engine.Handle(context.Background(), "follow", "add", payload)
	require.Error(t, err, "following self must be refused")
	assert.Contains(t, err.Error(), "yourself")

	// And the refusal left no state behind: the list stays empty.
	assert.Empty(t, alice.list(t))
}

// TestFollow_AddReturnsBeforeSlowListener pins the enqueue-not-send rule
// applied to the listener fan-out (the follow-timeout user report): the
// composition root's OnFollowsChanged listeners replan the ingestion pump
// (a re-dial of every relay — tens of seconds on a relay-restricted
// host), and running them on the request goroutine made follow.add
// itself take that long, which the frontend's 4s request timeout
// reports as a failed follow even though the commit landed immediately.
// The listener here blocks until released; the add must return long
// before that, with the commit already visible.
func TestFollow_AddReturnsBeforeSlowListener(t *testing.T) {
	net := &enginetest.FakeNetwork{}

	// The engine owns the module instance it builds, and the engine
	// API offers no lookup — so this test hands the engine a pre-made
	// instance whose listener registration it can reach directly.
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	graph := social.NewFollowGraph()
	host := &graphHost{graph: graph}
	mod := &follow.Follow{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"follow":    module.ModuleInfo{ID: "follow", New: func() module.Module { return mod }},
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)

	release := make(chan struct{})
	started := make(chan struct{})
	unregister := mod.OnFollowsChanged(func() {
		close(started)
		<-release // block until the test lets go
	})
	defer unregister()

	bobPK := "bob0000000000000000000000000000000000000000000000000000000"
	done := make(chan struct{})
	go func() {
		payload, err := json.Marshal(map[string]string{"pubkey": bobPK})
		require.NoError(t, err)
		_, err = e.Handle(context.Background(), "follow", "add", payload)
		require.NoError(t, err)
		close(done)
	}()

	// The listener runs on its own goroutine, so its close(started) can
	// land before this goroutine observes done — select on the two
	// channels cannot tell "ran on the request goroutine" from "got
	// scheduled first". What IS pinned is the contract that matters:
	// the add returns while the listener is still blocked on release
	// (it cannot finish — release is only closed at the end of this
	// test), so a request-path listener would hang done forever.
	select {
	case <-done:
		// The add returned with the listener still blocked — the
		// request path is clean of the listener's cost.
	case <-time.After(2 * time.Second):
		t.Fatal("the add did not return while the listener was blocked (the listener fan-out must not run on the request goroutine)")
	}
	// The async half still happened: the listener got its turn (it is
	// parked on <-release right now, started closed just before).
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the listener never ran after the add returned (the fan-out must still fire, asynchronously)")
	}
	// The commit is already visible: the authoritative half of the
	// follow does not wait for any listener.
	var listed struct {
		Pubkeys []string `json:"pubkeys"`
	}
	payload, err := json.Marshal(struct{}{})
	require.NoError(t, err)
	out, err := e.Handle(context.Background(), "follow", "list", payload)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(out, &listed))
	assert.Equal(t, []string{bobPK}, listed.Pubkeys)
	close(release)
}

// TestFollow_NewFollowerNotifies pins the follow.received alert: the
// not-following → following edge notifies exactly once, a follower
// re-publishing their list (re-listing self among others) never
// re-alerts, and the payload names the follower.
func TestFollow_NewFollowerNotifies(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	notifier := &module.MemoryNotifier{}
	alice := newUser(t, net, engine.WithNotifier(notifier))
	bob := newUser(t, net)
	carol := newUser(t, net)

	alicePK := alice.id.Signer.Pubkey()

	bob.add(t, alicePK)
	require.Eventually(t, func() bool {
		for _, n := range notifier.All() {
			if n.Type == "follow.received" {
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "a new follower must alert")
	require.Equal(t, alicePK, notifier.All()[0].For)

	// The same follower re-publishes their list (adding carol does not
	// drop alice): the edge is not new, no second alert may appear.
	bob.add(t, carol.id.Signer.Pubkey())
	require.Never(t, func() bool {
		count := 0
		for _, n := range notifier.All() {
			if n.Type == "follow.received" {
				count++
			}
		}
		return count > 1
	}, 300*time.Millisecond, 50*time.Millisecond, "a known follower's new edition must not re-alert")
}

// TestFollow_CommitNotifiesFollowsChanged pins the live refresh event
// (the staleness report: a new follow showed on no surface until a
// logout/login rebuilt the providers): every committed change to
// SELF's list — a local add, a remote edition's ingest — pushes the
// follows.changed presentation notification addressed to self, which
// the frontend's bridge turns into provider invalidations. It is
// live-only in the sink (a presentation event, never a center row).
func TestFollow_CommitNotifiesFollowsChanged(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	notifier := &module.MemoryNotifier{}
	alice := newUser(t, net, engine.WithNotifier(notifier))
	bob := newUser(t, net)

	// A local add commits and fires.
	alice.add(t, bob.id.Signer.Pubkey())
	require.Eventually(t, func() bool {
		for _, n := range notifier.All() {
			if n.Type == "follows.changed" && n.For == alice.id.Signer.Pubkey() {
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "a local follow commit must push follows.changed")

	// A REMOTE edition (bob publishes a list naming alice) ingests and
	// fires the same event — the surface the change actually shows on
	// is alice's own reader.
	bob.add(t, alice.id.Signer.Pubkey())
	require.Eventually(t, func() bool {
		count := 0
		for _, n := range notifier.All() {
			if n.Type == "follows.changed" && n.For == alice.id.Signer.Pubkey() {
				count++
			}
		}
		return count >= 2
	}, 2*time.Second, 5*time.Millisecond,
		"a remote edition's ingest must push follows.changed too")
}

// TestFollow_IngestNeverFiresListeners pins the listener contract the
// composition root's pump depends on: OnFollowsChanged fires for
// SELF's-set changes (add/remove) and NEVER for an ingested remote
// edition. A remote edition changes what other nodes' lists say, never
// self's edges — and the listeners are pump replans (a teardown +
// full drain of the standing subscriptions each time). Fired per
// ingested edition, the boot-time edition stream torn the pump down
// over and over and the discovery ring inside it never sampled long
// enough to answer: the owner's "Discover hangs on Gathering posts".
func TestFollow_IngestNeverFiresListeners(t *testing.T) {
	// The subscription delivers Bob's kind-3 to Alice's engine — a
	// RecordingNet (registered twice) routes the publish to every
	// registered engine, which is the ingest path the pin exercises.
	net := &enginetest.RecordingNet{FakeNetwork: &enginetest.FakeNetwork{}}

	// The engine owns the module instance it builds and offers no
	// lookup, so this test hands the engine a pre-made instance whose
	// listener registration it can reach directly (the
	// AddReturnsBeforeSlowListener pattern).
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	graph := social.NewFollowGraph()
	host := &graphHost{graph: graph}
	mod := &follow.Follow{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"follow":    module.ModuleInfo{ID: "follow", New: func() module.Module { return mod }},
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)
	selfPK := id.Signer.Pubkey()
	bobPK := "bob0000000000000000000000000000000000000000000000000000000"
	carolPK := "carol0000000000000000000000000000000000000000000000000000"

	add := func(t *testing.T, engine *engine.Engine, pubkey string) {
		t.Helper()
		payload, err := json.Marshal(map[string]string{"pubkey": pubkey})
		require.NoError(t, err)
		_, err = engine.Handle(context.Background(), "follow", "add", payload)
		require.NoError(t, err)
	}

	var fired int32
	unregister := mod.OnFollowsChanged(func() {
		atomic.AddInt32(&fired, 1)
	})
	defer unregister()

	// Bob publishes a list naming alice: one remote kind-3 lands in
	// alice's live graph via the subscription, the ingest applies it —
	// and the listener must stay silent. The helper returns the
	// engine; its edition's author is the GENERATED identity (the
	// fabricated bobPK string is only this test's label for the
	// follower — the graph assertion below uses the generated key).
	bobEngine, bobGeneratedPK := newFollowTestEngine(t, net, selfPK)
	add(t, bobEngine, selfPK)
	// A direct probe of the ingest seam: feed bob's captured kind-3
	// through alice's engine the way the real relay loop would, so the
	// pin's failure is about the subscription CONTRACT, not delivery
	// ordering.
	var bobEdition *nostr.Event
	require.Eventually(t, func() bool {
		for _, evt := range net.OfKind(nostrKindFollowList) {
			if evt.PubKey == bobGeneratedPK {
				bobEdition = &evt
				return true
			}
		}
		return false
	}, 2*time.Second, 5*time.Millisecond, "setup: bob's kind-3 captured")
	e.DeliverEvent(bobEdition)
	require.True(t, graph.IsFollowing(bobGeneratedPK, selfPK),
		"setup: the ingested edition must land in alice's graph")

	// One add by SELF fires the listener exactly once (the only legal
	// source of a fan-out in this test).
	add(t, e, bobPK)
	require.Eventually(t, func() bool { return atomic.LoadInt32(&fired) >= 1 },
		2*time.Second, 5*time.Millisecond,
		"setup: a self add must still fire the listener")

	// A second remote edition (bob re-publishes with carol added)
	// ingests — and the listener count must NOT move.
	add(t, bobEngine, carolPK)
	require.Eventually(t, func() bool {
		return graph.IsFollowing(bobGeneratedPK, carolPK)
	}, 2*time.Second, 5*time.Millisecond, "setup: bob's second edition landed")

	// Give the async fan-out its chance to misbehave, then assert it
	// did not.
	time.Sleep(300 * time.Millisecond)
	assert.Equal(t, int32(1), atomic.LoadInt32(&fired),
		"an ingested remote edition must not fire the listener fan-out (the pump replan storm)")
}

// newFollowTestEngine boots a second engine on the same fake network
// whose node follows [target] — the remote-edition source the ingest
// tests need (a real kind-3 over the wire, not a hand-built event).
// Returns the engine and the node's GENERATED pubkey (the edition's
// author; a fabricated label string is never a signer).
func newFollowTestEngine(t *testing.T, net *enginetest.RecordingNet, target string) (*engine.Engine, string) {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	graph := social.NewFollowGraph()
	host := &graphHost{graph: graph}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"follow":    (&follow.Follow{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)
	payload, err := json.Marshal(map[string]string{"pubkey": target})
	require.NoError(t, err)
	_, err = e.Handle(context.Background(), "follow", "add", payload)
	require.NoError(t, err)
	return e, id.Signer.Pubkey()
}
