# 01: Housekeeping — mechanical status fixes

Type: task

Status: resolved

Blocked by: none

## Question

Bring the recorded state of lvp-implementation in line with what the code and
ticket bodies already show. No decisions, just the mechanical edits:

- `.scratch/lvp-implementation/issues/`: flip `Status: ready-for-agent` to
  `done` on tickets 01–09 and 15, each of whose own checkboxes are fully ticked
  (and several of which already carry a `## Done` section below the stale
  status).
- In the same pass, fix any `Blocked by:` line that lists a now-done ticket as
  open — the dependency lines are part of the tracker too.

The deliberately-out-of-scope parts of the review are NOT touched here: no spec
writing, no ADR authoring, no changes to in-flight tickets 17 or 19.

## Answer

The nine stale `**Status:** ready-for-agent` lines on tickets 01–09 and 15 are
now `**Status:** done`, matching each file's own ticked checkboxes (and, for
04, 07, 08, 15, the `## Done` sections already present below the stale status).

The second half of the question — "fix any `Blocked by:` line that lists a
now-done ticket as open" — needed no edits: none does. Every `Blocked by:` line
in the tracker points at ticket numbers, which are all now in done status where
previously stale, so the dependency lines are consistent with the statuses.
Ticket 17's two-part blocked-by line (06/09/11/13 always; 18/19 for Phase B
remaining) deliberately stays as-is: it names tickets, not statuses, and 19 is
still genuinely partial.

