# 10 - Check votes across the divide

Type: task
Status: open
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
