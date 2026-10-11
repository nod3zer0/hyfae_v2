# 09: Language preferences in settings

Status: in progress

## Problem

Ticket 07 shipped the understood-languages preference (the feed's hard
language filter) with exactly one entry point: a section inside the feed
filter sheet. The user reports "I don't see preferred languages anywhere"
- the preference exists, supports multiple languages, but is buried two
sheets deep inside a tool most readers never open. A preference nobody
finds is a preference that doesn't exist.

## Decision (product owner)

The preference needs a discoverable home. Multiple selection is already
supported by the provider (ticket 07's `understoodLanguagesProvider` is a
`List<String>`); the gap is purely visibility.

## Approach

A dedicated tile in the settings screen, beside the UI-language picker in
the Appearance section, opening the same chip-based editor the feed
filter sheet already carries. The settings screen is where a reader looks
when they want to tell the app something about themselves; the filter
sheet is where they look when tuning one feed view. Both entry points
edit the same provider - there is exactly one source of truth.

- Scope 1: extract the language chip section from
  `FeedFilterSheet._LanguagesSection` into a shared widget
  (`LanguagePickerSection`) so the settings tile and the filter sheet
  render the same editor, not two divergent copies.
- Scope 2: a settings tile (Appearance section, directly under the
  UI-language picker) that opens a bottom sheet / page hosting the shared
  section. Subtitle shows the current selection count (or "all
  languages" when empty - empty means the filter passes everything, per
  ticket 07's opt-in rule).
- Scope 3: the existing filter-sheet section delegates to the shared
  widget (no behaviour change; the sheet tests keep passing).
- Scope 4: strings for the tile title/subtitle, EN + CS.
- Scope 5: tests - the settings tile opens the picker, chips round-trip
  the provider through the picker, and the filter-sheet section still
  works after the extraction.

## Notes

- No seeding from the UI locale (ticket 07's rule stands: the filter is
  opt-in, an empty preference passes everything).
- The feed filter sheet keeps its copy of the section: it is useful
  in-context tuning; the settings tile is the discoverable home. Same
  provider, same widget, two doors.
