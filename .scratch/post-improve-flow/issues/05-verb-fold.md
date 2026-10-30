# 05: One verb - the fold

Type: task
Status: open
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
