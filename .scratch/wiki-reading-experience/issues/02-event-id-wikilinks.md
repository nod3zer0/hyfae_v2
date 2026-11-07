# 02: Event-id wikilinks (`[[Title@id]]`)

Status: done (2026-11-07)

## Problem
Bare-title wikilinks resolve by slug alone — collision-prone in the
multiverse, and nothing at authoring time disambiguates.

## Work
- Syntax: `[[Title@<revisionId>]]` (also accepted: `[[Title @ <id>]]`
  whitespace-tolerant? — keep simple: no internal spaces in the `@id` part).
- `preprocessWikilinks` parses the optional `@<id>` suffix; the id is a
  hex nostr event id. Emits `[Title](wiki://<id>)`.
- `extractWikilinks` exposes dTag, label, AND optional target id.
- Tap resolution on the article screen: local revision lookup by id
  (`wiki.get`-shaped provider query over locally held revisions); found →
  navigate to (author, dTag) article at latest revision; not found → fall
  back to the by-d-tag search screen (same as bare links).
- Bare `[[Title]]` behavior unchanged (slug link → search screen).

## Acceptance
- A `[[Title@id]]` link in a published article taps through to the target
  article when held locally, and to the title search screen when not.
- `extractWikilinks` callers (wiki graph) still compile and pass tests.

## Implementation (2026-11-07)

The existing reading path resolves a held revision through `wiki.get` and
opens its current article. ID links now retain the normalized label d-tag as
query metadata; when no revision is held, tapping opens the title's ordinary
by-d-tag disambiguation screen rather than searching for the hexadecimal ID.
ID-only links created before this metadata was present keep their old fallback.
The parser accepts exactly 64 hexadecimal characters as a Nostr event ID;
shorter hex tails remain ordinary label text.

The new regressions failed before the change: the unresolved-link widget test
navigated to the raw ID, and the parser accepted a 16-character suffix. After
the change, the held-target, unresolved-target, bare-title, hover-preview and
long-press tests all pass, along with the 64-hex and href-metadata parser pins.
All 26 focused tests passed.

## Verification

- `flutter test test/wikilink_parser_test.dart test/wiki_article_wikilinks_test.dart`: all tests passed.
- `flutter test`: complete Flutter suite passed.
- `flutter analyze lib test integration_test --no-fatal-infos`: completed successfully; any non-fatal infos are not treated as a clean-tree claim.

These are real widget and parser tests, not a live-browser wiki-link click-through. No rendering-style or browser contrast claim is made here.
