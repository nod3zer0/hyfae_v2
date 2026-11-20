# 07 — Reduce repetitive generated persona content

Status: in-progress
Type: task
Blocked by: 05

## Problem

The overnight baseline conversation repeatedly returned to near-identical
AUR/reproducible-build claims. Many later posts restated the same argument with
minor wording changes, and multiple personas repeated each other's claims.
The result is a low-diversity workload that makes feed and moderation metrics
harder to interpret, even though each individual post was accepted by the
engine.

Evidence: `../overnight-results-2026-11-11.md` and the per-persona feeds in
`../../backend/runs/overnight-llm-baseline-20261111-continuous/report.md`.

## Goal

Reduce same-persona and cross-persona near-duplicate generated posts without
silently deleting legitimate content or forcing a fake diversity quota.

## Change

- Detect exact and near-duplicate generated posts before dispatch. Start with
  deterministic normalization (whitespace, tags, punctuation, case) plus a
  conservative similarity threshold; do not guess a semantic classifier.
- When a persona produces a near-duplicate of its own recent post, retry once
  with the prior post text and an explicit instruction to say something new.
  A second duplicate idles the turn and is logged under a new harness marker
  (e.g. `dedup-own-post`); it is never silently dropped.
- Give the persona memory a compact "topics you already posted about" summary
  so novelty is visible in the prompt without unbounded memory growth.
- Make scenario beats and persona cards provide varied concrete motivations
  rather than the same abstract stance on every turn.
- Cross-persona duplicates are not suppressed by this ticket; they are
  reported as a diversity metric. Social repetition can be a valid finding,
  unlike one persona restating its own identical claim.

## Acceptance criteria

1. Unit tests with a mock LLM cover exact duplicate, near-duplicate and
   distinct posts; the exact and near-duplicate cases retry once, then idle
   with the marker on the second failure.
2. The retry prompt names the prior post and asks for new content; no content
   is deleted without a log entry.
3. A bounded scripted or mock-LLM run reports same-persona duplicate rate
   before and after the change.
4. A subsequent bounded real-LLM run shows a lower same-persona
   near-duplicate rate while preserving normal posting, rating and comment
   activity.
5. Cross-persona repetition is reported, not suppressed.

## Out of scope

- Feed ranking changes; repetitive authorship is not evidence that feed
  placement is wrong.
- Hard-coding a minimum number of distinct topics or posts per persona.
- Semantic classification of organic posts; ticket 08 owns reviewed labels.

## Progress 2026-11-21

- The own-post near-duplicate gate landed in the driver: deterministic
  normalization (case/whitespace/punctuation), an 80-char normalized
  prefix match, a ring of 20 per persona; near-duplicate -> ONE
  RetryDecide with an explicit novelty instruction; a second duplicate
  idles under the `dedup-own-post` marker. Short bodies (under 40
  normalized chars) are never judged.
  (`forcing_test.go` TestNormalizeOwnPostDedup.)
- Open: any per-topic repetition beyond the own-post gate (the same
  argument across DIFFERENT personas) — measured, not gated, in the
  campaign run's morning report.
