# 04: Interactive evidence selection when flagging

Type: task

Status: settled — grilling 2026-11-19; implementation tracked as
pins-and-saves ticket 03 (.scratch/pins-and-saves/spec.md).

## Problem

Flagging a person for harassment today fires one person-level label.
The owner wants the flagging flow to collect evidence interactively:
"if you flag [an] author [for] harassment you should be able to select
which posts/comments it concerns (open a window with all posts and
comments and ability to select them)."

## Direction

- From the report sheet's author target, a "select what it concerns"
  affordance opens the author's held posts and comments (this node's
  store — the same rows the profile page lists) as a multi-select.
- Submission fans out: one person flag (the verdict) plus one post
  flag per selected item carrying the same value — the existing
  multi-target submission shape, no new wire kind. The person block's
  trust tally then has the per-post evidence trail behind it, and
  every selected post carries the label for readers whose trust
  agrees.
- The person flag's `reason` carries the owner's prose; the selected
  items are the evidence, not prose.

## Grill topic — SETTLED 2026-11-19

Fan-out confirmed (the house shape; no bundle event). Caps: 10 selected
evidence items; the person flag itself is outside the cap. Full record:
pins-and-saves/spec.md (picker UX, required reason on the person path,
pins + retraction-unpins, servability through the fan-out + wantlists).
