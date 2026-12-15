package relay_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// relayhost is the pseudo-module the FFI root registers: it owns the
// NetworkView and ConnectionManager built by the composition root; the
// relay module resolves it as a sibling at Provision. failover is nil in
// setups that do not exercise the set_profile widening, which is exactly
// the optional-host posture the op's error branch covers.
type relayhost struct {
	view     *network.NetworkView
	conn     *network.ConnectionManager
	failover *network.Failover
	queue    *network.ServeQueue
}

func (h *relayhost) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "relayhost", New: func() module.Module { return h }}
}

func (h *relayhost) View() *network.NetworkView       { return h.view }
func (h *relayhost) Conn() *network.ConnectionManager { return h.conn }
func (h *relayhost) Failover() *network.Failover      { return h.failover }
func (h *relayhost) ServeQueue() *network.ServeQueue  { return h.queue }

// fakeDialer satisfies network.Dialer without doing real I/O.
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

// invokeErr is invoke for the cases where the op is EXPECTED to fail: it
// returns the handler's error instead of failing the test on it.
func invokeErr(t *testing.T, e *engine.Engine, moduleID, operation string, req any) (json.RawMessage, error) {
	t.Helper()
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	return e.Handle(context.Background(), moduleID, operation, raw)
}

type listResponse struct {
	Items []struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
	} `json:"items"`
}

// TestListShowsBootstrapSeedsWhenNothingConnected pins the fallback
// relay report (kind-0-profiles follow-up): the three bootstrap seeds
// always list, connected or not, because Publish, the cold-tag read
// and profile.fetch all fall back to them on an empty plan — a
// connected-only list would render the fallback invisible and its
// off-verdict undiscoverable. The pre-report assertion (empty on
// nothing connected) encoded the connected-only view, which the
// user's report overruled: "the settings page does not show the
// relays that are used as fallback and no option to turn them off."
// The empty list survives as the seeds-with-no-verdicts shape below.
func TestListShowsBootstrapSeedsWhenNothingConnected(t *testing.T) {
	_, e := newSetup(t)
	resp := invoke(t, e, "relay", "list", map[string]any{})
	var out listResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Len(t, out.Items, len(network.DefaultBootstrapRelays))
	for _, seed := range network.DefaultBootstrapRelays {
		assert.Contains(t, out.Items, struct {
			URL       string `json:"url"`
			IsCustom  bool   `json:"isCustom"`
			RelayType string `json:"relayType"`
		}{URL: seed.ID, IsCustom: false, RelayType: "general"})
	}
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
	// 1 pinned + the 3 always-listed bootstrap seeds.
	require.Len(t, out.Items, 1+len(network.DefaultBootstrapRelays))
	var pinnedItem *struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
	}
	for i := range out.Items {
		if out.Items[i].URL == "wss://relay.example" {
			pinnedItem = &out.Items[i]
		}
	}
	require.NotNil(t, pinnedItem, "the pinned relay must still list")
	assert.True(t, pinnedItem.IsCustom)
	assert.Equal(t, "general", pinnedItem.RelayType)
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

func TestRemoveReleasesHomeLeaseBeforeDisconnect(t *testing.T) {
	host, e := newSetup(t)
	invoke(t, e, "relay", "add", map[string]any{"url": "wss://a.example"})
	home := network.Relay{
		ID:        "wss://a.example",
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://a.example"}},
		Type:      network.RelayOutbox,
	}
	require.NoError(t, host.conn.SetHomeAnchors([]network.Relay{home}))

	invoke(t, e, "relay", "remove", map[string]any{"url": "wss://a.example"})
	assert.Empty(t, host.view.PinnedRelays())
	assert.NotContains(t, host.conn.ConnectedRelayIDs(), "wss://a.example",
		"unpinning releases the persistent Home hold instead of leaving a connected ghost")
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

	// 2 pinned + the 3 always-listed bootstrap seeds (the fallback
	// relay report — see TestListShowsBootstrapSeedsWhenNothingConnected).
	resp := invoke(t, e2, "relay", "list", map[string]any{})
	var out listResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	require.Len(t, out.Items, 2+len(network.DefaultBootstrapRelays))
	var keep1, keep2 *struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
	}
	for i := range out.Items {
		switch out.Items[i].URL {
		case "wss://keep.example":
			keep1 = &out.Items[i]
		case "wss://keep2.example":
			keep2 = &out.Items[i]
		}
	}
	require.NotNil(t, keep1)
	require.NotNil(t, keep2)
	assert.True(t, keep1.IsCustom)
	assert.Equal(t, "inbox", keep1.RelayType)
	assert.Equal(t, "outbox", keep2.RelayType)

	// And a removal is just as durable in the other direction.
	invoke(t, e2, "relay", "remove", map[string]any{"url": "wss://keep.example"})
	_, e3, _ := newSetupWithStore(t, dsn)
	assert.Len(t, host2.view.PinnedRelays(), 1, "post-restart removal unpinned only in its own view")
	// 1 pinned + the 3 seeds.
	resp3 := invoke(t, e3, "relay", "list", map[string]any{})
	var out3 listResponse
	require.NoError(t, json.Unmarshal(resp3, &out3))
	require.Len(t, out3.Items, 1+len(network.DefaultBootstrapRelays))
	found := false
	for _, it := range out3.Items {
		if it.URL == "wss://keep2.example" {
			found = true
		}
	}
	assert.True(t, found, "the surviving pin must still list")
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

// TestSetProfileSwitchesBudgets (relays-as-trackers ticket 03): the op
// switches the session's automatic-budget posture and reports the budget
// it selected; an unknown posture is rejected, and a host without the
// failover widening answers the documented error instead of panicking.
func TestSetProfileSwitchesBudgets(t *testing.T) {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&fakeDialer{transport: network.TransportWSS})
	host := &relayhost{view: view, conn: conn, failover: network.NewFailover(conn, view, "self")}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"relay":     (&relay.Relay{}).HyfaeModule(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })

	resp := invoke(t, e, "relay", "set_profile", map[string]string{"profile": "background"})
	var out relay.SetProfileResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.True(t, out.OK)
	assert.Equal(t, network.BudgetBackgroundRelays, out.Budget)
	assert.Equal(t, network.BudgetBackgroundRelays, host.failover.RelayBudget())

	resp = invoke(t, e, "relay", "set_profile", map[string]string{"profile": "foreground"})
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Equal(t, network.BudgetForegroundRelays, out.Budget)

	_, err = invokeErr(t, e, "relay", "set_profile", map[string]string{"profile": "turbo"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "foreground")
}

// TestStateReadsBackRunningServices (the budget-posture redesign's
// rebase): relay.state reports the failover service's live posture with
// its wire spelling and the serving queue's live capacity, and a set
// through the write ops is what the next state read sees. A host
// without the services reports the zero shape, not defaults.
func TestStateReadsBackRunningServices(t *testing.T) {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&fakeDialer{transport: network.TransportWSS})
	host := &relayhost{
		view:     view,
		conn:     conn,
		failover: network.NewFailover(conn, view, "self"),
		queue:    network.NewServeQueue(nil, network.BudgetServeQueueCapacity),
	}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"relay":     (&relay.Relay{}).HyfaeModule(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })

	resp := invoke(t, e, "relay", "state", struct{}{})
	var out relay.StateResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Equal(t, "foreground", out.Profile, "the design default reads as foreground")
	assert.Equal(t, network.BudgetForegroundRelays, out.Budget)
	assert.Equal(t, network.BudgetServeQueueCapacity, out.Capacity)

	// A write is what the next read sees: the ops write live state.
	invoke(t, e, "relay", "set_profile", map[string]string{"profile": "background"})
	resp = invoke(t, e, "relay", "state", struct{}{})
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Equal(t, "background", out.Profile)
	assert.Equal(t, network.BudgetBackgroundRelays, out.Budget)
}

// TestStateWithoutServicesReportsZeroShape: a host that satisfies
// relay.Host but carries neither service answers the empty state —
// "not running on this host" — rather than inventing defaults.
func TestStateWithoutServicesReportsZeroShape(t *testing.T) {
	_, e := newSetup(t)
	resp := invoke(t, e, "relay", "state", struct{}{})
	var out relay.StateResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	assert.Empty(t, out.Profile)
	assert.Zero(t, out.Budget)
	assert.Zero(t, out.Capacity)
}

// TestSetProfileWithoutFailoverServiceAnswersDocumentedError: a host that
// satisfies relay.Host but not the widening keeps provisioning fine, and
// the op says so rather than dereferencing nil.
func TestSetProfileWithoutFailoverServiceAnswersDocumentedError(t *testing.T) {
	_, e := newSetup(t)
	_, err := invokeErr(t, e, "relay", "set_profile", map[string]string{"profile": "background"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failover")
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

// TestBootstrapSeedsAlwaysListAndToggle pins the fallback relay
// report: "the settings page does not show the relays that are used
// as fallback and no option to turn them off." The three seeds always
// list (connected or not — here nothing is connected, the exact
// shape of a host where the seeds are unreachable), and disabling
// one both flags it in the list and removes it from the fallback
// plan the ConnectionManager would dial — the off-switch is the
// existing set_enabled verdict, which rankEndpoints honors even
// when ranking the seeds themselves.
func TestBootstrapSeedsAlwaysListAndToggle(t *testing.T) {
	host, e, _ := newSetupWithStore(t, filepath.Join(t.TempDir(), "relays.db"))

	// Nothing connected: the seeds list anyway, enabled.
	resp := invoke(t, e, "relay", "list", struct{}{})
	var list listResponseFull
	require.NoError(t, json.Unmarshal(resp, &list))
	require.Len(t, list.Items, len(network.DefaultBootstrapRelays),
		"all three seeds list with nothing connected: %+v", list.Items)
	for _, it := range list.Items {
		assert.Equal(t, relay.SourceFallback, it.Source)
		assert.False(t, it.Disabled)
	}

	// Turn one off: still listed (visible verdict), now flagged.
	invoke(t, e, "relay", "set_enabled", map[string]any{
		"url": network.DefaultBootstrapRelays[0].ID, "enabled": false})
	resp = invoke(t, e, "relay", "list", struct{}{})
	require.NoError(t, json.Unmarshal(resp, &list))
	require.Len(t, list.Items, len(network.DefaultBootstrapRelays))
	var disabledSeed *struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
		Source    string `json:"source"`
		Disabled  bool   `json:"disabled"`
	}
	for i := range list.Items {
		if list.Items[i].URL == network.DefaultBootstrapRelays[0].ID {
			disabledSeed = &list.Items[i]
		}
	}
	require.NotNil(t, disabledSeed, "the disabled seed must still list")
	assert.True(t, disabledSeed.Disabled)

	// And the plan actually drops it: the fallback-with-no-plan path
	// (the one Publish and the cold-tag read take) dials the seeds,
	// so after a fallback Query the two enabled seeds are pooled and
	// the disabled one is not — the off-switch reaches the wire.
	_, _ = host.conn.Query(network.Filter{
		Kinds:               []int{1},
		Mode:                network.QueryRecent,
		FallbackToBootstrap: true,
	})
	connected := host.conn.ConnectedRelayIDs()
	assert.NotContains(t, connected, network.DefaultBootstrapRelays[0].ID,
		"the disabled seed must not be dialed by the fallback plan")
	assert.Contains(t, connected, network.DefaultBootstrapRelays[1].ID,
		"the enabled seeds are the fallback")
	assert.Contains(t, connected, network.DefaultBootstrapRelays[2].ID)
}

// failingDialer fails every dial, standing in for a relay that is
// down at add time (the handleAdd rule: the pin is durable past a
// failed dial).
type failingDialer struct{}

func (f *failingDialer) Transport() network.Transport { return network.TransportWSS }
func (f *failingDialer) Dial(addr network.Address) (network.Conn, error) {
	return nil, fmt.Errorf("dial %s", addr.Addr)
}

// TestListSurfacesPinnedButUnconnectedRelays pins the invisible-pin
// fix: handleAdd persists the pin BEFORE the dial and keeps it past a
// dial failure by design ("a transient network blip shouldn't undo the
// user's decision"), but handleList used to build rows only from
// ConnectedRelayIDs — a relay pinned while down appeared in NO list,
// and an invisible pin is an unremovable one (the UI's remove acts on
// list rows). The pinned-but-unconnected leg now surfaces it,
// connected=false, so the verdict on it stays visible and reversible.
func TestListSurfacesPinnedButUnconnectedRelays(t *testing.T) {
	view := network.NewNetworkView()
	view.SetTransportUsable(network.TransportWSS, true)
	conn := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	conn.RegisterDialer(&failingDialer{})

	host := &relayhost{view: view, conn: conn}
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": host.HyfaeModule(),
		"relay":     (&relay.Relay{}).HyfaeModule(),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })

	// The add fails on the dial (the honest verdict) but the pin
	// survives it — that durability is the module's own documented
	// rule, not a leak.
	raw, err := json.Marshal(map[string]any{"url": "wss://down.example"})
	require.NoError(t, err)
	_, err = e.Handle(context.Background(), "relay", "add", raw)
	require.Error(t, err, "the dial failure must surface on the add")

	pinned := host.view.PinnedRelays()
	require.Len(t, pinned, 1)
	assert.Equal(t, "wss://down.example", pinned[0].ID)

	// Nothing connected; the pin must still list, connected=false.
	assert.Empty(t, host.conn.ConnectedRelayIDs())
	resp := invoke(t, e, "relay", "list", map[string]any{})
	var out listResponse
	require.NoError(t, json.Unmarshal(resp, &out))
	var found *struct {
		URL       string `json:"url"`
		IsCustom  bool   `json:"isCustom"`
		RelayType string `json:"relayType"`
	}
	for i := range out.Items {
		if out.Items[i].URL == "wss://down.example" {
			found = &out.Items[i]
		}
	}
	require.NotNil(t, found, "a pinned-but-unconnected relay must list (an invisible pin is an unremovable one)")
	assert.True(t, found.IsCustom)
}

// TestAddRepairsAndRejectsByShape (live-app-fixes ticket 01): the
// corruption shapes real input takes are repaired to one canonical URL —
// scheme-less, dropped slash, and the "wss://wss/host" artifact
// nostr.NormalizeURL itself emits; genuinely unparseable URLs are rejected
// outright, and nothing about them is pinned or persisted. Before this,
// "wss:/nrl.ceskar.xyz" was pinned verbatim and deadline-looped a dial
// against the bogus host "wss" every boot, taking push ingestion down.
func TestAddRepairsAndRejectsByShape(t *testing.T) {
	host, e, store := newSetupWithStore(t, filepath.Join(t.TempDir(), "canonical.db"))

	for _, given := range []string{
		"nrl.ceskar.xyz",
		"wss:/nrl.ceskar.xyz",
		"wss://wss/nrl.ceskar.xyz",
		" wss://NRL.CESKAR.XYZ/ ",
	} {
		invoke(t, e, "relay", "add", map[string]any{"url": given})
	}
	pins, err := store.Relay().List(context.Background())
	require.NoError(t, err)
	require.Len(t, pins, 1, "every repairable shape of one relay must collapse to one row")
	assert.Equal(t, "wss://nrl.ceskar.xyz", pins[0].URL)

	for _, bad := range []string{"htp://nope.example", "://", "wss://", "//", "http://plain.example"} {
		raw, herr := json.Marshal(map[string]any{"url": bad})
		require.NoError(t, herr)
		_, herr = e.Handle(context.Background(), "relay", "add", raw)
		require.Error(t, herr, "unparsable url %q must be rejected", bad)
		assert.Contains(t, herr.Error(), "not a valid relay URL")
	}
	assert.Len(t, host.view.PinnedRelays(), 1, "rejected adds must not pin")
}

// TestProvisionHealsMalformedStoredRow (ticket 01): a repairable row stored
// before validation existed is rewritten under its canonical URL and
// pinned at boot; an unrepairable one is left in the table (the user
// removes it from settings) but is never pinned or dialed — so it can no
// longer starve the subscription plan behind a deadline-looping dial.
func TestProvisionHealsMalformedStoredRow(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "heal.db")

	store, err := sqlstore.NewStore(dsn)
	require.NoError(t, err)
	require.NoError(t, store.Relay().Upsert(context.Background(),
		repository.RelayConfig{URL: "wss:/nrl.ceskar.xyz", RelayType: network.RelayUnknown}))
	require.NoError(t, store.Relay().Upsert(context.Background(),
		repository.RelayConfig{URL: "wss://sound.example", RelayType: network.RelayUnknown}))
	require.NoError(t, store.Close())

	host, _, store2 := newSetupWithStore(t, dsn)

	pinned := host.view.PinnedRelays()
	ids := make([]string, 0, len(pinned))
	for _, p := range pinned {
		ids = append(ids, p.ID)
	}
	assert.ElementsMatch(t, []string{"wss://sound.example", "wss://nrl.ceskar.xyz"}, ids,
		"the sound row pins; the dropped-slash row is healed and pins canonical")

	rows, err := store2.Relay().List(context.Background())
	require.NoError(t, err)
	urls := make([]string, 0, len(rows))
	for _, row := range rows {
		urls = append(urls, row.URL)
	}
	assert.ElementsMatch(t, []string{"wss://sound.example", "wss://nrl.ceskar.xyz"}, urls,
		"the healed row is re-persisted under its canonical URL, not alongside the broken one")
}
