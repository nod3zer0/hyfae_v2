# 03: The Improve sheet

Type: task
Status: open
Blocked by: 02
ADR: 0034, bake-off of 01 (one verb, community chooses)

## Why

01's surface: the one place a post's escalation lives. It replaces the
two fork-blind verbs (postActionImprove and the rating nudge) with the
list of what the community already attached, the votes on it, and the
one slot that is mine.

## Scope

`frontend/lib/shared/widgets/improve_sheet.dart` (or the modules/wiki
side where its widgets live - the fork affordance talks to wiki
screens): a modal sheet on `postId`, opened from the post card and
from the rating nudge (routing itself is ticket 05; this ticket
provides the sheet and its show() seam).

- **The community's contexts.** Every row of
  `postWikiContextProvider` (02's fields on the wire): title, author,
  attacher with the WoT badge the card uses, tier badge when voted,
  the vote buttons seeded from `myVote` (a cast vote renders its
  recorded state, exactly the card row's post-vote copy - and a second
  verdict is one more vote, never a disabled mystery). The vote row
  widget lifts out of `context_list_widget.dart` rather than being
  cloned.
- **Yours.** The row whose attacher is the viewer (identityProvider)
  renders in this section instead, with the replace sentence next to
  the attach action in PLAIN words before the commit: "This replaces
  the article you attached before" (NIP-33 makes the old one vanish
  from relays the tap after). Empty slot: attach one of my articles
  (the search affordance from the old Link tab, scoped to my own
  articles) or write a new one seeded from the post - which finally
  calls `wiki.seedFromPost` for the prefill (title from the post
  head, quote body, the post's own tags), replacing the hand-rolled
  `'> $content\n\n'` in the editor openers.
- **Fork affordance per row**, opening WikiEditScreen on the PINNED
  revision (`forkOfRevision`, content+title+tags prefilled - the
  later-revision trap stays closed). A row whose revision is not on
  this node (reference-only, backfill ordering) disables fork with the
  sentence why. Attaching the published fork as my context is 04.
- Copy is English-arb only, with the Czech debt recorded in
  `untranslated.json` and the `_knownCsGaps` ratchet (the l10n
  discipline these tickets keep).
- Widget tests via the pumpLocalizedApp harness: empty sheet renders
  both sections' empties honestly; a voted row shows its verdict; a
  reference-only row's fork is disabled with its sentence; the
  replace sentence appears exactly when a prior attachment of mine
  exists; attach-mine search scopes to my articles.

## Boundaries

- No unattach in this ticket: 06 is the open decision on delete
  semantics.
- The card keeps rendering `ContextListWidget` unchanged here; the
  fold is 05.
- Routing the rating nudge through here is 05 too; this ticket only
  makes the sheet openable.
