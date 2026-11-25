package post_test

import (
	"context"
	"encoding/json"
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
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// i18n ticket 05, seams 3 and 4 at the module layer: the fake-relay
// round trip (the scripted conn stands in for a relay, recording the
// Filter it was handed so the test asserts the REQ carries the tag
// query) and the bounded-failure behaviour (a relay that never
// answers still yields the held-only group within a shrunken
// timeout).

// recordingDialer hands every relay the same recording conn, which
// answers Query with a fixed note set and records every Filter it was
// handed - the REQ-observable the seam-3 assertions read.
type recordingDialer struct {
	conn *recordingConn
}

func (d *recordingDialer) Transport() network.Transport               { return network.TransportWSS }
func (d *recordingDialer) Dial(network.Address) (network.Conn, error) { return d.conn, nil }

type recordingConn struct {
	mu      sync.Mutex
	filters []network.Filter
	notes   []network.Note
	// sleep, when set, makes every Query hang for this long - the
	// bounded-failure shape (a relay that never answers).
	sleep time.Duration
}

func (c *recordingConn) Endpoint() network.Endpoint { return network.Endpoint{} }
func (c *recordingConn) Healthy() bool              { return true }
func (c *recordingConn) Close() error               { return nil }
func (c *recordingConn) Publish(network.Note) error { return nil }
func (c *recordingConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}
func (c *recordingConn) Query(f network.Filter) ([]network.Note, error) {
	c.mu.Lock()
	c.filters = append(c.filters, f)
	notes := c.notes
	sleep := c.sleep
	c.mu.Unlock()
	if sleep > 0 {
		time.Sleep(sleep)
	}
	return append([]network.Note(nil), notes...), nil
}

func (c *recordingConn) recorded() []network.Filter {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]network.Filter(nil), c.filters...)
}

// newEditionFetchUser is newRoutingUser's shape with the recording
// dialer: an engine whose post module resolves a relayhost carrying a
// ConnectionManager whose every relay query lands in the recording
// conn.
func newEditionFetchUser(t *testing.T, net *enginetest.FakeNetwork, remoteNotes []network.Note) (*user, *recordingConn) {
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

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	rconn := &recordingConn{notes: remoteNotes}
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(&recordingDialer{conn: rconn})

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, engine: e, view: view, conn: conn}, rconn
}

// signedEditionEvent builds a signed kind:1 edition event translating
// originalID into lang - the wire shape ticket 04 fixed, authored by
// whoever's key is passed.
func signedEditionEvent(t *testing.T, priv, originalID, content, lang string) nostr.Event {
	t.Helper()
	pub, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey: %v", err)
	}
	evt := nostr.Event{
		PubKey:    pub,
		Kind:      1,
		Content:   content,
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"L", "lang"},
			{"l", lang, "lang"},
			// The relay-hint marker slot (index 3) - the harder of the
			// two positions, so the round trip proves the value match
			// is by tag value, not by position.
			{"e", originalID, "wss://relay.example", "i18n"},
		},
	}
	if err := evt.Sign(priv); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	return evt
}

// TestPost_EditionsFetchFindsANeverHeldSibling (seam 3, the
// acceptance clause): an #e REQ from a clean node finds and stores a
// sibling edition that was never in its store, and post.editions
// then reports it - end to end, over the scripted relay, not
// unit-only. The recorded REQ carries the #e tag query, proving the
// wire filter (not just the module's intent) asks for siblings.
func TestPost_EditionsFetchFindsANeverHeldSibling(t *testing.T) {
	net := &enginetest.FakeNetwork{}

	// The sibling lives only on the relay: a different author (a
	// translation by someone else is legitimate), carrying the i18n
	// e tag pointing at the original alice holds.
	translator := nostr.GeneratePrivateKey()
	sibling := signedEditionEvent(t, translator, "the-original-id", "ceska verze", "cs")
	raw, err := json.Marshal(sibling)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	remote := network.NoteFromEvent(sibling)
	remote.Raw = raw

	alice, rconn := newEditionFetchUser(t, net, []network.Note{remote})

	// Alice holds the original (with Raw, the honest fixture: the
	// module's noteFromEvent normalization runs on it, Lang derives
	// from the wire form).
	origPriv := nostr.GeneratePrivateKey()
	origPub, _ := nostr.GetPublicKey(origPriv)
	origEvt := nostr.Event{
		PubKey: origPub, Kind: 1, Content: "let's go for a beer",
		CreatedAt: nostr.Timestamp(time.Now().Add(-time.Hour).Unix()),
		Tags:      nostr.Tags{{"L", "lang"}, {"l", "en", "lang"}},
	}
	if err := origEvt.Sign(origPriv); err != nil {
		t.Fatalf("Sign: %v", err)
	}
	var created post.CreateResponse
	// Save the original through the module so its ID is the real
	// event id the sibling's e tag must name.
	alice.handle(t, "create", post.CreateRequest{Content: "let's go for a beer", Lang: "en", Tags: []string{"i18n"}}, &created)
	// Rebuild the sibling against the REAL original id (the created
	// note's id is the wire id; the pre-built one used a placeholder).
	sibling = signedEditionEvent(t, translator, created.Note.ID, "ceska verze", "cs")
	sibRaw, _ := json.Marshal(sibling)
	remote = network.NoteFromEvent(sibling)
	remote.Raw = sibRaw
	rconn.mu.Lock()
	rconn.notes = []network.Note{remote}
	rconn.mu.Unlock()

	var resp post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: created.Note.ID}, &resp)

	if len(resp.Editions) != 2 {
		t.Fatalf("editions = %d members, want 2 (the held original plus the fetched sibling): %+v", len(resp.Editions), resp.Editions)
	}
	wantLangs := map[string]string{created.Note.ID: "en", sibling.ID: "cs"}
	for _, e := range resp.Editions {
		if wantLangs[e.ID] != e.Lang {
			t.Fatalf("edition %s lang = %q, want %q", e.ID[:8], e.Lang, wantLangs[e.ID])
		}
	}

	// The REQ the module actually sent: exactly the original's id in
	// the #e values, kind-scoped - the wire observable.
	filters := rconn.recorded()
	if len(filters) == 0 {
		t.Fatal("post.editions never asked the network for siblings")
	}
	for _, f := range filters {
		vals := f.TagValues["e"]
		if len(vals) != 1 || vals[0] != created.Note.ID {
			t.Fatalf("recorded REQ #e values = %v, want [%s]", vals, created.Note.ID)
		}
	}
}

// TestPost_EditionsFetchSurvivesASilentRelay (seam 4): with a relay
// that never answers (every Query hangs past the timeout), the op
// still returns the held group within the shrunken budget - nothing
// hung, no error surfaced. The exported timeout var is the
// test-shrinkable knob (the RedeliveryCooldown convention).
func TestPost_EditionsFetchSurvivesASilentRelay(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, rconn := newEditionFetchUser(t, net, nil)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"i18n"}}, &created)
	var cs post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ceska verze", Lang: "cs", Tags: []string{"i18n"}, TranslateOf: created.Note.ID}, &cs)

	// The relay hangs longer than the whole budget: only the timeout
	// can end the pass.
	prev := post.EditionFetchTimeout
	post.EditionFetchTimeout = 50 * time.Millisecond
	defer func() { post.EditionFetchTimeout = prev }()
	rconn.mu.Lock()
	rconn.sleep = 10 * time.Second
	rconn.mu.Unlock()

	start := time.Now()
	var resp post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: created.Note.ID}, &resp)
	elapsed := time.Since(start)

	if elapsed > 5*time.Second {
		t.Fatalf("editions took %s with a silent relay - the timeout did not bound the pass", elapsed)
	}
	if len(resp.Editions) != 2 {
		t.Fatalf("editions = %d members, want the held pair (held-only stands on failure): %+v", len(resp.Editions), resp.Editions)
	}
}

// TestPost_EditionsFetchSeedsRelayHintsFromOrigins (i18n ticket 08,
// seam 4): a held original whose note_origins name a relay seeds the
// fetch's RelayHints with exactly those ids - the refinement ticket
// 05 recorded, now real. The scripted relay's view is empty, so the
// ONLY way the query's plan contains a relay is the hint rung
// (GetHistoricalRelays consults hints first, reconstructing unknown
// ids from the bare value).
func TestPost_EditionsFetchSeedsRelayHintsFromOrigins(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, rconn := newEditionFetchUser(t, net, nil)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"i18n"}}, &created)

	// The original was observed on this relay - the row the pump
	// writes from Note.SeenOn.
	if err := alice.store.Notes().SaveOrigins(context.Background(), created.Note.ID, []string{"wss://seen-here.example"}); err != nil {
		t.Fatalf("SaveOrigins: %v", err)
	}

	var resp post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: created.Note.ID}, &resp)
	if len(resp.Editions) != 1 {
		t.Fatalf("editions = %d members, want the held original alone: %+v", len(resp.Editions), resp.Editions)
	}

	// The REQ the module actually sent: its RelayHints carry the
	// observed origin. The recording conn is what every dialed relay
	// answers with, so the recorded filter IS the filter the plan's
	// first relay was handed.
	filters := rconn.recorded()
	if len(filters) == 0 {
		t.Fatal("post.editions never asked the network for siblings")
	}
	found := false
	for _, f := range filters {
		for _, hint := range f.RelayHints {
			if hint == "wss://seen-here.example" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("no recorded REQ carried the origin relay hint %q (filters: %+v)", "wss://seen-here.example", filters)
	}
}

// TestPost_EditionsFetchWithoutOriginsKeepsTheFallbackPlan (the
// negative half of ticket 08 seam 4): an original with NO recorded
// origins - a locally-created one, exactly what the sibling test
// above starts with - asks with no RelayHints at all, the pre-ticket
// bootstrap-fallback plan unchanged.
func TestPost_EditionsFetchWithoutOriginsKeepsTheFallbackPlan(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice, rconn := newEditionFetchUser(t, net, nil)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "original", Lang: "en", Tags: []string{"i18n"}}, &created)

	var resp post.EditionsResponse
	alice.handle(t, "editions", post.EditionsRequest{ID: created.Note.ID}, &resp)

	for _, f := range rconn.recorded() {
		if len(f.RelayHints) > 0 {
			t.Fatalf("REQ carried RelayHints %v for an original with no recorded origins - the fallback plan must be unchanged", f.RelayHints)
		}
	}
}
