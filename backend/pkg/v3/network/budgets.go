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
//     duplicated" rule: it is the one answer-repeat window, and the audit
//     answer to "where is the repeat window" is that one symbol in
//     fulfiller.go — duplicating the number here would recreate the
//     two-components-disagree failure this file exists to prevent.
//   - JitterMax's assertion is the sim-scale spread of answers over the
//     decorrelation window, which is a measurement the suite cannot take;
//     it moves with the milestone run that measures it, not before.
const (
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

	// Failover constants (relays-as-trackers ticket 03). The trigger is a
	// burst, not a rate: FailoverFailureThreshold failed dials inside
	// FailoverFailureWindow mark a relay degraded — two failures close
	// together is "this relay stopped answering now", which one failure
	// alone (a blip, a restart) is not. A successful dial clears both the
	// streak and the degraded mark, so recovery needs no second timer.
	FailoverFailureThreshold = 2
	FailoverFailureWindow    = 30 * time.Second

	// FailoverProbeCadence and BudgetFailoverProbeCandidates bound the
	// candidate probe pass: every minute, up to four not-currently-connected
	// learned relays get one dial each, so a route a peer's list named can
	// prove itself without waiting for a gap to force the question. Four is
	// the foreground budget — probing is the same act as joining, just
	// unsolicited — and the cadence matches the healer's minute, so the two
	// passes alternate on the same clock instead of interleaving.
	FailoverProbeCadence          = time.Minute
	BudgetFailoverProbeCandidates = 4

	// BudgetForegroundRelays and BudgetBackgroundRelays are the automatic
	// route budgets by session profile. The foreground number is
	// BudgetCoverageRelays (same plane, same ratchet symbol — the profiles
	// move the same dial); the background number is what a mobile node keeps
	// connected while backgrounded: the pinned home plus one healthy learned
	// route, not the full plan.
	// BudgetBackgroundAdmitPerSecond caps how many network-delivered notes
	// the background ingest path (the backfill dispatch sink) pushes through
	// the full pipeline per second, burst allowed above. The measured
	// problem (2026-11-24, live-relay run): a fresh account's backfill drove
	// the pipeline at 70-106%% of a core for minutes — on a laptop a fan
	// heater, on a phone a battery drain, and the network dies if its nodes
	// are that expensive to run. Five per second (burst 20) keeps a node
	// useful — a full backfill sweep still drains — while capping the
	// pipeline's share of the machine; the sweep loop blocks on the pacer,
	// so the throttle lands on the backfill's own loop, not the live pump.
	BudgetBackgroundAdmitPerSecond = 5

	// BudgetBackgroundAdmitBurst is the pacer's burst: how many notes the
	// background path may admit back-to-back before the per-second rate
	// bites. Twenty covers a sweep's first page without waiting.
	BudgetBackgroundAdmitBurst = 20

	BudgetForegroundRelays = BudgetCoverageRelays
	BudgetBackgroundRelays = 2

	// BudgetTopicForegroundRelays and BudgetTopicBackgroundRelays cap how
	// many topic-signal relays may enter the automatic plan per profile
	// (relays-as-trackers ticket 03). Topic signals are the weakest route
	// evidence — a tag's crowd, not a peer's signed list — so they may fill
	// a plan's spare capacity but never dominate it: two foreground slots,
	// one background.
	BudgetTopicForegroundRelays = 2
	BudgetTopicBackgroundRelays = 1

	// BudgetAutomaticAdvertisedRelays caps how many promoted fallback
	// routes the published edition may carry (relays-as-trackers ticket
	// 04): two, the maximum the automatic half of the advertised set can
	// grow to before the oldest promotion is evicted. The user's pins are
	// not counted — they are the user's list, and this cap governs only
	// what the node added to it on its own judgment.
	BudgetAutomaticAdvertisedRelays = 2

	// Protocol-hardening caps (relays-as-trackers ticket 07). Each is a
	// wire-shaped ceiling on what one coordination event may claim, so a
	// hostile peer cannot spend our memory with an oversized ask.
	BudgetWantIDsPerRequest     = 64  // ids one want or fetch may name
	BudgetWantAuthorsPerRequest = 16  // authors one want may name
	BudgetFetchBatchIDs         = 32  // ids one outbound fetch batches
	BudgetIntakePerSenderMinute = 30  // coordination events one sender may send per minute
	BudgetSignalPerSenderMinute = 60  // media signaling events one sender may send per minute
	BudgetClaimsSeenHandles     = 256 // WebRTC claim handles tracked at once
	BudgetClaimsSeenPerHandle   = 8   // claimants one handle may have
	BudgetWantLedgerKeys        = 64  // ids one fetch-wanted batch carries in the ledger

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

	// Forwarding-family caps and cadences (post-notice forwarding ticket).
	//
	// BudgetPresenceRelays bounds what one presence event may claim about
	// the sender's live connections, so a hostile presence cannot spend
	// our memory on a relay list the protocol never meant to carry.
	// Sixteen is the want-author scale, generous against honest NIP-65
	// sized lists (a handful of relays).
	//
	// PresenceRepublishCadence is how often a node re-issues its presence
	// edition, and PresenceFreshnessWindow is how long an edition stays
	// credible after its timestamp. The pair encodes the family's
	// freshness discipline: claims and acks are static while the
	// relationship is unchanged and borrow their freshness from the
	// claimant's presence, so the only periodic emission in the family is
	// one presence per node — twelve per hour at the five-minute cadence.
	//
	// BudgetNoticeTags bounds the tag hints one post notice may carry, so
	// a notice cannot smuggle an unbounded tag list past the
	// tag-subscription matcher. Eight covers an honestly-tagged post.
	BudgetPresenceRelays     = 16
	BudgetNoticeTags         = 8
	PresenceRepublishCadence = 5 * time.Minute

	// AckFreshnessWindow is how long a subscriber keeps treating that
	// ack as evidence the forwarder relationship holds. The pair gives
	// the ack its own freshness clock: the subscriber's receipt of the
	// ack is the direct evidence (it arrived through the p-tag route,
	// independent of the subscriber's control-plan coverage), and the
	// renegotiation's periodic re-ack keeps it alive without borrowing
	// from the claimant's presence — the presence arrives through the
	// control plane, whose coverage-planned legs lose the claimant hubs
	// at scale, and a subscriber-side gate keyed on the subscriber's
	// view of the claimant's presence breaks exactly when that plan
	// trims. The window is twice the cadence so one missed re-ack (a
	// slow relay retry, a replan gap) never locks a serving claimant out.
	// EmissionBudgetPresence caps presence editions per UNKNOWN-trust
	// sender per EmissionWindow. Honest traffic sits at twelve per hour
	// (the republish cadence above), so twenty-four is one full window of
	// headroom — enough that a slow relay retry never locks a node out of
	// its own liveness, while a presence flood from an unknown sender
	// still hits a real ceiling. Trusted senders are never capped
	// (EmissionLimiter.Allow); distrusted senders never allowed.
	//
	// BudgetNoticeLegRelays caps how many claimant outbox relays the
	// notice REQ leg may add to one plan (post-notice forwarding ticket
	// 06). The leg is the subscriber-side reception point for
	// replaceable-latest post notices: forwarders publish notices to
	// their own outboxes, so the leg dials those. Capped at the coverage
	// budget's scale — the leg substitutes for the coverage slots the
	// covered authors vacated, and an uncapped union over many covered
	// subjects would defeat the connection savings it exists to buy.
	// Claimants' relays overlap heavily in practice (co-followers
	// converge on the same relays), so the cap binds only on genuinely
	// scattered coverage, where the honest answer is to keep the closest
	// hub rather than chase every claimant.
	BudgetNoticeLegRelays = BudgetCoverageRelays

	// NoticeDesignatedForwarders is K, the redundancy the whole family
	// is built around (post-notice forwarding ticket 05): a subscriber
	// treats a subject as covered once up to this many distinct
	// claimants hold fresh acks for it — one deliverer, one redundancy,
	// exactly the shape BudgetDirectDeliveriesPerFetch pins for content.
	// Further acks change nothing: a fourth forwarder is the same bytes
	// bought at another peer's expense, so the designated set is a cap,
	// not a quorum to grow into.
	NoticeDesignatedForwarders = 2

	// NoticeAuditSamplingRate is the fraction
	// subscriber re-audits per audit sweep (post-notice forwarding ticket 02):
	// the low-rate random re-check half of the hash-existence audit, for
	// notices the subscriber never acts on. ~5% per the spec's open defaults —
	// each sweep samples a held notice with this probability, so a held notice
	// is re-checked on average once per 1/rate sweeps. The rate prices only
	// the subscriber's own resolve of the sampled post: minority sampling
	// keeps the honest cost negligible, while independent draws keep a planted
	// fake from predicting or outpacing the schedule into safety.
	//
	// NoticeAuditTTL is how long after a notice made its claim its referenced
	// post must resolve before unresolvable counts as fake. A day: long
	// enough that an honest post has crossed every freshness cycle the
	// forwarding family runs (the presence freshness window above and the
	// ≤24h watermark healing), short enough that a planted fake's penalty
	// lands while the notice still matters. Before the TTL an unresolvable
	// post is inconclusive — in flight is not a lie — and a found post is
	// never aged into a penalty at all: stale-but-real is not lying.
	NoticeAuditSamplingRate = 0.05
	NoticeAuditTTL          = 24 * time.Hour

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
	// the fetch memory ages on, and shares maxAnswered as the
	// one ledger bound.
	BudgetHaveAnswersPerWantPerRelay = 8

	// UsefulnessHalfLife is how long a served want keeps voting: a relay or
	// peer that delivered for us today counts half as much tomorrow.
	//
	// The horizon is a day because the question it answers — "does this one
	// actually deliver" — is worth re-answering daily (relays get congested,
	// peers go mobile) while still outlasting a night with the laptop shut.
	// Paired with UsefulnessFloor it gives ~six days of memory.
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
	// content bytes only inside these numbers
	// (relays-as-trackers ticket 05, spec decision 3).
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

	// BudgetAggregateIngest caps the node-wide total of UNKNOWN-trust
	// social-signal events (the sweep's security M4): per-sender budgets
	// bound one key, but a botnet of N keys multiplies every one of them.
	// The aggregate is the ceiling the per-sender math cannot give —
	// 1,000 keys x EmissionBudgetSocialSignal is 20,000 rows/hour unless
	// a node-wide window also bounds the sum. Counted across the gated
	// kinds (DMs, comments, labels, votes, ratings) at the same seams the
	// per-sender gate runs. Trusted traffic does not count against it:
	// the ceiling exists for the unevidenced middle, not for the readers
	// the WoT graph already vouches for. Generous relative to one
	// sender's twenty — a hundred strangers an hour is a very chatty
	// fresh node — but a real ceiling, unlike unbounded.
	BudgetAggregateIngest = 100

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

// The delivery queue's emission pace, as vars: package-level, never
// mutated in production, shrinkable by a test before the engine is
// constructed - the same contract RelayListPublishDebounce and the
// freshness windows carry. The pace exists because the queue is the
// burst source: a fetch serving forty notes or a day-zero relay-list
// publish fires its publishes back to back, and a burst that outruns
// the receiving side's bounded ingest buffers sheds ITSELF - the
// drop-oldest buffer drops the very notes the queue exists to deliver
// (the isolation probe measured ten of eighty possible receipts
// survive an unpaced forty-note burst). The paced retry is short by
// design: the meter's denial is a pacing decision, and the callers
// that enqueue from the ingest loop must never block on it - a blocked
// ingest sheds everything behind the note that waited.
var (
	BudgetDeliveryPublishPerSecond  = 2
	BudgetDeliveryPublishBurst      = 4
	BudgetDeliveryPublishPacedRetry = 250 * time.Millisecond
	BudgetDeliveryQueueTick         = time.Second
)

// The forwarding family's three clocks are vars, not consts, solely so
// tests can shrink them before the engines are constructed (the
// WatermarkCadence rule) — post-notice forwarding ticket 08's seam.
//
// PresenceFreshnessWindow is how long a presence edition stays credible
// after its timestamp. The freshness discipline: claims and acks are
// static while the relationship is unchanged and borrow their freshness
// from the claimant's presence, so the only periodic emission in the
// family is one presence per node — twelve per hour at the five-minute
// cadence. The covered-set gate's staleness half and the ack freshness
// check both read it, and a scenario that kills a claimant must be able
// to wait out the grace in seconds rather than the production half hour.
//
// RenegotiationWindow is how long a published subscription want must age
// before a subscriber holding fewer than NoticeDesignatedForwarders fresh
// acks for its subject may republish it at a fresh handle (the
// renegotiation half of ticket 05). Pinned to the presence freshness
// window — the family's one freshness clock — so an uncovered subject
// re-advertises at most twice per hour, and a republication is never
// tighter than the window a forwarder's presence needs to prove the
// claimant alive. Each republication burns EmissionBudgetDiscovery at
// every responder, which is exactly why the window floor and the
// per-subject bookkeeping (the ledger's updated_at) never lets a sweep
// tick tighten it. It rides the freshness window's value, so the two must
// move together.
//
// EmissionWindow is the sliding window every EmissionBudget* below is
// measured over (flood-control ticket 01). One hour: long enough that a
// legitimate burst (a user catching up on several ratings/endorsements in
// one sitting) clears it easily, short enough that a flood costs its
// sender real, repeated waiting rather than a one-time cap it shrugs off
// and then floods again a minute later. A sim that shrinks
// PresencePublishCadence below the honest twelve-per-hour would otherwise
// exhaust EmissionBudgetPresence against a wall-clock hour inside the
// first minute and read as a coverage collapse that is really a budget
// lockout. Production keeps every value below.
var (
	// EmissionBudgetPresence caps presence editions per UNKNOWN-trust
	// sender per EmissionWindow. Honest traffic sits at twelve per hour
	// (the republish cadence above), so twenty-four is one full window of
	// headroom. Trusted senders are never capped (EmissionLimiter.Allow);
	// distrusted senders never allowed. The family's other members
	// deliberately reuse existing tiers at their ingest seams: forwarder
	// claims and post notices ride EmissionBudgetSocialSignal, and
	// subscription acks ride EmissionBudgetCoordinationSignal.
	//
	// A var, not a const, solely so tests can raise it (the WatermarkCadence
	// rule's budget twin): a sim at a shrunk presence cadence plus the
	// backfill's re-delivered editions can exhaust the honest-cadence
	// headroom against a wall-clock window, and one lockout is not
	// cosmetic — the covered-set prune deletes a claim whose claimant's
	// presence blipped, and a static claim is never republished on its
	// own. Production keeps the value below.
	EmissionBudgetPresence = 24

	PresenceFreshnessWindow = 30 * time.Minute
	RenegotiationWindow     = PresenceFreshnessWindow
	EmissionWindow          = time.Hour

	// AckFreshnessWindow is how long a subscriber keeps treating a
	// SubscriptionAck as evidence the forwarder relationship holds.
	// Freshness is the ack's OWN receipt time — the subscriber's direct
	// evidence, refreshed by the claimant's AckRepublishCadence
	// re-acks — not the claimant's presence: the presence arrives
	// through the control plane, whose coverage-planned legs lose the
	// claimant hubs at scale, and a subscriber-side gate keyed on the
	// subscriber's view of the claimant's presence breaks exactly when
	// that plan trims (the static-overlay study's bootstrap gap). Twice
	// the freshness window so one missed re-ack never locks a serving
	// claimant out. A var (test-shrinkable), like PresenceFreshnessWindow.
	AckFreshnessWindow  = 2 * PresenceFreshnessWindow
	AckRepublishCadence = PresenceRepublishCadence

	// CoordinationReplanCadence is how often the Subscriber re-stands its
	// coordination-only REQs. The coordination REQ stands once and the
	// hub answers by replaying its whole archive; whatever the leg's
	// bounded buffer evicted under that burst is gone until something
	// asks again — and unlike a content leg there is no watermark resume
	// (the filter carries no Since), so nothing re-requests the dropped
	// band. A periodic re-stand replays the archive from zero; the
	// Subscriber's own funnel dedup suppresses what was already
	// delivered and lets through exactly the dropped band. Recovery, not
	// resilience: the cadence bounds how long a coordination fact
	// (want, claim, ack) stays missing after a replay-burst drop.
	// A var (test-shrinkable), like the freshness windows.
	CoordinationReplanCadence = 2 * time.Minute

	// WantFreshnessWindow bounds how old a wire want edition may be
	// before the replying side ignores it. The coordination REQ replays
	// the hub's whole archive at every re-stand, so a want published
	// days ago by an account that has since gone offline re-answered at
	// every boot: acks to dead subscribers, discovery queries for
	// subjects nobody holds anymore. Wants are republished by their
	// owners' own sweeps at a few minutes' cadence, so ten minutes is
	// two republish cycles - fresh enough that a live want always
	// answers, stale enough that days-old editions from abandoned test
	// accounts cost nothing. The bound is two renegotiation windows -
	// the negotiation loop republishes a want edition at a fresh handle
	// once its edition aged one window, so the replying side drops the
	// edition exactly when the loop is about to refresh it; a live want
	// always answers, a dead one costs nothing, and neither side
	// outraces the other. Derived from RenegotiationWindow the same way
	// AckFreshnessWindow derives from the presence freshness window.
	WantFreshnessWindow = 2 * RenegotiationWindow

	// AuthorFreshnessBatch is how many followed authors the backfill's
	// freshness rotation re-checks per sweep. The rotation is the posts
	// plane's proactive net: the weekly watermark only sees the current
	// week, so a post published Sunday 23:59 while the reader was
	// offline (the week-boundary drift) or an author whose watermark leg
	// died went quietly stale forever. The rotation re-asks a bounded
	// batch per sweep - an author-range want bounded by the reader's
	// own newest held timestamp for that author, so the reply carries
	// exactly what the reader missed and nothing else.
	AuthorFreshnessBatch = 8

	// AuthorFreshnessAskWindow bounds how deep the rotation's ask
	// reaches for an author the reader holds nothing from (day zero or
	// a wiped store). Deeper history stays the historical ask's job -
	// the profile page's author-range fetch - keeping the rotation's
	// replies bounded even when a follow is brand new.
	AuthorFreshnessAskWindow = 7 * 24 * time.Hour

	// BudgetAnswerSuppression is the fulfiller's served-answer window:
	// how long a served fetch request's content identity suppresses
	// re-serving. Its contract is "exceed the requester's sweep period"
	// (the app's backfill sweeps at 2 minutes; 5 minutes carries the
	// margin), so a sim whose sweep runs at 200ms shrinks it with the
	// family — the relay-amnesia scenario's flake: unshrunk, a pre-wipe
	// answer suppressed every post-wipe re-ask for the rest of the run.
	// A var (the WatermarkCadence rule); NewFulfiller reads it at
	// construction, so a shrink must land before the fulfillers stand.
	BudgetAnswerSuppression = 5 * time.Minute

	// FollowReconcileWindow is how often the follow-roster
	// reconciliation batch runs (subscription-liveness ticket 09): one
	// pass per window, matching the per-author maintenance budget the
	// spec's follows row names ("each author receives a bounded
	// maintenance turn within one hour" — the batch is the hub half of
	// that turn, the freshness rotation its direct half). A var (the
	// WatermarkCadence rule) so a sim can shrink it.
	FollowReconcileWindow = time.Hour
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

// ─── Trust-share plane (trust-share-slices spec) ──────────────────────────────

// MeasuredRelayMaxMessageLength is the smallest relay message ceiling the
// bootstrap context knows: all five DefaultBootstrapRelays run strfry,
// whose documented max_message_length default is 131072 bytes — the
// monoculture bootstrap.go's 2026-10-24 probe records explicitly. Every
// event-size budget derives from this floor the same way
// reconciliationFrameLimit does. Runtime refinement is possible —
// RelayFacts could carry limitation.max_message_length — but no planning
// path needs it yet, so the floor stays a static claim a test measures
// against.
const MeasuredRelayMaxMessageLength = 131072

// BudgetTrustShareCellsPerEvent caps one kind-8803 event's cell count.
// Derivation: floor × 3/4 = 98304 usable bytes (25% headroom — this is
// single-event-per-send traffic, unlike negentropy frames which multiply
// per reconciliation round, so a four-fold cut suffices) minus a 512-byte
// envelope for the Nostr event wrapper (id/pubkey/sig/created_at/kind/
// tags), divided by the budgeted worst-case cell: 280 bytes, measured by
// TestBudgetTrustShareCellsPerEvent_FitsTheMeasuredFloor — 74-byte 64-hex
// target field, 2×23 bytes for the worst float64 JSON rendering of r/w,
// 18-byte second-granularity stamp, JSON structure, and a 128-byte tag
// allowance (every tag the app mints today — topic tags, flag:tag/*, fn:*
// axes — is far shorter, and the test fails if that stops being true) —
// plus its 1-byte JSON join separator, so the divisor is 281.
// (98304 − 512) / 281 = 347.
const BudgetTrustShareCellsPerEvent = 347

// TrustStaleWindow is how old a sender's last trust refresh may be before
// a receiver that still discounts through that sender asks again
// (trust-share-slices spec §4). One day: trust moves at the 180-day
// evidence half-life's speed, so a day of staleness is invisible to any
// feed render, while bounding how long a lost slice can delay
// convergence. The ask is receiver-initiated — this constant is what
// replaces the old "next change re-carries the full vector" healing
// guarantee, so it bounds worst-case freshness, not average.
const TrustStaleWindow = 24 * time.Hour

// EmissionBudgetTrustAsk caps trust-refresh asks (the coordination kind
// ticket 04 adds) per unknown-trust sender per EmissionWindow. Asks are
// cheap to answer — one public refresh serves every asker for the same
// author — so the cap is generous: thirty covers a returning node
// re-rostering thirty stale trust senders in one catch-up session, and
// trusted senders pass uncapped per the EmissionLimiter's standing rule.
const EmissionBudgetTrustAsk = 30

// TrustAskCoalesceWindow is how long the sender side holds a refresh
// answer open for further asks about the same author before publishing:
// short enough that the first asker waits one debounce-like beat, long
// enough that a stale-window cohort arriving together triggers one
// broadcast instead of one per asker. Five seconds — the 2s
// TrustShareDebounce's sibling, sized for cohorts rather than bursts of
// local writes.
const TrustAskCoalesceWindow = 5 * time.Second

// TrustCellGCDays is the backstop prune: a peer cell unseen in ANY event
// from its sender for this long dies even without a verified-complete
// refresh pass — the sender-unreachable case. The primary retraction
// mechanism is absence from a verified-complete pass (trust-share-slices
// spec §2); this constant only bounds how long a phantom cell can outlive
// a sender that has gone silent entirely, and it must be far longer than
// TrustStaleWindow so ordinary staleness never prunes.
const TrustCellGCDays = 30

// TrustRefreshAssemblyTTL is how long an incomplete refresh sequence may
// sit uncompleted before the receiver drops its assembly state: a sender
// mid-sequence that went away. Generous — chunks travel over normal
// relay fan-out, seconds apart at worst — but bounded, so abandoned
// sequences cannot accumulate forever. Expiry loses nothing durable:
// already-arrived chunks merged (merge-only), and the next ask
// re-requests the whole sequence.
const TrustRefreshAssemblyTTL = 2 * time.Minute

// TrustStaleSweepPeriod is how often the receiver's stale-window
// scheduler re-scans its roster (trust-share-slices ticket 06): one
// minute — cheap (the roster is the set of senders with stored cells,
// one flat read) against a 24h stale window, so a share that lands the
// moment after a sweep waits at most one more minute to be noticed.
const TrustStaleSweepPeriod = time.Minute
