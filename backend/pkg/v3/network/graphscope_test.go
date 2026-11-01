package network

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// graphscope_test.go covers ADR 0036's Filter.GraphScoped: a read may plan
// from the social graph without letting that graph filter what the relay
// sends back. The case it exists for is the standing control-plane
// subscription — kinds-only, so it matches strangers on purpose, and so
// (before this directive) planning nothing and landing on the pinned
// fallback: the node hears its own relay's annotations and nobody else's.

// controlKinds is what the modules' declared interest collapses to for the
// control plane: community notes, attached context, wiki revisions. No
// authors, no tags — the shape that plans nothing on its own.
var controlKinds = []int{30005, 30007, 8818}

func controlFilter() Filter { return Filter{Kinds: controlKinds} }

func TestGraphScopedReadPlansOntoFollowedOutboxes(t *testing.T) {
	view := NewNetworkView()
	view.SetRelayList("self", []Relay{relayA("r-self", RelayOutbox)})
	view.SetRelayList("bob", []Relay{relayA("r-hub1", RelayOutbox)})
	view.SetRelayList("carol", []Relay{relayA("r-hub2", RelayOutbox)})
	// dave publishes on a hub of his own and is NOT followed: the graph
	// set must not grow to cover him.
	view.SetRelayList("dave", []Relay{relayA("r-stranger", RelayOutbox)})
	view.PinRelay(relayA("r-home", RelayOutbox))

	follows := social.NewFollowGraph()
	follows.Follow("self", "bob")
	follows.Follow("self", "carol")

	r := NewRendezvous(view, "self", follows)

	ids := endpointIDs(r.GetOptimalRelays(controlFilter()))
	assert.Empty(t, ids, "a kinds-only control filter still plans nothing by itself")

	ids = endpointIDs(r.GetOptimalRelays(Filter{Kinds: controlKinds, GraphScoped: true}))
	assert.Contains(t, ids, "r-hub1", "a followed author's hub carries the control read")
	assert.Contains(t, ids, "r-hub2", "the cap leaves room for it, so does the second hub")
	assert.Contains(t, ids, "r-self", "self is its own audience: annotations on our posts live here")
	assert.Contains(t, ids, "r-home", "the pin is not a coverage survivor")
	assert.NotContains(t, ids, "r-stranger", "the widening follows the graph, not the world")
}

func TestGraphScopedDirectiveNeverReachesTheWire(t *testing.T) {
	// The whole design rests on this: planning wider must not narrow what
	// the relay answers. GraphScoped is deliberately unmapped in
	// toNostrFilter, so the REQ stays kinds-only.
	nf := toNostrFilter(Filter{Kinds: []int{30007}, GraphScoped: true})
	assert.Empty(t, nf.Authors, "the graph plans endpoints; it does not filter events")
	assert.Equal(t, []int{30007}, nf.Kinds)
}

func TestGraphScopedPlanCapsAtMaxCoverageRelays(t *testing.T) {
	view := NewNetworkView()
	view.PinRelay(relayA("r-home", RelayOutbox))
	follows := social.NewFollowGraph()
	// Six followed authors, each publishing only to their own hub: coverage
	// must rank and cap, not fan out to every hub the graph touches.
	for i, name := range []string{"a", "b", "c", "d", "e", "f"} {
		view.SetRelayList(name, []Relay{relayA("hub"+string(rune('0'+i)), RelayOutbox)})
		follows.Follow("self", name)
	}

	r := NewRendezvous(view, "self", follows)
	ids := endpointIDs(r.GetOptimalRelays(Filter{Kinds: []int{30007}, GraphScoped: true}))

	assert.LessOrEqual(t, len(ids), BudgetCoverageRelays+1,
		"at most the coverage cap plus the pin: the control sub sits on relays this node already keeps open")
	assert.GreaterOrEqual(t, len(ids), 2)
}

func TestGraphScopedDayZeroPlansNothingForTheFallbackToCatch(t *testing.T) {
	// Day zero: no follows, no learned relay lists. The directive must not
	// invent a plan — Subscribe's pinned+bootstrap fallback is what carries
	// a fresh install, and it only fires on an empty plan.
	view := NewNetworkView()
	r := NewRendezvous(view, "self", social.NewFollowGraph())
	assert.Empty(t, r.GetOptimalRelays(Filter{Kinds: []int{30007}, GraphScoped: true}))

	// A planner built without a graph behaves the same way.
	rNoGraph := NewRendezvous(view, "self", nil)
	assert.Empty(t, rNoGraph.GetOptimalRelays(Filter{Kinds: []int{30007}, GraphScoped: true}))

	// With a pin, the pin is the plan — the home hub keeps its ears before
	// the graph knows anything.
	view.PinRelay(relayA("r-home", RelayOutbox))
	require.Equal(t, []string{"r-home"}, endpointIDs(r.GetOptimalRelays(Filter{Kinds: []int{30007}, GraphScoped: true})))
}

func TestGetOptimalRelays_PlainFilterUnchangedByTheDirectiveBranch(t *testing.T) {
	// Regression guard for every other caller: an author- or tag-planned
	// read that does not set the flag plans exactly what it did before.
	view := NewNetworkView()
	view.SetRelayList("bob", []Relay{relayA("r-hub1", RelayOutbox)})
	view.SetRelayList("owner", []Relay{relayA("r-tag", RelayOutbox)})
	view.RecordTagActivity("go", "r-tag")
	view.PinRelay(relayA("r-home", RelayOutbox))

	follows := social.NewFollowGraph()
	follows.Follow("self", "bob")
	r := NewRendezvous(view, "self", follows)

	authors := endpointIDs(r.GetOptimalRelays(Filter{Authors: []string{"bob"}}))
	assert.Equal(t, []string{"r-hub1"}, authors, "author planning does not gain the pin")
	tags := endpointIDs(r.GetOptimalRelays(Filter{Tags: []string{"go"}}))
	assert.Equal(t, []string{"r-tag"}, tags)
}
