# 08: codebase-review round 1 — the feed FAB language-filter regression

Source: the ticket-04 change reviewer's report of the six-reviewer round
(the last of the codebase-review-1 batches). One finding, verified by
hand against the code before fixing.

## The finding (verified)

Ticket 04's fix 3 (the "filter FAB's lying accent") gated the filter
FAB to composing slices only — tag, aggregate, and Home-with-
subscriptions. But the filter sheet hosts TWO filters with different
scopes: the dials (composition params, composing-only by design) AND
the understood-languages filter (deliberately every-slice — the sheet's
own comment: "this is an orthogonal every-slice filter"). With the FAB
gone from All/Friends/Discovery, the feed screen's only door to the
language filter was gone on those slices — only Settings reached it.

## The fix

The FAB renders on EVERY slice again; the dials are what stay
composing-only:

- `FeedFilterSheet` gained `showDials` (default true). When false, the
  sheet renders the title + LanguagePickerSection + Done, hiding the
  dials, the reset button, the presets row, and the save-preset field
  (a preset is a dial set — meaningless on a language-only sheet).
- The FAB passes `showDials: composing` using ticket 04's own
  predicate, so non-composing slices still never promise a
  recomposition they don't do (ticket 04 answer 5 stands).
- The FAB accent follows what is active ON THE CURRENT SLICE: dial
  neutrality on composing slices, understood-languages non-empty on
  the others (empty means all — the neutral state there).

Pinned by feed_language_filter_test's 'the filter FAB exists on the
All slice and opens the language-only sheet': the All slice
(follow.list empty) renders the FAB, tapping it opens the sheet with
the LanguagePickerSection present and zero Sliders (the composing-only
half absent).

## Suites

330 frontend tests green (327 + 3 new across tickets 07-08), analyze at
9 infos (one under the 10-info baseline). Backend untouched in this
ticket.
