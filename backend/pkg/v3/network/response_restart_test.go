package network_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type restoredRelay struct {
	relay network.Relay
	feed  chan network.Note
}

func newRestoredRelay(id string) *restoredRelay {
	return &restoredRelay{
		relay: network.Relay{ID: id, Addresses: []network.Address{{Transport: network.TransportWSS, Addr: id}}, Type: network.RelayOutbox},
		feed:  make(chan network.Note, 2),
	}
}
func (r *restoredRelay) Endpoint() network.Endpoint {
	return network.Endpoint{Relay: r.relay, Address: r.relay.Addresses[0]}
}
func (*restoredRelay) Healthy() bool                                { return true }
func (*restoredRelay) Close() error                                 { return nil }
func (*restoredRelay) Query(network.Filter) ([]network.Note, error) { return nil, nil }
func (*restoredRelay) Publish(network.Note) error                   { return nil }
func (r *restoredRelay) Subscribe(network.Filter) (<-chan network.Note, func(), error) {
	return r.feed, func() {}, nil
}

type restoredDialer struct{ relay *restoredRelay }

func (*restoredDialer) Transport() network.Transport { return network.TransportWSS }
func (d *restoredDialer) Dial(network.Address) (network.Conn, error) {
	return d.relay, nil
}

func TestResponseRestorationReattachesMatchingHave(t *testing.T) {
	ctx := context.Background()
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	contact := social.Contact{Node: social.NewNode("fulfiller", "")}
	want := network.WantList{Handle: "want-restored", RefEvents: []string{"root-1"}, Kinds: []int{network.KindComment}}.ToNote(contact)
	require.NoError(t, store.RecordResponse(ctx, network.ResponseJournalRow{
		Handle: "want-restored", RelayID: "accepted", Kind: network.KindWantList, Content: want.Content, AcceptedAt: 10,
	}))

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	relay := newRestoredRelay("accepted")
	view.SetRelayList("accepted", []network.Relay{relay.relay})
	manager := network.NewConnectionManager(network.NewRendezvous(view, "viewer", nil), view)
	manager.RegisterDialer(&restoredDialer{relay: relay})
	var answers atomic.Int32
	manager.SetResponseHandler(func(network.Note) { answers.Add(1) })
	manager.SetResponseJournal(store)

	assert.Equal(t, 1, manager.ResponseListenerCount())
	status, found := manager.ResponseStatus("want-restored")
	require.True(t, found)
	assert.Equal(t, []string{"accepted"}, status.Accepted)
	assert.Equal(t, []string{"accepted"}, status.Listening)
	relay.feed <- network.Have{Request: "want-restored", IDs: []string{"missing-comment"}}.ToNote(contact)
	require.Eventually(t, func() bool { return answers.Load() == 1 }, time.Second, time.Millisecond)

	manager.CompleteResponse("want-restored")
	rows, err := store.ListResponses(ctx)
	require.NoError(t, err)
	assert.Empty(t, rows)
	manager.DisconnectAll()
}
