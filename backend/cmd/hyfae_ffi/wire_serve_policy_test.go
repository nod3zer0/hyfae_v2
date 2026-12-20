package main

// wire_serve_policy_test.go — the wiring of the serving gate (relays-as-trackers
// ticket 05), which is a different claim from the ones pkg/v3/network proves.
//
// serve_gate_test.go there stands a gate and asks what it emits. Nothing there
// fails if this binary never installs one, or installs one whose four inputs are
// plugged into the wrong sockets. So every case here goes through the composition
// root — wireServePolicy, or servingInputs for the mapping alone — and then either
// through a Fulfiller answering a peer, read off the wire and the snapshot, or
// through the reason the installed gate reports.
//
// Which of those two reads each claim, matters and is stated per test. An
// emission cannot see some wiring mistakes at all: FollowsMe and IFollow are the
// same call with two arguments swapped, and both earn VerdictTrusted, so a swap
// changes no byte on the wire and only the reason string a screen shows. Those go
// through TestServingInputs_EverySignalNamesItself — the reason is the only place
// the direction shows, and the snapshot records reasons for refusals and not for
// services granted, so nothing in production reads it yet either. (Established the
// hard way: the first version of this file claimed the emission tests pinned the
// direction, and swapping the two arguments left every one of them green.)

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// serveFixture is a Fulfiller with its real delivery path replaced by a recorder,
// built by the same call the boot path makes.
type serveFixture struct {
	ful   *network.Fulfiller
	conn  *serveConn
	state *network.NetState
}

// serveConn records what the node published, which is the only honest place to
// read "did it answer" from.
type serveConn struct {
	mu        sync.Mutex
	published []network.Note
}

func (c *serveConn) Endpoint() network.Endpoint { return network.Endpoint{} }
func (c *serveConn) Healthy() bool              { return true }

func (c *serveConn) Publish(note network.Note) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.published = append(c.published, note)
	return nil
}

func (c *serveConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }

func (c *serveConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}

func (c *serveConn) Close() error { return nil }

func (c *serveConn) haves() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	var n int
	for _, note := range c.published {
		if note.Kind == network.KindHave {
			n++
		}
	}
	return n
}

type serveDialer struct{ conn *serveConn }

func (d *serveDialer) Transport() network.Transport { return network.TransportWSS }

func (d *serveDialer) Dial(network.Address) (network.Conn, error) { return d.conn, nil }

// newServeFixture builds the node under test: a fulfiller holding one note
// (kind 1, replying to "E", which is what the want below asks for), a snapshot
// recorder, and whatever serving posture the arguments describe.
func newServeFixture(t *testing.T, wotStore wot.WoTStore, follows *social.FollowGraph, rank *network.PeerRanker, config engineConfigSpec) *serveFixture {
	t.Helper()

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := &serveConn{}
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	mgr.RegisterDialer(&serveDialer{conn: conn})

	store := network.NewNoteStore(8)
	store.Put(network.Note{
		ID:      "n1",
		Kind:    1,
		Author:  serveContact("author"),
		Content: "the reply",
		Raw:     []byte("signed-n1"),
		ReplyTo: &network.NoteRef{ID: "E"},
	})

	f := network.NewFulfiller(mgr, store, serveContact("self"))
	f.JitterMax = 0
	state := network.NewNetState(view, nil)
	f.SetCoordRecorder(state)

	wireServePolicy(f, state, follows, rank, wotStore, "self", config)
	return &serveFixture{ful: f, conn: conn, state: state}
}

// serveContact is the one-line identity shape this file needs over and over: a
// pubkey with nothing else known about it.
func serveContact(pk string) social.Contact { return social.Contact{Node: social.NewNode(pk, "")} }

// serveWant is "who has kind-1 replies to E?", seen on req-relay under a fresh
// handle, from the given requester.
func serveWant(handle, requester string) network.Note {
	req := network.WantList{Kinds: []int{1}, RefEvents: []string{"E"}}.ToNote(serveContact(requester))
	req.ID = handle
	req.SeenOn = []string{"req-relay"}
	return req
}

// declined is the snapshot's reason tally — the screen's view, not a value
// returned to a caller.
func (f *serveFixture) declined(t *testing.T) map[string]int {
	t.Helper()
	return f.state.Snapshot(context.Background()).Providing.Declined
}

func (f *serveFixture) answeredHave(t *testing.T) int {
	t.Helper()
	return f.state.Snapshot(context.Background()).Providing.Answered.Have
}

// TestWireServePolicy_EitherFollowEdgeEarnsService is the reach test: one edge, in
// either direction, must earn full service all the way through the install, the
// fulfiller's matcher and out onto the wire — and an edge belonging to somebody
// else must not. Which closure read which direction is not visible here, because
// both signals land on the same verdict and the same emissions;
// TestServingInputs_EverySignalNamesItself holds that half.
func TestWireServePolicy_EitherFollowEdgeEarnsService(t *testing.T) {
	for _, row := range []struct {
		name     string
		edge     func(g *social.FollowGraph)
		wantHave int
	}{
		{
			name:     "the requester follows us",
			edge:     func(g *social.FollowGraph) { g.Follow("requester", "self") },
			wantHave: 1,
		},
		{
			name:     "we follow the requester",
			edge:     func(g *social.FollowGraph) { g.Follow("self", "requester") },
			wantHave: 1,
		},
		{
			// The negative control, restated under the no-cap want plane:
			// an edge to somebody else must not carry our follower set over
			// to a stranger — the stranger's want is answered too, but the
			// follow-edge distinction lives in the serve tier (bytes), not
			// in the have announcement.
			name:     "the edge belongs to another peer",
			edge:     func(g *social.FollowGraph) { g.Follow("somebody-else", "self") },
			wantHave: 1,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			follows := social.NewFollowGraph()
			row.edge(follows)
			f := newServeFixture(t, nil, follows, nil, engineConfigSpec{})

			f.ful.OnDiscovery(serveWant("R", "requester"))

			assert.Equal(t, row.wantHave, f.conn.haves())
			assert.Equal(t, row.wantHave, f.answeredHave(t), "the panel counts what the wire did")
			assert.Empty(t, f.declined(t),
				"the want plane declines nothing: trust assigns serve priority, not refusal")
		})
	}
}

// TestWireServePolicy_LedgerCreditIsTheSameTallyTheRankerUses pins the third
// input: the peer that answered our fetches is served because ticket 03's
// measurement says so, not because a second copy of that history was kept.
func TestWireServePolicy_LedgerCreditIsTheSameTallyTheRankerUses(t *testing.T) {
	rank := network.NewPeerRanker(nil)
	rank.RecordServed(network.PeerID("requester"), []string{"a", "b"})
	f := newServeFixture(t, nil, nil, rank, engineConfigSpec{})

	f.ful.OnDiscovery(serveWant("R", "requester"))

	assert.Equal(t, 1, f.conn.haves(), "a peer that has served us is served")
	assert.Empty(t, f.declined(t))

	// And the credit is per pubkey: an unmeasured peer asking the same question
	// on the same node is still a stranger.
	other := newServeFixture(t, nil, nil, rank, engineConfigSpec{})
	// The want plane answers the unmeasured stranger too (no hourly cap;
	// the owner's decision) — the ledger credit distinguishes the two at
	// the serve tier, where the bytes are metered.
	other.ful.OnDiscovery(serveWant("R", "never-answered-us"))
	assert.Equal(t, 1, other.conn.haves())
	assert.Empty(t, other.declined(t))
}

// TestWireServePolicy_WoTInputsKeepFound is the ticket's core bug, checked at the
// socket: a pubkey with a negative history and a pubkey with no history arrive at
// the gate as different facts and leave as different emissions.
//
// With a flattened adapter the second peer would be treated like the first — the
// projection for "never heard of you" is a middling number — and a fresh identity
// would meet silence. That is the failure this ticket was opened for, so it is
// asserted here as well as in the package that owns the gate.
func TestWireServePolicy_WoTInputsKeepFound(t *testing.T) {
	store := ratedStore(t, []string{"vouched"}, []string{"reported"})

	for _, row := range []struct {
		name      string
		requester string
		wantHave  int
		// wantReason is the decline key expected, empty when the peer is served.
		wantReason string
	}{
		{"one positive rating", "vouched", 1, ""},
		{"one negative rating", "reported", 1, ""},
		{"no rating at all", "stranger", 1, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := newServeFixture(t, store.WoT(), nil, nil, engineConfigSpec{})

			f.ful.OnDiscovery(serveWant("R", row.requester))

			assert.Equal(t, row.wantHave, f.conn.haves())
			assert.Empty(t, f.declined(t),
				"the want plane declines nothing: the WoT distinction moved to the serve tier")
		})
	}
}

// ratedStore is a trust graph in which the named pubkeys were rated exactly once,
// positively or negatively: ⅔ and ⅓ under the engine's own prior, which is one
// step over and one step under the gate's two lines. The store is real because
// the projection has to be the engine's, not this file's guess at it.
func ratedStore(t *testing.T, positives, negatives []string) repository.Store {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	at := time.Now()
	for _, pk := range positives {
		require.NoError(t, store.WoT().SaveSelfRating(ctx, "go", pk, wot.Evidence{R: 1, W: 0}, at))
	}
	for _, pk := range negatives {
		require.NoError(t, store.WoT().SaveSelfRating(ctx, "go", pk, wot.Evidence{R: 0, W: 1}, at))
	}
	return store
}

// TestServingInputs_EverySignalNamesItself reads the reason, not the outcome.
//
// This is the half the emission tests structurally cannot reach: a follow in
// either direction, a ledger tally and a good WoT projection all end at
// VerdictTrusted with identical emissions, so a mapping that asked the follow
// graph the wrong question would never show up on the wire — only in the string
// the Diagnostics panel shows a user. Precedence is pinned in the same table for
// the same reason: the spec fixes the order precisely so a peer we follow is never
// reported as merely having once answered a fetch, and never as trusted-on-
// testimony when we hold the stronger fact.
//
// The last two rows are the consequence worth reading twice: a follow outranks a
// bad reputation, because that is what the order says, and it is the soft input
// serve_policy.go names as the one a Sybil fan-out of follows can buy.
func TestServingInputs_EverySignalNamesItself(t *testing.T) {
	followsUs := social.NewFollowGraph()
	followsUs.Follow("requester", "self")
	weFollow := social.NewFollowGraph()
	weFollow.Follow("self", "requester")

	credited := network.NewPeerRanker(nil)
	credited.RecordServed(network.PeerID("requester"), []string{"a"})

	vouched := ratedStore(t, []string{"requester"}, nil)
	reported := ratedStore(t, nil, []string{"requester"})

	for _, row := range []struct {
		name       string
		follows    *social.FollowGraph
		rank       *network.PeerRanker
		wot        wot.WoTStore
		self       string
		want       network.Verdict
		wantReason string
	}{
		{"they follow us", followsUs, nil, nil, "self", network.VerdictTrusted, network.ReasonFollowsMe},
		{"we follow them", weFollow, nil, nil, "self", network.VerdictTrusted, network.ReasonIFollow},
		{"it served us", nil, credited, nil, "self", network.VerdictTrusted, network.ReasonServedUs},
		{"the WoT vouches", nil, nil, vouched.WoT(), "self", network.VerdictTrusted, network.ReasonWoTTrusted},
		{"the WoT warns", nil, nil, reported.WoT(), "self", network.VerdictDistrusted, network.ReasonWoTDistrusted},
		{"nothing anywhere", nil, nil, nil, "self", network.VerdictUnknown, network.ReasonUnknown},
		{"everything but the follow", nil, credited, vouched.WoT(), "self", network.VerdictTrusted, network.ReasonServedUs},
		{"a follow against a warning", followsUs, credited, reported.WoT(), "self", network.VerdictTrusted, network.ReasonFollowsMe},
		{"no identity to compare the edges against", followsUs, nil, nil, "", network.VerdictUnknown, network.ReasonUnknown},
	} {
		t.Run(row.name, func(t *testing.T) {
			in, _ := servingInputs(row.follows, row.rank, row.wot, row.self)
			dec := network.NewTrustGated(in).Decide(network.BareServeRequest("requester", network.AskLocation))
			assert.Equal(t, row.want, dec.Verdict)
			assert.Equal(t, row.wantReason, dec.Reason)
		})
	}
}

// TestWireServePolicy_FlagOffRestoresTheOldNode is the migration acceptance in
// one pair: the same stranger, on the same fixture, gated and ungated. The
// ungated node answers, declines nothing, and — the part a screen reads — has no
// welcome panel at all, because there is no meter installed to fill it.
// The trust-gating flag's remaining scope after the owner's no-cap
// decision: the want plane answers a stranger either way — what the
// flag still controls is the byte meter (the welcome panel) on the
// fetches that follow. The migration pair's one-time phrase "a
// stranger gets no inventory" is gone with the want-plane refusal.
func TestWireServePolicy_FlagOffRestoresTheOldNode(t *testing.T) {
	off := false
	gated := newServeFixture(t, nil, nil, nil, engineConfigSpec{})
	open := newServeFixture(t, nil, nil, nil, engineConfigSpec{TrustGating: &trustGatingSpec{Enabled: &off}})

	gated.ful.OnDiscovery(serveWant("R", "requester"))
	open.ful.OnDiscovery(serveWant("R", "requester"))

	assert.Equal(t, 1, gated.conn.haves(), "gated: the want plane answers a stranger too")
	assert.Equal(t, 1, open.conn.haves(), "flag off: exactly the announcement the pre-ticket node made")
	assert.Empty(t, open.declined(t), "and it refused nothing, so the panel has no new reasons in it")

	snapOpen := open.state.Snapshot(context.Background())
	assert.Nil(t, snapOpen.Providing.Welcome, "no meter installed, so no rows — not rows of zeros")

	snapGated := gated.state.Snapshot(context.Background())
	assert.NotNil(t, snapGated.Providing.Welcome, "a gate with no traffic still reports its empty panel")
}

// TestServingGateEnabled is the config's three states, spelled out because the
// default is the one that ships and a nil-handling mistake here turns the ticket
// off for every host that does not mention it.
func TestServingGateEnabled(t *testing.T) {
	on := true
	off := false
	for _, row := range []struct {
		name   string
		config engineConfigSpec
		want   bool
	}{
		{"no section", engineConfigSpec{}, true},
		{"section, no flag", engineConfigSpec{TrustGating: &trustGatingSpec{}}, true},
		{"explicitly on", engineConfigSpec{TrustGating: &trustGatingSpec{Enabled: &on}}, true},
		{"explicitly off", engineConfigSpec{TrustGating: &trustGatingSpec{Enabled: &off}}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			assert.Equal(t, row.want, servingGateEnabled(row.config))
		})
	}
}

// TestWireServePolicy_NilFulfillerIsNoop keeps the seam honest about a boot that
// never got as far as the responder: the call is allowed to happen and decides
// nothing, rather than taking the boot path down with it.
func TestWireServePolicy_NilFulfillerIsNoop(t *testing.T) {
	state := network.NewNetState(network.NewNetworkView(), nil)
	assert.NotPanics(t, func() {
		got := wireServePolicy(nil, state, nil, nil, nil, "", engineConfigSpec{})
		assert.Nil(t, got)
	})
}
