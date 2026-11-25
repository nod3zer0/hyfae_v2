package topic_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	topic "nod3zer0/hyfae-v2/backend/pkg/v3/modules/topic"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// recordingNet wraps FakeNetwork with a capture of everything published,
// so a test can assert on the exact events that reached the wire.
type recordingNet struct {
	*enginetest.FakeNetwork
	mu   sync.Mutex
	seen []nostr.Event
}

func (r *recordingNet) Publish(ctx context.Context, evt nostr.Event) error {
	r.mu.Lock()
	r.seen = append(r.seen, evt)
	r.mu.Unlock()
	return r.FakeNetwork.Publish(ctx, evt)
}

func (r *recordingNet) ofKind(kind int) []nostr.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []nostr.Event
	for _, e := range r.seen {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// topichost is the relayhost pseudo-module the way the FFI composition
// root registers it: it owns this client's NetworkView and
// ConnectionManager, which the topic module resolves at Provision.
type topichost struct {
	view *network.NetworkView
	conn *network.ConnectionManager
}

func (h *topichost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *topichost) View() *network.NetworkView       { return h.view }
func (h *topichost) Conn() *network.ConnectionManager { return h.conn }

// fakeDialer satisfies network.Dialer without doing real I/O (the same
// shape relay_test uses).
type fakeDialer struct{ transport network.Transport }

func (f *fakeDialer) Transport() network.Transport { return f.transport }

type fakeConn struct{ ep network.Endpoint }

func (f *fakeConn) Endpoint() network.Endpoint                   { return f.ep }
func (f *fakeConn) Healthy() bool                                { return true }
func (f *fakeConn) Publish(network.Note) error                   { return nil }
func (f *fakeConn) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (f *fakeConn) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	ch := make(chan network.Note)
	return ch, func() { close(ch) }, nil
}
func (f *fakeConn) Close() error { return nil }

func (f *fakeDialer) Dial(addr network.Address) (network.Conn, error) {
	return &fakeConn{ep: network.Endpoint{Relay: network.Relay{ID: addr.Addr, Addresses: []network.Address{addr}}, Address: addr}}, nil
}

// user bundles one identity's engine, store and network handles. The
// rating module rides along only so tests can set trust the way the real
// system does — over the wire, through the same module that owns it.
type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
	view   *network.NetworkView
	conn   *network.ConnectionManager
}

// userNet is what newUser needs from its network: engine registration
// (FakeNetwork's) plus the capture (recordingNet's). failingPublishNet
// satisfies both while overriding the publish.
type userNet interface {
	Register(*engine.Engine)
	ofKind(int) []nostr.Event
	Publish(context.Context, nostr.Event) error
}

func newUser(t *testing.T, net userNet) *user {
	t.Helper()
	id, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	conn.RegisterDialer(&fakeDialer{transport: network.TransportWSS})

	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&topichost{view: view, conn: conn}).HyfaeModule(),
		"topic":     (&topic.Topic{}).HyfaeModule(),
		"rating":    (&rating.Rating{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, engine: e, view: view, conn: conn}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, mod, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	require.NoError(t, err)
	out, err := u.engine.Handle(context.Background(), mod, op, payload)
	require.NoError(t, err)
	if resp != nil {
		require.NoError(t, json.Unmarshal(out, resp))
	}
}

// trustIn sets u's trust in person under tag, over the rating module's
// own wire op.
func trustIn(t *testing.T, u *user, tag, person string, score float64) {
	t.Helper()
	u.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: tag, Person: person, Score: score}, nil)
}

// TestTopic_SignalPutsKind30002OnTheWire proves the publish half: issuing
// a signal signs and publishes a parameterized-replaceable kind:30002
// event whose payload is exactly the (relay, tag) pair — a relay-address
// tag plus a t tag, with the tag as the d coordinate so a re-issue
// replaces rather than appends.
func TestTopic_SignalPutsKind30002OnTheWire(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	var resp topic.SignalResponse
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: " Mycology ", Relay: "wss://topic.example"}, &resp)

	assert.Equal(t, "mycology", resp.Tag, "the tag should come back normalized")
	assert.Equal(t, []string{"wss://topic.example"}, resp.Relays)
	assert.True(t, resp.Published)

	events := net.ofKind(topic.KindSignal)
	require.Len(t, events, 1, "exactly one kind:30002 event should have reached the wire")
	evt := events[0]
	assert.Equal(t, alice.pubkey(), evt.PubKey, "the signal must be signed by the signaler's identity")
	d := evt.Tags.Find("d")
	require.Len(t, d, 2, "the tag must ride as the parameterized-replaceable d coordinate")
	assert.Equal(t, "mycology", d[1])
	tt := evt.Tags.Find("t")
	require.Len(t, tt, 2)
	assert.Equal(t, "mycology", tt[1])
	r := evt.Tags.Find("r")
	require.Len(t, r, 2, "the relay address must ride as an r tag")
	assert.Equal(t, "wss://topic.example", r[1])
}

// TestTopic_TrustedSignalBecomesACandidateAndConnects proves the
// discovery half: a trusted peer's signal makes the relay a per-tag
// candidate weighted by the reader's own trust in the signaler, adopts it
// as a discovered relay, and actually connects to it.
func TestTopic_TrustedSignalBecomesACandidateAndConnects(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.8)
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)

	require.Len(t, resp.Candidates, 1)
	assert.Equal(t, "wss://topic.example", resp.Candidates[0].Relay)
	// trustIn stores {r:2.4, w:0} at OverrideMass 4; the weight is
	// that directional opinion's projection P = 3.4/4.4 = 17/22.
	assert.InDelta(t, wot.FromLean(0.8, wot.OverrideMass).P(), resp.Candidates[0].Weight, 1e-9,
		"the weight is the reader's own trust in the signaler, not a count")
	assert.Equal(t, []string{alice.pubkey()}, resp.Candidates[0].Signalers)

	// Adopted for the tag (ticket 20's routing reads this surface) and
	// actually connected — a relay the reader wasn't previously using.
	adopted := bob.view.DiscoveredRelaysByTag("mycology", 10)
	require.Len(t, adopted, 1)
	assert.Equal(t, "wss://topic.example", adopted[0].ID)
	assert.Contains(t, bob.conn.ConnectedRelayIDs(), "wss://topic.example")
}

// TestTopic_StrangersSignalHasNoEffect: no trust in the signaler means
// no weight, and no weight means no candidate, no adoption, no
// connection — an unweighted count is never consulted.
func TestTopic_StrangersSignalHasNoEffect(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	assert.Empty(t, resp.Candidates)
	assert.Empty(t, bob.view.DiscoveredRelaysByTag("mycology", 10))
	assert.NotContains(t, bob.conn.ConnectedRelayIDs(), "wss://topic.example")
}

// TestTopic_ConflictingSignalsResolveByTrust: two trusted friends
// signalling different relays for the same tag both become candidates,
// ranked by how much the reader trusts each — the reader's own
// relationships, not a global vote.
func TestTopic_ConflictingSignalsResolveByTrust(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.9)
	// Carol's former 0.5 fixture now means abstention and writes no trust
	// position at all. A mildly positive 0.6 keeps two actual candidates,
	// preserving this test's trust-ordering purpose under the new contract.
	trustIn(t, bob, "mycology", carol.pubkey(), 0.6)
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://alice-pick.example"}, nil)
	carol.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://carol-pick.example"}, nil)

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology", Max: 2}, &resp)

	require.Len(t, resp.Candidates, 2)
	assert.Equal(t, "wss://alice-pick.example", resp.Candidates[0].Relay)
	assert.InDelta(t, wot.FromLean(0.9, wot.OverrideMass).P(), resp.Candidates[0].Weight, 1e-9)
	assert.Equal(t, "wss://carol-pick.example", resp.Candidates[1].Relay)
	assert.InDelta(t, wot.FromLean(0.6, wot.OverrideMass).P(), resp.Candidates[1].Weight, 1e-9)
}

// TestTopic_RevokedTrustRemovesTheCandidate proves the weight is
// recomputed from the trust graph on each read: a signal that was
// adopted while its signaler was trusted stops counting the moment that
// trust is revoked — a stale signal carries no weight.
func TestTopic_RevokedTrustRemovesTheCandidate(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.8)
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	require.Len(t, resp.Candidates, 1)

	trustIn(t, bob, "mycology", alice.pubkey(), 0)

	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	assert.Empty(t, resp.Candidates, "a signal from a since-untrusted signaler must stop counting")
	assert.Empty(t, bob.view.DiscoveredRelaysByTag("mycology", 10))
}

// TestTopic_RetractionByReIssueDropsTheRelay: signaling is an ongoing
// statement — republishing the (signaler, tag) edition without a relay
// retracts it, and readers stop offering it as a candidate.
func TestTopic_RetractionByReIssueDropsTheRelay(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.8)
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)

	var retracted topic.RetractResponse
	alice.handle(t, "topic", "retract", topic.RetractRequest{Tag: "mycology", Relay: "wss://topic.example"}, &retracted)
	assert.Empty(t, retracted.Relays)
	assert.True(t, retracted.Published)

	// The retraction is itself a kind:30002 edition — the same coordinate,
	// an empty relay set.
	events := net.ofKind(topic.KindSignal)
	require.Len(t, events, 2)
	assert.Nil(t, events[1].Tags.Find("r"), "the retracting edition carries no r tags")

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	assert.Empty(t, resp.Candidates)
	assert.Empty(t, bob.view.DiscoveredRelaysByTag("mycology", 10))
}

// TestTopic_OlderSignalDoesNotReplaceNewer: kind:30002 is
// parameterized-replaceable, so a stale edition arriving after a newer
// one must not clobber it — delivery order cannot resurrect a retracted
// relay.
func TestTopic_OlderSignalDoesNotReplaceNewer(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.8)
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://new.example"}, nil)

	stale := nostr.Event{
		PubKey:    alice.pubkey(),
		Kind:      topic.KindSignal,
		CreatedAt: nostr.Timestamp(time.Now().Unix() - 10),
		Tags:      nostr.Tags{{"d", "mycology"}, {"t", "mycology"}, {"r", "wss://old.example"}},
	}
	require.NoError(t, alice.id.Signer.Sign(&stale))
	bob.engine.DeliverEvent(&stale)

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	require.Len(t, resp.Candidates, 1)
	assert.Equal(t, "wss://new.example", resp.Candidates[0].Relay)
}

// TestTopic_SelfSignalCarriesImplicitTrust: the reader's own signal
// needs no trust edge — you always trust yourself.
func TestTopic_SelfSignalCarriesImplicitTrust(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	bob := newUser(t, net)

	bob.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://own.example"}, nil)

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	require.Len(t, resp.Candidates, 1)
	assert.Equal(t, "wss://own.example", resp.Candidates[0].Relay)
	assert.InDelta(t, 1.0, resp.Candidates[0].Weight, 1e-9)
}

// TestTopic_MalformedSignalIsIgnored: a kind:30002 event missing either
// half of the spec's payload pair — the d coordinate or the t tag — is
// not a topic signal; it must change nothing and crash nothing.
func TestTopic_MalformedSignalIsIgnored(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.8)

	for name, tags := range map[string]nostr.Tags{
		"no d coordinate":    {{"r", "wss://topic.example"}},
		"no t tag":           {{"d", "mycology"}, {"r", "wss://topic.example"}},
		"t disagrees with d": {{"d", "mycology"}, {"t", "other"}, {"r", "wss://topic.example"}},
	} {
		malformed := nostr.Event{
			PubKey:    alice.pubkey(),
			Kind:      topic.KindSignal,
			CreatedAt: nostr.Now(),
			Tags:      tags,
		}
		require.NoError(t, alice.id.Signer.Sign(&malformed), name)
		bob.engine.DeliverEvent(&malformed)
	}

	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	assert.Empty(t, resp.Candidates)
}

// TestTopic_MissingFieldsAreRejected: the ops validate their inputs.
func TestTopic_MissingFieldsAreRejected(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	for name, req := range map[string]topic.SignalRequest{
		"no tag":         {Tag: "", Relay: "wss://topic.example"},
		"whitespace tag": {Tag: "   ", Relay: "wss://topic.example"},
		"no relay":       {Tag: "mycology", Relay: ""},
		"whitespace":     {Tag: "mycology", Relay: "  "},
	} {
		payload, err := json.Marshal(req)
		require.NoError(t, err)
		_, err = alice.engine.Handle(context.Background(), "topic", "signal", payload)
		assert.Error(t, err, "%s should be rejected", name)
	}
}

// TestTopic_SignalAdoptsImmediately proves the composition ticket 20's
// routing depends on: a signal is in the discovered-relay surface the
// moment handleSignal returns — no candidates call needed in between —
// so a feed query issued right after a signal routes to the signalled
// relay.
func TestTopic_SignalAdoptsImmediately(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)

	adopted := alice.view.DiscoveredRelaysByTag("mycology", 10)
	require.Len(t, adopted, 1, "signal must adopt into the discovered surface immediately")
	assert.Equal(t, "wss://topic.example", adopted[0].ID)
}

// TestTopic_RetractClearsTheAdoptedSurface is the flip side: a retraction
// that empties the edition must clear the discovered surface, not leave
// a stale relay there for ticket 20's routing to keep consulting.
func TestTopic_RetractClearsTheAdoptedSurface(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)
	require.Len(t, alice.view.DiscoveredRelaysByTag("mycology", 10), 1)

	alice.handle(t, "topic", "retract", topic.RetractRequest{Tag: "mycology", Relay: "wss://topic.example"}, nil)

	assert.Empty(t, alice.view.DiscoveredRelaysByTag("mycology", 10),
		"retracting the last relay must clear the discovered surface")
}

// TestTopic_UserDisabledRelayNeverAdopts pins the verdict rule: a
// relay the user turned off stays off even when a trusted peer
// signals it — adoptFor used to Connect every candidate ungated (and
// ConnectionManager.Connect does not filter disabled), so any peer's
// topic signal re-dialed what the user disabled, silently defeating
// the off-verdict. The disabled candidate is now dropped before
// registration and dialing.
func TestTopic_UserDisabledRelayNeverAdopts(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Bob turns the relay off before any signal mentions it.
	bob.view.SetUserDisabled("wss://spurned.example", true)

	trustIn(t, bob, "mycology", alice.pubkey(), 0.8)
	alice.handle(t, "topic", "signal", topic.SignalRequest{Tag: "mycology", Relay: "wss://spurned.example"}, nil)

	// The signal still counts as a candidate (the reader may want to
	// SEE what peers endorse) but never adopts, never dials.
	var resp topic.CandidatesResponse
	bob.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	require.Len(t, resp.Candidates, 1)

	assert.Empty(t, bob.view.DiscoveredRelaysByTag("mycology", 10),
		"a user-disabled relay must not adopt, even fully trusted")
	assert.NotContains(t, bob.conn.ConnectedRelayIDs(), "wss://spurned.example",
		"a user-disabled relay must not be re-dialed by a peer's signal")
}

// failingPublishNet fails every Publish, standing in for a relay
// outage at signal time. Embeds recordingNet (newUser's parameter
// type) but overrides the publish.
type failingPublishNet struct {
	*recordingNet
}

func (f *failingPublishNet) Publish(context.Context, nostr.Event) error {
	return errors.New("publish outage")
}

// TestTopic_FailedPublishLeavesPreviousEditionAuthoritative pins the
// commit-after-publish rule: publishEdition used to write the mutated
// relay set into the in-memory index BEFORE signing, so a sign or
// publish failure left memory claiming an edition that never went out
// (a failed retract still signalled the relay locally; a failed signal
// claimed a relay nobody ever saw). Now the index mutates only after a
// successful sign-and-publish; a failure leaves the previous edition
// authoritative.
func TestTopic_FailedPublishLeavesPreviousEditionAuthoritative(t *testing.T) {
	net := &failingPublishNet{recordingNet: &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}}
	alice := newUser(t, net)

	// Signal one relay, mutating the empty edition to {a}. The publish
	// failure surfaces as Published=false, not an error (the local
	// half still succeeded — the module's own documented contract).
	payload, err := json.Marshal(topic.SignalRequest{Tag: "mycology", Relay: "wss://a.example"})
	require.NoError(t, err)
	out, err := alice.engine.Handle(context.Background(), "topic", "signal", payload)
	require.NoError(t, err)
	var sigResp topic.SignalResponse
	require.NoError(t, json.Unmarshal(out, &sigResp))
	assert.False(t, sigResp.Published, "the publish outage must surface as published=false")

	// The in-memory index still holds the pre-signal (empty) edition:
	// the failed signal claimed nothing. Alice's own candidates read is
	// the window onto her index (self-signals carry implicit full
	// trust, so a leaked {a} would surface as a candidate — and would
	// also adopt, dialing a relay her peers never saw).
	var resp topic.CandidatesResponse
	alice.handle(t, "topic", "candidates", topic.CandidatesRequest{Tag: "mycology"}, &resp)
	assert.Empty(t, resp.Candidates,
		"a failed publish must not leak its edition into the in-memory index")

	// And the leak's downstream half: nothing adopted, nothing dialed.
	assert.Empty(t, alice.view.DiscoveredRelaysByTag("mycology", 10))
	assert.NotContains(t, alice.conn.ConnectedRelayIDs(), "wss://a.example")
}
