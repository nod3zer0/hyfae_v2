# 18: Post engagement primitives (like, repost, media)

**What to build:** The v3 `post` module currently exposes only `create` and `feed` — content and tags, nothing else. The pre-v3 Flutter app's feed also supports liking a post, reposting it, and attaching media, none of which exist anywhere in v3 (reply is *not* part of this gap — ticket 11 already unified replies into the generic `comment` module; the Flutter side just needs to call that instead of a bespoke post-reply path). This ticket adds the missing engagement primitives so ticket 17 Phase B's frontend cutover doesn't have to visibly remove liking/reposting from the app.

**Blocked by:** 07, 08

**Status:** open

- [ ] A post can be liked; a post's current like count is visible wherever a post is read (feed, single post).
- [ ] A post can be reposted (a lightweight "X reposted this" wrapper, not a full duplicate note); a post's repost count is visible.
- [ ] Liking and reposting are idempotent per (post, actor) pair — liking twice does not double-count, and unliking is possible.
- [ ] A post can carry one or more media attachments (at minimum: a URL and a MIME-type-ish hint) set at creation time, round-tripped through `feed`/`get`.
- [ ] `pkg/v3/API.md` documents every new operation via the existing `apidoc` generator — no hand-maintained doc drift.

## Notes for whoever picks this up

Discovered while scoping ticket 17 Phase B (the Flutter cutover): the old, pre-v3 engine's `twitter` module supported `post.like`, `post.repost`, and media on `post.create`, all backed by the old (deleted-in-v3) engine's own storage. None of that was ported when `pkg/v3/modules/post` was built (ticket 07), because ticket 07's scope was flat tags/feed only. The Flutter app's `twitter_post_card.dart`/`twitter_compose_screen.dart` still assume these exist and can't be pointed at the new engine until they do.

Consider whether "like" should route through the existing `rating` module (ticket 08) instead of a new counter — a like is arguably just `rating.rate` with quality=1 and no agreement axis — before building a second, parallel engagement-counting mechanism.
