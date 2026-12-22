// Package relay is the v3 module that exposes manual relay management
// (list / add / remove / set_type) over the engine wire. It wraps the
// existing mechanism from ticket 04 — NetworkView.PinRelay/UnpinRelay/
// PinnedRelays plus ConnectionManager.Connect — which previously lived one
// layer below the wire: the FFI root built them, but no module was
// registered to expose them, so every Dart `relay.*` call was answered
// `engine: unknown module "relay"` and dropped.
//
// Per the decision recorded in CONTEXT.md ("Pinned relay"), a manually
// added relay stays connected regardless of automatic coverage selection —
// the module guarantees that by pinning on add and never auto-disconnecting
// a pinned relay (the Convergence owns that invariant; the module simply
// hands it the pinned set).
//
// The two host handles the module needs (NetworkView, ConnectionManager)
// aren't in module.Context — they're composition-root artefacts, not
// generic module services. They arrive through a sibling pseudo-module
// registered as `_relayhost` that the relay module resolves via
// ctx.Module("relayhost") during Provision.
package relay

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"
	"sync"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network/repobridge"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// HostID is the sibling-module ID the relay module resolves at Provision
// to find its NetworkView/ConnectionManager. The FFI root registers a
// module under this ID before any op lands.
const HostID = "relayhost"

// Host is what the FFI root (or a test) registers under HostID.
type Host interface {
	View() *network.NetworkView
	Conn() *network.ConnectionManager
}

// Relay is v3 module.
type Relay struct {
	view *network.NetworkView
	conn *network.ConnectionManager
	// host is the raw relayhost sibling module Provision resolved, kept for
	// the optional widenings (relays-as-trackers ticket 03's failoverHost).
	host   any
	relays repository.RelayRepository
	// self is the running node's pubkey, captured at Provision for the
	// map readout's own-node half (network-pooling ticket 05). Empty on a
	// store-less, identity-less host — the honest state.
	self string

	// redeliverer re-seeds a newly added outbox with this node's own
	// recent signed history. migrationMu serializes Redeliver's cooldown
	// ledger when several relay.add calls finish together.
	redeliverer *network.Redeliverer
	migrationMu sync.Mutex

	// pinsMu guards pinsListeners; firePinsChanged runs callbacks without
	// holding it (a re-subscribing host may itself call back into the view).
	// pinsFireMu serializes whole notification passes: add's asynchronous
	// fire overlapping remove's synchronous one otherwise lets a listener
	// apply a stale store snapshot after the removal has already replanned.
	pinsMu        sync.Mutex
	pinsFireMu    sync.Mutex
	pinsSeq       int
	pinsListeners map[int]func()
}

func init() {
	module.Register(&Relay{})
}

// OnPinsChanged registers a listener fired on every successful add or
// remove, and returns its unregister func. The composition root uses it
// to re-establish its standing subscriptions onto the new pin set the
// moment a pin lands (ticket 35), instead of waiting for the next
// restart to pick it up.
func (r *Relay) OnPinsChanged(fn func()) (unregister func()) {
	r.pinsMu.Lock()
	defer r.pinsMu.Unlock()
	if r.pinsListeners == nil {
		r.pinsListeners = make(map[int]func())
	}
	r.pinsSeq++
	id := r.pinsSeq
	r.pinsListeners[id] = fn
	return func() {
		r.pinsMu.Lock()
		defer r.pinsMu.Unlock()
		delete(r.pinsListeners, id)
	}
}

// firePinsChanged notifies every registered listener in registration order,
// outside pinsMu so a listener that re-enters the module (or the view) cannot
// deadlock. Ordering is load-bearing at the composition root: the own-relay-list
// listener must clear a removed relay from the plan before the pump listener
// subscribes to that plan.
func (r *Relay) firePinsChanged() {
	r.pinsFireMu.Lock()
	defer r.pinsFireMu.Unlock()
	r.pinsMu.Lock()
	ids := make([]int, 0, len(r.pinsListeners))
	for id := range r.pinsListeners {
		ids = append(ids, id)
	}
	sort.Ints(ids) // map iteration order would scramble the registration contract
	listeners := make([]func(), 0, len(ids))
	for _, id := range ids {
		listeners = append(listeners, r.pinsListeners[id])
	}
	r.pinsMu.Unlock()
	for _, fn := range listeners {
		fn()
	}
}

// HyfaeModule identifies the module to the registry.
func (*Relay) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "relay",
		New: func() module.Module { return &Relay{} },
	}
}

var (
	_ module.Provisioner = (*Relay)(nil)
	_ module.Validator   = (*Relay)(nil)
	_ module.Handler     = (*Relay)(nil)
)

// Provision pulls the host's NetworkView and ConnectionManager from the
// sibling `_relayhost` module, restores every persisted pin into the view
// (ticket 34: manual configuration survives a restart), and dials them so
// the relays are usable before Convergence's first tick replaces
// DefaultBootstrapRelays.
func (r *Relay) Provision(ctx module.Context) error {
	anyMod, err := ctx.Module(HostID)
	if err != nil {
		return fmt.Errorf("relay: %q not registered: %w", HostID, err)
	}
	host, ok := anyMod.(Host)
	if !ok {
		return fmt.Errorf("relay: %q does not satisfy relay.Host", HostID)
	}
	// The raw host module is kept for the optional widenings (the failover
	// service's failoverHost, relays-as-trackers ticket 03): the narrow
	// Host assertion above stays the only mandatory contract, and a later
	// op checks the widening at call time rather than failing Provision on
	// a host that simply has no service.
	r.host = anyMod
	r.view = host.View()
	r.conn = host.Conn()
	r.self = ""
	if ctx.Identity != nil {
		r.self = ctx.Identity.Pubkey()
	}
	r.redeliverer = nil
	if ctx.Store != nil && ctx.Identity != nil {
		// Adding a write relay is a migration, not just a subscription
		// change: without this copy, replacing the old outbox would make
		// recent pre-migration posts disappear from the new topology even
		// though the author still holds their signed bytes locally.
		r.redeliverer = network.NewRedeliverer(
			r.conn, repobridge.New(ctx.Store), ctx.Identity.Pubkey(), nil,
		)
	}

	if ctx.Store != nil {
		r.relays = ctx.Store.Relay()
		pins, err := r.relays.List(ctx)
		if err != nil {
			return fmt.Errorf("relay: restore pinned relays: %w", err)
		}
		// The stored off-verdicts ride along on the same read: a disabled
		// relay must stay out of every plan across a restart, not just
		// until the next one (lvp-finishing ticket 02).
		all, err := r.relays.ListAll(ctx)
		if err != nil {
			return fmt.Errorf("relay: restore relay verdicts: %w", err)
		}
		for _, row := range all {
			if row.UserDisabled {
				r.view.SetUserDisabled(row.URL, true)
			}
		}
		for _, pin := range pins {
			// Heal at boot (live-app-fixes ticket 01): rows stored before
			// handleAdd gained validation can be malformed, and dialing a
			// malformed URL loops a context-deadline failure against a bogus
			// host every boot, starving the push-ingestion plan behind it.
			// A repairable row (scheme-less, dropped slash, double prefix)
			// is canonicalized and re-persisted under its right URL; an
			// unrepairable one stays in the table (the UI lists it so the
			// user can remove it) but is never pinned or dialed.
			url, ok := canonicalRelayURL(pin.URL)
			if !ok {
				log.Printf("relay: skipping malformed stored relay %q — remove and re-add it from settings", pin.URL)
				continue
			}
			if url != pin.URL {
				log.Printf("relay: healed stored relay URL %q -> %q", pin.URL, url)
				// Best-effort: a failed write here just means this row
				// re-enters the same healing pass on the next boot — the
				// URL on disk is still the unhealed one, not a wrong one.
				_ = r.relays.Upsert(ctx, repository.RelayConfig{URL: url, RelayType: pin.RelayType, UserDisabled: pin.UserDisabled})
				_ = r.relays.Delete(ctx, pin.URL)
			}
			rel := network.Relay{
				ID:        url,
				Addresses: []network.Address{{Transport: network.TransportWSS, Addr: url}},
				Type:      pin.RelayType,
			}
			r.view.PinRelay(rel)
			// Best-effort: a relay down at boot stays pinned — the same
			// durable-pin reasoning as handleAdd's dial-failure path.
			_ = r.conn.Connect(rel)
		}
	}
	return nil
}

// Validate rejects an engine whose FFI root forgot to register the host
// module — the module would nil-dereference on first use otherwise. A nil
// store is *not* rejected: relay management degrades to in-memory-only
// (pre-ticket-34 behavior) rather than failing an engine whose operator
// never persisted anything to restore.
func (r *Relay) Validate() error {
	if r.view == nil || r.conn == nil {
		return fmt.Errorf("relay: no NetworkView/ConnectionManager (is %q registered?)", HostID)
	}
	return nil
}

// RelayType strings the Dart UI already speaks: the FFI's vocabulary
// predates the Go-side enum and treats the two generic buckets as one.
const (
	typeGeneral = "general"
	typeInbox   = "inbox"
	typeOutbox  = "outbox"
)

func typeString(t network.RelayType) string {
	return network.RelayTypeName(t)
}

func parseType(s string) (network.RelayType, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", typeGeneral:
		return network.RelayUnknown, nil
	case typeInbox:
		return network.RelayInbox, nil
	case typeOutbox:
		return network.RelayOutbox, nil
	default:
		return 0, fmt.Errorf("relay: invalid relayType %q (want general|inbox|outbox)", s)
	}
}

// ListItem matches the Dart `RelayModel` fields exactly — the UI parses
// url / isCustom / relayType directly off `items[]` — plus the
// provenance field (lvp-finishing ticket 02): which of the three sources
// put this relay in front of the user.
type ListItem struct {
	URL       string `json:"url"`
	IsCustom  bool   `json:"isCustom"`
	RelayType string `json:"relayType"`
	// Source is "pinned" (the user added it), "discovered" (a trusted
	// peer's signal / coverage / tag activity chose it), or "fallback"
	// (a DefaultBootstrapRelays seed). Empty on rows from older servers.
	Source string `json:"source,omitempty"`
	// Disabled is the persisted off-verdict: the relay is excluded from
	// every plan, both directions, until re-enabled.
	Disabled bool `json:"disabled,omitempty"`
	// Connected is whether a transport to this relay is up right now.
	// Rows are listed even when not connected (disabled verdicts,
	// bootstrap seeds), and "listed but down" was indistinguishable from
	// "listed and up" — the notification center's network section
	// reports live state, not plan membership.
	Connected bool `json:"connected,omitempty"`
	// Degraded is the failover trigger's verdict (relays-as-trackers
	// ticket 08): FailoverFailureThreshold failed dials inside the
	// window. The UI reads it as "unhealthy" — a dead home relay is
	// visible as unhealthy with its replacement shown beside it.
	Degraded bool `json:"degraded,omitempty"`
	// Temporary marks a failover fallback (relays-as-trackers ticket
	// 08): a learned route the node connected because its whole plan
	// was unreachable, used before it is advertised. The UI renders it
	// temporary — never as a pin, because only the user's pin is one.
	Temporary bool `json:"temporary,omitempty"`
	// Alive reports the relay's last dial result: true when it
	// answered, false when the last attempt failed, and absent when the
	// node has never dialed it (the health struct's own honesty).
	Alive *bool `json:"alive,omitempty"`
	// LastErr is the reason behind Alive: the verbatim dial error, for
	// the row a reader is staring at trying to understand why nothing
	// loads.
	LastErr string `json:"lastErr,omitempty"`
}

// ListResponse is `relay.list`'s payload.
type ListResponse struct {
	Items []ListItem `json:"items"`
}

// Provenance labels for ListItem.Source.
const (
	SourcePinned     = "pinned"
	SourceDiscovered = "discovered"
	SourceFallback   = "fallback"
)

// AddRequest is `relay.add`'s payload: URL plus optional type (default
// general).
type AddRequest struct {
	URL       string `json:"url"`
	RelayType string `json:"relayType,omitempty"`
}

// AddResponse acknowledges the pin + connect.
type AddResponse struct {
	OK bool `json:"ok"`
}

// RemoveRequest is `relay.remove`'s payload.
type RemoveRequest struct {
	URL string `json:"url"`
}

// RemoveResponse acknowledges the unpin.
type RemoveResponse struct {
	OK bool `json:"ok"`
}

// SetTypeRequest is `relay.set_type`'s payload.
type SetTypeRequest struct {
	URL       string `json:"url"`
	RelayType string `json:"relayType"`
}

// SetTypeResponse acknowledges the type flip.
type SetTypeResponse struct {
	OK bool `json:"ok"`
}

// SetEnabledRequest is `relay.set_enabled`'s payload (lvp-finishing
// ticket 02): the off/on verdict for one relay, whichever source it
// came from.
type SetEnabledRequest struct {
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}

// SetEnabledResponse acknowledges the verdict.
type SetEnabledResponse struct {
	OK bool `json:"ok"`
}

// SetProfileRequest is `relay.set_profile`'s payload
// (relays-as-trackers ticket 03): the session's automatic-budget posture.
// "foreground" keeps the full automatic plan; "background" shrinks it to
// the pinned home plus the background budget — the mobile posture a UI
// lifecycle hook sets when the app stops being visible.
type SetProfileRequest struct {
	Profile string `json:"profile"`
}

// SetProfileResponse acknowledges the posture switch and names the budget
// it selected, so a caller can log what actually took effect.
type SetProfileResponse struct {
	OK     bool `json:"ok"`
	Budget int  `json:"budget"`
}

// StateResponse is `relay.state`'s response (the settings screen's
// read-back, the write side's counterpart): the failover service's
// current posture and relay budget, and the serving queue's live
// capacity. Absent services report their fields zero and the caller
// treats those rows as "not running on this host" rather than as
// defaults.
type StateResponse struct {
	// Profile is the posture as the wire spells it: "foreground" or
	// "background"; empty when no failover service runs.
	Profile string `json:"profile"`
	// Budget is the posture's automatic plan size.
	Budget int `json:"budget"`
	// Capacity is the serving queue's live capacity; 0 when no queue
	// runs.
	Capacity int `json:"capacity"`
}

// Operations exposes list / add / remove / set_type / set_enabled /
// set_profile, all built through module.Op so apidoc reflects their
// request/response types.
func (r *Relay) Operations() []module.Operation {
	return []module.Operation{
		module.Op("list", func(ctx context.Context, _ struct{}) (ListResponse, error) {
			return r.handleList(ctx)
		}),
		module.Op("add", r.handleAdd),
		module.Op("remove", r.handleRemove),
		module.Op("set_type", r.handleSetType),
		module.Op("set_enabled", r.handleSetEnabled),
		module.Op("set_profile", r.handleSetProfile),
		module.Op("set_serve_capacity", r.handleSetServeCapacity),
		module.Op("state", r.handleState),
		module.Op("map", r.handleMap),
	}
}

// handleList is the Node Status relay list as a three-source view
// (lvp-finishing ticket 02): every relay the node is actually using,
// each labeled with its provenance — pinned (user-added), discovered
// (coverage / tag activity / trusted peers' signals chose it), fallback
// (a DefaultBootstrapRelays seed). A user-disabled relay still lists,
// flagged, so the verdict is visible and reversible; it is excluded
// from every plan but never hidden from the person who made it.
func (r *Relay) handleList(_ context.Context) (ListResponse, error) {
	pinned := make(map[string]struct{})
	for _, p := range r.view.PinnedRelays() {
		pinned[p.ID] = struct{}{}
	}
	fallback := make(map[string]struct{})
	for _, b := range network.DefaultBootstrapRelays {
		fallback[b.ID] = struct{}{}
	}

	connected := r.conn.ConnectedRelayIDs()
	sort.Strings(connected)
	isConnected := make(map[string]bool, len(connected))
	for _, id := range connected {
		isConnected[id] = true
	}
	items := make([]ListItem, 0, len(connected))
	for _, id := range connected {
		rel, ok := r.view.RelayByID(id)
		if !ok {
			continue
		}
		url := firstWSSAddress(rel)
		if url == "" {
			continue // no dialable address surfaced — would confuse the UI
		}
		_, isCustom := pinned[id]
		source := SourceDiscovered
		if _, isPinned := pinned[id]; isPinned {
			source = SourcePinned
		} else if _, isFallback := fallback[id]; isFallback {
			source = SourceFallback
		}
		health := r.view.Health(id)
		alive := health.Alive
		items = append(items, ListItem{
			URL:       url,
			IsCustom:  isCustom,
			RelayType: typeString(rel.Type),
			Source:    source,
			Disabled:  r.view.IsUserDisabled(id),
			Connected: true,
			Degraded:  health.Degraded,
			Temporary: r.view.IsTemporary(id),
			Alive:     &alive,
			LastErr:   health.LastErr,
		})
	}

	// listed tracks what the legs below already surfaced, so each leg
	// skips its duplicates (a relay can be connected AND pinned AND a
	// seed — one row wins, connected=true carries the state).
	listed := make(map[string]struct{}, len(items))
	for _, it := range items {
		listed[it.URL] = struct{}{}
	}

	// Disabled verdicts for relays not currently connected surface too —
	// a verdict the user can't see is a verdict they can't undo. Sourced
	// from the store, the only place a disable for an unconnected relay
	// is recorded at all.
	if r.relays != nil {
		rows, err := r.relays.ListAll(context.Background())
		if err == nil {
			for _, row := range rows {
				if !row.UserDisabled {
					continue
				}
				if _, have := listed[row.URL]; have {
					continue
				}
				_, isPinned := pinned[row.URL]
				_, isFallback := fallback[row.URL]
				source := SourceDiscovered
				if isPinned {
					source = SourcePinned
				} else if isFallback {
					source = SourceFallback
				}
				items = append(items, ListItem{
					URL:       row.URL,
					IsCustom:  isPinned,
					RelayType: typeGeneral,
					Source:    source,
					Disabled:  true,
				})
				listed[row.URL] = struct{}{}
			}
		}
		// A failed read degrades the list to its connected half — the
		// shape every other read op here degrades to.
	}

	// Pinned-but-unconnected relays surface too (the handleAdd rule:
	// the pin is durable past a failed dial, "a transient network blip
	// shouldn't undo the user's decision"). A list built only from
	// connected ids renders that pin invisible — and an invisible pin is
	// an unremovable one, since the UI's remove acts on list rows. Every
	// pinned relay the connected pass above missed lists here, connected
	// false, so the verdict on it stays visible and reversible exactly
	// like a disabled one.
	for _, p := range r.view.PinnedRelays() {
		url := firstWSSAddress(p)
		if url == "" {
			continue
		}
		if _, have := listed[url]; have {
			continue // a connected or verdict-listed pin already shows
		}
		items = append(items, ListItem{
			URL:       url,
			IsCustom:  true,
			RelayType: typeString(p.Type),
			Source:    SourcePinned,
			Disabled:  r.view.IsUserDisabled(p.ID),
			Connected: isConnected[p.ID],
		})
		listed[url] = struct{}{}
	}

	// The bootstrap seeds always list, connected or not (the fallback
	// relay report): Publish, the cold-tag read and profile.fetch all
	// fall back to them on an empty plan, and on a host where the
	// seeds are unreachable they never connect — a connected-only list
	// would render the fallback invisible and its off-verdict
	// undiscoverable, exactly the "used but unmanageable" state. The
	// existing Disable toggle is the whole management surface they
	// need: rankEndpoints drops a user-disabled relay from the
	// fallback plan too, so one verdict turns the fallback off
	// everywhere at once.
	for _, seed := range network.DefaultBootstrapRelays {
		url := firstWSSAddress(seed)
		if url == "" {
			continue
		}
		if _, have := listed[url]; have {
			continue // a connected or verdict-listed seed already shows
		}
		items = append(items, ListItem{
			URL:       url,
			IsCustom:  false,
			RelayType: typeString(seed.Type),
			Source:    SourceFallback,
			Disabled:  r.view.IsUserDisabled(seed.ID),
			Connected: isConnected[seed.ID],
		})
	}
	return ListResponse{Items: items}, nil
}

// handleAdd pins the relay so Convergence keeps it running, and dials it
// immediately so the relay is usable now rather than after the next
// convergence tick.
// canonicalRelayURL turns user input into the one form that may be pinned
// and persisted, repairing the corruption shapes real input takes instead
// of only validating (live-app-fixes ticket 01):
//
//   - scheme-less ("nrl.ceskar.xyz") gets wss:// prepended;
//   - a dropped slash ("wss:/host") gets the slash reattached —
//     nostr.NormalizeURL mishandles this exact shape and emits
//     "wss://wss/host", which IsValidRelayURL then accepts because "wss" is
//     a syntactically fine hostname;
//   - that same double-prefix artifact ("wss://wss/host") is unwrapped back
//     to "wss://host";
//   - anything with no ws/wss scheme, no host, or no parse is rejected.
//
// The canonical form lowercases scheme and host, keeps the port, and drops
// a trailing "/" so one logical relay rows up under one URL.
func canonicalRelayURL(raw string) (string, bool) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", false
	}
	lower := strings.ToLower(u)
	for _, scheme := range []string{"wss:/", "ws:/"} {
		if strings.HasPrefix(lower, scheme) && !strings.HasPrefix(lower, scheme+"/") {
			u = scheme + "/" + strings.TrimLeft(u[len(scheme):], "/")
			lower = strings.ToLower(u)
			break
		}
	}
	if !strings.Contains(lower, "://") {
		u = "wss://" + u
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return "", false
	}
	if parsed.Scheme != "ws" && parsed.Scheme != "wss" {
		return "", false
	}
	// Unwrap the double-prefix artifact: a bare scheme word as the host
	// means the real address is sitting in the path.
	for range 8 {
		host := strings.ToLower(parsed.Hostname())
		if (host == "ws" || host == "wss" || host == "http" || host == "https") &&
			parsed.Path != "" && parsed.Path != "/" {
			parsed, err = url.Parse(host + "://" + strings.TrimLeft(parsed.Path, "/"))
			if err != nil {
				return "", false
			}
			continue
		}
		break
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", false
	}
	canonical := parsed.Scheme + "://" + host
	if p := parsed.Port(); p != "" {
		canonical += ":" + p
	}
	if p := strings.TrimSuffix(parsed.EscapedPath(), "/"); p != "" {
		canonical += p
	}
	return canonical, true
}

func (r *Relay) handleAdd(ctx context.Context, req AddRequest) (AddResponse, error) {
	url := strings.TrimSpace(req.URL)
	if url == "" {
		return AddResponse{}, fmt.Errorf("relay: url is required")
	}
	// Canonicalize at the seam, not at dial time (live-app-fixes ticket 01):
	// a malformed URL that slips past here gets persisted, re-dialed every
	// boot, and takes the whole push-ingestion subscription down with its
	// deadline loops against a bogus host.
	canonical, ok := canonicalRelayURL(url)
	if !ok {
		return AddResponse{}, fmt.Errorf("relay: %q is not a valid relay URL (want wss://host[/path])", strings.TrimSpace(req.URL))
	}
	url = canonical
	rt, err := parseType(req.RelayType)
	if err != nil {
		return AddResponse{}, err
	}

	rel, known := r.view.RelayByID(url)
	if known {
		rel.Type = rt
		// Also carry any new address shape the caller supplied (today the
		// Dart UI only ever sends a bare URL, and the ID equals it).
	} else {
		rel = network.Relay{
			ID:        url,
			Addresses: []network.Address{{Transport: network.TransportWSS, Addr: url}},
			Type:      rt,
		}
	}

	r.view.PinRelay(rel)
	// Re-adding is an explicit opt-in, not a no-op over a previous disable
	// verdict. Clear both copies before the publish planner evaluates it.
	r.view.SetUserDisabled(url, false)
	// Persist before connecting: a failed dial must still leave a durable
	// record convergence will keep retrying — same reasoning as the in-memory
	// pin above surviving the connect error.
	if r.relays != nil {
		if err := r.relays.Upsert(ctx, repository.RelayConfig{URL: url, RelayType: rt}); err != nil {
			return AddResponse{}, fmt.Errorf("relay: persist %s: %w", url, err)
		}
		if err := r.relays.SetDisabled(ctx, url, false); err != nil {
			return AddResponse{}, fmt.Errorf("relay: enable %s: %w", url, err)
		}
	}
	if err := r.conn.Connect(rel); err != nil {
		// Pinning is durable — the next convergence tick will retry. Surface
		// the dial failure without un-pinning: a transient network blip
		// shouldn't undo the user's decision.
		return AddResponse{}, fmt.Errorf("relay: connect %s: %w", url, err)
	}
	// The pin is durable, persisted, and connected — tell the host so its
	// standing subscriptions can re-plan onto it this session (ticket 35).
	// Asynchronously, like set_enabled's fire and unlike handleRemove's:
	// the replan re-dials the whole plan (seconds on a relay-restricted
	// host) and nothing in this response depends on it having completed —
	// the pin itself is already durable and connected above.
	go r.firePinsChanged()
	if r.redeliverer != nil && rt != network.RelayInbox {
		// Fulfill is targeted at the new relay only. It preserves the
		// original signed events and does not fan history out to unrelated
		// hubs. Failure leaves the durable pin intact; the canary/redelivery
		// path can retry later, exactly like the initial connect policy.
		go func() {
			r.migrationMu.Lock()
			defer r.migrationMu.Unlock()
			if err := r.redeliverer.Redeliver(url); err != nil {
				log.Printf("relay: migrate own history to %s: %v", url, err)
			}
		}()
	}
	return AddResponse{OK: true}, nil
}

// handleRemove unpins, then disconnects immediately *unless the relay
// carries a live subscription* — the same guard Convergence.converge()
// applies (SubCount > 0 keeps the wire) — so the Node Status list reflects
// the removal right away instead of showing a ghost entry until the next
// convergence tick. This is ticket 04's break-then-make rule applied to an
// explicit user removal: the pin dies now, the wire dies with it, and only
// a standing subscription (someone's actual read stream) outranks the
// user's decision.
func (r *Relay) handleRemove(ctx context.Context, req RemoveRequest) (RemoveResponse, error) {
	url := strings.TrimSpace(req.URL)
	if url == "" {
		return RemoveResponse{}, fmt.Errorf("relay: url is required")
	}
	r.view.UnpinRelay(url)
	if r.relays != nil {
		if err := r.relays.Delete(ctx, url); err != nil {
			return RemoveResponse{}, fmt.Errorf("relay: forget %s: %w", url, err)
		}
	}
	// End the persistent Home claim before disconnecting: otherwise the
	// lease itself refuses the close. When no subscription blocks removal,
	// disconnect BEFORE the host replan — a full pump rebuild can take
	// seconds, and delaying this close behind it leaves a connected ghost
	// in relay.list even though the pin is already gone.
	r.conn.ReleaseHomeAnchor(url)
	if r.view.Health(url).SubCount == 0 {
		_ = r.conn.Disconnect(url)
	}
	// A host listener (the FFI pump and the media tier) tears any standing
	// subscriptions down synchronously here. Recheck afterwards so their
	// relay is removed too; the first close above keeps the common
	// no-subscription case immediate.
	r.firePinsChanged()
	if r.view.Health(url).SubCount == 0 {
		// Best-effort: a relay already gone is a successful removal.
		_ = r.conn.Disconnect(url)
	}
	return RemoveResponse{OK: true}, nil
}

// handleSetType flips a relay's RelayType in place. The connection is
// untouched — only the classification changes.
func (r *Relay) handleSetType(ctx context.Context, req SetTypeRequest) (SetTypeResponse, error) {
	url := strings.TrimSpace(req.URL)
	if url == "" {
		return SetTypeResponse{}, fmt.Errorf("relay: url is required")
	}
	rt, err := parseType(req.RelayType)
	if err != nil {
		return SetTypeResponse{}, err
	}

	rel, known := r.view.RelayByID(url)
	if !known {
		return SetTypeResponse{}, fmt.Errorf("relay: unknown relay %q", url)
	}
	rel.Type = rt
	r.view.PinRelay(rel) // re-pin carries the new value through registry + pinned
	if r.relays != nil {
		if err := r.relays.Upsert(ctx, repository.RelayConfig{URL: url, RelayType: rt}); err != nil {
			return SetTypeResponse{}, fmt.Errorf("relay: persist type for %s: %w", url, err)
		}
	}
	return SetTypeResponse{OK: true}, nil
}

// handleSetEnabled persists and applies the user's off/on verdict for a
// relay from any source (lvp-finishing ticket 02). Disabling applies to
// both directions — the pump's fallback union and every publish plan —
// because per-direction toggles are a v2 concern if ever needed; relay
// type (inbox/outbox) already expresses direction.
func (r *Relay) handleSetEnabled(ctx context.Context, req SetEnabledRequest) (SetEnabledResponse, error) {
	url := strings.TrimSpace(req.URL)
	if url == "" {
		return SetEnabledResponse{}, fmt.Errorf("relay: url is required")
	}
	r.view.SetUserDisabled(url, !req.Enabled)
	if r.relays != nil {
		if err := r.relays.SetDisabled(ctx, url, !req.Enabled); err != nil {
			return SetEnabledResponse{}, fmt.Errorf("relay: persist verdict for %s: %w", url, err)
		}
	}
	// The pump re-plans on a verdict change just like on a pin change --
	// but asynchronously, unlike handleRemove's synchronous fire. Remove
	// must tear the standing subscription down before its SubCount-based
	// disconnect decision, so its replan has to complete first; nothing
	// here depends on that ordering, and a replan that re-dials live
	// relays can take seconds -- an eternity to hold a module response
	// for. The verdict itself is already durable and already applied to
	// the view; the pump and Convergence each honor it on their own
	// clocks, and a relay disabled while connected is disconnected by
	// the next convergence tick even if the SubCount guard below skips.
	go r.firePinsChanged()
	if !req.Enabled && r.view.Health(url).SubCount == 0 {
		_ = r.conn.Disconnect(url)
	}
	return SetEnabledResponse{OK: true}, nil
}

// failoverHost is the optional widening of relay.Host that exposes the
// failover service (relays-as-trackers ticket 03) — the set_profile op's
// write target. Same opt-in pattern as the backfill widening comment.go
// defines: a host satisfies relay.Host without growing a Failover() method
// it has no use for, and the op answers a documented error when the host
// carries no service.
type failoverHost interface {
	Host
	Failover() *network.Failover
	// ServeQueue is the fair serving queue (relays-as-trackers ticket
	// 06), the set_serve_capacity op's write target. The widening grew
	// by one method when the queue landed; hosts that predate it fail
	// the assertion and the op answers its documented error, the same
	// degrade the missing Failover gets.
	ServeQueue() *network.ServeQueue
}

// SetServeCapacityRequest is `relay.set_serve_capacity`'s payload
// (relays-as-trackers ticket 06): the user's serving budget, applied to
// the fair queue live — no restart.
type SetServeCapacityRequest struct {
	Capacity int `json:"capacity"`
}

// SetServeCapacityResponse acknowledges the new budget and names what
// took effect, clamped into the sane range.
type SetServeCapacityResponse struct {
	OK       bool `json:"ok"`
	Capacity int  `json:"capacity"`
}

// serveCapacityFloor and serveCapacityCeiling bound the user's budget:
// one below is a queue that refuses everything, and anything past the
// ceiling is a typo asking the node to serve the internet at once.
const (
	serveCapacityFloor   = 1
	serveCapacityCeiling = 4096
)

// handleSetServeCapacity applies the user's serving budget to the fair
// queue live (relays-as-trackers ticket 06): SetCapacity takes effect on
// the very next admission, no restart, which is the acceptance the ticket
// names.
func (r *Relay) handleSetServeCapacity(_ context.Context, req SetServeCapacityRequest) (SetServeCapacityResponse, error) {
	if req.Capacity < serveCapacityFloor || req.Capacity > serveCapacityCeiling {
		return SetServeCapacityResponse{}, fmt.Errorf("relay: capacity must be between %d and %d, got %d",
			serveCapacityFloor, serveCapacityCeiling, req.Capacity)
	}
	var svc *network.ServeQueue
	if fh, ok := r.host.(failoverHost); ok {
		svc = fh.ServeQueue()
	}
	if svc == nil {
		return SetServeCapacityResponse{}, fmt.Errorf("relay: set_serve_capacity needs a serving queue; this host has none")
	}
	svc.SetCapacity(req.Capacity)
	return SetServeCapacityResponse{OK: true, Capacity: svc.Capacity()}, nil
}

// handleSetProfile switches the session's automatic-budget posture
// (relays-as-trackers ticket 03). The budgets live in the failover
// service's profile; convergence reads them on its next pass, so the
// switch takes effect on the plan level without tearing anything down
// here — a background switch never disconnects a healthy relay mid-use,
// it only shrinks what the NEXT plan rebuilds to.
func (r *Relay) handleSetProfile(_ context.Context, req SetProfileRequest) (SetProfileResponse, error) {
	var profile network.FailoverProfile
	switch strings.ToLower(strings.TrimSpace(req.Profile)) {
	case "foreground":
		profile = network.ProfileForeground
	case "background":
		profile = network.ProfileBackground
	default:
		return SetProfileResponse{}, fmt.Errorf("relay: profile must be \"foreground\" or \"background\", got %q", req.Profile)
	}
	var svc *network.Failover
	if fh, ok := r.host.(failoverHost); ok {
		svc = fh.Failover()
	}
	if svc == nil {
		return SetProfileResponse{}, fmt.Errorf("relay: set_profile needs a failover service; this host has none")
	}
	svc.SetProfile(profile)
	return SetProfileResponse{OK: true, Budget: svc.RelayBudget()}, nil
}

// handleState is the settings screen's read-back (the budget-posture
// redesign's rebase on the design defaults): the failover service's
// current posture with its wire spelling and the serving queue's live
// capacity. This is a read of what IS, not of what a setting once said
// — the ops write live state on running services, so the honest read
// is the services themselves.
func (r *Relay) handleState(_ context.Context, _ struct{}) (StateResponse, error) {
	out := StateResponse{}
	if fh, ok := r.host.(failoverHost); ok {
		if svc := fh.Failover(); svc != nil {
			switch svc.Profile() {
			case network.ProfileForeground:
				out.Profile = "foreground"
			case network.ProfileBackground:
				out.Profile = "background"
			}
			out.Budget = svc.RelayBudget()
		}
		if q := fh.ServeQueue(); q != nil {
			out.Capacity = q.Capacity()
		}
	}
	return out, nil
}

// firstWSSAddress returns the relay's first WSS URL, falling back to
// whatever address it has — the UI only understands URLs, not transports.
func firstWSSAddress(r network.Relay) string {
	for _, a := range r.Addresses {
		if a.Transport == network.TransportWSS {
			return a.Addr
		}
	}
	if len(r.Addresses) > 0 {
		return r.Addresses[0].Addr
	}
	return ""
}
