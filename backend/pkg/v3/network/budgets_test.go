package network_test

// The ratchet's binding assertions (relays-as-trackers ticket 07). budgets.go
// states the rule — every emission rate is an exported symbol a protocol
// change must edit deliberately — and this file is its teeth for bindings no
// other test already reads: a constructor default that drifted back to a
// literal would leave every mechanism test green while the audit point in
// budgets.go stopped meaning anything.
//
// Bindings already pinned elsewhere on purpose, and where:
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
		t.Fatalf("NewConvergence MaxRelays = %d, want budget %d — "+
			"the coverage cap is ratchet's number, never constructor literal",
			c.MaxRelays, network.BudgetCoverageRelays)
	}
}

// TestFailover_ForegroundBudgetIsTheCoverageBudget pins the profiles'
// relationship (relays-as-trackers ticket 03): the foreground budget is
// the coverage plane's own symbol, not a second four, so the two can
// never drift; the background number is its own ratchet row. The probe
// cap reads the foreground budget too, which is why it is bound by the
// same equality rather than a second constant.
func TestFailover_ForegroundBudgetIsTheCoverageBudget(t *testing.T) {
	if network.BudgetForegroundRelays != network.BudgetCoverageRelays {
		t.Fatalf("BudgetForegroundRelays = %d, want the coverage budget %d — "+
			"the profiles move the same dial, never two numbers that disagree",
			network.BudgetForegroundRelays, network.BudgetCoverageRelays)
	}
	if network.BudgetFailoverProbeCandidates != network.BudgetForegroundRelays {
		t.Fatalf("BudgetFailoverProbeCandidates = %d, want the foreground budget %d — "+
			"probing is joining at the same cap, not a separate quota",
			network.BudgetFailoverProbeCandidates, network.BudgetForegroundRelays)
	}
}
