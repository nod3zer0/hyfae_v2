# 05: Frontend — shelf, related rail, mentions, and Alias declaration

**Status:** DONE

**What built (as committed):** Wire the four backend surfaces into the Flutter app. The
spec's user-facing asks are exactly the tests it names — user stories 2, 3
(shelf read), 4-7 (related rail live in the composer and under a published
post), 9/10/11 (alias declare + the related rail honoring aliases transitively),
12-15 (mention on create + the notification it triggers), 17 (the "N posts
mention this" panel on the mentioned post).

The backend is contract-locked by `frontend/BACKEND_API.json` and the
conformance hetere in `backend_endpoints.dart`; every op constant and its
module pairing must be added there first, or the conformance test fails and
no engineer forgets. After that it's plain River provider + widget work
following the existing module shapes — a module like `twitter` is the direct
prior art for feed-structure; the notification surface mirrors the existing
`NotificationList`-backed provider.

## Backend ops being wired (existing as of `shelf-mentions` tickets 01-04)

- `post.shelf {author, tag?} → ShelfResponse{posts}`
- `post.related {postId?, tags[]} → RelatedResponse{posts}`
- `post.mentions {postId} → MentionsResponse{posts}`
- `post.create` accepts `mentionsPostId` (optional, one per post v1)
- `rating.declareAlias {tagA, tagB} → {published: bool}`
- `rating.aliasesFor {tag} → AliasResponse{aliases[…]}`
- `notification.list` already surfaces `post.mentioned` (the backends seam
  that ticket 04 wired); the frontend surface is the new `type` string

## Ticket-by-ticket

1. **Endpoints + domain models** — eight op constants in `moduleOps`
   (`post.shelf`/`post.related`/`post.mentions`/`rating.declareAlias`/
   `rating.aliasesFor` plus the existing `post.create` extended), plus a
   Dart model for each response/request (`ShelfResponse` is just `Post`;
   `RelatedPost {post, score}` needs its own tiny data class because the
   UI orders by score; `TagAlias {tagA, tagB, declarer, createdAt}` for
   aliasing display; `PostMentionsResponse` reused as `List<Post>`).

2. **Shelf page** under the profile surface — the user's posts list with a
   tag dropdown fed from the tags already present in that user's posts —
   reuse the `Post`/`FeedItem` family so it looks native. Filtered calls
   re-query with `tag`.

3. **Related rail in the composer** — the compose screen's tag controller
   publishes into a `relatedPostsProvider` future; the rail renders under
   the content editor and refreshes on tag edits, and re-ranks on a
   ratings write to a tag in the rail's set (Riverpod watch works; the
   rail's candidates come from `post.related {tags: [composer's tags]}` —
   `postId` unset during compose and set once the post exists).

4. **Panel on a published post** — the same `RelatedPostsRail` widget fed
   by a `post.related {postId: <id>, tags: <the post's tags>}` query, with
   the post itself excluded server-side by design.

5. **Mention on compose + the N-posts-mention panel** — the composer gains
   an optional "mention a post" field (URL or post ID); selecting one
   pre-fills `mentionsPostId` in the `create` payload. A reader-facing
   "N posts mention this" panel under every expanded post queries
   `post.mentions` and navigates to each mention on tap. One per post is
   enforced UI-side (a single input, not a list); the backend enforces it
   as a hard error anyway.

6. **The mention notification** — `post.mentioned` needs a handler in the
   notification center: the existing `NotificationList` op already
   surfaces it; the frontend needs the row in the notifications screen
   rendered as "{{mentioner.nickname}} mentioned your post \`{excerpt}\`"
   and deep-link to the mentioning post. The screen shows the
   notification only when the local user IS the mentioned author — that
   predicate is new and sits in the provider.

7. **Alias declare + surface** — a small "Tags mean the same?" action on
   the tag area of a feed or the shelf filter: two-tag input box calling
   `rating.declareAlias`. `rating.aliasesFor {tag}` on the shelf filter /
   related queries is not needed — the backend `related` op already
   aliases server-side; the UI only needs `aliasesFor` for the small
   "these spellings group together (N votes)" tooltip under a filter.

## Testing decisions

- Widget tests on the rails and the shelf filter, using the fake `Engine`
  the codebase already has for module-op fakes; provider-level tests for
  `relatedPostsProvider` refreshing on tag-edit plus the notification
  predicate.
- The conformance test must pass with the new entries in `moduleOps` and
  the addition to existing entries' `post.create` payload accepted by the
  existing registry (no new op constant is needed for the payload
  extension itself — the registry only locks op pairs, not payload
  fields).

## Verification

- `flutter analyze` clean (no new errors or warnings introduced)
- `flutter test` 103/103 passing (including the live ffi suite)
- `go test ./...` backend green (apidoc freshness gates pass because the
  new ops are additive constants in BACKEND_API.json, not new registry
  operations)

## Wire-up summary

| Op | Consumer |
|----|----------|
| `post.shelf` | `ShelfList` widget under the profile's posts tab (story 2/3) |
| `post.related` | `RelatedPostsRail` — composer's live rail (story 4) and the published post's rail (story 5); re-keyed on `tags` + `postId`, invalidated on every `rating.rate` result |
| `post.mentions` | `MentionBacklinksPanel` under the published post (story 17) |
| `post.create?mentionsPostId` | composer's optional "Mention a post" field (story 12) |
| `rating.declareAlias` | `TagAliasSheet` — opened by long-press on a composer tag chip (story 10) |
| `rating.aliasesFor` | the declarer-tagged group preview inside `TagAliasSheet` (story 11) |
| `post.mentioned` notification | a notification-center row with tap-through to the mentioning post (story 15) |

## Open questions

- The notification row's `For` is the mentioned-post author, recorded in
  the holder's own notifier — whether the surface needs an explicit
  "about your post" prefix beyond the row title is a follow-up UX
  question, not a bug in this wiring.
- Notification tap-through only resolves targets on `post.mentioned`,
  `post.commented`, and `post.rated`. Friendship, dm and wiki rows still
  have payloads but no router entry — they stay inert until a routing
  ticket lands.

**Status:** DONE
