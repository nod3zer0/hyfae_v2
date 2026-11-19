package rendezvous_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func routeTableSetup(t *testing.T) (*rendezvous.RouteTable, *network.NetworkView, *sqlstore.SQLStore) {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })

	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	self := "self-pubkey"
	return rendezvous.NewRouteTable(view, store.NodeRelayLists(), store.Relay(), self), view, store
}

func TestRouteTable_MergesPinsPeerListsAndTopicSignals(t *testing.T) {
	table, view, store := routeTableSetup(t)

	require.NoError(t, store.Relay().Upsert(context.Background(), repository.RelayConfig{
		URL:          "wss://pin.example",
		RelayType:    network.RelayOutbox,
		UserDisabled: false,
	}))
	require.NoError(t, store.NodeRelayLists().ReplaceAll(context.Background(), "peer", []repository.AdvertisedRelay{
		{RelayID: "wss://peer.example", Role: repository.RelayListRoleOutbox},
	}, 100))
	view.SetDiscoveredRelays("go", []network.Relay{
		{ID: "wss://topic.example", Type: network.RelayTemp},
	})

	routes, err := table.Routes(context.Background())
	require.NoError(t, err)

	byID := map[string]rendezvous.Route{}
	for _, route := range routes {
		byID[route.RelayID] = route
	}
	require.Contains(t, byID, "wss://pin.example")
	assert.Equal(t, rendezvous.RouteSourcePin, byID["wss://pin.example"].Source)
	assert.Equal(t, network.RelayOutbox, byID["wss://pin.example"].Role)

	require.Contains(t, byID, "wss://peer.example")
	assert.Equal(t, "peer", byID["wss://peer.example"].Peer)
	assert.Equal(t, rendezvous.RouteSourcePeerList, byID["wss://peer.example"].Source)
	assert.Equal(t, network.RelayOutbox, byID["wss://peer.example"].Role)

	require.Contains(t, byID, "wss://topic.example")
	assert.Equal(t, rendezvous.RouteSourceTopic, byID["wss://topic.example"].Source)
	assert.True(t, byID["wss://topic.example"].Temporary)
}

func TestRouteTable_BlocksRelayAcrossSources(t *testing.T) {
	table, _, store := routeTableSetup(t)
	ctx := context.Background()

	require.NoError(t, store.Relay().Upsert(ctx, repository.RelayConfig{
		URL:       "wss://blocked.example",
		RelayType: network.RelayOutbox,
	}))
	require.NoError(t, store.NodeRelayLists().ReplaceAll(ctx, "peer", []repository.AdvertisedRelay{
		{RelayID: "wss://blocked.example", Role: repository.RelayListRoleBoth},
	}, 100))

	routes, err := table.Routes(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, routes)

	require.NoError(t, table.Block(ctx, "wss://blocked.example"))
	routes, err = table.Routes(ctx)
	require.NoError(t, err)
	assert.Empty(t, routes)

	require.NoError(t, table.Unblock(ctx, "wss://blocked.example"))
	routes, err = table.Routes(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, routes)
}

func TestRouteTable_PeerRoutesFiltersByPeer(t *testing.T) {
	table, _, store := routeTableSetup(t)
	ctx := context.Background()

	require.NoError(t, store.NodeRelayLists().ReplaceAll(ctx, "alice", []repository.AdvertisedRelay{
		{RelayID: "wss://alice.example", Role: repository.RelayListRoleOutbox},
	}, 100))
	require.NoError(t, store.NodeRelayLists().ReplaceAll(ctx, "bob", []repository.AdvertisedRelay{
		{RelayID: "wss://bob.example", Role: repository.RelayListRoleOutbox},
	}, 100))

	alice, err := table.PeerRoutes(ctx, "alice")
	require.NoError(t, err)
	require.Len(t, alice, 1)
	assert.Equal(t, "wss://alice.example", alice[0].RelayID)
}
