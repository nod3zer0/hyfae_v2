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
//
// What none of these can prove is the number at scale: that is the sim-run
// half of ticket 07, which asserts the counters CoordSnapshot exports rather
// than re-counting here.

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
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
