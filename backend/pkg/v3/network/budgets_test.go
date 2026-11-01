package network_test

// The ratchet's binding assertions (relays-as-trackers ticket 07). budgets.go
// states the rule — every emission rate is an exported symbol a protocol
// change must edit deliberately — and this file is its teeth for bindings no
// other test already reads: a constructor default that drifted back to a
// literal would leave every mechanism test green while the audit point in
// budgets.go stopped meaning anything.
//
// Bindings already pinned elsewhere on purpose, and where:
//   - BudgetCapabilityRelays: peer_capability_test.go feeds more relays than
//     the symbol through NormalizeListen and reads the cut back off the same
//     symbol, on the ingest path and on the published payload.
//   - one 11003 per author per cadence: rendezvous's publish tests (a burst
//     of signals stages one edition; the reconcile tick catches an
//     unsignalled plan change) — the cadence is the relay-list leg's own
//     deadline, not a constant this package owns.
//   - zero new REQs for the announcement: CoordinationKinds carries 11003
//     over the subscription that already exists (the comment at the symbol
//     states the design), and relayleg's
//     TestSubscriptionKindsIsolatesThePeerPlane pins both signaling kinds on
//     one subscription — an integer in a REQ already being sent, never a
//     second REQ.
//   - the marker cap's MECHANISM (the third deliverer backs off):
//     TestFulfiller_ServeRecorderSilentWhenCapped in fulfiller_test.go,
//     which reads the field rather than any constant, as a mechanism test
//     should.
//   - the coverage cap's MECHANISM (a graph-scoped plan fans out to at most
//     the cap plus the pin): graphscope_test.go, which reads
//     BudgetCoverageRelays for its bound, so the cap moving moves the
//     expectation with it.
//   - the tag cap (BudgetTagRelays) has no constructor to bind — every path
//     reads the symbol inline — so its single reader IS the mechanism:
//     TestGetPublishRelays_CapsTagFanOutAtTheBudget in coverage_test.go cuts
//     a five-hub tag at exactly the symbol.
//
// What none of these can prove is the number at scale: that is the sim-run
// half of ticket 07, which asserts the counters CoordSnapshot exports rather
// than re-counting here.

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// TestDirectFetcher_MaxHopsReadsTheSignalingBudget pins the production
// default to the ratchet symbol. The mechanism bound itself (the dial count
// stops at MaxHops) lives with the dial leg in directfetch_dial_test.go and
// reads the same symbol, so editing the budget moves the expectation and the
// default together — while a constructor that quietly picked its own number
// fails here.
func TestDirectFetcher_MaxHopsReadsTheSignalingBudget(t *testing.T) {
	peers := network.NewPeerManager()
	d := network.NewDirectFetcher(peers, network.NewSourceSelector(peers))
	if d.MaxHops != network.BudgetSignalingOffersPerFetch {
		t.Fatalf("NewDirectFetcher MaxHops = %d, want the budget %d — "+
			"the default is the ratchet's number, never a constructor literal",
			d.MaxHops, network.BudgetSignalingOffersPerFetch)
	}
}

// TestFulfiller_MaxFulfillersReadsTheDeliveryBudget pins the marker cap's
// production default the same way, at the constructor itself: the suite's
// Fulfiller fixtures are white-box (package network), and borrowing one
// would move the binding an indirection away from the literal it guards.
func TestFulfiller_MaxFulfillersReadsTheDeliveryBudget(t *testing.T) {
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	f := network.NewFulfiller(mgr, network.NewNoteStore(1),
		social.Contact{Node: social.NewNode("self", "")}, nil, 0)
	if f.MaxFulfillers != network.BudgetDirectDeliveriesPerFetch {
		t.Fatalf("NewFulfiller MaxFulfillers = %d, want the budget %d — "+
			"the delivery cap is the ratchet's number, never a constructor literal",
			f.MaxFulfillers, network.BudgetDirectDeliveriesPerFetch)
	}
}

// TestConvergence_MaxRelaysReadsTheCoverageBudget pins the bounded
// connection set's default: MaxRelays is how many relays convergence keeps
// open to hold an audience covered, and if the constructor re-acquired a
// literal, relay.go's three planning call sites could follow it and the
// symbol in budgets.go would say one number while the plane ran another.
// The mechanism half (the planned read fans out to at most the cap plus the
// pin) lives in graphscope_test.go and reads the same symbol.
func TestConvergence_MaxRelaysReadsTheCoverageBudget(t *testing.T) {
	view := network.NewNetworkView()
	mgr := network.NewConnectionManager(network.NewRendezvous(view, "self", nil), view)
	c := network.NewConvergence(mgr, view, "self", nil)
	if c.MaxRelays != network.BudgetCoverageRelays {
		t.Fatalf("NewConvergence MaxRelays = %d, want the budget %d — "+
			"the coverage cap is the ratchet's number, never a constructor literal",
			c.MaxRelays, network.BudgetCoverageRelays)
	}
}
