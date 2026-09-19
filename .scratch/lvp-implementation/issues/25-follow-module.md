# 25: `follow` module — FollowGraph on the wire, plus the Friends feed

**What to build:** NIP-02 follow ops in v3. `pkg/v3/social/follows.go` has a
complete, tested `FollowGraph` — `Follow`, `Unfollow`, `Following`, `Followers`,
`IsFollowing` — and no module exposes any of it, so the profile screen's follow
button reports `Follow failed: engine: unknown module "network"`, unfollow
reports nothing at all (false-success path, fixed by 22), and the feed's Friends
tab has no query path. Follow gets its **own module** rather than folding into
`friendship`: the glossary is emphatic that Follow (one-way, public, kind-3) and
Friend (bilateral, consented, NIP-59) are different things, and the module
vocabulary should not contradict that where two tickets already spent effort
separating the concepts. The Friends feed follows the resolution rule agreed for
this batch (Dart conforms to v3 where possible; the backend extends only where the
shape genuinely can't express the need): `post.feed` grows an optional `authors`
filter, and Dart resolves the author list itself via `follow.list` — the post
module stays ignorant of the social graph, and by-tag feeds are untouched.

**Blocked by:** None (can start immediately; the Dart side wants 22 first)

**Status:** open

- [ ] `follow` module registered: `follow.add`, `follow.remove`, `follow.list`
      via `module.Op[Req,Resp]`, backed by `FollowGraph` (publishing/parsing the
      kind-3 event as the graph's wire representation, per CONTEXT.md's Note).
      Larger than it reads: `follows.go` is currently **in-memory only** — no
      persistence, no kind-3 publish or ingest anywhere in v3 — so this box
      includes a repository surface for the graph plus the publish/ingest
      path, not just module plumbing.
- [ ] `post.feed` gains optional `authors: []string` (empty/absent = no filter).
      No `followsOnly` flag, no separate `post.followsFeed` op — the post module
      does not import the social graph (decision of this batch; the same
      Follow/Friend conflation Q7 rejected at module level, rejected at op level).
- [ ] `API.md` regenerated; freshness test green.
- [ ] Dart: `profile_screen.dart` follow/unfollow call sites (`network.follow`,
      `network.unfollow`) cut to `follow.add`/`follow.remove`;
      `network_provider.dart`'s follow-list reader cut to `follow.list`.
- [ ] Dart: `twitter_friends_feed_provider.dart` becomes `follow.list` →
      `post.feed{authors: […]}`. The Friends tab shows posts of followed
      people — never of friends — matching the glossary.
- [ ] The profile **network-graph tab is removed**, not stubbed (it currently
      renders hard-coded fake nodes — "mycelium_king", "fungi_zone" — after a 2 s
      timeout; a graph-read API is a design question, kept on the map's fog list).
      Its follow/unfollow buttons move or stay per existing layout; only the
      visualization dies.
- [ ] Live round-trip test: `follow.add` → `follow.list` shows the target →
      `post.feed{authors}` returns a post authored by them → `follow.remove` →
      `follow.list` empty.
- [ ] `test/ffi_roundtrip_test.dart` extended accordingly; `network_provider.dart`
      either reduced to what still exists or deleted with its last consumer.

## Comments
