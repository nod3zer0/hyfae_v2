# 05: Functional-expertise trust axis — moderation skill and contribution behavior as a third trust direction

Type: grilling
Status: resolved

## Question

NOTE (ticket 02's resolution, 2026-09-29): the moderation-expertise
half of this ticket's substance — agree/disagree votes accruing a
flagger's trust-for-flagging and trust-in-flagged-tags — was resolved
BY ticket 02 and lands with its implementation. What remains for THIS
ticket is the general schema around that accrual: seed/leech
contribution behavior, combination rules with per-tag quality trust,
anti-gaming, and visibility.

The user's charting-time note, verbatim: "we should add for these
things separate expertise as moderation is transferable skill. Then when
deciding if and who to trust it gets added to per tag expertise. I
would see it as third direction for functional expertise (like things
people do) there could also be hidden seed leech ratio...."

Today trust is strictly two-axis per-tag (agreement signed ∈ [-1,1],
quality unsigned ∈ [0,1], trust derived from quality only) — nothing in
code or prior specs treats *what a node does* as trust evidence. This
ticket designs the functional-expertise axis as one frame:

- **Moderation expertise**: a transferable skill — someone whose flags
  consistently match outcomes (confirmed by later consensus or by
  trusted peers' agreement) accrues moderation expertise that feeds
  their per-tag flag weight, and possibly leaks across tags (unlike
  quality trust, which is strictly per-tag — is transferability the
  axis's defining difference, and how much leaks?).
- **Contribution behavior**: seed/leech ratio, serving stats,
  uptime — trust derived from what a node *does* for the network. The
  `p2p_ledger` table exists with zero writers; contribution visibility
  is a degraded verdict today. Does the axis consume ledger data, and
  does the axis design unlock the ledger's writers?
- **Schema**: the user notes "wot can already have easily multiple
  instances" — decide the storage shape (a third per-tag axis
  alongside agreement/quality? a separate expertise table keyed by
  (rater, subject, domain)?), how the axis combines with per-tag
  quality trust where they co-apply (flag tally weight, feed rank), and
  whether contribution behavior is gated (a node can game seeding
  cheaply — is there an anti-gaming rule worth deciding now?).
- **Hidden or visible**: "hidden seed leech ratio" — is contribution
  scoring surfaced to the user (contribution visibility screens) or
  only consumed by ranking? Rides with the degraded
  contribution-visibility verdict.

Blocked by ticket 02 (trust-weighted flagging and the vote tally): the
expertise axis's most immediate consumer is the flag tally's weights,
and designing the axis against an unsettled tally rule is designing
against fog. One ticket covers both moderation expertise and
contribution behavior — same schema question, and splitting after the
schema resolves is cheap.

Not ship-blocking for test users (no test user hits a wall because
moderation trust conflates quality-trust with moderation-trust) — but
in the destination by the user's explicit call, because it reshapes
the trust schema and gets harder to add later.

## Comments

## Answer

**Resolved 2026-10-04, two grilling rounds (user answered every
question):**

**1. Schema frame: reserved-prefix axes on the EXISTING WoT engine.**
Functional expertise = WoT engine tags under a reserved prefix
(`fn:moderation`, `fn:contribution`), one engine, any number of
expertise axes as tag names — extension is a new tag, zero schema
change. The user's charting note "wot can already have easily multiple
instances" reads exactly as this: the engine is the instance, the tag
is the axis. Every expertise axis rides the existing 2-hop
recalculation, IngestBulk gossip snapshots, and gatekeeping for free.
Ticket 02's `flag`/`flag:<value>` axes are GRANDFATHERED as the first
instance of the pattern (kept as-is, no rename — implemented, tested,
persisting; new axes follow the `fn:` naming rule).

**2. Transferability: global + per-tag offsets, Bayesian-shrinkage
blend.** Each expertise axis holds a global score (`fn:moderation`)
plus per-tag offsets (`fn:moderation:golang`); combined by weighted
fallback — specific evidence wins when it exists, the global prior
carries as per-tag evidence thins (the same shape as 02's
graph-distance benefit of the doubt). For the moderation axis, the
landed `flag` + `flag:<value>` already form the two scales; the
shrinkage blend is the refinement of how labelWeight combines them
when next touched.

**3. Contribution behavior: own ledger + gated attestations.** The
own p2p_ledger experience is the anchor (score exists only where this
node has direct experience); peer attestations (p2p_reputation) widen
coverage but are gossip, gated on the attester's overall trust >= the
ingest threshold (0.1, the same rule as every other gossip — the
user: "same principle as elsewhere, same code transferable").
Strangers start unscored, not zero (benefit of the doubt).

**4. Anti-gaming: all three cheap rules.** (a) Serving volume counts
only toward wants this node actually expressed — matched-to-want
serving is verifiable locally via the fulfilled-wants table's
`fulfilled_by`; unprompted volume is not evidence of usefulness.
(b) Attestation weight scales with the attester's own observed
contribution (flows from the gating). (c) Exponential decay on ledger
entries: old serving fades if not maintained.

**5. VISIBLE, not hidden (the user's correction — "that must have
been error on my part, visible seems better").** The contribution
score is surfaced to users, not just consumed by ranking. The honest
inputs (you served X this week, top serving peers, a peer's
seed/leech ratio) are the contribution-visibility surface — the
degraded contribution-visibility verdict graduates with this axis's
implementation. Design of the actual screens rides with that effort;
this ticket records the seam: `fn:contribution` exists to be seen,
not just to rank.

**Map impact**: the map's contribution-visibility rows keep their
degraded verdict but note the axis now has a decided source; the
p2p-ledger writers (recording fulfilled-by) become the axis's
prerequisite and ride with implementation. No new tickets; no fog
graduated (the visibility screens stay inside the existing
contribution-visibility area).

## Implementation notes (2026-10-05, landed)

Backend, end to end:

- **wot frame**: `Expertise` reserved prefix ("fn:"), named axes
  `AxisModeration`/`AxisContribution`, `ExpertiseTags(axis, tag)`
  (global at "fn:<axis>", per-tag at "fn:<axis>:<tag>"),
  `Blend(global, globalFound, perTag, perTagFound, weight)` — the
  Bayesian-shrinkage combination (specific evidence wins at 0.7, the
  global prior carries as per-tag evidence thins), and
  `ExpertiseScore(axis, tag, nodeID)` on the engine reading both
  positions. Every axis rides the existing recalculation, IngestBulk
  gossip, and gatekeeping with zero schema change, per answer 1.
- **Contribution ledger** (the p2p-ledger writers the map named as
  prerequisite): `contribution_ledger` table + `PruneContributions`,
  `ContributionRepository` on the Store, wired in both store paths.
  Writers live in the FFI root's `startBackfill`:
  - responder side — `Fulfiller.SetServeRecorder` fires after a
    successful delivery with the requester and served ids, recording
    a row under the LOCAL identity's pubkey ("own serving");
  - requester side — `Subscriber` routes kind-21001 markers to the
    new `Backfill.RecordMarker`, which attributes a marker naming
    one of OUR outstanding fetch handles to the serving peer
    (`SetServedRecorder`), clips ids to what we still lacked
    (anti-gaming rule a: matched-to-want serving only), and removes
    the handle from the tracked set.
- **Visible op** `rendezvous.contribution`: reads the ledger whole,
  folds each row through exponential decay (half-life 7 days, ids
  counted not bytes, per-answer rule c), reports the own row plus
  per-peer decayed scores sorted best-first, AND writes the
  `fn:contribution` global-tag self ratings normalized to the top
  scorer (skipping sub-0.1 writes — the engine's own prune
  threshold; a node never rates itself). Empty ledger = honest zero,
  not an error.
- **Moderation labelWeight blend** (answer 2's refinement): the flag
  / flag:<value> pair now combines via `wot.Blend` at 0.7 instead of
  the raw add ticket 02 landed — the two axes are blended, not
  stacked, so one trusted vote's tally reads 0.2 (both axes at 0.2),
  not 0.4. `TestModeration_ForeignVoteGatedOnVoterTrust` updated to
  the blended semantics with the rationale in place.

Frontend: `rendezvousContribution` endpoint registered in
backend_endpoints.dart so the op is reachable from Dart — the seam
answer 5 asked for. The visibility screens' design rides with that
effort, unchanged from the answer.

Tests: wot expertise suite (naming, Blend's four cases,
ExpertiseScore's blend/carry/stranger), repository contribution
round-trip + prune, Fulfiller serve-recorder (fires on delivery,
silent on rejection), Backfill marker attribution (ours vs foreign
handle, no double attribution), rendezvous contribution op (decayed
summary, normalization write, prune-threshold skip, honest zero).
Full backend suite green, 167 frontend tests green, analyze at the
10 pre-existing infos, API docs regenerated (both destinations),
libhyfae.so rebuilt and synced.

Open questions / deliberate scope notes:

- **Attestation gossip (answer 3's peer-attestation half) deferred**:
  the own-ledger anchor is live (both writers), but
  p2p_reputation-style peer attestations of a third node's
  contribution are NOT wired — the ticket's answer gates them on
  the attester's trust >= 0.1 via IngestBulk's existing mechanism,
  which needs a producer of contribution-axis gossip snapshots.
  That producer is the natural follow-on once the visibility
  screens exist and nodes have a reason to gossip their view.
- **Attestation weight scaling with the attester's own observed
  contribution (rule b)** rides with that deferred gossip producer.
- The rendezvous module holds the contribution read rather than a
  new module — it is the network self-organisation surface ticket 24
  built, and the op needed no new host handles beyond ctx.Store.

## Code-review outcomes (2026-10-05)

Three fixes over the landed implementation (/code-review pass,
spec axis):

- **Stale fn:contribution rows**: a peer whose decayed score fell
  below the 0.1 prune threshold kept its previously-written rating
  forever — the skip-the-write logic left SaveSelfRating's old row
  standing, so decay never propagated past the threshold crossing.
  Below-threshold peers now get DeleteSelfRating'd by the same read.
  Regression test: TestContribution_DecayPropagatesOffTheAxis.
- **Ledger row on failed delivery**: OnFetch fired the recorder
  after swallowing FulfillOn's error, so a fetch whose every send
  failed still recorded a serving. FulfillOn's error now gates both
  the return value and the ledger write. Regression test:
  TestFulfiller_ServeRecorderGatedOnDelivery.
- **AxisModeration dead constant removed** — the frame's doc now
  states the honest position: moderation expertise has no separate
  fn: axis, ticket 02's grandfathered flag axes ARE its instance
  of the pattern. Re-add the constant when a writer exists.
- **Ledger size bound**: PruneContributions had no production
  caller, so the table only grew. handleContribution now prunes
  past a ten-half-life horizon (a ~0.1% decay factor, below
  anything the axis could see — a size cleanup, not a scoring
  change) on every read.

## Code-review round 2 (2026-10-05, standards axis)

Fixes applied to the round-1 fix pass: handleContribution's
top<=0 break removed — it skipped the delete pass exactly when
decay was most total (every peer at zero); below-threshold peers
now always get DeleteSelfRating'd, with the zero-top case handled
by scoring 0 rather than breaking out. OnFetch's doc contract
updated with the new false reason (all sends failed), and the
failure-gate comment now states the partial-failure semantics
(FulfillOn errors only when sent == 0) and the recovery ownership
(the requester's cap/timeout machinery, same as a crash
mid-delivery). Dead test lines removed.

## Code-review round 3 (2026-10-05, spec axis over the fix pass)

Three fixes over round 2:

- **The prune/delete interaction hole**: a peer whose ledger rows all
  fell past the ten-half-life prune horizon no longer appears in the
  response, so the round-2 delete (iterating resp.Peers) never
  reached them — their stale fn:contribution rating survived
  exactly when decay was most total. The axis write is now a DIFF
  against the axis's current rows (LoadSelfVector) rather than an
  upsert over the response: above-threshold peers are saved, every
  existing row not in the keep-set is deleted. Regression:
  TestContribution_FullyPrunedPeerLosesItsRating (read -> prune ->
  next-read sequence pinned).
- **Vacuous regression test**: TestFulfiller_ServeRecorderGatedOnDelivery
  killed transport usability, which takes the rejectFetch path
  BEFORE FulfillOn on both pre- and post-fix code (verified by
  mutation: reverting the gate did not fail it). Rewritten to fail
  at the DIAL (a refusing recordingDialer with WSS still usable):
  endpoint resolves, serveTransport accepts, every send fails.
  Mutation-verified: fails pre-fix, passes post-fix.
- **Stale fn:moderation doc examples**: wot.go's Expertise doc and
  the wot tests still used fn:moderation as the canonical example
  after AxisModeration's removal; the doc now states there is no
  separate fn:moderation (ticket 02's grandfathered flag axes are
  moderation's instance of the pattern), and the tests use a
  neutral "curating" axis name.

Minor cleanup in the same pass: the widen else-branch's guaranteed
no-op call removed (non-empty local feeds never widen - now stated
in the comment instead of implied by a dead call).

## Test-suite analysis (post round 3)

The user asked for an adequacy/redundancy pass over the tickets'
test suites. Findings and outcomes:

- **TestContribution_FullyPrunedPeerLosesItsRating was vacuous**
  (mutation-verified: it passed against the round-2
  response-iterating code it claimed to discriminate, because bob
  appeared in the second read's response below threshold, where
  the round-2 delete already handled him; the third read then
  passed trivially). Rewritten: bob's rating is seeded AFTER his
  ledger row is pruned — the peer is absent from the response
  entirely, the state the round-3 diff-based sync exists for.
  Mutation-verified against the round-2 shape: now fails with the
  right message.
- **lastAt was never asserted** — a wire contract field the
  frontend reads. Pinned in TestContribution_ReportsDecayedSummary
  (both peers).
- **Zero-top case unpinned** (round 2's "every previous row goes"
  edge): TestContribution_ZeroTopClearsTheWholeAxis (empty id list
  -> top 0 -> the axis clears, not freezes).
- **decay's guards unpinned**: TestContribution_DecayEdges (future
  row clamps to zero age; non-JSON NoteIDs counts as one id; Weight
  2 doubles the score — the multiplier was otherwise untested).
- **Repo prune boundary unpinned**:
  TestContributions_PruneKeepsTheBoundaryRow (served_at == cutoff
  survives; the SQL is strict <).
- **Fulfiller capped path unpinned**:
  TestFulfiller_ServeRecorderSilentWhenCapped (cap pre-spent with
  two distinct foreign markers — the count is per-peer).
- **RecordMarker's unheld clipping unpinned** (anti-gaming rule a):
  TestBackfill_RecordMarkerClipsToUnheldIds (a marker naming an id
  we already held attributes only the genuinely-new one).
- Deferred (recorded, not fixed): handleFetchById's rescue path
  (SaveIgnoringBlock + ClearTombstone needs a conn in tests), the
  blockTag/unblockTag/tombstone empty-tag error paths, the FFI
  wiring of SetServeRecorder/RecordMarker, and weight != 1 in the
  repo round-trip (now pinned at the op level instead).
