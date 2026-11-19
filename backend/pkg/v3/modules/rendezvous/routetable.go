package rendezvous

import (
	"context"
	"slices"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// RouteSource names where a learned relay route came from. The precedence the
// planner applies lives beside the planner; the table records provenance so a
// user can see and block what a peer, a topic, or their own pin contributed.
type RouteSource string

const (
	// RouteSourcePin is the user's own explicit relay choice.
	RouteSourcePin RouteSource = "pin"
	// RouteSourceSelfList is this node's own advertised relay list.
	RouteSourceSelfList RouteSource = "self_list"
	// RouteSourcePeerList is a target peer's author-signed NIP-65 list.
	RouteSourcePeerList RouteSource = "peer_list"
	// RouteSourceTopic is a peer's topic-scoped relay signal.
	RouteSourceTopic RouteSource = "topic_signal"
)

// Route is one (peer, relay, source) fact about where traffic can go.
//
// A Route is a routing hint, not an identity anchor: a relay is a transport
// address, and several peers may name the same relay. The table records each
// source separately so blocking and diagnostics can show what contributed a
// route without pretending the source is unique.
type Route struct {
	Peer       string              `json:"peer"`
	RelayID    string              `json:"relay"`
	Role       network.RelayType   `json:"role"`
	Source     RouteSource         `json:"source"`
	Temporary  bool                `json:"temporary"`
	SeenAt     time.Time           `json:"seenAt"`
	VerifiedAt time.Time           `json:"verifiedAt,omitempty"`
	Addresses  []network.Address   `json:"addresses,omitempty"`
	Health     network.RelayHealth `json:"health"`
}

// RouteTable merges durable relay-list facts with the live network view into
// one queryable route model.
//
// The table is deliberately read-only over its inputs: it does not become a
// second source of truth. `NetworkView` remains the live planner's source, and
// the repositories remain the durable source of pins and peer lists. This type
// exists to make provenance, blocking, and route selection explicit instead of
// deriving them at every call site.
type RouteTable struct {
	view  *network.NetworkView
	lists repository.NodeRelayListRepository
	pins  repository.RelayRepository
	self  string
	now   func() time.Time
}

// NewRouteTable builds a route table over the live view and durable stores.
// The repository arguments may be nil in a store-less host; the table then
// reports only what the live view knows.
func NewRouteTable(
	view *network.NetworkView,
	lists repository.NodeRelayListRepository,
	pins repository.RelayRepository,
	self string,
) *RouteTable {
	return &RouteTable{
		view:  view,
		lists: lists,
		pins:  pins,
		self:  self,
		now:   time.Now,
	}
}

// SetNow replaces the table's clock. Used by tests to pin expiry and health
// aging without sleeping.
func (t *RouteTable) SetNow(now func() time.Time) {
	if now != nil {
		t.now = now
	}
}

// Routes returns every non-blocked learned route, sorted for deterministic
// rendering and tests.
func (t *RouteTable) Routes(ctx context.Context) ([]Route, error) {
	out := make([]Route, 0, 16)

	if t.pins != nil {
		configs, err := t.pins.ListAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, config := range configs {
			if config.UserDisabled || t.view.IsUserDisabled(config.URL) {
				continue
			}
			relay, _ := t.view.RelayByID(config.URL)
			relay.Type = config.RelayType
			out = append(out, t.route(Route{
				Peer:       t.self,
				RelayID:    config.URL,
				Role:       config.RelayType,
				Source:     RouteSourcePin,
				SeenAt:     t.now(),
				VerifiedAt: t.now(),
			}, relay))
		}
	}

	if t.self != "" {
		for _, relay := range t.view.OutboxRelays(t.self) {
			out = append(out, t.route(Route{
				Peer:       t.self,
				RelayID:    relay.ID,
				Role:       network.RelayOutbox,
				Source:     RouteSourceSelfList,
				SeenAt:     t.now(),
				VerifiedAt: t.now(),
			}, relay))
		}
		for _, relay := range t.view.InboxRelays(t.self) {
			out = append(out, t.route(Route{
				Peer:       t.self,
				RelayID:    relay.ID,
				Role:       network.RelayInbox,
				Source:     RouteSourceSelfList,
				SeenAt:     t.now(),
				VerifiedAt: t.now(),
			}, relay))
		}
	}

	if t.lists != nil {
		rows, err := t.lists.ListAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if t.view.IsUserDisabled(row.Relay.RelayID) {
				continue
			}
			relay, _ := t.view.RelayByID(row.Relay.RelayID)
			relay.Type = relayListRoleToType(row.Relay.Role)
			out = append(out, t.route(Route{
				Peer:    row.Pubkey,
				RelayID: row.Relay.RelayID,
				Role:    relay.Type,
				Source:  RouteSourcePeerList,
				SeenAt:  t.now(),
			}, relay))
		}
	}

	for _, tag := range t.view.DiscoveredRelayTags() {
		for _, relay := range t.view.DiscoveredRelaysByTag(tag, 0) {
			if t.view.IsUserDisabled(relay.ID) {
				continue
			}
			out = append(out, t.route(Route{
				Peer:      "",
				RelayID:   relay.ID,
				Role:      relay.Type,
				Source:    RouteSourceTopic,
				Temporary: true,
				SeenAt:    t.now(),
			}, relay))
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Peer != out[j].Peer {
			return out[i].Peer < out[j].Peer
		}
		if out[i].RelayID != out[j].RelayID {
			return out[i].RelayID < out[j].RelayID
		}
		return out[i].Source < out[j].Source
	})
	return out, nil
}

// PeerRoutes returns the routes one peer contributes. Empty peer means
// topic-signal routes with no single named owner.
func (t *RouteTable) PeerRoutes(ctx context.Context, peer string) ([]Route, error) {
	all, err := t.Routes(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(r Route) bool { return r.Peer != peer }), nil
}

// Block disables a relay for this account across every learned source.
func (t *RouteTable) Block(ctx context.Context, relayID string) error {
	t.view.SetUserDisabled(relayID, true)
	if t.pins != nil {
		return t.pins.SetDisabled(ctx, relayID, true)
	}
	return nil
}

// Unblock clears the account's local off-verdict. It does not re-add a relay to
// any peer list; the next learned list does that.
func (t *RouteTable) Unblock(ctx context.Context, relayID string) error {
	t.view.SetUserDisabled(relayID, false)
	if t.pins != nil {
		return t.pins.SetDisabled(ctx, relayID, false)
	}
	return nil
}

func (t *RouteTable) route(base Route, relay network.Relay) Route {
	if len(relay.Addresses) > 0 {
		base.Addresses = relay.Addresses
	}
	base.Health = t.view.Health(relay.ID)
	return base
}

func relayListRoleToType(role repository.RelayListRole) network.RelayType {
	switch role {
	case repository.RelayListRoleInbox:
		return network.RelayInbox
	case repository.RelayListRoleOutbox:
		return network.RelayOutbox
	default:
		return network.RelayUnknown
	}
}
