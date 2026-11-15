# Core-flow onboarding — how the network works

Status: shipped (2026-11-15).

Owner direction, verbatim:

> We need do some kind onboarding explaining network works,
> how posts work, tags are — only important features
> main flow.

## Settled (2026-11-14)

The existing first-run page flow is rewritten to three owner topics
(network → posts/ratings → tags), one idea per page, skippable, shown
once. The sequence ends in the standing interest picker, whose action
the tag page just justified. The mandatory display-name step stays in
signup (identity-presentation). Czech-first, with English through the
existing l10n path.

## What shipped

`frontend/lib/src/app/first_run_tour.dart` now always builds exactly
three pages:

1. **A network, not a company** — independent relays carry posts and
   follows; the reader's key is their identity.
2. **You set the direction** — agreement and quality ratings decide
   feed rank and shape network trust.
3. **Ownerless topics** — tags are topics rather than groups; selecting
   two subscriptions starts a populated home feed, with later changes
   in the tag browser.

Both locales state these mechanics without borrowing platform labels.
The tags page explains that subscribing to a topic changes the home
feed rather than joining a group. The name step still precedes the
tour during account creation (`app.dart`); the tour's created/replayed
paths share the same three topics rather than repeating a custody
browser page.

The last page continues to call `InterestPickerSheet`, followed by
`FirstRunTourController.markSeen`, preserving a key existing
invariant: the first cold feed need not be empty and dismissing the
picker never nags later. Skip and replay behavior is unchanged.

Removed obsolete phrase-page forwarding from the widget tree and
updated the screenshot fixture's page names and count.

## Verification

- `flutter test test/first_run_tour_test.dart
  test/interest_picker_sheet_test.dart` — 10 tests passing: the
  network/rating/tags sequence, one-topic-per-page semantics, three-page
  counter, existing picker pin/skip path, persistence across relaunch,
  settings replay, and Czech copy.
- `flutter test integration_test/screenshot_test.dart -d linux
  --plain-name 'first-run tour: the three topics, and the picker on the
  last'` — passed; `tour_network.png`, `tour_compass.png`,
  `tour_tags.png` and `tour_tags_picker.png` inspected.
- `flutter test integration_test/screenshot_test.dart -d linux
  --plain-name 'first-run tour in Czech, and the worst-case pair'` —
  passed; the Czech tag page at 280dp is readable and fully on-screen
  (`tour_tags_cs_280.png`).
- `flutter test --concurrency=4 test/` — 840 tests passing.
- `theme_contrast_test.dart` and `design_doctrine_guard_test.dart`
  passed; targeted Dart analysis reports no issues.
