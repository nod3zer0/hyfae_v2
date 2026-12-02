package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

type resolverQueryConn struct {
	*fakeFeedConn
	note network.Note
}

func (c *resolverQueryConn) Query(network.Filter) ([]network.Note, error) {
	return []network.Note{c.note}, nil
}

func TestRelayHostResolvePostIngestsBeforeReportingFound(t *testing.T) {
	author, err := identity.Generate()
	require.NoError(t, err)
	evt := nostr.Event{Kind: 1, Content: "persisted by resolver", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"t", "golang"}}}
	require.NoError(t, author.Signer.Sign(&evt))
	note := network.NoteFromEvent(evt)
	queryConn := &resolverQueryConn{fakeFeedConn: &fakeFeedConn{feed: make(chan network.Note)}, note: note}
	conn := &resolverDialer{conn: queryConn}

	var manager *network.ConnectionManager
	viewer, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	view.SetRelayList(evt.PubKey, []network.Relay{{ID: queryConn.Endpoint().Relay.ID,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://origin.invalid"}},
		Type:      network.RelayOutbox}})
	manager = network.NewConnectionManager(network.NewRendezvous(view, viewer.Signer.Pubkey(), nil), view)
	manager.RegisterDialer(conn)
	eng, err := engine.New(map[string]module.ModuleInfo{"post": (&post.Post{}).HyfaeModule()},
		engine.WithSigner(viewer.Signer), engine.WithStore(store), engine.WithPublisher(enginetest.NewRecordingNet()))
	require.NoError(t, err)
	install := replaceResolverGlobals(eng, store, view, manager)
	t.Cleanup(func() {
		restoreResolverGlobals(install)
		require.NoError(t, eng.Shutdown(context.Background()))
		require.NoError(t, store.Close())
	})

	found, ok, err := (relayHost{}).ResolvePost(context.Background(), evt.PubKey, evt.ID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, evt.ID, found.ID)
	assert.Equal(t, evt.PubKey, found.Author.Node.Pubkey)
	stored, err := store.Notes().Get(context.Background(), evt.ID)
	require.NoError(t, err, "found means readable local content, not raw relay response bytes")
	assert.Equal(t, "persisted by resolver", stored.Content)
}

func TestRelayHostResolvePostRejectsUnverifiableBytes(t *testing.T) {
	author, err := identity.Generate()
	require.NoError(t, err)
	evt := nostr.Event{Kind: 1, Content: "signed contents", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"t", "golang"}}}
	require.NoError(t, author.Signer.Sign(&evt))
	note := network.NoteFromEvent(evt)
	// Tamper with content after signing: there is no valid wire ID/signature.
	note.Raw = []byte(fmt.Sprintf(`{"id":%q,"pubkey":%q,"kind":1,"created_at":%d,"tags":[],"content":"tampered","sig":%q}`,
		evt.ID, evt.PubKey, evt.CreatedAt, evt.Sig))
	queryConn := &resolverQueryConn{fakeFeedConn: &fakeFeedConn{feed: make(chan network.Note)}, note: note}
	viewer, err := identity.Generate()
	require.NoError(t, err)
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	view.SetRelayList(evt.PubKey, []network.Relay{{ID: queryConn.Endpoint().Relay.ID,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://origin.invalid"}},
		Type:      network.RelayOutbox}})
	manager := network.NewConnectionManager(network.NewRendezvous(view, viewer.Signer.Pubkey(), nil), view)
	manager.RegisterDialer(&resolverDialer{conn: queryConn})
	eng, err := engine.New(map[string]module.ModuleInfo{"post": (&post.Post{}).HyfaeModule()},
		engine.WithSigner(viewer.Signer), engine.WithStore(store), engine.WithPublisher(enginetest.NewRecordingNet()))
	require.NoError(t, err)
	install := replaceResolverGlobals(eng, store, view, manager)
	t.Cleanup(func() {
		restoreResolverGlobals(install)
		require.NoError(t, eng.Shutdown(context.Background()))
		require.NoError(t, store.Close())
	})

	_, ok, err := (relayHost{}).ResolvePost(context.Background(), evt.PubKey, evt.ID)
	assert.False(t, ok)
	assert.Error(t, err, "invalid bytes are inconclusive, never definitive absence")
}

type resolverDialer struct{ conn *resolverQueryConn }

func (resolverDialer) Transport() network.Transport { return network.TransportWSS }
func (d *resolverDialer) Dial(network.Address) (network.Conn, error) {
	return d.conn, nil
}

type resolverGlobals struct {
	engine *engine.Engine
	store  *sqlstore.SQLStore
	view   *network.NetworkView
	conn   *network.ConnectionManager
	notes  *network.NoteStore
	watch  func(string)
}

func replaceResolverGlobals(e *engine.Engine, s *sqlstore.SQLStore, v *network.NetworkView, c *network.ConnectionManager) resolverGlobals {
	old := resolverGlobals{engine: eng, store: store, view: netView, conn: netConn, notes: netNotes, watch: netObserveServeRead}
	eng, store, netView, netConn = e, s, v, c
	netBackfill, netNotes, netObserveServeRead = nil, network.NewNoteStore(8), nil
	return old
}

func restoreResolverGlobals(old resolverGlobals) {
	eng, store, netView, netConn = old.engine, old.store, old.view, old.conn
	netNotes, netObserveServeRead = old.notes, old.watch
	netBackfill = nil
}
