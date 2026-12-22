package main

// Push-delivery tests (ticket 32): the sinkNotifier unit (For-filter and
// event shape) and the inbound leg end to end — signed notes flowing
// through a real ConnectionManager and startEventPump into a real engine's
// module subscriptions, out to the FFI eventSink as "notification"
// EngineEvents. Unlike the rest of this file's tests, these construct the
// engine directly instead of going through InitEngine: the singleton
// lifecycle's identity is not the one under test, and a module that always
// notifies on ingest gives the same observable sink output with far less
// machinery.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// notifierModule is the smallest possible push path: one subscription whose
// handler unconditionally notifies a fixed party. Its filter's kind (7) and
// its notification type vocabulary are test fixtures, nothing more.
type notifierModule struct {
	localPubkey string
}

func (m notifierModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "notifier", New: func() module.Module { return m }}
}

func (m notifierModule) Subscriptions() []module.Subscription {
	return []module.Subscription{
		{
			Name: "incoming",
			Filter: func(module.Context) nostr.Filter {
				// Kinds 1 and 7: kind 1 rides the tags REQ's routing
				// proof (network-pooling ticket 11's consumer — the
				// stranger's tagged post must reach the engine as
				// ordinary input, never the ring).
				return nostr.Filter{Kinds: []int{1, 7}}
			},
			Handle: func(ctx module.Context, evt *nostr.Event) error {
				return ctx.Notify.Notify(ctx, module.Notification{
					Type: "incoming.received",
					For:  m.localPubkey,
					Payload: struct {
						Author string `json:"author"`
					}{Author: evt.PubKey},
				})
			},
		},
	}
}

func TestSinkNotifier_ForwardsOwnNotificationsWithEventShape(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	var captured [][]byte
	eventSink = func(b []byte) { captured = append(captured, b) }
	t.Cleanup(func() { eventSink = nil })

	s := sinkNotifier{localPubkey: id.Signer.Pubkey()}

	// Someone else's notification never reaches the sink.
	if err := s.Notify(context.Background(), module.Notification{
		Module: "wiki", Type: "merge.request.received", For: "somebody-else",
		Payload: struct{}{},
	}); err != nil {
		t.Fatalf("Notify(for someone else): %v", err)
	}
	if len(captured) != 0 {
		t.Fatalf("sink captured %d events for a foreign recipient, want 0", len(captured))
	}

	// Our own notification lands as a "notification" EngineEvent carrying
	// the module/type and a {for, payload} object — never a bare value,
	// which the Dart side's EngineEvent.fromJson cannot parse.
	if err := s.Notify(context.Background(), module.Notification{
		Module: "dm", Type: "dm.message.received", For: id.Signer.Pubkey(),
		Payload: struct {
			Peer string `json:"peer"`
		}{Peer: "peer-pubkey"},
	}); err != nil {
		t.Fatalf("Notify(for us): %v", err)
	}
	if len(captured) != 1 {
		t.Fatalf("sink captured %d events, want 1", len(captured))
	}
	var evt EngineEvent
	if err := json.Unmarshal(captured[0], &evt); err != nil {
		t.Fatalf("unmarshal sink event: %v", err)
	}
	if evt.Type != "notification" {
		t.Fatalf("event type = %q, want notification", evt.Type)
	}
	if evt.Module != "dm" || evt.Operation != "dm.message.received" {
		t.Fatalf("module/operation = %q/%q, want dm/dm.message.received", evt.Module, evt.Operation)
	}
	if evt.RequestID != 0 {
		t.Fatalf("notification carried requestId %d, want 0 (request/response waiters filter on it)", evt.RequestID)
	}
	var payload struct {
		For     string `json:"for"`
		Payload struct {
			Peer string `json:"peer"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(evt.Payload, &payload); err != nil {
		t.Fatalf("unmarshal notification payload: %v", err)
	}
	if payload.For != id.Signer.Pubkey() || payload.Payload.Peer != "peer-pubkey" {
		t.Fatalf("payload = %+v, want for=our pubkey and peer=peer-pubkey", payload)
	}
}

// pumpHarness wires the whole inbound leg: a ConnectionManager whose
// rendezvous plan is empty (kinds-only filter, no authors or tags), so
// Subscribe falls back to DefaultBootstrapRelays and dials the in-test
// fake conn — proving the fallback a fresh install actually takes.
type pumpHarness struct {
	conn   *fakeFeedConn
	eng    *engine.Engine
	pubkey string
	// mgr is the connection manager the harness's pump ran on — a
	// second pump stand (the tags REQ's own test) reuses it.
	mgr *network.ConnectionManager
}

// newPumpHarness builds the inbound leg around modsFor's modules. The
// factory receives the harness identity's pubkey so a fixture module can
// notify exactly the party the harness's sinkNotifier filters for.
func newPumpHarness(t *testing.T, modsFor func(localPubkey string) map[string]module.ModuleInfo, opts ...engine.Option) *pumpHarness {
	return newPumpHarnessWithTags(t, modsFor, nil, opts...)
}

// newPumpHarnessWithTags is newPumpHarness with the tags-scoped REQ's
// subscribed set (network-pooling ticket 11's consumer): the pump stands
// the tags REQ beside the others when the set is non-empty.
func newPumpHarnessWithTags(t *testing.T, modsFor func(localPubkey string) map[string]module.ModuleInfo, tags []string, opts ...engine.Option) *pumpHarness {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &fakeFeedConn{feed: make(chan network.Note, 16)}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(feedDialer{conn: conn})

	opts = append(opts,
		engine.WithSigner(id.Signer),
		engine.WithNotifier(sinkNotifier{localPubkey: id.Signer.Pubkey()}),
	)
	eng, err := engine.New(modsFor(id.Signer.Pubkey()), opts...)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { eng.Shutdown(context.Background()) })

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(mgr, eng, eng.SubscriptionFilters(), id.Signer.Pubkey(), nil, pumpDone, discoverySink{}, nil, tags, nil, nil, nil, store)
	t.Cleanup(func() {
		stop()
		<-pumpDone
	})
	return &pumpHarness{conn: conn, eng: eng, pubkey: id.Signer.Pubkey(), mgr: mgr}
}

// fakeFeedConn is a Conn whose subscription feed the test writes into
// directly — the wire's eye view of relays pushing notes at us.
type fakeFeedConn struct {
	mu     sync.Mutex
	feed   chan network.Note
	subFm  network.Filter
	subFms []network.Filter
}

func (c *fakeFeedConn) Healthy() bool { return true }
func (c *fakeFeedConn) Endpoint() network.Endpoint {
	return network.Endpoint{Relay: network.Relay{ID: "feed-1"}}
}

func (c *fakeFeedConn) Publish(network.Note) error                   { return nil }
func (c *fakeFeedConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (c *fakeFeedConn) Close() error                                 { return nil }

func (c *fakeFeedConn) Subscribe(f network.Filter) (<-chan network.Note, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.subFm = f
	c.subFms = append(c.subFms, f)
	return c.feed, func() {}, nil
}

func (c *fakeFeedConn) filters() []network.Filter {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]network.Filter(nil), c.subFms...)
}

type feedDialer struct{ conn *fakeFeedConn }

func (feedDialer) Transport() network.Transport { return network.TransportWSS }
func (d feedDialer) Dial(network.Address) (network.Conn, error) {
	return d.conn, nil
}

// signedNote builds a minimal signed event of the given kind, as a relay
// would hand it over: Raw is the verbatim wire bytes.
func signedNote(t *testing.T, kind int) network.Note {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	evt := nostr.Event{Kind: kind, Content: "hello push", CreatedAt: nostr.Now()}
	if err := id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return network.Note{ID: evt.ID, Kind: kind, Raw: raw}
}

// pollFor spins on cond until it holds or the 5s deadline trips.
func pollFor(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !cond() {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func waitForNotification(t *testing.T, ch chan []byte, timeout time.Duration) EngineEvent {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case raw := <-ch:
			var evt EngineEvent
			if err := json.Unmarshal(raw, &evt); err != nil {
				t.Fatalf("unmarshal event: %v", err)
			}
			if evt.Type == "notification" {
				return evt
			}
			// not a notification (error/ack etc. from some other
			// activity) — keep waiting
		case <-deadline:
			t.Fatal("timed out waiting for a notification event on the sink")
			return EngineEvent{}
		}
	}
}

func TestStartEventPump_DeliversWireNotesAsNotifications(t *testing.T) {
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	t.Cleanup(func() { eventSink = nil })

	h := newPumpHarness(t, func(localPubkey string) map[string]module.ModuleInfo {
		return map[string]module.ModuleInfo{
			"notifier": (notifierModule{localPubkey: localPubkey}).HyfaeModule(),
		}
	})

	// A kinds-only plan selects nothing from an empty view — the fallback
	// to DefaultBootstrapRelays is what dialed our fake conn, so the
	// subscription's filter carries exactly the pump's kinds.
	// The notifier fixture subscribes kinds [1, 7] — kind 1 is the tags
	// REQ's routing proof's delivery target (network-pooling ticket 11's
	// consumer), so the pump's wire REQ carries the union.
	if len(h.conn.subFm.Kinds) != 2 || h.conn.subFm.Kinds[0] != 1 || h.conn.subFm.Kinds[1] != 7 {
		t.Fatalf("wire subscription filter kinds = %v, want [1 7]", h.conn.subFm.Kinds)
	}

	// The pump is a live tail, not a history pull: the filter must carry a
	// startup cutoff, or a kinds-only REQ with no since asks the relay for
	// its entire stored history of those kinds (observed as a self-hosted
	// relay streaming its whole database at every app start). The cutoff
	// sits a minute behind "now" to cover clock skew and the dial gap; a
	// duplicate from that overlap is deduped by note id.
	if h.conn.subFm.Since.IsZero() || time.Since(h.conn.subFm.Since) > 5*time.Minute {
		t.Fatalf("wire subscription filter since = %v, want a cutoff shortly before now", h.conn.subFm.Since)
	}

	note := signedNote(t, 7)
	h.conn.feed <- note

	evt := waitForNotification(t, ch, 5*time.Second)
	if evt.Module != "notifier" || evt.Operation != "incoming.received" {
		t.Fatalf("module/operation = %q/%q, want notifier/incoming.received", evt.Module, evt.Operation)
	}

	// The same note arriving again (a second relay forwarding the same
	// event) is deduped and does not fire a second notification.
	h.conn.feed <- note
	select {
	case raw := <-ch:
		t.Fatalf("duplicate note produced another sink event: %s", raw)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestSinkNotifier_PersistsOwnNotificationsForTheCenter proves the
// persist half of the FFI root's notifier (lvp-finishing ticket 01):
// everything it forwards to the live app also lands in the notification
// store, under a content-derived id that dedupes the wire echo.
func TestSinkNotifier_PersistsOwnNotificationsForTheCenter(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	var captured [][]byte
	eventSink = func(b []byte) { captured = append(captured, b) }
	t.Cleanup(func() { eventSink = nil })

	s := sinkNotifier{localPubkey: id.Signer.Pubkey(), store: store.Notifications()}

	// A foreign recipient's notification: neither forwarded nor stored.
	if err := s.Notify(context.Background(), module.Notification{
		Module: "wiki", Type: "merge.request.received", For: "somebody-else",
		Payload: struct{}{},
	}); err != nil {
		t.Fatalf("Notify(for someone else): %v", err)
	}

	// Ours: stored (unread), forwarded, and stored exactly once across a
	// wire echo.
	ours := module.Notification{
		Module: "dm", Type: "dm.message.received", For: id.Signer.Pubkey(),
		Payload: struct {
			Peer string `json:"peer"`
		}{Peer: "peer-pubkey"},
	}
	for range 2 {
		if err := s.Notify(context.Background(), ours); err != nil {
			t.Fatalf("Notify(for us): %v", err)
		}
	}

	rows, err := store.Notifications().List(context.Background(), id.Signer.Pubkey(), false, 100)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("stored rows = %d, want 1 (the echo must dedupe through the content id)", len(rows))
	}
	if rows[0].Module != "dm" || rows[0].Type != "dm.message.received" || rows[0].Payload == "" {
		t.Fatalf("stored row = %+v, want dm/dm.message.received with a payload", rows[0])
	}
	// The stored payload is the module's own inner shape — NOT the {for,
	// payload} wrapper the forwarded event carries. notification.list
	// passes this row through verbatim and the center's renderer indexes
	// its keys at the top level (n.payload['peer']), so a wrapped row
	// would render every detail line blank.
	var stored struct {
		Peer string `json:"peer"`
	}
	if err := json.Unmarshal([]byte(rows[0].Payload), &stored); err != nil {
		t.Fatalf("stored payload is not the module's own object: %v (%s)", err, rows[0].Payload)
	}
	if stored.Peer != "peer-pubkey" {
		t.Fatalf("stored payload.peer = %q, want peer-pubkey (stored verbatim, not wrapped)", stored.Peer)
	}
	unread, err := store.Notifications().UnreadCount(context.Background(), id.Signer.Pubkey())
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if unread != 1 {
		t.Fatalf("UnreadCount = %d, want 1", unread)
	}

	// Persistence is never a gate on the live event: a store that errors
	// still forwards. The failing repo pattern from engine_test.go, applied
	// to the notification repo's own Save.
	failing := failingNotifRepo{err: errors.New("disk on fire")}
	s2 := sinkNotifier{localPubkey: id.Signer.Pubkey(), store: failing}
	if err := s2.Notify(context.Background(), ours); err != nil {
		t.Fatalf("Notify with a failing store: %v", err)
	}
	// The forward gate: the two Notifications above with the failing
	// store's real-repo twin (fresh=true on a persistence error keeps the
	// live event flowing) and this third one with the failing store
	// forward; the ECHO with the real store does not — the push stream
	// re-alerts for nothing. 1 (ours) + 0 (echo suppressed) + 1 (failing
	// store still forwards) = 2.
	if len(captured) != 2 {
		t.Fatalf("sink captured %d events, want 2 (ours, echo suppressed as duplicate, failing store still forwards)", len(captured))
	}
}

// failingNotifRepo fails every operation — the minimal stand-in for a
// broken store behind the persisting notifier.
// namespaceWireModule gives the pump one tag-constrained kind and one ordinary
// kind, so the test can prove the tag reaches the wire without splitting every
// other kind into its own request.
type namespaceWireModule struct{}

func (namespaceWireModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "namespace-wire", New: func() module.Module { return namespaceWireModule{} }}
}

func (namespaceWireModule) Subscriptions() []module.Subscription {
	handle := func(module.Context, *nostr.Event) error { return nil }
	return []module.Subscription{
		{Name: "labels", Filter: func(module.Context) nostr.Filter {
			return nostr.Filter{Kinds: []int{1985}, Tags: nostr.TagMap{"L": {"ugc", "annotation", "appreciation"}}}
		}, Handle: handle},
		{Name: "ordinary", Filter: func(module.Context) nostr.Filter {
			return nostr.Filter{Kinds: []int{3}}
		}, Handle: handle},
	}
}

func TestStartEventPump_PreservesModuleTagConstraintsOnWire(t *testing.T) {
	h := newPumpHarness(t, func(string) map[string]module.ModuleInfo {
		return map[string]module.ModuleInfo{"namespace-wire": namespaceWireModule{}.HyfaeModule()}
	})

	filters := h.conn.filters()
	ordinaryCount, labelCount := 0, 0
	want := []string{"ugc", "annotation", "appreciation"}
	for _, filter := range filters {
		if !filter.GraphScoped {
			t.Fatalf("outbound filter lost its graph-scoped relay plan: %+v", filter)
		}
		switch {
		case slices.Equal(filter.Kinds, []int{3}):
			ordinaryCount++
			if len(filter.TagValues) != 0 {
				t.Fatalf("ordinary outbound filter = %+v, want no tag constraints", filter)
			}
		case slices.Equal(filter.Kinds, []int{1985}):
			labelCount++
			if got := filter.TagValues["L"]; !slices.Equal(got, want) {
				t.Fatalf("label outbound #L values = %v, want %v", got, want)
			}
		default:
			t.Fatalf("unexpected outbound filter: %+v", filter)
		}
	}
	// The fallback plan fans logical requests out to multiple relays and may
	// coalesce their endpoint sets. Assert both distinct shapes reached the
	// connection, not a particular relay count.
	if ordinaryCount == 0 || labelCount == 0 {
		t.Fatalf("outbound filters = %+v, want both ordinary and namespace-scoped requests", filters)
	}
}

type failingNotifRepo struct {
	repository.NotificationRepository
	err error
}

func (f failingNotifRepo) Save(context.Context, repository.StoredNotification) (bool, error) {
	return false, f.err
}

// TestStartEventPump_FollowScopesPostKinds proves the pump's wire split
// (error-triage ticket 01, extended by implicit-endorsement ticket 03):
// the post kinds (1, 6, 7 — posts, reposts, reactions) subscribe with an
// authors set of self plus everyone self follows, while every other
// module kind subscribes kinds-only. A kinds-only REQ on public relays
// is the firehose the live node was drinking (24k bot notes measured in
// a week of use); kind 6/7 ride the author-scoped REQ because the only
// endorsement signals we derive trust from are graph members'.
func TestStartEventPump_FollowScopesPostKinds(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	followed, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &fakeFeedConn{feed: make(chan network.Note, 16)}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(feedDialer{conn: conn})

	// The graph the pump scopes by, seeded the way the follow module's
	// Provision seeds it before the pump stands: self follows one party.
	graph := social.NewFollowGraph()
	graph.Follow(id.Signer.Pubkey(), followed.Signer.Pubkey())

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(mgr, nil /* engine unused by the wire assertion */, []int{1, 7}, id.Signer.Pubkey(), graph, pumpDone, discoverySink{}, nil, nil, nil, nil, nil, store)
	t.Cleanup(func() {
		stop()
		<-pumpDone
	})

	// The endorsement kinds are given to the pump alongside the post
	// kind, so the author-scoped sub records all three and the kinds-only
	// sub (with any non-post kind like 3) records none of them.
	stop2, _ := startEventPump(mgr, nil, []int{1, 6, 7, 3}, id.Signer.Pubkey(), graph, pumpDone, discoverySink{}, nil, nil, nil, nil, nil, store)
	_ = stop2

	if len(conn.subFm.Kinds) != 1 {
		t.Fatalf("expected one-kind filters per sub, got kinds %v", conn.subFm.Kinds)
	}

	// The authors-scoped assertion: the posts sub's authors set carries
	// self and the followed party. The conn records only the most recent
	// Subscribe call, so assert against the recorded filter when it is
	// the posts sub by driving a second subscription ordering:
	// re-run the pump with only the post kinds, making the single recorded
	// filter unambiguous.
	conn.subFm = network.Filter{}
	stop()
	<-pumpDone
	pumpDone = make(chan struct{})
	stop, _ = startEventPump(mgr, nil, []int{1, 6, 7, 16}, id.Signer.Pubkey(), graph, pumpDone, discoverySink{}, nil, nil, nil, nil, nil, store)
	t.Cleanup(func() {
		stop()
		<-pumpDone
	})

	if len(conn.subFm.Kinds) != 4 {
		t.Fatalf("posts sub kinds = %v, want [1 6 7 16]", conn.subFm.Kinds)
	}
	for _, k := range conn.subFm.Kinds {
		if k != 1 && k != 6 && k != 7 && k != 16 {
			t.Fatalf("unexpected kind %d in posts sub", k)
		}
	}
	want := map[string]bool{
		id.Signer.Pubkey():       true,
		followed.Signer.Pubkey(): true,
	}
	if len(conn.subFm.Authors) != len(want) {
		t.Fatalf("posts sub authors = %v, want self+followed", conn.subFm.Authors)
	}
	for _, a := range conn.subFm.Authors {
		if !want[a] {
			t.Fatalf("unexpected author %s in posts sub", a)
		}
	}
	if conn.subFm.Since.IsZero() {
		t.Fatal("posts sub filter carries no since cutoff")
	}
}

// TestStartEventPump_DiscoverySubSeparateRingStorage proves the
// discovery sub's wire shape and routing (implicit-endorsement spec
// Q20): a third REQ standing with kinds [1] only and no authors set,
// whose notes bypass DeliverEvent and land in the discovery ring
// (flagged, bounded by the trim) while a followed author's kind:1
// arriving on the author-scoped sub is an ordinary note the ring
// never sees.
func TestStartEventPump_DiscoverySubSeparateRingStorage(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	followed, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &fakeFeedConn{feed: make(chan network.Note, 16)}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(feedDialer{conn: conn})

	graph := social.NewFollowGraph()
	graph.Follow(id.Signer.Pubkey(), followed.Signer.Pubkey())

	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	// An engine with the post module installed, so a delivered kind:1
	// landing in the ordinary notes table is observable through it.
	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(&enginetest.FakeNetwork{}),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(mgr, e, []int{1}, id.Signer.Pubkey(), graph, pumpDone, discoverySink{store: store}, nil, nil, nil, nil, nil, store)
	t.Cleanup(func() {
		stop()
		<-pumpDone
	})

	// The wire shape: two subscriptions stand — the author-scoped
	// posts sub and the discovery sub. The fake conn records only the
	// most recent Subscribe call; the discovery sub stands first, so
	// record-then-assert needs a beat for the second call to land.
	// Instead of racing, assert on the store side (what matters) plus
	// the recorded filter being one of the two expected shapes after
	// both stood.
	time.Sleep(50 * time.Millisecond)
	if len(conn.subFm.Kinds) != 1 || conn.subFm.Kinds[0] != 1 {
		t.Fatalf("last recorded sub kinds = %v, want [1] (both subs are kind:1-only)", conn.subFm.Kinds)
	}

	// A stranger's post on the feed: the pump routes it to the ring.
	strangerNote := signedNote(t, 1)
	strangerNote.Author = social.Contact{Node: social.NewNode("stranger-pk", "")}
	conn.feed <- strangerNote
	waitFor := func(cond func() bool, what string) {
		t.Helper()
		pollFor(t, cond, what)
	}
	waitFor(func() bool {
		rows, err := store.Notes().ListDiscoveryNotes(context.Background())
		return err == nil && len(rows) == 1 && rows[0].ID == strangerNote.ID
	}, "the stranger's note to land in the discovery ring")

	// The stranger's note never reached the engine's ordinary notes:
	// ListByKind excludes the ring, and the post module's feed (the
	// all feed) shows nothing.
	// The all feed is gone (materialized-pools spec, owner decision
	// 2026-12-02); the same non-leakage assertion rides a scoped read
	// whose tag the ring note does not carry.
	var all post.FeedResponse
	payload, err := json.Marshal(post.FeedRequest{Tag: "push-unscoped"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out, err := e.Handle(context.Background(), "post", "feed", payload)
	if err != nil {
		t.Fatalf("Handle feed: %v", err)
	}
	if err := json.Unmarshal(out, &all); err != nil {
		t.Fatalf("unmarshal feed: %v", err)
	}
	for _, p := range all.Posts {
		if p.Note.ID == strangerNote.ID {
			t.Fatal("the ring's stranger note surfaced in the ordinary all feed")
		}
	}

	// And the discovery feed op carries it with engagement readouts.
	out, err = e.Handle(context.Background(), "post", "discoveryFeed", payload)
	if err != nil {
		t.Fatalf("Handle discoveryFeed: %v", err)
	}
	var disc post.FeedResponse
	if err := json.Unmarshal(out, &disc); err != nil {
		t.Fatalf("unmarshal discoveryFeed: %v", err)
	}
	if len(disc.Posts) != 1 || disc.Posts[0].Note.ID != strangerNote.ID {
		t.Fatalf("discoveryFeed = %+v, want the stranger's note", disc.Posts)
	}
}

// TestStartEventPump_DiscoverySubDropsFollowedAuthorCopy is the
// followed-author race regression (found in self-review of ticket 05):
// the discovery sub is global, so a followed author's kind:1 arrives on
// it too, and both readers share the dedup map — if this one wins, the
// note was routed to the ring as discovered=1 and the authors sub's
// copy was dropped as a dup, silently excluding a followed author's
// post from every ordinary feed. The fix routes self/followed-author
// notes down the ordinary path from whichever sub they arrive on;
// Save's upsert makes the later copy harmless.
func TestStartEventPump_DiscoverySubDropsFollowedAuthorCopy(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	followedID, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &fakeFeedConn{feed: make(chan network.Note, 16)}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(feedDialer{conn: conn})

	graph := social.NewFollowGraph()
	graph.Follow(id.Signer.Pubkey(), followedID.Signer.Pubkey())

	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(&enginetest.FakeNetwork{}),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	pumpDone := make(chan struct{})
	stop, _ := startEventPump(mgr, e, []int{1}, id.Signer.Pubkey(), graph, pumpDone, discoverySink{store: store}, nil, nil, nil, nil, nil, store)
	t.Cleanup(func() {
		stop()
		<-pumpDone
	})
	time.Sleep(50 * time.Millisecond) // let both subs stand

	// The followed author's note, arriving on the discovery sub first
	// (the worst case for the race): it must still land as an ordinary
	// note, never in the ring.
	evt := nostr.Event{Kind: 1, Content: "followed author speaks", CreatedAt: nostr.Now(), PubKey: followedID.Signer.Pubkey()}
	if err := followedID.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	conn.feed <- network.Note{
		ID:     evt.ID,
		Kind:   1,
		Raw:    raw,
		Author: social.Contact{Node: social.NewNode(followedID.Signer.Pubkey(), "")},
	}

	pollFor(t, func() bool {
		rows, err := store.Notes().ListByAuthor(context.Background(), followedID.Signer.Pubkey())
		return err == nil && len(rows) == 1 && rows[0].ID == evt.ID
	}, "the followed author's note to land as an ordinary note")

	// And it never entered the ring.
	rows, err := store.Notes().ListDiscoveryNotes(context.Background())
	if err != nil {
		t.Fatalf("ListDiscoveryNotes: %v", err)
	}
	for _, r := range rows {
		if r.ID == evt.ID {
			t.Fatal("the followed author's note landed in the discovery ring")
		}
	}
}

// TestStartEventPump_RecordsNoteOrigins (i18n ticket 08, seam 3): a
// note that reaches DeliverEvent lands its serving relay in
// note_origins — relay provenance survives the pump, the refinement
// ticket 05 recorded. The empty rendezvous plan falls back to the
// bootstrap seeds and the fake dialer answers every address with the
// same conn, so the note is stamped by whichever endpoint's reader
// wins the shared feed channel — the assertion is exactly one
// origin row (seen is seen, whoever served it), not a specific ID.
func TestStartEventPump_RecordsNoteOrigins(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &fakeFeedConn{feed: make(chan network.Note, 16)}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	mgr.RegisterDialer(feedDialer{conn: conn})

	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	// An engine with the post module installed so a delivered kind:1
	// is an ordinary ingest (the discovery-ring path is NOT under test
	// here; origins belong to notes that reach DeliverEvent).
	e, err := engine.New(map[string]module.ModuleInfo{
		"post": (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(&enginetest.FakeNetwork{}),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	pumpDone := make(chan struct{})
	// No follows: the posts sub's authors set is self alone, so the
	// simplest observable path is a note authored by this identity —
	// it reaches DeliverEvent (not the discovery ring) and the pump
	// records its origins on the way in.
	stop, _ := startEventPump(mgr, e, []int{1}, id.Signer.Pubkey(), nil, pumpDone, discoverySink{store: store}, nil, nil, nil, nil, nil, store)
	t.Cleanup(func() {
		stop()
		<-pumpDone
	})

	own := signedNote(t, 1)
	own.Author = social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}
	conn.feed <- own
	pollFor(t, func() bool {
		origins, err := store.Notes().OriginsFor(context.Background(), own.ID)
		return err == nil && len(origins) == 1 && origins[0] != ""
	}, "the note's origin row naming the serving relay")
}
