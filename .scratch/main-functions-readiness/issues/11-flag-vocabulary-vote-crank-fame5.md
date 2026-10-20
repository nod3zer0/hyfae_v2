# 11: Flag value vocabulary, vote crank, and the fame5 50-user run

Type: feature
Status: resolved (run complete; two harness follow-ups spun out below)

## Question

The user's request (2026-10-20): "yes add the expected values and
maybe crank a bit chance that other people will vote for the post.
Could we try also for overnight run bigger number of users? Like 50."

The evidence behind it: runs 2-4 flagged with `value: "1"` twice in a
row (an open vocabulary with no spelling shown gets invented), and the
400-turn fame4 run ended with ZERO votes — the cast never discovered
the vote op before the claims rotated out of every feed.

## Decision

- **The prompt teaches the vocabulary.** `turnPrompt`'s examples now
  include a full `moderation.flag` example (namespace enumeration, the
  starter values — spam, nsfw, misinformation, spoiler, well-sourced,
  cw-*, off-topic/<tag> — with their effects named) and a full
  `moderation.vote` example with the agree/dissent shape.
- **The undecided line names the flagger.** `verdictMarker` renders
  prompt-tier flaggers from BOTH the trusted and the untrusted lists —
  a prompt-tier flag's author can sit on either side of the trust
  line, and the vote's `labeler` field is unwritable without a name.
  (The "you honor" applied line keeps trusted carriers only.)
- **The standing prompt makes voting normal.** `personaSystemPrompt`
  adds: voting to second or dissent an undecided flag is what a
  regular user does here.
- **fame5.yaml**: the fame4 core cast verbatim + 38 ordinary users
  (50 total), every new persona with an intro beat, a third claim
  (5g-headaches) dropping at 2h30m from bohumil the conspiracy
  podcaster, 8h duration at 90s sweeps.

## Implementation (2026-10-20)

`pkg/hyfsim/brain.go` (turnPrompt examples, verdictMarker flaggers
map, personaSystemPrompt sentence); tests: extended
`TestBrain_PromptContent` (vocabulary + vote example reach the
prompt) and new `TestBrain_PromptNamesPromptTierFlagger` (an undecided
flag renders with the flagger's name and the labeler hint — bob's
flag sits on alice's untrusted side, proving the both-sides render).

## Smoke-run findings (2026-10-20, before the overnight launch)

Two run-tuning bugs the smoke runs caught, both fame5-config fixes:
- **429 storms at cast 50.** ~30-call sweeps at maxConcurrent 4 hit
  56% final-failure 429s (12-persona runs saw ~10% at ~10-call
  bursts) — the endpoint throttles request rate, not just
  concurrency. maxConcurrent 2 + 150s sweeps: 0 429s over 300+ calls.
- **forcePostEvery must scale with the cast.** mustPost counts
  GLOBAL turns since the persona's last post: 12 meant "one skipped
  round" for fame4's 12 personas, but at 50 personas 12 turns pass
  within half a sweep — every persona force-posted nearly every turn
  (smoke: 120 creates / 122 turns). 150 (~5 sweeps) keeps the floor's
  intent; the fresh run's first 90 turns came out 53 ratings, 50
  comments, 2 creates, 2 flags, 3 votes.
- One vote failed on an invented labeler ("moderator1", no real flag
  in that persona's view) — the vote example now pins labeler to the
  name the post's flag line shows. First 90 turns of the real run:
  petr, lucie and macink dissent klara's spam flags; klara and jana
  flag misinformation with real values.

The overnight run (runs/fame5/) launched 2026-10-20 01:05, 8h
duration.

## Overnight run observation (2026-10-20 ~04:10, turn 3105)

Vote success collapsed in hour four (25 fails, 1 success; 36OK/37fail
total). Failure labelers include "you honor", "system", "mod", "you":
personas were reading the APPLIED flag line ("; you honor: spam
(tally ...)") as a votable flag and inventing a labeler from its
wording — as more flags reached applied tier, more prompts carried
the line and late-run votes increasingly misfired. The run cannot be
hot-patched (the prompt lives in the launched binary); the
correctly-attributed undecided-line votes (36 landed) still exceed
fame4's zero by any measure. Post-run fix (committed during the run,
affects the next run only): the applied line now reads "applied for
you: %s (settled, tally ...)" — "settled" says there is no vote to
cast, and no name-shaped phrase precedes the value.

## Overnight run outcome (2026-10-20 09:07, exit 0)

5854 turns (~117/persona), 0 engine errors, 0 429s across 6091 LLM
calls, 92 snapshots. Action mix: 2764 ratings, 2640 comments, 1722
posts. Moderation: 664 flags filed, 61 votes landed (report counts
successful acts only; events show 59 OK / 107 failed — the failures
are the applied-line misfire above). Flag values were clean all night
(misinformation, spam, well-sourced — no "1"-style garbage), so the
vocabulary fix held at cast 50.

Reach decay: all three claims were visible in exactly ONE snapshot
window (fluoride 48 slots, grains 46, 5g-headaches 24 at snapshot 29)
then 0 everywhere — rotation working, but that also means the claims
were read once and gone; grains-poison drew 3 flags (first 1:10AM),
5g-headaches 0 (a mid-run claim into a warmed graph was never flagged).

Collateral damage: dan's legitimate posts fell from 50.0 to 0.04
avg feed slots/snapshot after his claim was first flagged — but with
the applied-tier reads broken (below) this cannot be attributed to
moderation vs content pressure + rotation.

**The report's "honors: nothing applied" lines are UNMEASURED, not
zero.** The end-of-run health check timed out reading labels: every
persona logged "1126/1126 label reads failed" (context deadline
exceeded — 50 personas x 1126 ground posts through one time-limited
context; the same exhaustion produced the one benign fail-open WARN
during the final snapshot). Applied-tier flags demonstrably existed
during the run: 9 logged votes misfired on labeler "you honor", and
that applied line only renders into a prompt when an applied flag is
live in that persona's feed at that moment. So the reach-decay
suppression differential has events in the stores, but the report
pass could not read them.

## Open questions / follow-ups

- **Harness bug (this run's cost): the honors health check exhausts
  its context at cast 50.** 50 personas x 1126 posts of per-post
  postLabels reads need a dedicated longer context (or batched reads)
  in the report pass, not the shared time-limited one. Until fixed,
  "honors" sections from large casts read as empty by error.
- The applied-line fix ("applied for you ... (settled, tally ...)",
  jj f9bbc257) rides the NEXT run; fame5's 107 failed votes were the
  old wording being parsed as a labeler name. If votes still
  misfire on stale flags (labelers whose label rotated out), the next
  lever is persona-card-level vote priming for more of the cast
  (fame5 already vote-primes ~20 of 50).
- The Flutter viewport-impression wiring (ticket 10's follow-up) is
  still open on the frontend side.
