# 03: The Improve sheet

Type: task
Status: resolved 2026-10-30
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

## Resolution

Done 2026-10-30.

- `shared/widgets/improve_sheet.dart`: `ImproveSheet.show(postId,
  targetNickname, targetContent)` - modal at 0.8 viewport (the
  menu-sheet rule), `HyfaeTokens.surface` sheet fill (the layer
  ladder), post preview, and three parts:
  - **The community's contexts**: every `postWikiContextProvider` row
    whose attacher is not the viewer (identityProvider, whoami) -
    title ("untitled revision" when reference-only), the tier chip of
    02's tier (same mapping as community_note_card's), meta naming
    both facts (article author + attacher, WoT badge), the vote row
    seeded from `myVote`, and a fork per row on the pinned revision
    (WikiEditScreen with `forkOfRevision` + prefilled title/content/
    tags/boundPostId). Reference-only rows disable the fork with the
    sentence why (forkability = a title reached this node; publish
    requires one, so an empty title marks the missing revision).
  - **Yours**: the viewer's row pulled out of the community list, the
    replace sentence exactly when it exists, attach-mine (wiki.search
    filtered to authorPubkey == me; one tap attaches, kind 30007's
    replace-per-attacher does the rest), and the new-from-post draft
    that finally calls `wiki.seedFromPost` for the prefill (title
    from the post head at 60 chars, quote body, the post's tags) -
    the hand-rolled `'> $content\n\n'` openers are next to go (05).
  - Dedupe note: getContext collapses same-article rows to the
    best-WoT attacher, so a mine-row could theoretically hide under a
    better-trusted attacher; self scores 1.0 in own WoT, so in
    practice mine wins. Asserted by the replace-sentence test under
    the harness's own WoT-free fixtures.
- `shared/widgets/attachment_vote_row.dart`: the vote row lifted out
    of `context_list_widget.dart` (which now uses it), with
    `initialVote` seeding the recorded state from the wire and a
    didUpdateWidget resync rule (a provider re-read wins over the
    optimistic local state). The "second verdict is one more vote"
    rule landed: buttons stay armed next to the recorded copy - a
    deliberate behavioral change on the card too, since the card row
    now shares the widget. A successful vote invalidates the context
    provider so the tier it changed re-reads.
- `WikiBlock` gained `tags` (the fork prefill); the provider parses
    from the pinned revision.
- l10n: 15 en-only improve* keys in app_en.arb, untranslated.json,
    and the `_knownCsGaps` ratchet (untranslated.json already carried
    them from the ticket-filing pass).
- Tests (`test/improve_sheet_test.dart`, 6): both empty states
    honest; voted row shows tier + recorded verdict with buttons
    still armed; reference-only row disables fork with its sentence
    (finder lesson pinned in the test: `find.byType` matches the
    exact runtime type, so `TextButton.icon`'s private
    `_TextButtonWithIcon` needs a predicate's `is` check); replace
    sentence exactly when my slot is occupied; attach-mine search
    filters the other author's result away.
- Suites: full `flutter test` green (651); `flutter analyze` at the
    4 pre-existing infos.
- Boundaries kept: the card route and the nudge still point at the
    old verbs (05), no unattach (06).
