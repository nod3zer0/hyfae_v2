package network

import "time"

// Budgets are the coordination plane's emission and consumption limits, and
// since ticket 03 the numbers its ranking decisions are made of.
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

	// UsefulnessHalfLife is how long a served want keeps voting: a relay or
	// peer that delivered for us today counts half as much tomorrow.
	//
	// The horizon is a day because the question it answers — "does this one
	// actually deliver" — is worth re-answering daily (relays get congested,
	// peers go mobile) while still outlasting a night with the laptop shut.
	// Paired with UsefulnessFloor it gives ~six days of memory, which is the
	// same "a week" the referral floor uses for location knowledge: two
	// numbers in this file that mean "recently", not two that disagree.
	UsefulnessHalfLife = 24 * time.Hour

	// UsefulnessFloor is where a decayed tally is dropped rather than kept:
	// one sixty-fourth of a single serve, i.e. six half-lives back. Below
	// that the tally cannot change a comparison at the precision ranking
	// works in, so keeping it would only make "served us in 2019" and "never
	// served us" look like different answers.
	UsefulnessFloor = 1.0 / 64

	// UsefulnessCredit is the tally at which "this one serves me" is fully
	// believed. Past it the question is answered and further evidence is
	// noise: a chatty peer that served us twice a minute for an hour must not
	// out-score one that served us once an hour for a day, and an unbounded
	// tally would let measured history outrank the tiers below.
	UsefulnessCredit = 8.0

	// PeerTierServed and PeerTierFollows are the decades a direct-fetch
	// candidate starts in: a peer that has served us outranks a peer we
	// merely follow, which outranks a stranger (relays-as-trackers ticket
	// 03). The decade is ten wide and UsefulnessCredit is eight, so measured
	// history can reorder candidates *within* a tier and never across one.
	PeerTierServed  = 20.0
	PeerTierFollows = 10.0
)
