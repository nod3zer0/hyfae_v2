# 02: Event-id wikilinks (`[[Title@id]]`)

Status: claimed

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
