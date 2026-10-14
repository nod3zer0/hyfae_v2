# 02: select a passage → suggest a fix

Status: done (2026-10-14) — landed in the same change as ticket 01.

Type: task

## What's missing

The article screen's selection context menu offers exactly one custom
action: "attach context" (the anchored note). The user's ask: selecting
a passage should also let them *edit it and suggest a fix*.

The fork pipeline the fix needs is complete and wire-proven: fork
(publish under own pubkey, fork marker e-tag) → edit → proposeMerge →
the author's merge inbox with the diffable base/proposed pair. The
article screen already opens WikiEditScreen with forkOfRevision for the
version-sheet and DAG-inspector fork actions. What's missing is the
selection-menu entry that routes there with the passage in hand.

## Plan

1. `_SelectableProse`'s context menu gains a second button,
   "Suggest a fix" (shown under the same `canAttach` non-empty-
   selection gate). Handler resolves the selection to a TextRange in
   the revision content (findSelectionRange, same as _handleAttach),
   then navigates:
   - **someone else's article** → `WikiEditScreen` with
     `forkOfRevision: widget.revision`, initial content = the
     revision's content, and the selected range handed over so the
     editor pre-focuses it.
   - **the local user's own article** (revision.authorPubkey == the
     identityProvider pubkey, resolved before navigation — the
     profile_screen read shape) → a plain edit of their own article
     (a new revision), same pre-focused selection.
2. `WikiEditScreen` gains an optional `initialSelection: TextRange`
   param: after the content controller is seeded, its selection is set
   so the passage is highlighted and visible; on a very long article
   where the selection may be off-screen, the editor's TextField is
   inside a ScrollController that's jumped to bring the selection into
   view (best-effort; if the range no longer matches, nothing breaks —
     it's a focus convenience, not a data path).
3. The passage is NOT copied into a new note, NOT wrapped in `==...==`
   markers (that syntax is the note-anchor highlight, injecting it
   would publish note-syntax into article content), and NOT quoted
   into the draft. The pre-selected span in the full-content editor
   is the whole affordance — the user sees exactly the passage they
   were reading, selected, ready to retype.
4. The "also propose to author" checkbox (default on) already chains
   proposeMerge after the fork publishes — no change needed; a reader
   fixing someone's article gets the merge request by default.
   For own-article edits there is no proposal step (it's their
   article).
5. l10n: "Suggest a fix" selection-menu string, EN+CS.

## Decisions recorded

- No separate "suggest fix" wire op: a fix is a fork + merge request,
  the pipeline the module already has. A different mechanism would
  duplicate kind 8819.
- The authorship check is at navigation time only, not persisted —
  the editor stays dumb (it just edits/forks what it's given).
- When the selection cannot be re-found in the content (whitespace
  collapsed by markdown rendering), the fix button still opens the
  editor with the full content, selection unset — the honest degrade,
  same policy as _handleAttach's unmatchable-selection path.
