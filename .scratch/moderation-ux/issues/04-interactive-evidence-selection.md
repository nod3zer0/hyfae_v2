# 04: Interactive evidence selection when flagging

Type: task

Status: open — needs the grilling round's answers.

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

## Grill topic

Fan-out (N+1 events) vs a bundle event — the existing multi-target
sheet already fans out (post + author + media as separate requests),
so the fan-out is the house shape, but confirm the caps.
