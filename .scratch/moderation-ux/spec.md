# Moderation UX rework — CW picker, flag options, flag inbox, interactive flagging

Status: open — owner directions recorded 2026-11-14; design needs a
grilling round before implementation.

Owner notes, verbatim:

> For CWs I would not reuse reason. Should open like for blocking
> tags: existing CWs we loaded, and option to add new one. CW should
> not [have] spaces. Author contains weird flag options (missing
> source, outdated, well sourced, good faith). We should [in] some
> place see all flags about people we received — will allow us to do
> further decisions (this guy flagged for harassment: block/unblock,
> agree/disagree). Also flagging needs to be more interactive: if you
> flag [an] author [for] harassment you should be able to select which
> posts/comments it concerns (open window with all posts/comments and
> ability to select them).

## Tickets

- [01-cw-picker-like-tag-blocking.md](issues/01-cw-picker-like-tag-blocking.md)
- [02-flag-vocabulary-cleanup.md](issues/02-flag-vocabulary-cleanup.md)
- [03-person-flag-inbox.md](issues/03-person-flag-inbox.md)
- [04-interactive-evidence-selection.md](issues/04-interactive-evidence-selection.md)

The backend already carries the semantics these UIs need: the
open value vocabulary (any `cw-<category>` blurs at the applied tier,
cw.go), person flags with the acting set + agree/disagree votes
(person_block.go), and the per-post flag surface.

## Grill topics (before building)

- The CW picker's "existing CWs we loaded": loaded from where — this
  node's seen labels only, or the starter set + seen? Cap?
- Interactive evidence selection: multi-target flags exist (post +
  author + media in one sheet submission); the selected posts/comments
  fan out as multiple flag events with one reason, or a new
  "flag bundle" shape?
- Person-flag inbox ordering: most-trusted-flagger first? Unresolved
  (no agree/disagree vote yet from this viewer) first?

## Settled (grilling 2026-11-14, rounds 1–2)

- **CW picker (01)**: the vocabulary is this node's seen cw-label
  values (distinct, most-frequent-first, capped 8) with the three
  starter categories pinned at top — local truth, no global registry.
  Add-new input normalizes (trim, lowercase, spaces→dashes). On
  collision with an existing category: **silently auto-select the
  existing chip** (no "already exists" text — the owner called it
  redundant); one category never exists twice.
- **Person-flag inbox (03)**: a **Flags tab in the notification
  center**. Row: flagger (with viewer's trust), value, standing block
  state, actions Agree/Disagree (8825 vote) + Mute/Unmute (personal,
  tally-independent). Order: unresolved-first (no viewer vote yet),
  then most-trusted flagger. Cap 30 rows. **Vote semantics: one vote
  per flag, latest wins** — the replaceable-event shape; re-casting
  flips the evidence, never stacks it; verify the vote ingest honors
  latest-valid-revision per rater and the row renders its state from
  it.
- **Evidence selection (04)**: fan-out, no bundle event. Cap 10
  selected items. The submit button states the count ("Flag author +
  4 posts for harassment").
- **Vocabulary cleanup (02)**: unchanged from the ticket — remove
  missing-source/outdated/well-sourced/good-faith from the sheet
  (they remain valid wire values; this is UI grouping).
