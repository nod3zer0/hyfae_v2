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
// The older rates (JitterMax, AnswerTTL and the rest) still sit on the
// components that use them; ticket 07's ratchet pulls them in here alongside
// the assertions that read them, so the move happens in one change with its
// measurements rather than in a rename that nothing checks. Two deliberate
// exceptions to the pull:
//
//   - AnswerTTL STAYS a Fulfiller field, by the table's own "reused, not
//     duplicated" rule: it is the one answer-repeat window, the referral
//     ledger shares the field rather than naming a second window, and the
//     audit answer to "where is the repeat window" is that one symbol in
//     fulfiller.go — duplicating the number here would recreate the
//     two-components-disagree failure this file exists to prevent.
//   - JitterMax's assertion is the sim-scale spread of answers over the
//     decorrelation window, which is a measurement the suite cannot take;
//     it moves with the milestone run that measures it, not before.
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

	// BudgetCoverageRelays caps how many relays the greedy set-cover may
	// pick to carry one audience: the graph-read plan, the publish plan,
	// the mirror plan and Convergence's MaxRelays default all read it, so
	// "how many relays a follower's worth of coverage costs this node" is
	// one number, not four. It was relay.go's maxCoverageRelays until
	// ticket 07's ratchet pulled it here alongside its readers —
	// graphscope_test.go asserts the fanned-out read stays inside the
	// symbol plus the pin, and budgets_test.go pins the Convergence
	// default to it.
	//
	// Four was the plane's number before the ratchet named it (relays
	// picked to cover followers: the greedy cover stops adding relays once
	// the marginal one covers nobody new, so four is the ceiling on a
	// well-chosen handful, not a target), and its honest measurement at
	// scale is the milestone run's connection-count assertion, which reads
	// this symbol like every other row.
	BudgetCoverageRelays = 4

	// BudgetTagRelays caps how many topic-active relays one tag may add to
	// one plan, on every path that consults tag activity: the graph read
	// (GetOptimalRelays), the publish plan and the mirror plan. A tag is a
	// hint about where a topic lives, and the plan already carries the
	// follower's coverage plus the outbox, so what the tag may add is the
	// handful beyond that — two, the topic's best hub and its runner-up,
	// the plane's number from before the ratchet named it (relay.go's
	// maxTagRelays until ticket 07 moved it here, with the reader that
	// made the move honest: coverage_test.go asserts a publish plan's tag
	// fan-out is cut at exactly this symbol however wide the tag's reach).
	BudgetTagRelays = 2

	// BudgetDirectDeliveriesPerFetch caps how many peers this node may be
	// while they all deliver for one fetch: the marker cap a fulfiller
	// checks after its jitter wait, so the third peer to notice the same
	// want backs off instead of making the answer a crowd (the "a couple"
	// of the jitter-plus-marker discipline this plane has always had, now
	// named). It is NewFulfiller's MaxFulfillers default — the field stays
	// settable for tests, the literal may not come back, and
	// budgets_test.go is the binding.
	//
	// Two, and the two-ness is the load math: one deliverer is the answer,
	// the second is the redundancy that survives a flaky peer, and every
	// further one is the same bytes bought at another peer's expense.
	BudgetDirectDeliveriesPerFetch = 2

	// BudgetHaveAnswersPerWantPerRelay caps the Haves one want may draw from
	// this node on one relay inside one AnswerTTL window, counted by the
	// want's content identity (requester plus the filter fields), never its
	// handle — a sweep re-asks under a fresh handle by design, so the handle
	// is the one key this cap must not read. Until it landed the count was
	// unbounded: the per-handle delta-suppression stops repeats within one
	// handle and says nothing across sweeps, and this is the "8" the design
	// table set aside for exactly that ("unbounded today, delta-suppressed").
	//
	// Eight because honest traffic sits far under it: a two-minute sweep
	// re-asks a five-minute window's gap about twice, so a patient requester
	// whose re-asks genuinely earned new content still has headroom, while a
	// script re-asking every turn is done after eight answers — and pays
	// with its own missing answers, which is where the anti-troll plan wants
	// the cost (the asker's side, nobody else's bytes).
	//
	// The claim is spent per relay in SeenOn at answer time (a want that was
	// gated or had nothing new spends nothing), ages on the same AnswerTTL
	// the fetch and referral memory ages on, and shares maxAnswered as the
	// one ledger bound so "how much coordination history this node keeps"
	// cannot become three numbers that disagree.
	BudgetHaveAnswersPerWantPerRelay = 8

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

	// PeerTierServed and PeerTierFollows are contribution tiers for relay
	// serving and ranking: prior service is stronger evidence than a follow,
	// which is stronger than a stranger. They do not permit a direct event
	// session; all event retrieval goes through relays (ADR 0051).
	PeerTierServed  = 20.0
	PeerTierFollows = 10.0

	// The welcome allowance is what an unevidenced requester gets from us:
	// referrals always, content bytes only inside these three numbers
	// (relays-as-trackers ticket 05, spec decision 3).
	//
	// Both caps exist because they bind on different shapes of request. The
	// item count bounds a flood of ordinary notes; the byte cap bounds the
	// handful of large ones — a wiki revision, a long document — that would
	// sail under any count. Dropping either one lets the corresponding
	// request shape through unbounded.
	BudgetWelcomeItems  = 32
	BudgetWelcomeBytes  = 4 << 20 // 4 MiB, ~128 KiB per item at the count above
	BudgetWelcomeWindow = time.Hour

	// ServingTrustLine is the WoT projection at which a requester we have no
	// relationship with stops being a stranger.
	//
	// The number is arithmetic rather than taste, and the arithmetic belongs to
	// the WoT engine, which this package may not import — so it is spelled out
	// here and asserted in serve_policy_test.go against the engine's own
	// constants. wot.Evidence projects P = (R + BaseRate·PriorWeight) /
	// (Mass + PriorWeight) with BaseRate = ½ and PriorWeight = 2, so a vacuous
	// or balanced history is exactly 0.5, one positive data point is 0.667 and
	// one negative is 0.333. 0.6 therefore means "at least one positive
	// projection, with nothing negative dragging it back", and it sits far
	// enough above the vacuous opinion that decay arithmetic landing near 0.5
	// cannot tip a stranger into being served.
	ServingTrustLine = 0.6

	// ServingDistrustLine is below the engine's base rate: any negative mass at
	// all pulls a projection under 0.5, so a requester here has been observed
	// behaving badly rather than merely being unknown.
	//
	// Strictly below, on purpose. A history that is empty and a history that is
	// balanced both project to exactly 0.5 (wot.GetOpinion documents it: only
	// uncertainty tells them apart), and the gate's whole purpose is to treat
	// those as "no evidence" rather than as a bad report.
	ServingDistrustLine = 0.5

	// EmissionWindow is the sliding window every EmissionBudget* below is
	// measured over (flood-control ticket 01). One hour: long enough that a
	// legitimate burst (a user catching up on several ratings/endorsements
	// in one sitting) clears it easily, short enough that a flood costs its
	// sender real, repeated waiting rather than a one-time cap it shrugs off
	// and then floods again a minute later.
	EmissionWindow = time.Hour

	// EmissionBudgetSocialSignal caps how many single-fact social-signal
	// events (one rating, one dispute, one moderation label, one moderation
	// vote, one wiki endorsement or resolution) an UNKNOWN-trust sender may
	// emit per EmissionWindow. These are this codebase's cheapest-to-produce,
	// most numerous custom events — a reader legitimately rates or endorses
	// several things in a sitting — so the cap is generous relative to the
	// structural budget below, but still a real ceiling: twenty is "a busy
	// hour of genuine reading," not "a script."
	//
	// Trusted senders are never capped (EmissionLimiter.Allow); distrusted
	// senders are never allowed. This number only ever binds on the
	// unevidenced middle, the same welcome-allowance shape
	// BudgetWelcomeItems already uses for content requests.
	EmissionBudgetSocialSignal = 20

	// EmissionBudgetStructural caps the more expensive, less frequent
	// custom events — a wiki revision, a merge request, a merge response,
	// an attached context claim — an UNKNOWN-trust sender may emit per
	// EmissionWindow. Tighter than EmissionBudgetSocialSignal because each
	// one is a bigger artifact (a revision carries a full article body; an
	// attachment is a standing claim every node stores) and because a
	// legitimate author rarely produces more than a handful of these per
	// hour even when genuinely productive.
	EmissionBudgetStructural = 5

	// EmissionBudgetCoordinationSignal caps infrastructure assertions — a
	// relay-congestion notice, a relay-migration claim — an UNKNOWN-trust
	// sender may emit per EmissionWindow. A single legitimate node rarely
	// has more than one or two genuine infrastructure changes to report in
	// an hour; three leaves headroom for a node correcting an earlier
	// claim without opening the door to repeated false steering.
	EmissionBudgetCoordinationSignal = 3

	// EmissionBudgetTrustShare caps public whole-vector trust updates per
	// sender per EmissionWindow. These events are larger and more expensive to
	// ingest than a single rating: twelve allows occasional corrections beyond
	// a normal reading session while the debounce coalesces ordinary bursts.
	// Publication and ingestion use separate local ledgers, so receiving our
	// own echo cannot consume our publication allowance.
	EmissionBudgetTrustShare = 12

	// EmissionBudgetDiscovery caps how many want-lists (kind 21000... now
	// 30008, KindWantList) an UNKNOWN-trust sender may emit per
	// EmissionWindow, checked on the RESPONDER side (Fulfiller.OnDiscovery)
	// rather than the requester's own emission — relays-as-trackers ticket
	// 12's gap: every peer subscribed to the coordination plane pays the
	// processing cost of every want that crosses its relays, not just a
	// chosen target, so the cost of an unthrottled want flood lands on
	// bystanders rather than the sender. Tighter than
	// EmissionBudgetCoordinationSignal's 3: a single legitimate catch-up
	// session (several distinct "replies to post X" requests after being
	// offline a while) plausibly wants more than a couple, but a script
	// probing distinct wants every tick should still run out quickly. Ten is
	// "a genuinely busy catch-up session," not "continuous discovery."
	EmissionBudgetDiscovery = 10

	// EmissionBudgetContentSearch caps post/wiki free-text wants separately
	// from ordinary discovery. Three is a small interactive batch: one search
	// over both supported content scopes costs two wants, leaving room for a
	// refinement, while a sender varying terms to enumerate peers' content
	// indexes exhausts this budget long before the general discovery cap.
	// Name-search wants deliberately retain their existing discovery budget.
	EmissionBudgetContentSearch = 3

	// emissionKeyContentSearch is an internal EmissionLimiter namespace, not
	// a wire event kind. Content searches still count toward the general
	// KindWantList budget as well, so this tighter counter is additive rather
	// than a way to buy extra want-lists by changing the query shape.
	emissionKeyContentSearch = -KindWantList
)

// PeopleActivityHalfLife is the recency decay applied to a peer's
// tag-activity observations in the people-in-tag read (people-discovery
// ticket 01): one half-life for every signal, no per-source tuning —
// the grilling's settled rule. A week matches the freshness floors the
// rest of the routing evidence uses, so "active in tag" and "where the
// tag lives" go stale on the same clock.
const PeopleActivityHalfLife = 7 * 24 * time.Hour

// RelayActivityHalfLife is the recency decay applied to the relay-kind
// tag-activity ranking (network-pooling ticket 07): a relay's
// observation score halves for every week since it was last seen
// serving the tag. Deliberately the same figure as
// PeopleActivityHalfLife so "who is active in tag" and "where the tag
// lives" stale on one clock — the asymmetry this constant removed was
// a relay that hosted a tag heavily weeks ago outranking one serving
// it now until the 30-day prune cliff removed it wholesale. The prune
// cliff stays as the storage bound; this is the ranking truth.
const RelayActivityHalfLife = 7 * 24 * time.Hour

// NIP11FactsTTL bounds how long fetched relay facts are trusted before the
// next successful dial re-fetches them (network-pooling ticket 01). It is
// also the failure backoff's ceiling: a relay whose HTTP endpoint is dead
// can never be retried more often than a fresh fact would have been
// fetched, so the facts machinery cannot become a polling loop on a broken
// relay. A week matches the freshness floors routing evidence uses
// elsewhere.
const NIP11FactsTTL = 7 * 24 * time.Hour

// NIP11BackoffInitial is where the failure ladder starts: after a failed
// fetch, the next try is one hour away, then doubling from there (capped by
// NIP11FactsTTL). Fetches are dial-triggered only — no dial, no retry — so
// the ladder spends nothing on relays no plan still names.
const NIP11BackoffInitial = time.Hour

// FollowObservedMaxEntries bounds one kind-30009 follow-observed report: a
// follow set larger than this publishes only the most recently updated
// entries, because the report is replaceable (the stored set never grows)
// and a comparing peer needs the freshest stamps first — the tail of a
// huge follow set is the part with no comparison value. A thousand
// comfortably covers real follow sets while keeping the event's content
// under the relays' max_message_length floors.
const FollowObservedMaxEntries = 1000

// PeopleServeWeight is how much more one observed serve (a Have
// answering a tag-shaped want) counts than one observed post in the
// people-in-tag read (people-discovery ticket 01). Serving is the
// scarcer, more honest cooperation signal — anyone can post into a
// tag, only a peer holding content answers a want — so it carries a
// named multiplier rather than being counted 1:1 with posting. Five:
// one serve outweighs a handful of posts, not a month of them.
const PeopleServeWeight = 5.0

// RelayDeadThreshold is how long a previously-answering relay must stay
// silent before this node publishes a dead verdict about it (network-pooling
// ticket 04): three days of failed probes — long enough that a bad weekend
// is not a death, short enough that a dead relay stops being published to
// within the watermark's weekly window. The emission itself stays
// gate-bounded by RelayVerdictEmissionGate.
const RelayDeadThreshold = 72 * time.Hour
