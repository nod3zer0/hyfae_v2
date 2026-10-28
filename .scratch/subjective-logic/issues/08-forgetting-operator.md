# 08 - Forgetting: continuous decay of r and w

Type: task
Status: resolved
Blocked by: 02

## The change

With evidence counts as the stored quantity, the forgetting operator
is one multiplication (map.md decision 9): stored (r, w) age toward
u=1 — "trust decays when a relationship goes quiet" — with the
book's decay shape (ticket 01's λ, stated as a half-life,
provisionally ~180 days).

## The mechanism (exact, not hand-wavy)

Stored aggregates carry a `materializedAt` timestamp. At **read**
(or just-before-write) time:

    age = now − materializedAt
    r_eff = r · λ^(age/halfLife),  w_eff = w · λ^(age/halfLife)

This is *exactly* Σ rows·λ^(now − t_row) for any accrual history,
provided the accrual discipline holds: every write first decays the
stored aggregate to `now`, then adds the new mass, and stamps
`materializedAt = now`. Prove that equivalence in a unit test (two
row histories, lazy-read vs row-by-row recompute, equal to epsilon)
— it is the whole reason the mechanism is cheap. No re-scans, no
background sweeper, no window table.

Accrual sites to bring under the discipline: compass ratings
(`post_rating`-derived accumulation), implicit endorsement ingest
(ticket 06's path), flag-axis vote accrual and flag tallies (ticket
05's path), and the `fn:` expertise axes. All axes uniformly — the
same argument ticket 02 made for representation applies to decay.

## What it fixes

Evidence from arbitrarily old windows keeps moving present verdicts
with zero weight for recency — the class of finding the fame6
overnight runs exposed (`.scratch/report-honored-flags/spec.md`,
ADR 0033's context: old state holding the feed and honors still).
The audit named it "claims persist across windows"; the acceptance
test below pins the decay directly rather than resting on that
characterization.

## Acceptance

- Equivalence test (lazy decay ≡ per-row decay) green.
- Hand-computed: a relationship idle for one half-life has u
  back up exactly as far as λ says; after two half-lives a
  one-rating history is indistinguishable-from-thin again (u past
  ticket 02's Known()-threshold — the two tickets' parameters must
  compose without contradiction; pin the interaction as a test).
- Decay applied at every accrual site: an ancient flag tally
  contributes its decayed mass to a tier read (fixture from ticket
  05's corpus, re-run with a clock jump).
- hyfsim overnight: a time-skipped run shows trust relaxing toward
  neutral for idle pairs (check whether the fame harnesses already
  inject a clock for read-state expiry; if not, the decay reads
  should take an injectable now — same seam the expiry tests use,
  whatever it turns out to be).

## Answer

Shipped as the stamp-carrying cell. `wot_self` gains
`materialized_at`; every write is decay-then-add (read the decayed
aggregate, add the new mass, stamp now) — but, crucially, the engine
no longer stores a fused self-opinion at all: the scores cache holds
the discounted-PEER parts only, and self evidence folds in decayed at
every read (`fusedEvidenceLocked`/`tagScoresLocked` union peer-part
keys with decayed self cells; a cell decayed below the 0.1 mass
threshold reads ABSENT, never as a lying zero). Every accumulate path
— compass ingest, endorsement recompute, flag accrual, dispute
penalties, `fn:` axes — runs through the decayed `GetSelfEvidence` →
`Add` → applyTrust (which stamps the module clock), so the whole graph
inherits the discipline from that one seam. The headline equivalence
(ticket text: "the whole reason the mechanism is cheap") is pinned:
`TestDecayed_LazyEqualsPerRow` proves lazy read ≡ per-row recompute
to 1e-12 for two-row histories, and every pre-ticket-06/07 golden
(23/45, 4/9, 585/1282, …) passes unmodified — a zero-age history's
decay factor is 1, so fresh behavior is untouched.

Decisions the ticket left open, owned here and pinned by tests:

- **Day granularity.** `DecayFactor` is 2^(−⌊age⌋/180) on whole days —
  sources.md §2's own per-day λ_d = 2^(−1/180), not an approximation
  of it. The pragmatic reason to adopt the book's discrete form
  rather than the continuous one: sub-second wall-clock drift inside
  a test run moved exact-value pins by ~1e-10, flipping wiki basis
  branches on noise. Whole days make every hand-computed value exact
  against real time and make the lazy≡per-row proof trivially true
  (ages stay integral). The Eq-16.8 sanity the ticket cites
  (sustained accrual caps at ~260·m) is pinned against the *discrete*
  closed form 1/(1−2^(−1/180)) ≈ 260.185·daily-mass — the book's
  t½/ln2 ≈ 259.69 is the continuous-integral approximation and sits
  1/2 below the discrete sum (Euler–Maclaurin), as
  `TestDecayed_SustainedAccrualConvergesToTheBound` documents.
- **The peer matrix does not decay.** A peer re-broadcasts its own
  vector decayed-to-send-time on every share (`broadcastTrustShare`
  now decays each cell through `wot.Decayed` and skims
  below-threshold cells), so receiver-side decay of peer rows would
  double-count. The rationale lives on the `selfStamp` field comment.
- **The acceptance's "two half-lives" claim is corrected, not
  confirmed.** One half-life: a one-rating history ({r:1}) decays to
  mass 0.5, u = 2/2.5 = 0.8 exactly (pinned). Two half-lives: mass
  0.25, u = 8/9 ≈ 0.889 — thin but NOT past ticket 02's
  Known-threshold (mass-0.1 prune ↔ u = 2/2.1 ≈ 0.9524). The
  parameters compose without contradiction precisely *because*
  ticket 02's known-ness rule is a threshold on mass, not on u: the
  unit-mass cell crosses absence at 180·log2(10) ≈ 597.95 days
  (≈3.32 half-lives), pinned at day 597 present (mass 0.1004) / day
  598 absent (0.09997). "Indistinguishable-from-thin" arrives at
  ~3.3 half-lives, expressed as the prune rather than reached by u.
- **Clock seams.** `WoTEngine.SetNow` plus the rating module's
  exported `var Now = time.Now` (both engine constructions in
  Provision are wired through it by closure); the rating event itself
  is built at `nostr.Timestamp(Now().Unix())` because FakeNetwork's
  loopback has `ingestRating` overwrite the compass row's created_at
  from the event — a real dependency the decay tests exposed (fake
  clock + wall-time event = cells restamped to wall time). The
  ticket's "same seam the expiry tests use" did not exist — wiki
  read-state expiry has no injectable clock — so this seam is an
  owned choice. moderation/wiki/rendezvous still stamp `time.Now()`
  at their write sites: honest in production, but a full-graph
  fake-clock hyfsim run needs the same seam there. That is on ticket
  11's plumbing list alongside its overnight acceptance.

Recompute sites as they now stand: `AverageQualityForAuthorTag :one`
is gone (pooling erases ages) — `QualityHistoryForAuthorTag :many`
returns (quality, created_at) rows and `decayedQualityEvidence` pools
the per-row decayed masses; `EndorserAlignmentForTag` carries both
halves' created_at and a prediction pair ages from the NEWER half
(the pair becomes a Bernoulli trial only once both sides exist —
`pairEvidenceAt`), pooled decayed with the lean remap after pooling.
Pinned end-to-end: a repost pair written 180 days before an identical
fresh pair aggregates to P = 1.225/2.375 = 49/95 (the older pair
carrying exactly λ of the newer), and one further half-life of
silence relaxes the stamped cell to 89/175; the compass slice of the
same gap pools q=1.0 with q=0.0 at λ to mass 1.5, P = 3/7.

Pinned flips (old verdicts preserved in the test comments): the
debounce contract — self evidence now reads live, so
`TestDebounce_ScoresStaleUntilRecalculate` asserts the self cell
visible pre-recalc and only PEER testimony waits for the recalc; and
`TestGetScore_BeforeRecalculateReadsSelfLive` flips found=false →
true for the same reason.

Follow-ons: `cmd/wotbackfill` replays per-row through
`wot.Decayed(... created_at ..., now)` — by the lazy≡per-row
equivalence, a backfilled cell is bit-identical to the live-computed
one, and the tool's header now documents its pre-existing scope (it
rebuilds mechanism B only; the fused A⊕B cell's alignment half
regrows at the next live endorsement recompute; the user's own action
is running it against the real database after next app start). The
hyfsim acceptance line is deferred to ticket 11 per the standing
instruction (implementation first, validation second) — its inputs
(SetNow, rating.Now) are in place.
