package network

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type responseTestRelay struct {
	mu       sync.Mutex
	relay    Relay
	reject   bool
	channels []chan Note
	queries  []Filter
	closes   int
}

func newResponseTestRelay(id string) *responseTestRelay {
	return &responseTestRelay{relay: Relay{ID: id, Addresses: []Address{{Transport: TransportWSS, Addr: id}}}}
}
func (r *responseTestRelay) Endpoint() Endpoint {
	return Endpoint{Relay: r.relay, Address: r.relay.Addresses[0]}
}
func (r *responseTestRelay) Healthy() bool { return true }
func (r *responseTestRelay) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closes++
	return nil
}
func (r *responseTestRelay) Query(Filter) ([]Note, error) { return nil, nil }
func (r *responseTestRelay) Publish(Note) error {
	if r.reject {
		return fmt.Errorf("want rejected by relay")
	}
	return nil
}
func (r *responseTestRelay) Subscribe(f Filter) (<-chan Note, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := make(chan Note, 4)
	r.channels = append(r.channels, ch)
	r.queries = append(r.queries, f)
	return ch, func() {
		r.mu.Lock()
		r.closes++
		r.mu.Unlock()
		// Do not close this channel directly: ConnectionManager's stream teardown
		// owns the merged listener close, and this fixture must tolerate expiry.
	}, nil
}
func (r *responseTestRelay) send(note Note) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ch := range r.channels {
		ch <- note
	}
}
func (r *responseTestRelay) subscriptions() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.channels)
}

func TestResponseLeaseTracksAcceptedRelayMultiplexesAndExpires(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetRelayList("viewer", []Relay{homeRelay("relay-a"), homeRelay("relay-b")})
	a, b := newResponseTestRelay("relay-a"), newResponseTestRelay("relay-b")
	a.reject = true
	cm := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	cm.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"relay-a": a, "relay-b": b}})
	cm.responses.idle = 15 * time.Millisecond
	contact := social.Contact{Node: social.NewNode("fulfiller", "")}
	want := WantList{Handle: "want-1", Authors: []string{"author"}}.ToNote(contact)
	require.NoError(t, cm.Publish(want))

	other := homeRelay("relay-b").AsEndpoint()
	otherWant := WantList{Handle: "want-2", Authors: []string{"author"}}.ToNote(contact)
	require.NoError(t, cm.prepareResponse(otherWant, otherWant.DTag, []Endpoint{other}))
	cm.markResponseAccepted(otherWant, "relay-b")
	require.Len(t, cm.responses.sessions, 1, "unaccepted relay A lost its planned listener")
	assert.Equal(t, 1, b.subscriptions(), "both outstanding handles share one listener on accepted relay B")
	assert.Contains(t, cm.responses.sessions["relay-b"].requests, "want-1")
	assert.Contains(t, cm.responses.sessions["relay-b"].requests, "want-2")

	var responses sync.Map
	cm.SetResponseHandler(func(n Note) { responses.Store(n.Kind, true) })
	b.send(Have{Request: "nobody", IDs: []string{"irrelevant"}}.ToNote(contact))
	b.send(Have{Request: "want-1", IDs: []string{"content-id"}}.ToNote(contact))
	require.Eventually(t, func() bool { _, ok := responses.Load(KindHave); return ok }, time.Second, time.Millisecond)

	cm.CompleteResponse("want-1")
	assert.NotContains(t, cm.responses.sessions["relay-b"].requests, "want-1")
	assert.Contains(t, cm.responses.sessions["relay-b"].requests, "want-2",
		"one completed handle must not cancel its neighbours")
	cm.CompleteResponse("want-2")
	require.Eventually(t, func() bool {
		cm.responses.mu.Lock()
		defer cm.responses.mu.Unlock()
		return len(cm.responses.sessions) == 0
	}, time.Second, time.Millisecond, "completion and quiet period close the response lease")
	cm.DisconnectAll()
}

func TestResponseLeaseMatchesSubscriptionAckBySubject(t *testing.T) {
	view := NewNetworkView()
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	relay := newResponseTestRelay("forwarder")
	manager.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"forwarder": relay}})
	contact := social.Contact{Node: social.NewNode("viewer", "")}
	want := WantList{Handle: "person-scope", Kinds: []int{KindPostNotice}, Authors: []string{"pk-alice"}}.ToNote(contact)
	require.NoError(t, manager.prepareResponse(want, "person-scope", []Endpoint{relay.Endpoint()}))

	backfill := NewBackfill(manager, NewNoteStore(4), NewNoteStore(4), contact, NewDeliveryQueueFunc(func(Note) error { return nil }))
	defer backfill.Stop()
	var accepted atomic.Int32
	backfill.SetNoticeAckSink(func(NoticeSubject, string, time.Time) { accepted.Add(1) })
	for _, ack := range []SubscriptionAck{
		{From: "claimed", SubjectType: ClaimSubjectAuthor, SubjectID: "someone-else", Subscriber: "viewer"},
		{From: "honest", SubjectType: ClaimSubjectAuthor, SubjectID: "pk-alice", Subscriber: "someone-else"},
		{From: "honest", SubjectType: ClaimSubjectAuthor, SubjectID: "pk-alice", Subscriber: "viewer"},
	} {
		relay.send(ack.ToNote(contact))
	}
	require.Eventually(t, func() bool { return accepted.Load() == 1 }, time.Second, time.Millisecond)
	manager.DisconnectAll()
}

func TestResponseLeaseAppliesExactIDContentFilter(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	relay := newResponseTestRelay("origin")
	ep := relay.Endpoint()
	cm := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	cm.RegisterDialer(&responseDialer{relays: map[string]*responseTestRelay{"origin": relay}})

	request := FetchRequest{Handle: "fetch-1", IDs: []string{"wanted-id"}}.ToNote(social.Contact{Node: social.NewNode("viewer", "")})
	require.NoError(t, cm.prepareResponse(request, "fetch-1", []Endpoint{ep}))
	require.Len(t, relay.channels, 2, "coordination and exact-content filters are separate without a second dial")
	assert.Equal(t, []string{"wanted-id"}, relay.queries[1].IDs)
	cm.DisconnectAll()
}

type responseDialer struct{ relays map[string]*responseTestRelay }

func (d *responseDialer) Transport() Transport { return TransportWSS }
func (d *responseDialer) Dial(addr Address) (Conn, error) {
	relay := d.relays[addr.Addr]
	if relay == nil {
		return nil, fmt.Errorf("unknown response test relay: %s", addr.Addr)
	}
	return relay, nil
}

func (r Relay) AsEndpoint() Endpoint { return r.endpoint() }

// endpoint returns the first usable transport without relying on an API query.
func (r Relay) endpoint() Endpoint {
	return Endpoint{Relay: r, Address: r.Addresses[0]}
}
