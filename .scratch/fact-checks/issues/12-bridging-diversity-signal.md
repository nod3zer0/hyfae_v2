# 12: Bridging-diversity signal for check votes (Community Notes lesson)

Type: research

Status: parked - the community/fact-check module was removed from the engine boot (owner decision 2026-11-19); the research survives here if the direction returns.

Blocked by: none

Origin: 2026-11-12 prior-art analysis
(`.scratch/media-webrtc/research-prior-art.md`, recommendation 8) —
owner agreed to the recommendation set.

## Question

ADR 0034 weights check votes per-viewer by trust. X Community Notes'
ranking adds a different property ([ranking
docs](https://github.com/twitter/communitynotes/blob/main/documentation/under-the-hood/ranking-notes.md)):
a note only shows when raters who *usually disagree* with each other
agree on it — cluster diversity, which resists coordinated rating
clusters that per-rater weighting cannot see.

Is a bridging signal worth adding to Hyfae's check-vote tally, and
at what corpus size does it become meaningful?

## Why this is a measurement question, not a build order

Bridging needs a rating corpus large enough to contain "usually
disagree" clusters. Hyfae's fact-check corpus is small; on a small
corpus the signal is noise and the per-viewer trust weighting
(ADR 0034) already handles the trust dimension. The honest sequence
is: measure the corpus first, decide from data.

## What to measure

Using the fact-checks hyfsim runs (see
`.scratch/fact-checks/issues/08-hyfsim-fact-checks.md`):

1. Rating-pair agreement matrix per post: how often do two raters of
   one check agree, across posts where both voted?
2. Whether identifiable rater clusters exist at all (if every pair
   agrees ~always or ~never, there is no "usually disagree" middle
   for bridging to find).
3. Simulated coordinated-cluster attack: does per-viewer trust
   weighting alone catch a clique that mutually rates high, or does
   the clique launder through a viewer who trusts one member?

## Trigger

Add bridging-diversity to the tally only if (2) shows real cluster
structure and (3) shows per-viewer weighting alone is blind to it.
Also candidate regardless of outcome: an explicit "insufficient
independent ratings" state (Community Notes' other honest signal) —
a chip that says *not enough disagreement-resolved evidence* instead
of quietly averaging, which needs no corpus size to be correct.
