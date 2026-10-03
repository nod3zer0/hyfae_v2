# 01: Which ask is the next track, and what shape does it take?

Type: grilling
Status: superseded

The re-ranked candidate list is in the map's Notes; unlike the naive reading
of product-vision.md, the fact review (2026-09-21) found the Trust Compass
already built — which changes *this* ticket's root question from "what to
build of the vision" to "which of the genuinely-missing pieces comes first"
and kills my original draft of this file (it recommended the Compass as the
next track on the stale premise that the Compass did not exist; see comments
below if the history matters).

## Round 1

❓ **Q1** - **the next track is which ask**: with the Compass landed, the
strongest-reading candidates are **(a) the refinement tier** — the vision's
middle surface, the only tier with no implementation shape at all (comments
are explicitly stance-free by comment.go:9, no for/against structure, no
citations, the disagree→Reply nudge lands in an ordinary thread); **(b) the
escalation tail** — a deliberately small ticket-set: merge-hint on
high-quality-but-disagreed content, wire `seedFromPost`, the contestable/
experiential content marker; **(c) relay robustness** — canary on relay
loss + thread-scoped convergence, the demo-resilience line; **(d) trust-
weighted flagging** — tally + shared label code over the moderation
module. (a) is the biggest single move toward the vision's raison d'être
and is what the Compass's disagree-axis always pointed at; (b) is honest
completion of what the Compass started (unsexy, quick, and it makes the
product story *finished* end-to-end before a new tier opens); (c) is
infrastructure that protects every feature everywhere; (d) shares machinery
with 1 (the trust-reading is the same per-tag walk), but has less product
narrative than 1 today.

➡️ Recommendation: **(a) the refinement tier**, scoped thin: stance-
annotated comments only — no new surface, no new event kind, no debate
feed — with (b)'s three small items folded in as the track's epilogue
tickets because they intersect the same screens (compose intent marker,
wiki escalation nudges). (c) stays a side queue per issue 03; (d) follows
the refinement track per issue 04, because the refinement tier's stance
vocabulary is itself the second label-like vocabulary the shared-code
extraction of (d) should consume.

❓ **Q2** - **does the track include the "quote/clip a fact into a wiki
article" reference path**: the vision's second wiki on-ramp ("reference
path": a festival tip clipped into a living article without any debate)
currently *approximately* exists as the low-quality Improve flow — but its
entry condition is backwards: Improve is offered when a post is *bad*, the
reference path wants clipping when a post is *good-but-buried*. The same
boundPostId mechanism serves both; the question is whether the refinement
track also flips the trigger (a high-quality rating offers "Clip into a
wiki article?") or whether the reference path stays discoverable only
through the existing Add-context sheet (`add_context_sheet.dart:186`).

➡️ Recommendation: **yes, fold into the track as a one-screen change**:
a quality > threshold rating nudge goes *both* ways — Improve when low
(exists) and Clip when high (new) — so the wiki grows from praise, not
only from complaint. This is the adoption lever from the vision's "write-
up friction" open tension, and it costs one nudge branch and one already-
existing screen, not a new flow.

❓ **Q3** - **what happens to the deferral register (media) and 08's key-
custody UX relative to the chosen track**: the media register (issue 06)
is trigger-based and rides nothing; the key-backup UX (issue 07) is one
screen but becomes load-bearing the moment rating history = reputation
(04's argument). Does either gate the chosen track, ride along inside it,
or stay parked?

➡️ Recommendation: **neither gates the track**; key-backup UX is one
follow-up ticket scheduled on its own (deliberately not inside the
refinement track — the track's theme is debate structure, and hiding a
key-flow inside it is how it never ships). The media register stays
trigger-based per issue 06.

## Comments

- The original version of this ticket (rewritten 2026-09-21 after the
  fact review) recommended the Trust Compass as the next track including
  a "thinnest viable refinement fork (stance-annotated comment)" and a
  merge-route branch — elements of that survive here as Q1's (a) and the
  epilogue, but the premise that two-axis ratings were unbuilt was wrong.
  Product-vision.md's "Two-axis Trust Compass" section is documentation
  stale by design (written before tickets 22–33 landed) and should get a
  stale-marker edit at the end of this effort regardless of what this
  ticket decides.

## Answer

**Superseded by main-functions-readiness** (2026-09-29): the user
charted a readiness map over the app's core-loop questions
(`.scratch/main-functions-readiness/map.md`), which is a strictly
better-organized frame for the same decision — "what is built next"
is now answered by "what is ship-blocking for a test user," with a
survey-backed severity triage. This ticket closes unanswered; its
successor tickets live under main-functions-readiness.
