# Wiki tags + select-to-suggest-fix

Status: in progress (2026-10-14, overnight autonomous session)

User ask (verbatim): "Whats still missing are tags. And I would imagine
bit more interaction while viewing artickles. Mainly ability to select
parts of it and either mention it in debate or edit it and suggest fix."

The "mention it in debate" half already works: the article screen's
selection menu opens the AttachContextSheet, whose note is anchored to
the selected span (quote/prefix/suffix) and rendered as an amber
highlight with a tap-through to the thread. Nothing to build there.

The two genuine gaps:

1. **Tags** — the backend, wire, and model layers are complete
   (normalizeTags, `t` tags on kind 8818, fork inheritance when
   `tags == nil`, wiki.feed/ListByTag, WikiRevision.tags parses from the
   wire), but no UI ever sets or displays them: the editor's submit path
   hardcodes `tags: const []` (wiki_providers.dart submitEdit default),
   and the article screen never renders a revision's tags.
   Notable: because the frontend always sends a `tags` key (empty list,
   non-nil in Go), the backend's fork-inherits-source-tags branch is
   dead in the UI path today.
2. **Select → suggest fix** — the fork → evolve → proposeMerge pipeline
   exists and is wire-proven (lifecycle_wire_test), but the only entry
   points are the version sheet and the DAG inspector. There is no path
   from "I'm reading this article and this passage is wrong" to the
   editor.

## Design decisions

- **Editor tags prefill fixes fork inheritance.** The editor opens
  pre-filled with the source revision's tags (edit: current revision's
  tags; fork: forked revision's tags; new article: empty) and always
  sends the explicit list. This makes the backend's nil-inherits branch
  irrelevant on this path and makes tag-clobbering on an own-article
  edit an explicit user action rather than a silent default.
- **No new backend ops.** wiki.feed already returns the tag feed;
  publish/fork already accept tags. Frontend-only change.
- **Tag tap-through opens a new `WikiTagFeedScreen`** backed by
  wiki.feed, deduped to the newest revision per article (the
  FeedResponse doc leaves that reduction to the caller).
- **Selection → suggest fix opens the editor as a fork** of the
  currently displayed revision, with the selected passage
  pre-selected in the markdown field (a controller `TextSelection`,
  no content mutation — no `==...==` markers injected into the draft,
  those are the note-anchor syntax and must not leak into published
  content). The editor's existing "also propose to author" checkbox
  (default on) already chains proposeMerge, so the fix lands in the
  author's merge inbox with a diffable base. One asymmetry, accepted:
  when the local user *is* the article's author, the same menu item
  opens a plain edit (new revision of their own article) instead of a
  fork — resolving the authorship at navigation time via
  `identityProvider`, the same read profile_screen uses.
- **Tags are language-neutral**, like the twitter composer's shared
  tag chips: one tags row outside any per-language tab (the wiki editor
  has no language tabs anyway).

## Tickets

- `issues/01-tags-end-to-end.md` — editor input, wire passthrough,
  article display, tap-through feed screen.
- `issues/02-selection-suggest-fix.md` — the selection menu entry and
  the fork-with-prefocused-selection editor path.
