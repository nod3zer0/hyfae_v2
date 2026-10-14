# 01: wiki tags end to end

Status: done (2026-10-14) — landed in the same change as ticket 02
(one sitting, the editor carries both features' edits).

Type: task

## What's missing

The wire carries tags (kind 8818 `t` tags, fork inheritance, wiki.feed
ListByTag) and `WikiRevision` parses them, but no UI sets or shows them:

- `WikiEditController.submitEdit` takes a `tags` param defaulting to
  `const []` — `wiki_edit_screen.dart` never passes one, and
  `submitFromPost` doesn't even have the param.
- The editor has no tags input.
- The article screen never renders `selected.tags`.
- Tapping a tag has nowhere to go: `wiki.feed` (the tag feed) has no
  frontend call site at all (recorded in commit febf22c as one of the
  four orphaned ops).

## Plan

1. Editor: a tags input row (chips + add field, the twitter composer's
   `_selectedTags`/`_addTag` shape, no KNN suggestions — that's the
   post-tag suggester's surface), pre-filled from the source
   revision's tags (edit → the current revision's tags; fork → the
   forked revision's tags; post-bound/new → empty). Normalization:
   trim + lowercase + dedupe, mirroring the backend's normalizeTags.
2. `submitEdit`/`submitFromPost` pass the editor's list. Fork always
   sends the explicit list (pre-filled from source), which makes the
   backend's `tags == nil` inherit branch moot on this path — and
   keeps the UI honest: whatever the user sees in the chips is what
   ships.
3. Article screen: a tags chip row under the author/revision meta row
   (before the label badges), each chip tappable.
4. New `WikiTagFeedScreen` (in a new file,
   `frontend/lib/modules/wiki/wiki_tag_feed_screen.dart`): calls
   wiki.feed for the tapped tag, reduces to the newest revision per
   (authorPubkey, dTag) — the FeedResponse doc's caller-side reduction
   — and renders ListTiles to the article screen. Modeled on
   WikiDTagSearchScreen, but a revision list from a tag feed rather
   than a d-tag lookup.
5. l10n: new strings EN+CS for the tags field hint, the feed screen's
   empty/error states, chip semantics. Both arb files JSON-validated
   after edit; gen-l10n clean.

## Open questions (recorded for the user, defaults chosen)

- Should the article screen's tag chips show a post-count (how many
  articles carry the tag)? Default chosen: no — the feed screen is
  local-only, a count would read as a global number it isn't.
- Where the tags row sits relative to label badges. Default: between
  the author meta row and the label badges (tags describe the topic;
  labels describe trust verdicts — separate rows, separate colors).
