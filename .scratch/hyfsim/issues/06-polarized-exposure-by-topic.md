# 06 — Investigate polarized exposure by topic

Status: open
Type: research
Blocked by: 05

## Problem

The relay run's perspective-retention section contains substantial groups
with **0% opposing-view exposure**, particularly on health and politics. Many
of these are marked `low-power`, but several are explicitly `measured` rather
than unmeasured:

- health: `hana 0% (measured, n=54)`, `macink 0% (measured, n=60)`,
  `michaela 0% (measured, n=64)`, `nikola 0% (measured, n=54)`,
  `onka 0% (measured, n=54)`, `sarka 0% (measured, n=59)`,
  `vera 0% (measured, n=45)`, `klara 0% (measured, n=117)`;
- politics: several low-power populist groups at 0%;
- gaming has genuine cross-view exposure, e.g. `eva 60% (measured, n=48)`,
  `simon 62% (measured, n=47)`, `zuzka 51% (measured, n=39)`.

The results therefore differ by topic and community. This is not enough to
label the feed algorithm broken, but it is also not evidence that the
anti-echo-chamber goal is met. The measured zeros are a concrete finding that
needs a causal diagnosis rather than a tuning guess.

Evidence: `../overnight-results-2026-11-11.md` and
`../../backend/runs/overnight-llm-relay-20261111-continuous/report.md`.

## Question

Why do health and politics produce 0% measured opposing-share groups while
gaming produces meaningful cross-view exposure? Is this caused by follow
topology, generated content volume, activity rates, tag/stance adoption,
feed placement, moderation, or intended persona behavior?

## Required investigation

1. Separate **measured 0%** from `low-power` and `unmeasured` rows; do not
   average the three states into a single number.
2. For representative personas on each side, inspect the actual source posts
   and follow graph, not just the report percentages.
3. Compare topic communities while holding the same run/config and persona
   activity rates fixed where possible.
4. Use hyfsim's controlled comparison support where applicable. An independent
   regenerated LLM run is not a counterfactual control, and the current
   observational result must not be reported as a causal moderation or
   ranking effect.
5. Record whether the current outcome follows the intended feed design or
   identifies a specific ranking or content-supply defect.

## Deliverable

A written analysis with:

- per-topic cause attribution grounded in stored events/config;
- a clear distinction between measured zero, low-power and unmeasured;
- a recommendation for any concrete feed, follow or scenario change, with
  the evidence that justifies it;
- if an implementation ticket is warranted, its scope and a reproducible
  expected metric.

## Out of scope

- Forcing a fixed share of opposing posts into feeds as a harness-side
  intervention; that would falsify the experiment rather than improve the
  product.
- Claiming causality without a controlled comparison.
