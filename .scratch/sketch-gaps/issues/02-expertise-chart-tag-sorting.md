# 02: Profile expertise tag-cloud chart and tag-filtered posts

Status: resolved
Type: task

## Body

From the user (against the sketch): "Also the profile does not contain
the expertise chart as I have drawn. And no sorting by tag."

The sketch shows:

1. **Expertise chart as a tag cloud**: the profile's top tags rendered
   large (more expertise = bigger), with a "rest of tags" pile of
   smaller chips — not the current `_ExpertiseSection` text rows.
2. **Tag-sorted posts**: "(posts showed by selected tag)" — tapping a
   tag in the cloud filters the profile's posts list to that tag.

## Design notes

- `expertiseProvider` already computes per-tag avgQuality + count
  (viewer-relative, ui-rework 11); the chart is a rendering change
  over that data (font size scaled by score/rank, top N large + the
  rest under a "rest of tags" label).
- Tag filtering: `post.feed {authors, tag}` intersection exists
  backend-side; the profile's posts provider takes an optional tag and
  the chip tap wires it in. Pure frontend wiring.

## Answer

Implemented, frontend-only as the design notes predicted.

**Tag cloud** (`_ExpertiseSection` in profile_screen.dart): the top 5
tags (count-desc from expertiseProvider = the rank) render as chips
whose font size scales down with rank (18px → 12px), the remaining tags
under a "rest of tags" label as flat 11px chips. The per-tag numbers
the old text rows carried (x.x/5 · N rated) move to the chip's
`semanticsLabel` — the cloud is the ranking; the numbers stay one
long-press away. Empty and error states unchanged.

**Tag-filtered posts**: `authorPostsProvider`'s family key widened
from `String?` to `AuthorPostsQuery = ({String? author, String? tag})`
(record typedef, follows wikiArticleProvider's record-key precedent).
A new `selectedProfileTagProvider` (Notifier family keyed by viewed
pubkey, null = self) holds the selection; a chip tap toggles it (tap
the active tag to clear — same gesture in and out), and a filter
banner above the posts section states "posts in #tag" with a clear
link. The fetch passes `'tag': tag` into the existing
`post.feed {authors, tag}` intersection and omits the key entirely
when unset. The posts section's empty copy is tag-aware.

Tests: author_posts_provider_test.dart updated for the record key; new
case asserting the tag rides into the payload and that an unset tag
omits the key. flutter analyze clean (pre-existing infos only), all
127 frontend tests green.
