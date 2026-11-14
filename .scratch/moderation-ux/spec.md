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
