# 04: Profile — my posts wiring

**What to build:** The profile's own-posts section is a hardcoded
placeholder — `profile_screen.dart:468-477` renders
'— your posts will appear here —' with a `// TODO: Backend hook - fetch
posts by authorPubkey`; no backend call is made at all (external users'
posts are also never fetched). This is NOT the ticket-35 feed class: the
fix is new UI wiring, not a query fix.

- Wire the own-posts section to `post.feed {authors: [selfPubkey]}`
  (the author-filtered path already exists and works — Friends tab uses
  it). Render with the existing post-card widgets.
- External profiles: same call with the viewed pubkey, so profile
  navigation from feed/tap-on-author shows their posts.
- When the shelf-mentions track lands its `post.shelf` op, this wiring
  migrates to it (shelf = author + optional tag filter over the same
  seam) — build the provider so the op swap is one line.

**Status:** done

**Implementation notes:**

- `authorPostsProvider` (NotifierProvider.autoDispose.family keyed by
  the viewed pubkey, null = own profile) added to
  twitter_friends_feed_provider.dart next to the Friends feed it
  shares the seam with. Own profile resolves self via identity.whoami
  first (post.feed needs a concrete key); external profiles pass the
  viewed key straight through, no whoami. Failures degrade to an empty
  section, never a stuck spinner.
- profile_screen.dart's hardcoded placeholder replaced with
  `_AuthorPostsSection` rendering the same TwitterPostCard the feeds
  use, onOpen pushing the thread screen; works for both own and
  external profiles now (tap-on-author navigation shows their posts).
- post.shelf migration path: one-line op swap inside the provider's
  _fetch — the profile section never talks to the backend directly.
- Tests: test/author_posts_provider_test.dart (3: own resolves self +
  filters, external skips whoami, failing engine degrades to empty),
  ffi_roundtrip extended with an author-filtered post.feed check
  (whoami -> feed {authors: [self]} contains the created post).
  103 Flutter tests pass, analyzer at baseline 11. No backend change,
  so libhyfae.so unchanged.
