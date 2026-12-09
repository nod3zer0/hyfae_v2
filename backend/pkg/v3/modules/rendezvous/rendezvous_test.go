// Package rendezvous_test proves the module against a real engine, the
// same way relay_test does: a pseudo-module host owns the composition-root
// artefacts (NetworkView, ConnectionManager, FollowGraph, DeliveryQueue)
// and the module resolves them as a sibling at Provision. The DeliveryQueue
// is built over a recording publish path so wantlist.broadcast's wire note
// is observable without a real relay.
package rendezvous_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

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
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// host is the pseudo-module the FFI root registers under relay.HostID: it
// owns the live NetworkView/ConnectionManager/FollowGraph/DeliveryQueue the
// rendezvous module resolves at Provision.
type host struct {
	view     *network.NetworkView
	conn     *network.ConnectionManager
	follows  *social.FollowGraph
	queue    *network.DeliveryQueue
	pub      *recordingPublisher
	backfill *network.Backfill
}

func (h *host) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *host) View() *network.NetworkView       { return h.view }
func (h *host) Conn() *network.ConnectionManager { return h.conn }
func (h *host) Follows() *social.FollowGraph     { return h.follows }
func (h *host) Queue() *network.DeliveryQueue    { return h.queue }
func (h *host) Backfill() *network.Backfill      { return h.backfill }

// recordingPublisher captures what the DeliveryQueue sends so a test can
// assert on the published want-list note instead of a real relay's word.
// recordingPublisher records everything Enqueue sends. Mutex-guarded:
// handleBroadcast enqueues on its own goroutine, so publishes arrive
// concurrently with the test's reads.
type recordingPublisher struct {
	mu    sync.Mutex
	notes []network.Note
	fail  bool
}

func (p *recordingPublisher) publish(n network.Note) error {
	if p.fail {
		return context.DeadlineExceeded
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.notes = append(p.notes, n)
	return nil
}

// count reports how many notes have landed so far.
func (p *recordingPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.notes)
}

// latest returns the most recent note, if any.
func (p *recordingPublisher) latest() (network.Note, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.notes) == 0 {
		return network.Note{}, false
	}
	return p.notes[len(p.notes)-1], true
}

// fakeConn/fakeDialer satisfy network's interfaces without I/O, mirroring
// relay_test's own pair.
type fakeDialer struct{}

func (fakeDialer) Transport() network.Transport { return network.TransportWSS }

type fakeConn struct{ ep network.Endpoint }

func (f *fakeConn) Endpoint() network.Endpoint { return f.ep }

func (f *fakeConn) Healthy() bool                                { return true }
func (f *fakeConn) Publish(network.Note) error                   { return nil }
func (f *fakeConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (f *fakeConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}
func (f *fakeConn) Close() error { return nil }

func (f fakeDialer) Dial(addr network.Address) (network.Conn, error) {
	return &fakeConn{ep: network.Endpoint{Relay: network.Relay{ID: addr.Addr, Addresses: []network.Address{addr}}, Address: addr}}, nil
}

func newSetup(t *testing.T) (*host, *engine.Engine, *identity.Identity) {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	self := id.Signer.Pubkey()

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, nil), view)
	conn.RegisterDialer(fakeDialer{})

	follows := social.NewFollowGraph()
	pub := &recordingPublisher{}
	queue := network.NewDeliveryQueueFunc(pub.publish)

	h := &host{view: view, conn: conn, follows: follows, queue: queue, pub: pub}
	store := network.NewNoteStore(8)
	// The ledger fix (2026-12-09): the backfill must exist BEFORE
	// engine.New — Provision snapshots host.Backfill() once, so an
	// after-the-fact assignment leaves the op on the bare-enqueue path
	// and the standing-row assertions below never see a tracked row.
	b := network.NewBackfill(h.conn, store, store, contactOf(id.Signer.Pubkey()), queue)
	h.backfill = b

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":  h.HyfaeModule(),
		"rendezvous": (&rendezvous.Rendezvous{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return h, e, id
}

func invoke(t *testing.T, e *engine.Engine, operation string, req any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	resp, err := e.Handle(context.Background(), "rendezvous", operation, raw)
	require.NoError(t, err)
	return resp
}

// follow wires self -> author with the author's outbox relays registered in
// the view — the state "following a test peer with a known outbox".
func follow(t *testing.T, h *host, self, author string, relayIDs ...string) {
	t.Helper()
	h.follows.Follow(self, author)
	relays := make([]network.Relay, 0, len(relayIDs))
	for _, id := range relayIDs {
		relays = append(relays, network.Relay{
			ID:        id,
			Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://" + id}},
			Type:      network.RelayOutbox,
		})
	}
	h.view.SetRelayList(author, relays)
}

// ─── coverage.get ────────────────────────────────────────────────────────────

func TestCoverageGet_ReportsCoverageOfFollowedAuthors(t *testing.T) {
	h, e, id := newSetup(t)
	self := id.Signer.Pubkey()

	// Two followed authors: alice publishes to two relays, bob to one.
	follow(t, h, self, "alice", "r-alpha", "r-beta")
	follow(t, h, self, "bob", "r-beta")
	// carol is followed but advertises no relays yet: followed but unreachable.
	h.follows.Follow(self, "carol")

	var resp struct {
		TotalFollows     int     `json:"totalFollows"`
		ReachableFollows int     `json:"reachableFollows"`
		CoverageRatio    float64 `json:"coverageRatio"`
		PerRelay         []struct {
			RelayURL     string `json:"relayUrl"`
			CoveredCount int    `json:"coveredCount"`
			UniqueCount  int    `json:"uniqueCount"`
		} `json:"perRelay"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, e, "coverage.get", struct{}{}), &resp))

	assert.Equal(t, 3, resp.TotalFollows)
	assert.Equal(t, 2, resp.ReachableFollows)
	assert.InDelta(t, 2.0/3.0, resp.CoverageRatio, 1e-9)

	byURL := map[string]int{}
	for _, r := range resp.PerRelay {
		byURL[r.RelayURL] = r.CoveredCount
	}
	assert.Equal(t, 1, byURL["r-alpha"], "r-alpha covers only alice")
	assert.Equal(t, 2, byURL["r-beta"], "r-beta covers alice and bob")
}

func TestCoverageGet_EmptyFollowsIsZeroNotError(t *testing.T) {
	_, e, _ := newSetup(t)

	out := invoke(t, e, "coverage.get", struct{}{})
	assert.JSONEq(t, `{"totalFollows":0,"reachableFollows":0,"coverageRatio":0,"perRelay":[]}`, string(out),
		"zero coverage is a valid answer, distinct from an error")
}

// ─── wantlist.broadcast ──────────────────────────────────────────────────────

func TestWantlistBroadcast_TagRange(t *testing.T) {
	h, e, _ := newSetup(t)

	var resp struct {
		QueryID string `json:"queryId"`
		Handle  string `json:"handle"`
	}
	baseline := h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "tag-range", "tag": "mycology", "since": 1700000000, "until": 1700003600,
	}), &resp))

	assert.Equal(t, "tag-range:mycology:1700000000:1700003600", resp.QueryID)
	assert.NotEmpty(t, resp.Handle)

	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok, "the broadcast must reach the wire as a parseable want-list (kind 30008)")
	assert.Equal(t, []string{"mycology"}, w.Tags)
	assert.True(t, w.Since.Equal(time.Unix(1700000000, 0)))
	assert.True(t, w.Until.Equal(time.Unix(1700003600, 0)))
}

func TestWantlistBroadcast_AuthorRange(t *testing.T) {
	h, e, _ := newSetup(t)

	var resp struct {
		QueryID string `json:"queryId"`
	}
	baseline := h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "author-range", "author": "abc123", "since": 0, "until": 1700000000, "mode": "full",
	}), &resp))

	assert.Equal(t, "author-range:abc123:0:1700000000", resp.QueryID)

	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok, "the broadcast must reach the wire as a parseable want-list (kind 30008)")
	assert.Equal(t, []string{"abc123"}, w.Authors)
	assert.True(t, w.Until.Equal(time.Unix(1700000000, 0)))
}

func TestWantlistBroadcast_Event(t *testing.T) {
	h, e, _ := newSetup(t)

	var resp struct {
		QueryID string `json:"queryId"`
	}
	baseline := h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "event", "eventId": "deadbeef",
	}), &resp))

	assert.Equal(t, "event:deadbeef", resp.QueryID)

	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok)
	assert.Equal(t, []string{"deadbeef"}, w.IDs)
}

func TestWantlistBroadcast_DTag(t *testing.T) {
	h, e, _ := newSetup(t)

	var resp struct {
		QueryID string `json:"queryId"`
	}
	baseline := h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "d-tag", "dTag": "my-article", "kind": 30818,
	}), &resp))

	assert.Equal(t, "d-tag:30818:my-article:", resp.QueryID)

	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok)
	assert.Equal(t, "my-article", w.DTag)
	assert.Equal(t, []int{30818}, w.Kinds)
	assert.Empty(t, w.Authors, "an unscoped d-tag want targets any author")

	// The author-scoped variant narrows to one author's revision.
	baseline = h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "d-tag", "dTag": "my-article", "kind": 30818, "author": "abc123",
	}), &resp))
	w, ok = network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok)
	assert.Equal(t, []string{"abc123"}, w.Authors)
}

func TestWantlistBroadcast_UnknownVariantIsRejected(t *testing.T) {
	_, e, _ := newSetup(t)

	raw, _ := json.Marshal(map[string]any{"type": "bogus"})
	_, err := e.Handle(context.Background(), "rendezvous", "wantlist.broadcast", raw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown wantlist type")
}

func TestWantlistBroadcast_MissingFieldsAreRejected(t *testing.T) {
	_, e, _ := newSetup(t)

	for _, payload := range []map[string]any{
		{"type": "tag-range", "since": 1, "until": 2},                       // no tag
		{"type": "author-range", "author": "a"},                             // no until (open-ended)
		{"type": "author-range", "author": "a", "until": 2, "since": 5},     // since > until
		{"type": "author-range", "author": "a", "until": 2, "mode": "refs"}, // refs mode: superseded by v3's two-phase protocol
		{"type": "event"},                                         // no eventId
		{"type": "d-tag", "kind": 30818},                          // no dTag
		{"type": "tag-range", "tag": "t", "since": 5, "until": 1}, // since > until
	} {
		raw, _ := json.Marshal(payload)
		_, err := e.Handle(context.Background(), "rendezvous", "wantlist.broadcast", raw)
		require.Errorf(t, err, "payload %v must be rejected", payload)
	}
}

// lastPublished returns the most recent note the DeliveryQueue sent past
// baseline. handleBroadcast enqueues on its own goroutine (the request
// path must not block on the wire), so the note may land before or after
// this call: the baseline is captured BEFORE the broadcast is invoked,
// and this polls until one more note than that has arrived. Passing the
// baseline from the caller rather than reading it here is what makes it
// correct — a goroutine that already published would otherwise be waited
// on for a second note that never comes.
func lastPublished(t *testing.T, h *host, baseline int) network.Note {
	t.Helper()
	note := lastPublishedOfKind(t, h, baseline, network.KindWantList)
	if note.Kind != network.KindWantList {
		t.Fatal("wantlist.broadcast published nothing")
	}
	return note
}

// lastPublishedOfKind waits for a note of kind PAST the baseline count and
// returns the newest such note — Run's boot legs (the relay list, the
// capabilities person-document) publish asynchronously next to the op
// under test, so "the latest note" stopped being "the op's note" the
// moment a second boot publication existed, and "any note of the kind"
// stopped being "the op's note" the moment two broadcasts shared a test.
func lastPublishedOfKind(t *testing.T, h *host, baseline int, kind int) network.Note {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		h.pub.mu.Lock()
		var match *network.Note
		if len(h.pub.notes) > baseline {
			for i := baseline; i < len(h.pub.notes); i++ {
				if h.pub.notes[i].Kind == kind {
					match = &h.pub.notes[i]
				}
			}
		}
		h.pub.mu.Unlock()
		if match != nil {
			return *match
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing of kind %d published past the %d notes already seen", kind, baseline)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestWantlistBroadcast_NameSearch(t *testing.T) {
	h, e, _ := newSetup(t)

	// The ledger fix (2026-12-09): the ask rides the backfill layer's
	// emitWant, so the same want the relay leg sees is a tracked
	// standing row. newSetup wires the host's backfill before
	// engine.New so Provision snapshots it; a host without the
	// backfill layer keeps the bare enqueue (the nil-backfill host
	// below).
	b := h.backfill

	var resp struct {
		QueryID string `json:"queryId"`
		Handle  string `json:"handle"`
	}
	baseline := h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "name-search", "query": "alice",
	}), &resp))

	assert.Equal(t, "name-search:alice", resp.QueryID)
	assert.Equal(t, resp.Handle, lastWantHandle(t, h, baseline), "the op returns the emitted want's handle")

	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok, "the broadcast must reach the wire as a parseable want-list (kind 30008)")
	assert.Equal(t, "alice", w.Query)
	assert.Equal(t, []int{0}, w.Kinds, "a name-search want pins kind 0 so the relay leg cannot fan out a whole-feed request")

	// And the ask is a standing row: the responder count the search UI
	// shows comes alive the moment a Have answers the handle.
	b.RecordHave(network.Have{Request: resp.Handle, IDs: []string{"k0-1"}}.ToNote(contactOf("peer-a-pubkey")))
	rows := b.SearchWants()
	require.Len(t, rows, 1, "the people ask is a tracked standing row")
	assert.Equal(t, resp.Handle, rows[0].Handle)
	assert.Equal(t, "alice", rows[0].Query)
	assert.Equal(t, 1, rows[0].ResponderCount)
}

// TestWantlistBroadcast_NameSearchWithoutBackfill pins the degrade: a
// host that runs rendezvous without the backfill layer still emits the
// want (the bare enqueue), the op answers its query id — nothing panics,
// nothing silently vanishes.
func TestWantlistBroadcast_NameSearchWithoutBackfill(t *testing.T) {
	h, e, _ := newSetup(t)

	var resp struct {
		QueryID string `json:"queryId"`
		Handle  string `json:"handle"`
	}
	baseline := h.pub.count()
	require.NoError(t, json.Unmarshal(invoke(t, e, "wantlist.broadcast", map[string]any{
		"type": "name-search", "query": "alice",
	}), &resp))
	assert.Equal(t, "name-search:alice", resp.QueryID)
	assert.NotEmpty(t, resp.Handle)
	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok)
	assert.Equal(t, []int{0}, w.Kinds)
}

// lastWantHandle names the handle the last published want-list carried,
// for asserting the op echoes the ledger's own handle.
func lastWantHandle(t *testing.T, h *host, baseline int) string {
	t.Helper()
	w, ok := network.ParseWantList(lastPublished(t, h, baseline))
	require.True(t, ok)
	return w.Handle
}

// contactOf wraps a pubkey as the contact the backfill constructor wants.
func contactOf(pubkey string) social.Contact {
	return social.Contact{Node: social.NewNode(pubkey, "")}
}

func TestWantlistBroadcast_NameSearchRequiresQuery(t *testing.T) {
	_, e, _ := newSetup(t)

	raw, _ := json.Marshal(map[string]any{"type": "name-search"})
	_, err := e.Handle(context.Background(), "rendezvous", "wantlist.broadcast", raw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires a query")
}

// ─── contribution (ticket 05) ─────────────────────────────────────────────────

// contributionSetup is newSetup plus a real in-memory store, so the
// module's ledger and WoT writes are observable through the same engine
// wire the production root uses.
func contributionSetup(t *testing.T) (*engine.Engine, *identity.Identity, repository.Store) {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	self := id.Signer.Pubkey()

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, self, nil), view)
	conn.RegisterDialer(fakeDialer{})
	follows := social.NewFollowGraph()
	pub := &recordingPublisher{}
	queue := network.NewDeliveryQueueFunc(pub.publish)

	h := &host{view: view, conn: conn, follows: follows, queue: queue, pub: pub}
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost":  h.HyfaeModule(),
		"rendezvous": (&rendezvous.Rendezvous{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return e, id, store
}

func recordLedger(t *testing.T, store repository.Store, peer, ids string, servedAt int64) {
	t.Helper()
	err := store.Contributions().RecordContribution(context.Background(), repository.ContributionEntry{
		Peer: peer, NoteIDs: ids, Weight: 1, ServedAt: servedAt,
	})
	require.NoError(t, err)
}

// TestContribution_ReportsDecayedSummary proves the visible op's read:
// the self row, per-peer decayed scores sorted best-first, and the
// exponential decay actually decaying (an older equal serving scores
// less than a fresh one).
func TestContribution_ReportsDecayedSummary(t *testing.T) {
	e, id, store := contributionSetup(t)
	self := id.Signer.Pubkey()

	fresh := time.Now().Add(-time.Hour).Unix()
	stale := time.Now().Add(-28 * 24 * time.Hour).Unix()  // four 7-day half-lives back
	recordLedger(t, store, self, `["s1","s2"]`, fresh)    // this node served two
	recordLedger(t, store, "alice", `["n1","n2"]`, fresh) // alice served two, recently
	recordLedger(t, store, "bob", `["n1","n2"]`, stale)   // bob served two, long ago

	var resp struct {
		Self struct {
			Peer   string  `json:"peer"`
			Served int     `json:"served"`
			Score  float64 `json:"score"`
		} `json:"self"`
		Peers []struct {
			Peer   string  `json:"peer"`
			Served int     `json:"served"`
			Score  float64 `json:"score"`
			LastAt int64   `json:"lastAt"`
		} `json:"peers"`
	}
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &resp))

	assert.Equal(t, self, resp.Self.Peer)
	assert.Equal(t, 2, resp.Self.Served, "the own row counts this node's serving")
	require.Len(t, resp.Peers, 2)
	assert.Equal(t, "alice", resp.Peers[0].Peer, "the fresh server outranks the stale one")
	assert.Greater(t, resp.Peers[0].Score, resp.Peers[1].Score, "four half-lives old decays below fresh")
	// The wire contract: lastAt is the peer's most recent serving time
	// (unix seconds), surfaced so the UI can say "last served 3d ago".
	assert.Equal(t, fresh, resp.Peers[0].LastAt, "alice's lastAt is her fresh row")
	assert.Equal(t, stale, resp.Peers[1].LastAt, "bob's lastAt is his stale row")

	// The axis write: alice (top scorer, normalized to 1.0) and bob
	// (2 ids at 1/16 decay, normalized against alice, below the 0.1
	// prune threshold -> skipped) checked via the WoT store.
	wotRows, err := store.WoT().LoadSelfVector(context.Background())
	require.NoError(t, err)
	require.Contains(t, wotRows, "fn:contribution", "the axis write landed under its reserved tag: %v", wotRows)
	top, ok := wotRows["fn:contribution"]["alice"]
	require.True(t, ok, "the top serving peer holds the fn:contribution axis")
	// Normalization puts the top scorer at lean 1.0 (FromLean at
	// OverrideMass 4); the axis row holds the evidence, read as
	// P = (1·4+1)/6.
	assert.InDelta(t, 5.0/6.0, top.P(), 1e-9, "normalization puts the top scorer at lean 1.0")
	_, ok = wotRows["fn:contribution"]["bob"]
	assert.False(t, ok, "a peer below the 0.1 prune threshold holds no axis write")
	_, ok = wotRows["fn:contribution"][self]
	assert.False(t, ok, "a node does not vouch for its own contribution")
}

// TestContribution_EmptyLedgerIsHonestZero: a day-zero node reports an
// empty self row and no peers, not an error — the honest "you have not
// served anything" answer.
func TestContribution_EmptyLedgerIsHonestZero(t *testing.T) {
	e, id, _ := contributionSetup(t)

	var resp rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &resp))
	assert.Equal(t, id.Signer.Pubkey(), resp.Self.Peer)
	assert.Equal(t, 0, resp.Self.Served)
	assert.Empty(t, resp.Peers)
}

// TestContribution_DecayPropagatesOffTheAxis (code-review fix): a peer
// whose decayed score falls below the prune threshold gets its previous
// fn:contribution rating DELETED, not skipped — otherwise a burst of
// serving buys a permanent rating the ledger no longer supports.
func TestContribution_DecayPropagatesOffTheAxis(t *testing.T) {
	e, _, store := contributionSetup(t)

	// Alice serves two notes fresh (score 2, top, normalized to 1.0).
	recordLedger(t, store, "alice", `["n1","n2"]`, time.Now().Add(-time.Hour).Unix())

	var first rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &first))
	require.Len(t, first.Peers, 1)
	rows, err := store.WoT().LoadSelfVector(context.Background())
	require.NoError(t, err)
	require.Contains(t, rows["fn:contribution"], "alice", "the fresh write landed")

	// Bob serves two notes so old they decay below the 0.1 floor
	// relative to alice: his write is skipped AND his stale previous
	// row (seeded here as what an earlier epoch would have left) is
	// deleted by the same read.
	require.NoError(t, store.WoT().SaveSelfRating(context.Background(), "fn:contribution", "bob", wot.FromLean(0.5, wot.OverrideMass), time.Now()))
	stale := time.Now().Add(-28 * 24 * time.Hour).Unix() // four half-lives: ~1/16 of alice
	recordLedger(t, store, "bob", `["n1"]`, stale)

	var second rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &second))
	rows, err = store.WoT().LoadSelfVector(context.Background())
	require.NoError(t, err)
	require.NotContains(t, rows["fn:contribution"], "bob", "the stale rating decayed off the axis")
	require.Contains(t, rows["fn:contribution"], "alice", "the live rating stays")
}

// TestContribution_FullyPrunedPeerLosesItsRating (code-review round
// 3): a peer whose every ledger row fell past the prune horizon no
// longer appears in the response AT ALL, yet their previously-written
// fn:contribution rating must still go — the axis write is a diff
// against the axis's current rows, not an upsert over the response. A
// response-iterating sync never sees such a peer (they are absent
// from the response), so their stale rating survives it; the
// diff-based sync removes it.
func TestContribution_FullyPrunedPeerLosesItsRating(t *testing.T) {
	e, _, store := contributionSetup(t)

	// Alice serves fresh: she holds a rating and stays the top scorer.
	recordLedger(t, store, "alice", `["n1","n2"]`, time.Now().Add(-time.Hour).Unix())

	// Bob served once, past the ten-half-life prune horizon. The read
	// lists his row before the prune cuts it (the prune is a size
	// bound on future reads, not a mid-read mutation), so he still
	// appears in this response at a ~0.0009 decayed score — and the
	// prune removes his ledger row for every read after this one.
	ancient := time.Now().Add(-71 * 24 * time.Hour).Unix() // ten half-lives + a day
	recordLedger(t, store, "bob", `["n9"]`, ancient)

	var first rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &first))
	require.Len(t, first.Peers, 2, "bob's row is read before the prune cuts it: both appear")

	// NOW bob's rating appears — an earlier epoch's write landing
	// after his ledger rows were already pruned. This is the state
	// the round-3 hole is about: the rating exists on the axis while
	// the peer is absent from the response entirely. Seeding it
	// earlier would let the below-threshold delete (a peer visible
	// in the response under the 0.1 floor) do the work instead, which
	// is DecayPropagatesOffTheAxis's scenario, not this one.
	require.NoError(t, store.WoT().SaveSelfRating(context.Background(), "fn:contribution", "bob", wot.FromLean(0.5, wot.OverrideMass), time.Now()))

	var second rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &second))
	require.Len(t, second.Peers, 1, "bob's pruned row no longer lists: only alice appears")
	rows, err := store.WoT().LoadSelfVector(context.Background())
	require.NoError(t, err)
	require.NotContains(t, rows["fn:contribution"], "bob",
		"the vanished peer's rating must be deleted, not left standing on a response-iterating sync")
	require.Contains(t, rows["fn:contribution"], "alice", "the live rating stays")
}

// TestContribution_ZeroTopClearsTheWholeAxis (code-review round 2's
// edge case): when the top score itself is zero (every ledger row
// carrying an empty id list), every listed peer falls below the
// threshold and every previous rating goes — total decay must reach
// the axis the same way partial decay does, not leave a frozen axis
// behind. The clock-skew and hand-seeded edges ride along: a future
// row counts fully (never negative), and a non-JSON NoteIDs value
// still counts as one served id.
func TestContribution_ZeroTopClearsTheWholeAxis(t *testing.T) {
	e, _, store := contributionSetup(t)

	// A rating from a livelier epoch, for a peer whose ledger row now
	// carries zero ids (a hand-seeded `[]`).
	require.NoError(t, store.WoT().SaveSelfRating(context.Background(), "fn:contribution", "bob", wot.FromLean(0.5, wot.OverrideMass), time.Now()))
	recordLedger(t, store, "bob", `[]`, time.Now().Add(-time.Hour).Unix())

	var resp rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &resp))
	require.Len(t, resp.Peers, 1, "bob lists with a zero score")
	assert.Equal(t, 0.0, resp.Peers[0].Score, "an empty id list scores zero")

	rows, err := store.WoT().LoadSelfVector(context.Background())
	require.NoError(t, err)
	require.NotContains(t, rows["fn:contribution"], "bob",
		"top == 0: every previous row goes, the axis is not left frozen")
}

// TestContribution_DecayEdges pins decay's guards against hand-seeded
// rows: a clock-skewed future row counts fully (a negative age clamps
// to zero, never inflating the score), and a non-JSON NoteIDs value
// falls back to counting as one served id rather than silently
// disappearing the row.
func TestContribution_DecayEdges(t *testing.T) {
	e, _, store := contributionSetup(t)

	// Future row: no decay, no negative score.
	recordLedger(t, store, "alice", `["n1"]`, time.Now().Add(time.Hour).Unix())
	// Hand-seeded non-JSON value: one id, not zero.
	recordLedger(t, store, "bob", "plain-id", time.Now().Add(-time.Hour).Unix())
	// Carol: same shape as bob (one id, one hour old) but Weight 2 —
	// the row's weight scales the score, pinned here because every
	// other test records Weight 1 and the multiplier is otherwise
	// untested multiplication.
	require.NoError(t, store.Contributions().RecordContribution(context.Background(), repository.ContributionEntry{
		Peer: "carol", NoteIDs: `["n9"]`, Weight: 2, ServedAt: time.Now().Add(-time.Hour).Unix(),
	}))

	var resp rendezvous.ContributionResponse
	require.NoError(t, json.Unmarshal(invoke(t, e, "contribution", struct{}{}), &resp))
	require.Len(t, resp.Peers, 3)
	var bobScore, carolScore float64
	for _, p := range resp.Peers {
		if p.Peer == "alice" {
			assert.InDelta(t, 1.0, p.Score, 1e-9, "a future row counts fully")
		}
		if p.Peer == "bob" {
			assert.Equal(t, 1, p.Served, "a non-JSON NoteIDs value counts as one id")
			assert.Greater(t, p.Score, 0.0, "the hand-seeded row still scores")
			bobScore = p.Score
		}
		if p.Peer == "carol" {
			carolScore = p.Score
		}
	}
	assert.InDelta(t, 2*bobScore, carolScore, 1e-9, "weight 2 doubles the decayed score")
}
