# 26: Post and trust vocabulary cutover — `twitter.*`/`network.trust.*` → `post.*`/`rating.*`/`comment.*`

**What to build:** The largest silent breakage in the app, cut over. Tickets 18
and 08 landed a working v3 `post` module (`create`/`feed`/`get`/`repost`) and a
complete `rating` module (`rate`/`trust`/`setTrust`/`dispute`/`resolveDispute`/
`friendAgreements`) — and the Flutter app calls **none of it**. The entire feed UI
still speaks `twitter.*` (13 ops) and trust still speaks `network.trust.*` (4
ops), so: the home feed spins forever (`loading` only clears on `result`), compose
looks optimistic then vanishes, opening a post shows an empty thread, reposts
silently revert, tag-repair shows a success snackbar for a request that errored,
and — worst — every compass evaluation (`network.trust.evaluate`) is dropped, so
the WoT loop runs blind *and* pays a 4 s timeout per tag on the send path waiting
for an ack that never matches. The v3 `post` and `rating` modules are entirely
unreachable from the UI: real backends with no caller. This ticket is the wiring.

**Blocked by:** 22 (honest error paths, so mistakes during the remap are visible),
24 (`rendezvous.wantlist.broadcast` lifts the backfill no-op from
`twitter_feed_screen.dart`'s infinite scroll)

**Status:** done

- [x] Module rename `twitter` → `post` across every provider (12 call sites),
      resolving the same-constant/two-module-IDs hazard (`postAttachWikiContext`
      is used with `'wiki'` in one file and `'post'` in another — only wiki's is
      live; fix during this remap). — `grep "module: 'twitter'\|module: 'network'"`
      over `lib/` returns nothing; all call sites now speak `'post'`/`'comment'`/
      `'rating'`/`'follow'`/`'wiki'`/`'dm'`.
- [x] Feed queries: `twitter.feed.get` → `post.feed`, reading `payload['posts']`
      (`PostWithEngagement[]`) not the old `payload['items']`; `twitter.feed.by_tag`
      → `post.feed{tag}`. — Both providers read `posts`; the tag feed sends the
      `{tag}` payload. Friends-tab query path landed with ticket 25
      (`post.feed{authors}`).
- [x] Post create/get: `twitter.post.create` → `post.create`, `twitter.post.get`
      → `post.get` with the v3 `PostWithEngagement` shape (engagement summary, not
      a flat count). — `PostSerializer.fromJson` unwraps `note` and reads
      `repostCount`/`numRaters`/`avgQuality`/`repostedBySelf`; `replyCount` has no
      wire field (the post screen fills it from `comment.list`), and `wotScore`
      is `avgQuality * 5` with `null` when unrated.
- [x] Replies move to the comment module: `twitter.post.get_replies` →
      `comment.list`, `twitter.post.reply` → `comment.create` (ticket 11 unified
      replies into comments; this is the Dart half ticket 17 deferred). —
      `_fetchPostAndReplies` does `post.get` + `comment.list{rootId}`; the reply
      box sends `comment.create{rootId, parentId, content}`.
- [x] Repost: `twitter.post.repost` → `post.repost` (backend already landed in 18).
      — Boost sends `post.repost{postId}`; quote commentary (which `post.repost`
      cannot carry) goes as `comment.create` on the original rather than being
      silently dropped.
- [x] Likes are Ratings: `twitter.post.like` → `rating.rate`. This is the one place
      old vocabulary had *no* v3 counterpart shape (there is no "like"); it becomes
      an Agreement-axis rating, matching the glossary (Agreement is first-person and
      direct — verify the button maps to a real rating, not a synthetic blend). —
      Vacuous in the end: there was never a like button to rewire (the old
      `_applyOptimisticAction` like branch died unused); the like-count badge now
      renders `numRaters` ("rated by N") instead.
- [x] Tag-repair: `twitter.post.tag_repair`/`get_tag_repairs` →
      `rating.dispute`/`rating.resolveDispute` (tag-repair-as-dispute is ticket
      08's design — `dispute`/`resolveDispute` with a resolved-invalid verdict
      halving the disputer's trust in that tag — implemented in the rating
      module; not ticket 11's).
      `tag_repair_sheet.dart`'s unconditional "Tag repair submitted" snackbar is
      removed here (22 makes the failure visible; this rewires the call). — The
      sheet sends one `rating.dispute{postId, tag}` per suggested tag through the
      shared error path; the post screen lists existing disputes via the new
      `rating.disputesFor` op (below).
- [x] Compass evaluation: `network.trust.evaluate` → `rating.rate`; WoT-history
      `network.trust.get_my_evaluations` → `rating.trust`/`rating.friendAgreements`;
      `network.trust.get_profile` reputation → `rating.trust`. This removes the
      per-tag 4 s send-path timeout, the most user-noticeable symptom. —
      Compass → `RatingService.rate(agreement, quality)`; the 4 s timeout path
      died with `sendAction`/`TrustService` (both deleted). History/profile reads
      deferred: see Comments.
- [x] `post.debug` (`post_debug_screen.dart` Raw Event view): no v3 equivalent —
      either back it with `post.get`'s raw event or remove the screen. — Backed
      with `post.get`; `note.Raw` arrives base64 (Go marshals `[]byte` as base64)
      and is decoded before the JSON re-indent.
- [x] Payload-shape conformance throughout per the batch rule: adapt Dart to
      `API.md` where only shapes/names differ; a backend change only if the shape
      genuinely can't express the need. — One justified backend addition
      (`rating.disputesFor`, below); everything else is Dart-side remap.
- [x] `API.md` unchanged unless a shape gap forces a `post`/`rating` edit; then it
      regenerates and the freshness test still passes. — Regenerated with
      `rating.disputesFor`; `TestAPIDoc_IsUpToDate` green.
- [x] Live round-trip tests: post create→get→repost→rate→comment each asserted
      against the real engine; `post.feed{tag}` returns what was posted under it.
      — `test/ffi_roundtrip_test.dart` "post/rating/comment round trip (ticket
      26)": create → get (note.ID match) → repost → rate (rating.postId match) →
      comment.create → comment.list (length 1) → `post.feed{tag:'golang'}` hits.

## Comments

- **Backend addition `rating.disputesFor{postId}` → `DisputesForPostResponse`**
  (`backend/pkg/v3/modules/rating/rating.go`, `repository.ListForPost`, sqlc
  `ListDisputesForPost`): the old UI rendered per-post tag-repair suggestions
  (`post.get_tag_repairs`); no existing v3 op lists a post's disputes. Registered,
  tested (`TestRating_DisputesForPostListsThePostsDisputes`), API.md regenerated.
- **Deferred — wot_history screen**: renders an honest empty state; no v3 op lists
  "my evaluations" (`rating.trust` is per (tag, person) queries, `friendAgreements`
  is per post — neither is a history query). Needs a `rating` history read before
  the tab can go data-driven again.
- **Deferred — profile reputation radar**: stays an empty state; no per-tag
  profile read exists in the rating module (ticket 25 had already stripped the
  fabricated v1 data).
- **Deferred — wiki vocabulary**: `add_context_sheet`/`post_wiki_context_provider`
  still call `module: 'wiki'` with `attach_wiki_context`/`get_post_wiki_context`,
  which are v2-only ops. Belongs to the wiki cutover (tickets 27/28), recorded here
  so it isn't forgotten.
- **Review**: two-fork code review (spec + standards) run to completion; all
  confirmed findings fixed (v1-shape dispute rendering, dropped quote text, Raw
  base64 decode, nonexistent replyCount field, dead rootIdOf/endpoint constants,
  serializer cast cleanup, stale comments).
