# 05: One verb - the fold

Type: task
Status: resolved
Blocked by: 03, 04
ADR: 01 owner decision 3

## Why

Two verbs doing one concept is the drift 01 exists to close. With the
sheet (03) and the fork dance (04) in place, the post card's "Improve"
and "Add Context" collapse into one, and the old sheet's misleading
parts die with it.

## Scope

- The post card action row keeps ONE Improve verb opening
  ImproveSheet.show; the Add Context button disappears.
- The low-rating Improve nudge (compass rating sheet,
  content_rating_mixin) routes to ImproveSheet.show - the
  linked-article routing next-horizon 05 wanted, delivered by the
  sheet itself rather than a special branch in the nudge.
  `openWikiEscalation` dies where the sheet is the caller's only
  reach.
- `add_context_sheet.dart` is deleted wholesale: its Link/New tabs
  live on inside 03's yours-section (already built there), its Note
  tab (a plain comment in disguise) is gone - the real community-note
  flow keeps its own home on the prose-selection composer, untouched.
- l10n cleanup: the keys only Add Context used
  (addContextTitle/TabLink/TabNew/TabNote/SearchHint/NoArticles/
  SelectArticle/OpenArticle/AttachArticle, contextNoteAdded, and any
  siblings a grep shows went cold) leave the arb, with
  `untranslated.json` and the `_knownCsGaps` ratchet edited to match;
  `postActionContext` goes too. Keys shared with the new sheet stay.
- Tests: the card offers one Improve verb; the nudge's Improve opens
  the sheet; compiling is the proof the old sheet references are all
  gone.

## Boundaries

- `ContextListWidget` stays as the card's read surface (its vote row
  was lifted in 03; the card keeps using its own copy lanes).

## Resolution

- The card's action row carries ONE verb: Improve opens
  `ImproveSheet.show` with the post's id/nickname/content; the Add
  Context `ActionButton` and `postActionContext` are gone. The
  low-rating nudge (`content_rating_mixin.showRatingNudges`) routes its
  Improve to the same sheet, and `openWikiEscalation` is deleted -
  both of its callers were folded, so the special wiki-editor branch
  no longer exists. The compass rating sheet's full-width escape now
  opens the sheet too (relabeled to the one verb, `postActionImprove`,
  icon matched to the card's), and captures the Navigator before
  popping - the old `pop(); AddContextSheet.show(context, ...)` showed
  a modal from a popped route's context, which worked only by frame
  timing.
- `add_context_sheet.dart` is deleted. Its l10n keys left both arbs:
  the 15 addContext* keys, contextNoteAdded, contextNoteFailed (only
  the dead Note tab used them - the prose-selection community-note
  composer keeps its own keys), attachWikiContext and
  postActionContext. contextLinkedAs/contextNotLinked stay (the 03
  sheet uses them); nothing was in `_knownCsGaps` or untranslated.json,
  so the ratchet lists are unchanged. gen-l10n regenerated; compiling
  is the proof no reference survived.
- Tests (`improve_verb_fold_test.dart`, 4): the card offers one
  Improve verb and no Context verb; the card's verb, the nudge's
  Improve (via a minimal ContentRatingMixin host calling
  showRatingNudges directly) and the rating sheet's escape each open
  the Improve sheet. Suite: 659 green.
