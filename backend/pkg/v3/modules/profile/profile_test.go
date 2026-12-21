package profile_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/profile"
	syncmod "nod3zer0/hyfae-v2/backend/pkg/v3/modules/sync"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// feedHost is the relayhost pseudo-module, the same subset shape the
// post module's routing tests use.
type feedHost struct {
	view *network.NetworkView
	conn *network.ConnectionManager
}

func (h *feedHost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}
func (h *feedHost) View() *network.NetworkView       { return h.view }
func (h *feedHost) Conn() *network.ConnectionManager { return h.conn }

// scriptedDialer hands every relay the same scripted conn, the same
// shape the post module's routing tests use.
type scriptedDialer struct{ conn *scriptedConn }

func (d *scriptedDialer) Transport() network.Transport { return network.TransportWSS }
func (d *scriptedDialer) Dial(network.Address) (network.Conn, error) {
	return d.conn, nil
}

// scriptedConn answers Query with a fixed note set and records every
// filter it was asked, the serving-dialer precedent of rendezvous's
// own relayList.fetch test: a fetch test asserts the queried AUTHORS,
// not just the count that came back.
type scriptedConn struct {
	queryNotes []network.Note
	mu         sync.Mutex
	queries    []network.Filter
}

func (c *scriptedConn) Endpoint() network.Endpoint { return network.Endpoint{} }
func (c *scriptedConn) Healthy() bool              { return true }
func (c *scriptedConn) Close() error               { return nil }
func (c *scriptedConn) Publish(network.Note) error { return nil }
func (c *scriptedConn) Query(f network.Filter) ([]network.Note, error) {
	c.mu.Lock()
	c.queries = append(c.queries, f)
	c.mu.Unlock()
	return append([]network.Note(nil), c.queryNotes...), nil
}

// recordedQueries returns the filters asked so far
// (ConnectionManager may fan one op query out to several conns — the
// assertion unions over all of them, so the routing detail is not
// pinned, the author set is).
func (c *scriptedConn) recordedQueries() []network.Filter {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]network.Filter(nil), c.queries...)
}
func (c *scriptedConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}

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

type testUser struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

func newTestUser(t *testing.T, net messaging.Publisher, extra map[string]module.ModuleInfo) *testUser {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	mods := map[string]module.ModuleInfo{
		"profile": (&profile.Profile{}).HyfaeModule(),
	}
	for k, v := range extra {
		mods[k] = v
	}
	e, err := engine.New(mods,
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	if fn, ok := net.(*enginetest.FakeNetwork); ok {
		fn.Register(e)
	}
	if rn, ok := net.(*enginetest.RecordingNet); ok {
		rn.Register(e)
	}

	return &testUser{id: id, store: store, engine: e}
}

func (u *testUser) pubkey() string { return u.id.Signer.Pubkey() }

func (u *testUser) call(t *testing.T, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), "profile", op, payload)
	if err != nil {
		t.Fatalf("profile.%s: %v", op, err)
	}
	if err := json.Unmarshal(out, resp); err != nil {
		t.Fatalf("unmarshal %s response: %v", op, err)
	}
}

func (u *testUser) get(t *testing.T, pubkey string) profile.GetResponse {
	var resp profile.GetResponse
	u.call(t, "get", profile.GetRequest{Pubkey: pubkey}, &resp)
	return resp
}

// signerKey signs stranger events. The ingest path never verifies
// signatures (the wire layer did), so one throwaway identity serves.
var signerKey = func() string {
	id, err := identity.Generate()
	if err != nil {
		panic(err)
	}
	return id.Signer.Pubkey()
}()

func metaEvent(pubkey, content string, createdAt int64) *nostr.Event {
	return &nostr.Event{
		PubKey:    pubkey,
		Kind:      profile.KindMetadata,
		Content:   content,
		CreatedAt: nostr.Timestamp(createdAt),
	}
}

func timeFromUnix(sec int64) time.Time { return time.Unix(sec, 0).UTC() }

func socialContact(pubkey string) social.Contact {
	return social.Contact{Node: social.Node{Pubkey: pubkey}}
}

func nodeWith(pubkey, name, avatar string, updatedAt int64) social.Node {
	return social.Node{Pubkey: pubkey, Name: name, AvatarURL: avatar, UpdatedAt: updatedAt}
}

func TestProfile_SetRecordsOutbox(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	probe := &outboxProbe{}
	u := newTestUser(t, net, map[string]module.ModuleInfo{"sync": probe.HyfaeModule()})
	u.call(t, "set", profile.SetRequest{Name: "PC name", About: "shared description"}, &profile.SetResponse{})
	if len(probe.raw) != 1 {
		t.Fatalf("profile outbox records = %d, want one", len(probe.raw))
	}
	var event nostr.Event
	if err := json.Unmarshal([]byte(probe.raw[0]), &event); err != nil {
		t.Fatal(err)
	}
	if event.Kind != 0 || !strings.Contains(event.Content, "PC name") || !strings.Contains(event.Content, "shared description") {
		t.Fatalf("profile outbox event = %+v", event)
	}
}

func TestProfile_BootReplayWaitsForSyncProvision(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Nodes().Save(context.Background(), social.Node{
		Pubkey: id.Signer.Pubkey(), Name: "existing name", Description: "existing description", UpdatedAt: 100,
	}); err != nil {
		t.Fatal(err)
	}
	net := enginetest.NewRecordingNet()
	e, err := engine.New(map[string]module.ModuleInfo{
		"profile": (&profile.Profile{}).HyfaeModule(),
		"sync":    (&syncmod.Sync{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatalf("boot with existing profile and real sync: %v", err)
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)
	deadline := time.Now().Add(2 * time.Second)
	for len(net.OfKind(nostr.KindGiftWrap)) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := len(net.OfKind(nostr.KindGiftWrap)); got != 1 {
		t.Fatalf("boot replay produced %d sync envelopes, want one", got)
	}
}

// TestProfile_IngestStoresNameAndPicture pins the happy path: a
// kind-0 with name + picture lands in the nodes table and profile.get
// reads it back.
func TestProfile_IngestStoresNameAndPicture(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)

	stranger := strings.Repeat("ab", 32)
	e := metaEvent(stranger, `{"name":"alice","picture":"https://example.com/a.png","about":"hi"}`, 1000)
	u.engine.DeliverEvent(e)

	resp := u.get(t, stranger)
	if resp.Name != "alice" {
		t.Fatalf("name = %q, want alice", resp.Name)
	}
	if resp.AvatarURL != "https://example.com/a.png" {
		t.Fatalf("avatar = %q, want the picture url", resp.AvatarURL)
	}
}

// TestProfile_DisplayNameOutranksName pins NIP-01 precedence.
func TestProfile_DisplayNameOutranksName(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)

	stranger := strings.Repeat("cd", 32)
	e := metaEvent(stranger, `{"name":"alice","display_name":"Alice The Great","picture":""}`, 1000)
	u.engine.DeliverEvent(e)

	if resp := u.get(t, stranger); resp.Name != "Alice The Great" {
		t.Fatalf("name = %q, want the display_name", resp.Name)
	}
}

// TestProfile_StaleReplayDoesNotRollBack pins the updated_at guard: an
// older kind-0 arriving after a newer one must not overwrite it.
func TestProfile_StaleReplayDoesNotRollBack(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)

	stranger := strings.Repeat("ef", 32)
	u.engine.DeliverEvent(metaEvent(stranger, `{"name":"new"}`, 2000))
	u.engine.DeliverEvent(metaEvent(stranger, `{"name":"old"}`, 1000))

	if resp := u.get(t, stranger); resp.Name != "new" {
		t.Fatalf("name = %q, want the newer edition to win", resp.Name)
	}
}

// TestProfile_SelfStaleEchoDoesNotRollBack keeps the stale-echo guard while
// allowing legitimate self-authored updates from another account device.
func TestProfile_SelfStaleEchoDoesNotRollBack(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)

	// Set a profile locally first.
	var setResp profile.SetResponse
	u.call(t, "set", profile.SetRequest{Name: "me", AvatarURL: "https://example.com/me.png"}, &setResp)
	if !setResp.Published {
		t.Fatal("set did not report the enqueue")
	}

	// A delayed echo of an older edition must not roll it back.
	u.engine.DeliverEvent(metaEvent(u.pubkey(), `{"name":"stale-echo"}`, 1))

	if resp := u.get(t, u.pubkey()); resp.Name != "me" {
		t.Fatalf("name = %q, want the committed set to survive the echo", resp.Name)
	}
}

func TestProfile_SelfNewerEditionFromAnotherDeviceApplies(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)
	u.call(t, "set", profile.SetRequest{Name: "before"}, &profile.SetResponse{})
	u.engine.DeliverEvent(metaEvent(u.pubkey(), `{"name":"from-other-device","about":"synced description"}`, time.Now().Add(time.Hour).Unix()))
	resp := u.get(t, u.pubkey())
	if resp.Name != "from-other-device" || resp.About != "synced description" {
		t.Fatalf("self edition from another device = %+v", resp)
	}
}

// TestProfile_SetPersistsTheKind0Event pins the self half of the
// servable-event contract: profile.set writes the signed kind-0 note
// as well as the nodes row, so this node can answer a name-search want
// for its own name through the normal Have->fetch handshake. Before
// this, a searcher could find a stranger's ingested profile but not the
// profile of the very peer that owned it.
func TestProfile_SetPersistsTheKind0Event(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u := newTestUser(t, net, nil)

	var setResp profile.SetResponse
	u.call(t, "set", profile.SetRequest{Name: "me"}, &setResp)
	if !setResp.Published {
		t.Fatal("set did not report the enqueue")
	}

	ctx := context.Background()
	ids, err := u.store.Nodes().SearchEventIDs(ctx, "me", 10)
	if err != nil {
		t.Fatalf("SearchEventIDs: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("own name search = %v, want one servable kind-0 id", ids)
	}
	note, err := u.store.Notes().Get(ctx, ids[0])
	if err != nil {
		t.Fatalf("Get(%q): %v", ids[0], err)
	}
	if note.Kind != profile.KindMetadata || note.Author.Node.Pubkey != u.pubkey() {
		t.Fatalf("own note = kind %d author %q, want kind 0 by self", note.Kind, note.Author.Node.Pubkey)
	}
	if len(note.Raw) == 0 {
		t.Fatal("own note must carry verifiable event bytes")
	}
}

// TestProfile_SetPublishesKind0 pins the wire half: the publish path
// signed and sent a kind-0 carrying the metadata JSON.
func TestProfile_SetPublishesKind0(t *testing.T) {
	net := enginetest.NewRecordingNet()
	u := newTestUser(t, net, nil)

	var setResp profile.SetResponse
	u.call(t, "set", profile.SetRequest{Name: "me", AvatarURL: "https://example.com/me.png"}, &setResp)

	// The publish runs on its own goroutine (the enqueue-not-send
	// rule), so poll for it with a deadline.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, evt := range net.OfKind(profile.KindMetadata) {
			var meta profile.Metadata
			if err := json.Unmarshal([]byte(evt.Content), &meta); err != nil {
				t.Fatalf("kind-0 content not metadata JSON: %v", err)
			}
			if meta.Name != "me" || meta.Picture != "https://example.com/me.png" {
				t.Fatalf("published metadata = %+v", meta)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no kind-0 reached the wire")
}

// TestProfile_FetchQueriesNetworkAndIngests pins the fetch path: a
// missing author's kind-0 comes back from the network through the
// same ingest parse the subscription uses, and an author already
// held is not re-asked.
func TestProfile_FetchQueriesNetworkAndIngests(t *testing.T) {
	net := &enginetest.FakeNetwork{}

	stranger := strings.Repeat("12", 32)
	known := strings.Repeat("34", 32)
	remote := []network.Note{{
		ID:        "evt-remote",
		Kind:      profile.KindMetadata,
		Content:   `{"name":"remote-name","picture":"https://example.com/r.png"}`,
		Timestamp: timeFromUnix(5000),
		Author:    socialContact(stranger),
	}}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "viewer", nil), view)
	conn.RegisterDialer(&scriptedDialer{conn: &scriptedConn{queryNotes: remote}})

	u := newTestUser(t, net, map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn}).HyfaeModule(),
	})

	// The known author is already stored; fetch must not re-query it
	// (the query only names the missing stranger).
	if err := u.store.Nodes().Save(context.Background(), nodeWith(known, "known-name", "", 4000)); err != nil {
		t.Fatalf("seed known node: %v", err)
	}

	var resp profile.FetchResponse
	u.call(t, "fetch", profile.FetchRequest{Pubkeys: []string{stranger, known}}, &resp)
	if resp.Fetched != 1 {
		t.Fatalf("fetched = %d, want 1", resp.Fetched)
	}
	if got := u.get(t, stranger); got.Name != "remote-name" {
		t.Fatalf("stranger name = %q, want the fetched one", got.Name)
	}
	if got := u.get(t, known); got.Name != "known-name" {
		t.Fatalf("known name = %q, want the stored one (not re-queried)", got.Name)
	}
}

// TestProfile_FetchEmptyDerivesPeopleSet pins network-map-v2 ticket
// 05's empty-request convention: no pubkeys in the request means the
// module derives self + follows ∪ the self trust vector's targets,
// then asks the network for the MISSING ones only — a trust target
// nobody follows (the map's nameless person, the user report the
// ticket exists for) gets a kind-0 query, and a follow already held
// is not re-asked. The map's own people set is the same union minus
// self (rendezvous's peopleSet); the extra self leg refreshes the
// user's own kind-0 on the same course.
func TestProfile_FetchEmptyDerivesPeopleSet(t *testing.T) {
	net := &enginetest.FakeNetwork{}

	followed := strings.Repeat("12", 32)
	trusted := strings.Repeat("56", 32)
	known := strings.Repeat("34", 32) // followed AND already stored — never re-queried
	remote := []network.Note{
		{
			ID:        "evt-followed",
			Kind:      profile.KindMetadata,
			Content:   `{"name":"followed-name","picture":"https://example.com/f.png"}`,
			Timestamp: timeFromUnix(5000),
			Author:    socialContact(followed),
		},
		{
			ID:        "evt-trusted",
			Kind:      profile.KindMetadata,
			Content:   `{"name":"trusted-name"}`,
			Timestamp: timeFromUnix(5000),
			Author:    socialContact(trusted),
		},
	}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "viewer", nil), view)
	scripted := &scriptedConn{queryNotes: remote}
	conn.RegisterDialer(&scriptedDialer{conn: scripted})

	u := newTestUser(t, net, map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn}).HyfaeModule(),
	})

	ctx := context.Background()
	// The three legs of the derived set: a follow with no stored
	// profile, a trust target nobody follows, and a follow whose
	// kind-0 is already held.
	if err := u.store.Follows().ReplaceAll(ctx, u.pubkey(), []string{followed, known}, 3000); err != nil {
		t.Fatalf("seed follows: %v", err)
	}
	if err := u.store.WoT().SaveSelfRating(ctx, "cultivation", trusted, wot.FromLean(0.8, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("seed trust rating: %v", err)
	}
	if err := u.store.Nodes().Save(ctx, nodeWith(known, "known-name", "", 4000)); err != nil {
		t.Fatalf("seed known node: %v", err)
	}

	var resp profile.FetchResponse
	u.call(t, "fetch", profile.FetchRequest{}, &resp)
	if resp.Fetched != 2 {
		t.Fatalf("fetched = %d, want 2 (followed + trusted)", resp.Fetched)
	}
	if got := u.get(t, followed); got.Name != "followed-name" {
		t.Fatalf("followed name = %q, want the fetched one", got.Name)
	}
	if got := u.get(t, trusted); got.Name != "trusted-name" {
		t.Fatalf("trusted name = %q, want the fetched one — the trust target's kind-0 must arrive", got.Name)
	}
	if got := u.get(t, known); got.Name != "known-name" {
		t.Fatalf("known name = %q, want the stored one (not re-queried)", got.Name)
	}

	// The queried author set is the derived missing set: self (its own
	// kind-0 is a refresh leg too), the follow, the trust target — and
	// NOT the already-held follow.
	asked := make(map[string]bool)
	for _, f := range scripted.recordedQueries() {
		for _, author := range f.Authors {
			asked[author] = true
		}
	}
	for _, want := range []string{u.pubkey(), followed, trusted} {
		if !asked[want] {
			t.Fatalf("queried authors %v: %s was never asked for", asked, want)
		}
	}
	if asked[known] {
		t.Fatalf("queried authors %v: %s was re-asked though already stored", asked, known)
	}
}

// TestProfile_GetMissingIsTheNullShape pins the absent case: an
// author whose kind-0 was never seen returns empty fields, not an
// error and not a fabricated name.
func TestProfile_GetMissingIsTheNullShape(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)

	resp := u.get(t, strings.Repeat("77", 32))
	if resp.Name != "" || resp.AvatarURL != "" {
		t.Fatalf("missing author = %+v, want the empty null shape", resp)
	}
}

// TestProfile_IngestPersistsTheKind0Event pins the servable-event half
// (user-search ticket 01): the subscription's ingest writes the kind-0
// note itself -- id and verbatim Raw -- alongside the metadata row, so
// this node can serve the event to a name-searching peer through the
// normal Have->fetch handshake. A raw-less event (a malformed wire
// copy) must still update the metadata row without failing the
// subscription.
func TestProfile_IngestPersistsTheKind0Event(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	u := newTestUser(t, net, nil)

	stranger := strings.Repeat("ab", 32)
	e := metaEvent(stranger, `{"name":"alice","picture":"https://example.com/a.png"}`, 1000)
	e.ID = e.GetID()
	u.engine.DeliverEvent(e)

	note, err := u.store.Notes().Get(context.Background(), e.ID)
	if err != nil {
		t.Fatalf("the kind-0 event must be persisted as a note: %v", err)
	}
	if note.Kind != profile.KindMetadata || note.Author.Node.Pubkey != stranger {
		t.Fatalf("persisted note = kind %d author %s, want kind 0 author the stranger", note.Kind, note.Author.Node.Pubkey)
	}
	if len(note.Raw) == 0 {
		t.Fatal("persisted note must carry the event's verifiable bytes (Raw)")
	}
}

// TestProfile_FetchPersistsTheKind0Event pins the same half on the
// fetch path: a kind-0 pulled by profile.fetch must land in the notes
// store too, not only the nodes table -- that is the path a
// name-search originator's fetched events take on the answering peer's
// side.
func TestProfile_FetchPersistsTheKind0Event(t *testing.T) {
	net := &enginetest.FakeNetwork{}

	stranger := strings.Repeat("12", 32)
	remote := []network.Note{{
		ID:        "evt-remote2",
		Kind:      profile.KindMetadata,
		Content:   `{"name":"remote-name","picture":"https://example.com/r.png"}`,
		Timestamp: timeFromUnix(5000),
		Author:    socialContact(stranger),
		Raw:       []byte(`{"id":"evt-remote2"}`),
	}}

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "viewer", nil), view)
	conn.RegisterDialer(&scriptedDialer{conn: &scriptedConn{queryNotes: remote}})

	u := newTestUser(t, net, map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn}).HyfaeModule(),
	})

	var resp profile.FetchResponse
	u.call(t, "fetch", profile.FetchRequest{Pubkeys: []string{stranger}}, &resp)
	if resp.Fetched != 1 {
		t.Fatalf("fetched = %d, want 1", resp.Fetched)
	}
	note, err := u.store.Notes().Get(context.Background(), "evt-remote2")
	if err != nil {
		t.Fatalf("the fetched kind-0 must be persisted as a note: %v", err)
	}
	if string(note.Raw) != `{"id":"evt-remote2"}` {
		t.Fatalf("raw = %s, want the verbatim bytes", note.Raw)
	}
}
