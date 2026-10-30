# 04: A fork published from a post attaches back as my context

Type: task
Status: resolved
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

## Resolution

- The attach-back is a second `CheckboxListTile` beside "also propose",
  gated on `boundPostId != null` (a fork FROM a post is the only fork
  with a post to attach back to), default on, and its wording switches
  to the replace sentence exactly when 02's rows show one of my
  attachments already on the post (`_myPriorAttachment` reads
  `postWikiContextProvider` against `identityProvider`; a viewer who
  cannot be identified yet simply gets the plain wording, never the
  wrong one). The same replace sentence now sits above the submit on
  the fromPost new-article path under the same condition, so both
  replaces are announced in one wording.
- `_submit` runs the attach immediately after a successful publish and
  BEFORE the propose-merge step: `post.attachContext` carries the
  freshly published revision id of MY copy (never the source author's
  - the community votes on my revision, which is the point of the
  flow). A failed attach is caught locally and reported as the named
  partial success `wikiAttachBackFailed` (published, attach failed),
  and the publish navigation still happens; the propose toggle and its
  semantics are untouched.
- A successful attach invalidates `postWikiContextProvider` so the post
  card's Improve sheet reflects the new row without a manual refresh,
  and cancel-invalidating nothing else - the article screen the editor
  navigates to reads its own providers.
- Tests (`wiki_edit_attach_back_test.dart`, 4): the toggle pair shows
  on the post-bound fork with attach defaulted on; a fork without a
  bound post shows no attach toggle; a published post-bound fork fires
  exactly one `attachContext` carrying the new revision id while
  propose still fires; the replace sentence appears on the fromPost
  path when my attachment already exists.
- Two doctrine ratchets bit here, both now satisfied downward: the new
  tile briefly copied its neighbour's raw `fontSize: 12`, and the guard
  counts occurrences - so both tiles (the new one and the legacy
  propose one it sat beside) now compose `HyfaeText.bodySmall`
  (`textDim` kept via copyWith), 287 back to 285.
- English-only for now: `wikiAttachBackToPost`,
  `wikiAttachBackToPostReplacing`, `wikiAttachBackFailed` are recorded
  in `untranslated.json` and `_knownCsGaps` (and the filing pass's
  duplicate block in `untranslated.json` was deduped back to one).
- Full flutter suite green (655).
