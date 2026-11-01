package network

import "time"

// Budgets are the coordination plane's emission and consumption limits.
//
// They live here, exported, because every one of them is a claim about
// amplification that someone has to be able to find, quote and measure.
// A rate buried in a component's constructor cannot be audited against
// the sim run that is supposed to prove it, and two components that each
// picked their own cap disagree about the network's size — which is how
// a budget stops being one. Any protocol change that moves an emission
// rate moves it here and to the test that reads the symbol, never to a
// literal at the call site (relays-as-trackers spec, code shape rule 3).
//
// Only the constants this plane's new traffic needs are gathered so far.
// The older rates (JitterMax, MaxFulfillers, AnswerTTL, maxCoverageRelays
// and the rest) still sit on the components that use them; ticket 07's
// ratchet pulls them in here alongside the post-run assertions that read
// them, so the move happens in one change with its measurements rather
// than in a rename that nothing checks.
const (
	// BudgetReferralsPerWant caps a referral in both directions, and the
	// two halves are one number on purpose: a responder never names more
	// relays than a requester will ever consume, so a peer that wants to
	// push a relay list at us cannot do it in one packet.
	//
	// Three is BitTorrent-PEX-scale small on purpose. A referral is a hint
	// about where to LOOK, and the content still has to verify, so the cost
	// of the hint being wrong is one query round — the cheapest place in the
	// protocol to be wrong, and therefore the place to keep the least traffic.
	BudgetReferralsPerWant = 3

	// ReferralFreshnessFloor is how old the kind-10002 behind a referral may
	// be. Measured against the edition's own stamp (the relay list's version
	// anchor), never against when this node happened to store it: a list
	// synced from a backup yesterday is not fresh knowledge.
	//
	// Flat, and deliberately not a function of trust or churn. Seven days is
	// "a week of someone moving house without telling us" — long enough that
	// a normal author's list is still current, short enough that a relay
	// that has since closed stops being recommended on the strength of stale
	// gossip. Past the floor the answer is silence, which is what the
	// want-list already gets from a peer that simply does not know.
	ReferralFreshnessFloor = 7 * 24 * time.Hour
)
