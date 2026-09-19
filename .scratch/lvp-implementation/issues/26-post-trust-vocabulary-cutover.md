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

**Status:** open

- [ ] Module rename `twitter` → `post` across every provider (12 call sites),
      resolving the same-constant/two-module-IDs hazard (`postAttachWikiContext`
      is used with `'wiki'` in one file and `'post'` in another — only wiki's is
      live; fix during this remap).
- [ ] Feed queries: `twitter.feed.get` → `post.feed`, reading `payload['posts']`
      (`PostWithEngagement[]`) not the old `payload['items']`; `twitter.feed.by_tag`
      → `post.feed{tag}`. The Friends-tab query path is ticket 25's, not this one —
      land after 25 or leave the tab honestly empty until it does.
- [ ] Post create/get: `twitter.post.create` → `post.create`, `twitter.post.get`
      → `post.get` with the v3 `PostWithEngagement` shape (engagement summary, not
      a flat count).
- [ ] Replies move to the comment module: `twitter.post.get_replies` →
      `comment.list`, `twitter.post.reply` → `comment.create` (ticket 11 unified
      replies into comments; this is the Dart half ticket 17 deferred).
- [ ] Repost: `twitter.post.repost` → `post.repost` (backend already landed in 18).
- [ ] Likes are Ratings: `twitter.post.like` → `rating.rate`. This is the one place
      old vocabulary had *no* v3 counterpart shape (there is no "like"); it becomes
      an Agreement-axis rating, matching the glossary (Agreement is first-person and
      direct — verify the button maps to a real rating, not a synthetic blend).
- [ ] Tag-repair: `twitter.post.tag_repair`/`get_tag_repairs` →
      `rating.dispute`/`rating.resolveDispute` (tag-repair-as-dispute is ticket
      08's design — `dispute`/`resolveDispute` with a resolved-invalid verdict
      halving the disputer's trust in that tag — implemented in the rating
      module; not ticket 11's).
      `tag_repair_sheet.dart`'s unconditional "Tag repair submitted" snackbar is
      removed here (22 makes the failure visible; this rewires the call).
- [ ] Compass evaluation: `network.trust.evaluate` → `rating.rate`; WoT-history
      `network.trust.get_my_evaluations` → `rating.trust`/`rating.friendAgreements`;
      `network.trust.get_profile` reputation → `rating.trust`. This removes the
      per-tag 4 s send-path timeout, the most user-noticeable symptom.
- [ ] `post.debug` (`post_debug_screen.dart` Raw Event view): no v3 equivalent —
      either back it with `post.get`'s raw event or remove the screen.
- [ ] Payload-shape conformance throughout per the batch rule: adapt Dart to
      `API.md` where only shapes/names differ; a backend change only if the shape
      genuinely can't express the need.
- [ ] `API.md` unchanged unless a shape gap forces a `post`/`rating` edit; then it
      regenerates and the freshness test still passes.
- [ ] Live round-trip tests: post create→get→repost→rate→comment each asserted
      against the real engine; `post.feed{tag}` returns what was posted under it.

## Comments
