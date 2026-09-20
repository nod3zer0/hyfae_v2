package relay_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// relayhost is the pseudo-module the FFI root registers: it owns the
// NetworkView and ConnectionManager built by the composition root; the
// relay module resolves it as a sibling at Provision.
type relayhost struct {
	view *network.NetworkView
	conn *network.ConnectionManager
}

func (h *relayhost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *relayhost) View() *network.NetworkView       { return h.view }
func (h *relayhost) Conn() *network.ConnectionManager { return h.conn }

// fakeDialer satisfies network.Dialer without doing real I/O.
type fakeDialer struct{ transport network.Transport }

func (f *fakeDialer) Transport() network.Transport { return f.transport }

type fakeConn struct{ ep network.Endpoint }

func (f *fakeConn) Endpoint() network.Endpoint                   { return f.ep }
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

func newSetup(t *testing.T) (*relayhost, *engine.Engine) {
	t.Helper()
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&fakeDialer{transport: network.TransportWSS})

	host := &relayhost{view: view, conn: conn}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"relay":     (&relay.Relay{}).HyfaeModule(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return host, e
}

// newSetupWithStore is newSetup plus a real SQL store wired through the
// engine — the persistence path (ticket 34) needs a live
// repository.Store, and the engine gets the same one a restart would
// reopen if the DSN pointed at a file rather than :memory:.
func newSetupWithStore(t *testing.T, dsn string) (*relayhost, *engine.Engine, *sqlstore.SQLStore) {
	t.Helper()
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&fakeDialer{transport: network.TransportWSS})

	store, err := sqlstore.NewStore(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	host := &relayhost{view: view, conn: conn}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"relay":     (&relay.Relay{}).HyfaeModule(),
	},
		engine.WithStore(store),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return host, e, store
}

func invoke(t *testing.T, e *engine.Engine, moduleID, operation string, req any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	resp, err := e.Handle(context.Background(), moduleID, operation, raw)
	require.NoError(t, err)
	return resp
}

type listResponse struct {
	Items []struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
	} `json:"items"`
}

func TestListEmptyWhenNothingConnected(t *testing.T) {
	_, e := newSetup(t)
	resp := invoke(t, e, "relay", "list", map[string]any{})
	var out listResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Empty(t, out.Items)
}

func TestAddPinsAndConnects(t *testing.T) {
	host, e := newSetup(t)
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://relay.example"})

	pinned := host.view.PinnedRelays()
	require.Len(t, pinned, 1)
	assert.Equal(t, "wss://relay.example", pinned[0].ID)
	assert.Equal(t, network.RelayUnknown, pinned[0].Type, `"general" maps to Unknown`)

	connected := host.conn.ConnectedRelayIDs()
	assert.Contains(t, connected, "wss://relay.example")

	resp := invoke(t, e, "relay", "list", map[string]any{})
	var out listResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	require.Len(t, out.Items, 1)
	assert.Equal(t, "wss://relay.example", out.Items[0].URL)
	assert.True(t, out.Items[0].IsCustom)
	assert.Equal(t, "general", out.Items[0].RelayType)
}

func TestAddRejectsEmptyURL(t *testing.T) {
	_, e := newSetup(t)
	raw, err := json.Marshal(map[string]any{"url": "   "})
	require.NoError(t, err)
	_, err = e.Handle(context.Background(), "relay", "add", raw)
	require.Error(t, err)
}

func TestRemoveUnpinsAndDisconnectsWhenNoLiveSubscription(t *testing.T) {
	host, e := newSetup(t)
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://a.example"})
	require.Contains(t, host.conn.ConnectedRelayIDs(), "wss://a.example")

	invoke(t, e, "relay", "remove", map[string]any{"url": "wss://a.example"})
	assert.Empty(t, host.view.PinnedRelays())
	assert.NotContains(t, host.conn.ConnectedRelayIDs(), "wss://a.example",
		"removal must be visible in relay.list immediately, not on the next convergence tick")
}

func TestSetTypeChangesTypeWithoutDisconnect(t *testing.T) {
	host, e := newSetup(t)
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://x.example"})
	require.Contains(t, host.conn.ConnectedRelayIDs(), "wss://x.example")

	invoke(t, e, "relay", "set_type", map[string]any{
		"url":       "wss://x.example",
		"relayType": "inbox",
	})

	rel, ok := host.view.RelayByID("wss://x.example")
	require.True(t, ok)
	assert.Equal(t, network.RelayInbox, rel.Type)

	// Connection survives the type flip.
	assert.Contains(t, host.conn.ConnectedRelayIDs(), "wss://x.example")

	pinned := host.view.PinnedRelays()
	require.Len(t, pinned, 1)
	assert.Equal(t, network.RelayInbox, pinned[0].Type, "pinned set tracks the new type")
}

func TestSetTypeErrorsOnUnknownRelay(t *testing.T) {
	_, e := newSetup(t)
	raw, err := json.Marshal(map[string]any{"url": "wss://nowhere", "relayType": "inbox"})
	require.NoError(t, err)
	_, err = e.Handle(context.Background(), "relay", "set_type", raw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown relay")
}

// The regression box from the ticket, driven through the module (not raw
// view calls): add via relay.add, then converge with no coverage interest —
// the pinned relay must stay.
func TestModuleAddPinsSurviveConvergence(t *testing.T) {
	host, e := newSetup(t)
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://pinned.example"})

	conv := network.NewConvergence(host.conn, host.view, "self", nil)
	conv.Tick(context.Background())
	assert.Contains(t, host.conn.ConnectedRelayIDs(), "wss://pinned.example")
}

// The ticket-34 regression: relays added through the module reappear
// after a full engine teardown + rebuild over the same store — the
// module-level stand-in for InitEngine → ShutdownEngine → InitEngine.
func TestPinnedRelaysSurviveRestart(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "restart.db")

	_, e, _ := newSetupWithStore(t, dsn)
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://keep.example", "relayType": "inbox"})
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://keep2.example"})
	// Also prove set_type is durable, not just add.
	invoke(t, e, "relay", "set_type", map[string]any{"url": "wss://keep2.example", "relayType": "outbox"})

	// "Restart": a brand-new view/conn/engine over the same on-disk store.
	host2, e2, _ := newSetupWithStore(t, dsn)

	pinned := host2.view.PinnedRelays()
	require.Len(t, pinned, 2, "both persisted pins restored into the fresh view")
	assert.Equal(t, "wss://keep.example", pinned[0].ID)
	assert.Equal(t, network.RelayInbox, pinned[0].Type)
	assert.Equal(t, "wss://keep2.example", pinned[1].ID)
	assert.Equal(t, network.RelayOutbox, pinned[1].Type)

	resp := invoke(t, e2, "relay", "list", map[string]any{})
	var out listResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	require.Len(t, out.Items, 2)
	assert.Equal(t, "wss://keep.example", out.Items[0].URL)
	assert.True(t, out.Items[0].IsCustom)
	assert.Equal(t, "inbox", out.Items[0].RelayType)
	assert.Equal(t, "outbox", out.Items[1].RelayType)

	// And a removal is just as durable in the other direction.
	invoke(t, e2, "relay", "remove", map[string]any{"url": "wss://keep.example"})
	_, e3, _ := newSetupWithStore(t, dsn)
	assert.Len(t, host2.view.PinnedRelays(), 1, "post-restart removal unpinned only in its own view")
	resp3 := invoke(t, e3, "relay", "list", map[string]any{})
	var out3 listResponse
	require.NoError(t, json.Unmarshal(resp3, &out3))
	require.Len(t, out3.Items, 1)
	assert.Equal(t, "wss://keep2.example", out3.Items[0].URL)
}

type listResponseFull struct {
	Items []struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
		Source    string `json:"source"`
		Disabled  bool   `json:"disabled"`
	} `json:"items"`
}

// TestSetEnabledPersistsAndRestoresAcrossRestart (lvp-finishing ticket 02):
// disabling a fallback relay is a durable verdict — it must be excluded
// from the fallback set after a restart, not just until one.
func TestSetEnabledPersistsAndRestoresAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	dsn := filepath.Join(dir, "relays.db")

	_, e1, _ := newSetupWithStore(t, dsn)
	// A pin and a disable in session one.
	invoke(t, e1, "relay", "add", map[string]string{"url": "wss://pinned.example"})
	// Disable one of the DefaultBootstrapRelays seeds.
	invoke(t, e1, "relay", "set_enabled", map[string]any{"url": network.DefaultBootstrapRelays[0].ID, "enabled": false})

	// Session two, same database: the verdict survives.
	host2, e2, _ := newSetupWithStore(t, dsn)

	// The pinned relay came back as a pin.
	resp := invoke(t, e2, "relay", "list", struct{}{})
	var list listResponseFull
	require.NoError(t, json.Unmarshal(resp, &list))
	sawPinned := false
	for _, it := range list.Items {
		if it.URL == "wss://pinned.example" && it.Source == relay.SourcePinned {
			sawPinned = true
		}
	}
	assert.True(t, sawPinned, "pin survived the restart: %+v", list.Items)

	// The disabled fallback is off the plan: rankEndpoints skips it, so
	// the manager's publish fallback must not dial it. Direct check on
	// the view the module restored into.
	assert.True(t, host2.view.IsUserDisabled(network.DefaultBootstrapRelays[0].ID),
		"the disabled verdict survived the restart into the view")
}

// TestSetEnabledRoundTripListsDisabledVerdicts: a disabled relay that is
// not connected still shows in the list, flagged, so the verdict is
// visible and reversible (lvp-finishing ticket 02).
func TestSetEnabledRoundTripListsDisabledVerdicts(t *testing.T) {
	_, e, _ := newSetupWithStore(t, filepath.Join(t.TempDir(), "relays.db"))
	invoke(t, e, "relay", "set_enabled", map[string]any{"url": "wss://never-connected.example", "enabled": false})

	resp := invoke(t, e, "relay", "list", struct{}{})
	var list listResponseFull
	require.NoError(t, json.Unmarshal(resp, &list))
	found := false
	for _, it := range list.Items {
		if it.URL == "wss://never-connected.example" && it.Disabled {
			found = true
		}
	}
	assert.True(t, found, "disabled verdict for an unconnected relay surfaced in the list: %+v", list.Items)

	// Re-enable: the row loses the flag and, being unpinned and
	// unconnected, leaves the list again.
	invoke(t, e, "relay", "set_enabled", map[string]any{"url": "wss://never-connected.example", "enabled": true})
	resp = invoke(t, e, "relay", "list", struct{}{})
	require.NoError(t, json.Unmarshal(resp, &list))
	for _, it := range list.Items {
		if it.URL == "wss://never-connected.example" {
			t.Fatalf("re-enabled, unpinned, unconnected relay still listed: %+v", it)
		}
	}
}
