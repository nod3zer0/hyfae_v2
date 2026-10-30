# 04: A fork published from a post attaches back as my context

Type: task
Status: open
Blocked by: 03
ADR: 01's fork outcome (attach is the primary motion; merge is the
opt-in collaborative verb)

## Why

Today the wiki editor's fork dance (`WikiEditScreen` with
`forkOfRevision` + the `_alsoPropose` toggle) ends at "published, and
optionally proposed upstream". From a post's Improve sheet the fork is
a CONTEXT candidate: publishing without attaching strands my improved
copy one verb short of the competition the flow exists for, and the
post-scoped attach either happens invisibly or not at all - neither of
which the design permits.

## Scope

`wiki_edit_screen.dart` (+ `wiki_providers.dart`):

- The fork submit path (submitEdit with `forkOf` set) gains the
  attach-back step when `boundPostId` is non-null: after the fork
  revision publishes, `post.attachContext` of MY new revision on the
  bound post. This is a second toggle beside "also propose merge" -
  visible only on the fork-from-post path, default ON, labelled for
  what replaces ("Attach as my context on the post (replaces my
  previous one)" when 02's rows say I had one). Neither toggle hides
  the other's consequence; both outcomes are reported, and a failed
  attach after a successful publish is a named partial success, never
  an error that implies the publish was lost (the submitFromPost
  path's existing attach-failure handling is the template).
- `submitFromPost` (the new-article path, which already attaches)
  gets the same replace-sentence treatment in its snackbar/label copy
  when a prior attachment of mine exists - same truth as the toggle
  above, one wording.
- The propose-merge toggle stays exactly as authored (default on,
  the upstream author's gate untouched).

## Boundaries

- Success-state UI (the sheet reflecting the attached fork) is the
  provider invalidation this ticket performs, not a new sheet state.
- No changes to fork/proposeMerge/respondMerge semantics.
