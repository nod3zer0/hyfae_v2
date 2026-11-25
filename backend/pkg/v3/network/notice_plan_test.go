package network

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// seedCoveredAuthor wires one author's covered-set evidence: the author's
// outbox list, plus two claimants whose presence, relay lists and claims
// all name the author's relay.
func seedCoveredAuthor(t *testing.T, view *NetworkView, author string, claimantRelay string) {
	t.Helper()
	view.SetRelayList(author, []Relay{relayA("r-"+author, RelayOutbox)})
	// The claimants stand on their OWN hub (the overlay's core), not the
	// covered author's relay — the real topology: the claimant hubs are
	// the notice plane's infrastructure and stay in the plan while the
	// covered author's hub is what the trim drops.
	for i, claimant := range []string{"fwd-a", "fwd-b"} {
		ownHub := fmt.Sprintf("r-claimant-%c", 'a'+rune(i))
		view.SetRelayList(claimant, []Relay{relayA(ownHub, RelayOutbox)})
		view.RecordPresence(Presence{From: claimant, Relays: []string{claimantRelay}})
		view.RecordForwarderClaim(ForwarderClaim{
			From: claimant, SubjectType: ClaimSubjectAuthor, SubjectID: author,
		})
	}
}

func TestGetOptimalRelays_DropsCoveredAuthorFromCoverage(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	trust := map[string]float64{"fwd-a": ServingTrustLine, "fwd-b": ServingTrustLine}
	view.SetNoticeTrustReader(func(pk string) float64 { return trust[pk] })

	// two followed authors on distinct relays; alice is covered by two
	// claimants standing her outbox relay, bob is covered by nobody
	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	follows.Follow("self", "bob")
	seedCoveredAuthor(t, view, "alice", "r-alice")
	view.SetRelayList("bob", []Relay{relayA("r-bob", RelayOutbox)})

	r := NewRendezvous(view, "self", follows)
	eps := endpointIDs(r.GetOptimalRelays(Filter{GraphScoped: true}))
	// The covered author's hub drops from the plan: the covered set's
	// trim excludes alice from the coverage audience, the claimant hubs
	// join through the infrastructure leg, and the self-inbox leg is
	// inert for a pure subscriber (its inbox is its own pinned hub).
	assert.NotContains(t, eps, "r-alice",
		"the covered author's outbox relay drops out of the coverage plan")
	assert.Contains(t, eps, "r-bob",
		"the uncovered author keeps competing for the coverage budget")

	// one claimant falling below the adoption gate: the hysteresis hold
	// bridges the dip — the covered set stays closed through the grace
	// window (the renegotiation decides past it), so the plan must NOT
	// flap on a transient trust dip. The claimant hubs stay in the plan
	// (the notice plane's infrastructure).
	trust["fwd-a"] = 0
	eps2 := endpointIDs(r.GetOptimalRelays(Filter{GraphScoped: true}))
	assert.NotContains(t, eps2, "r-alice",
		"the hysteresis hold bridges a single claimant's trust dip — no flap")
	assert.Contains(t, eps2, "r-claimant-a",
		"the claimant hubs are the notice plane's infrastructure")
}

func TestConvergence_TargetExcludesCoveredAuthors(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	view.SetNoticeTrustReader(func(string) float64 { return ServingTrustLine })

	follows := social.NewFollowGraph()
	follows.Follow("self", "alice")
	follows.Follow("self", "bob")
	seedCoveredAuthor(t, view, "alice", "r-alice")
	view.SetRelayList("bob", []Relay{relayA("r-bob", RelayOutbox)})

	mgr := NewConnectionManager(NewRendezvous(view, "self", follows), view)
	c := NewConvergence(mgr, view, "self", follows)
	target := relayIDsOf(c.targetRelays())
	assert.NotContains(t, target, "r-alice",
		"the covered author's relay is not a convergence target while coverage holds")
	assert.Contains(t, target, "r-bob",
		"the uncovered author's relay stays targeted")
}
