# 10 - Check votes across the divide

Type: task
Status: resolved
Blocked by: 09

## Context

Fact-check voting (kind 8823, `.scratch/fact-checks/issues/
06-check-votes.md`, done; ADR 0034) tallies votes weighted by the
`fn:fact-checking` expertise carrier into hidden/plain/prominent
tiers — trust-weighted, per-viewer, never a post-level effect (that
rule holds unchanged here; flags remain the only post-moderation
concept). What it lacks is the bridge: votes from friends who all
agree with each other carry the same weight as votes from friends
who habitually disagree — and a check that *only your camp* likes
is exactly the case a fact-check should not wave through. X's
production algorithm exists precisely to answer "would a person who
disagrees with the people who liked this also like it?"
(`books/communitynotes/` — the `mf_core_scorer` family; ticket 01
extracts the mechanism and the citation).

## The change (map.md decision 12: a + c, dissent exposure stays fog)

1. **Tally-side dependence discount** — check votes fuse through
   the same discounted, `dis()`-corrected machinery as every other
   fusion (legs `(rater, rater)`; the 09 table, no new statistic).
2. **Cross-camp prominent tier** — a check reaches *prominent* only
   when its agreeing supporters include a pair with high
   `dis(A,B)` ("your camp and your usual dissenters agree this
   belongs here"); without a cross-camp pair, a well-supported
   check reaches plain, not prominent. The divide is measured inside
   the viewer's own graph — no global population, first-person rule
   preserved.
3. **Author feedback state** — the check's author sees, on their own
   check, "prominent among people who usually disagree with you"
   (legs `(author, rater)` — same table, decision-11 vocabulary).
   This is X's "inspiring" state in first-person form, and it is the
   confidence principle applied to checks: your small, dissenting
   contribution is visible *as* dissent, not averaged away.

No new event kinds, no wire change: 1 and 2 are read-side tally
math over existing 8823 votes; 3 is a read-side marker on the
author's own list plus one UI line.

## Acceptance

- Unit: four mutually-agreeing trusted supporters → plain, not
  prominent; two of them plus one habitual dissenter of theirs →
  prominent; the same votes, a different viewer graph → different
  verdict (per-viewer preserved, the fact-checks-06 test shape).
- Unit: the `(self, ·)` prohibition holds by construction — the
  viewer's own disagreement with supporters affects *display copy*
  only, never the tier.
- Author feedback renders for the author only, on checks with ≥1
  cross-camp supporter; doctrine guards green.
- fact-checks 06's suite: intents per decision 6's flip discipline.
- Thesis handoff: the paragraph "X needed matrix factorization over
  millions of anonymous raters to estimate bridge; a friend graph
  estimates it by mutual-disagreement rate over co-rated posts"
  cites ticket 01's extraction, lands in ticket 12.

## Answer

**All three deliverables consume ticket 09's legs table through the
shared `repository.CoRatedStats` seam — no new statistic, no new
event kind, no wire change, exactly as the ticket's design
constrains.** The two formulas (the Laplace-smoothed disagreement
rate, the `1 − |2·dis − 1|` independence weight) are MIRRORED in
`community/bridge.go` from their home in `rating/disagreement.go`,
with the mirror pinned on the same numbers
(`bridge_unit_test.go`) so a drift on either side fails loudly —
mirrored, not shared, because no feature module imports another's
package (the `checkThreshold`-mirrors-`flagThreshold` precedent).
The floors are one vocabulary: five co-rated posts before a pair
says anything (decision 10), disagreement rate ≥ 1/2 to call a pair
habitual dissenters (decision 11 — the badge, the tier, and the
author feedback speak of the same dissenter).

1. **Tally-side dependence discount** — each side's ballots fuse
   ticket-09-style: heaviest-first (pubkey tiebreak, so the vote
   rows' storage order cannot move a tally), every further voice
   counting only `w × min over already-counted` of the pair
   independence weight. A clone chorus — however many voices,
   however heavy — sums to about one voice (pinned: five 0.3-weight
   clones over a ten-post agreement streak fuse to 0.3 + 4·(0.3/6) =
   0.5, where undiscounted they read 1.5); genuinely independent
   supporters add up like voices. Both sides are fused symmetrically;
   disagreeing is testimony identical in standing to agreeing.

2. **Cross-camp prominent tier** — `checkThreshold` (a trusted
   carrier or the net tally reaching it) is now necessary but NOT
   sufficient: prominent also asks `crossCampSupporters` — a pair of
   agreeing supporters, both weight-carrying (a stranger's vote is
   not evidence, so it cannot be a bridge end either), whose legs
   read `n ≥ 5` and rate ≥ 1/2 against EACH OTHER. Without that pair
   a well-supported check reads plain: supported, and honestly so.
   The own-check rule is unchanged — the author always sees their
   own check; that was never a statement about the crowd. The pin
   (the acceptance's sentences verbatim): four mutually-agreeing
   trusted supporters → plain; the same four plus one habitual
   dissenter of theirs → prominent; the same votes through a viewer
   who weights only their own vote → plain (per-viewer preserved).

3. **Author feedback (decision-11 vocabulary)** — when the viewer IS
   the check's author, `NoteVerdict` carries
   `dissentersApproving`: the weight-carrying supporters whose legs
   against the author read habitual dissent. Display flavor ONLY —
   absent for every other viewer, pinned so. The frontend renders it
   on the author's own note detail: "N people who usually disagree
   with you back this check" — the confidence principle applied to
   checks, the small dissenting contribution visible AS dissent, not
   averaged away. Plural-aware en/cs; the backend names pubkeys, the
   copy counts them (the ticket-09 badge rule inherited).

**The (self, ·) prohibition is pinned as an experiment, not a
claim:** the viewer rates all six seed posts AGAINST the entire
camp, making (self, supporter) a habitual-dissent pair everywhere —
and neither the tier nor the tally twitches, because the tally never
receives (self, ·) legs at all (the bridge reads (rater, rater) for
weights and (author, rater) for the author's own flavor; the tier
knows nothing of the viewer's agreement habit).

**Flips (decision-6 discipline).** Three pre-ticket assertions moved
by intent, each re-pinned with the reason in the comment: a single
trusted carrier's agree lifts a note from hidden to PLAIN (was
prominent — one camp's word); an own vote at weight 1 with no other
weighted supporter reads plain; the feed-card marker for a lone
carrier's attachment agree reads plain. Nothing else moved: the
per-viewer verdict, the disagree-sink, the hidden persistence of
attachment presence, the post-untouched rule, the accrual pins.

**Thesis handoff stands as written** — the mf_core_scorer question
"would a person who disagrees with the people who liked this also
like it?" is answered by matrix factorization over millions of
anonymous raters on X, and by the mutual-disagreement rate over
co-rated posts on a friend graph; the paragraph cites ticket 01's
extraction and lives in ticket 12.

**Deferred, per standing instruction:** hyfsim validation waits for
ticket 11. The legs the bridge needs are wall-clock-independent
facts, so time-skipped simulations need no new seam here — but the
SIMULATION must seed co-rated histories or every check will read
one-camp plain by construction; verdict_sim_* harness runs land
under ticket 11's umbrella.
