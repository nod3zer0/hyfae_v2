# 05: Escalation tail — the Compass's leftover edges and the write-up-friction question

Type: grilling
Status: absorbed
Blocked by: 02

The Compass landed with two loose ends the fact review found and one
philosophical question the vision left open. Small pieces, but each is a
decision, not a task — which is why they are a grilling ticket.

## Round (claim after 02's track is running; each item is separable)

❓ **Q1** - **merge-hint vs fork-hint when rating content that's already
wiki-linked**: today the low-quality Improve nudge always forks a *new*
article (`openWikiEscalation` → `WikiEditScreen(isNewArticle: true)`)
even when the post is already context-attached to an existing article
(post↔wiki context from lvp ticket 27). Options: (a) when a linked article
exists, the nudge offers "propose an improvement *of article X*" routing
to the merge-request flow instead; (b) always fork, merge is manual; (c)
choose via a two-option sheet ("improve existing / start new"). (a) is the
vision's argument-persistence story working as intended — conclusions
accumulate in one place instead of forking articles the way bad claims
fork on social media. (c) adds one decision for the user at the exact
moment the flow should be frictionless.

➡️ Recommendation: **(a), silent branch, no sheet** — linked article
present → propose-improvement routes to that article's edit/merge flow;
absent → today's new-article flow. The merge-review-ranking question this
raises (requests from high tag-scoped-quality reviewers ranked higher in
the article inbox) is a later ticket inside whichever track owns the
wiki inbox.

❓ **Q2** - **`wiki.seedFromPost` — wire or delete**: the backend op exists
(parses a post into a prefill shape); the frontend never calls it — the
compose-side prefill in `WikiEditScreen` hand-rolls `'> $content\n\n'`
instead (`wiki_edit_screen.dart:91-96`). The op's reason to exist is that
"seed from post" is semantically a *read* of the post (with author,
tags, and structure) that the edit screen shouldn't duplicate. Dead-ish
backend ops are contract surface for nothing.

➡️ Recommendation: **wire it** — `WikiEditScreen`'s bound-post prefill
comes from `seedFromPost`, replacing the manual quote construction. If
when wiring it the op turns out to return nothing the manual path can't
already produce, then the op was wrong-weight: delete the op and let the
screen own prefill; the manifest gate makes deletion cheap and honest.
Either way the wire-or-delete decision gets made by evidence instead of
drifting.

❓ **Q3** - **the write-up-friction lever beyond prefill**: the vision's
open design tension is that wiki write-up is real effort with delayed
reward, and the named lever is "drafting the article directly from the
source thread." With issue 02's refinement shape in mind, the draft-from-
thread options grow: (a) prefill content + quoted post (today); (b)
prefill including the stance-grouped comments' citations (issue 02 Q3's
structured cite tags make this one ingest rule away); (c) a full draft
skeleton — title, claims under dispute as sections, evidence lists —
generated client-side from the subtree. (c) is where the adoption lever
actually bites; it is also the first place in the app where the client
*authors structure on the user's behalf*, which the "manual, social
escalation" stance constrains.

➡️ Recommendation: **(a) now (already exists), (b) in the same ticket-set
as 02's cite tags (nearly free), (c) as an explicit later experiment with
a "draft from thread" button** — disclosed as machine-assisted in the UI
("drafted from N comments; edit freely"), never silent. The manual-
escalation stance is about *escalating content*, not about refusing
drafting help; but the user's signature lands on the final, not the
machine's.

## Open questions (recorded)

- Whether the Improve nudge's quality threshold (0.3) should be user-
  tunable or per-tag calibrated once real rating volume exists; a
  tune-when-there's-data question.

## Answer

**Absorbed by main-functions-readiness** (2026-09-29): its blocker
(next-horizon 02) closed as superseded, so the ticket is re-charted
unblocked as `.scratch/main-functions-readiness/issues/07-escalation-tail-leftovers.md`. Resolve it there.
