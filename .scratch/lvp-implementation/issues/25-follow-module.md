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

**Status:** done (2026-09-20; review section below records findings + fixes)

- [x] `follow` module registered: `follow.add`, `follow.remove`, `follow.list`
      via `module.Op[Req,Resp]`, backed by `FollowGraph` (publishing/parsing the
      kind-3 event as the graph's wire representation, per CONTEXT.md's Note).
      Larger than it reads: `follows.go` is currently **in-memory only** — no
      persistence, no kind-3 publish or ingest anywhere in v3 — so this box
      includes a repository surface for the graph plus the publish/ingest
      path, not just module plumbing.
- [x] `post.feed` gains optional `authors: []string` (empty/absent = no filter).
      No `followsOnly` flag, no separate `post.followsFeed` op — the post module
      does not import the social graph (decision of this batch; the same
      Follow/Friend conflation Q7 rejected at module level, rejected at op level).
- [x] `API.md` regenerated; freshness test green.
- [x] Dart: `profile_screen.dart` follow/unfollow call sites (`network.follow`,
      `network.unfollow`) cut to `follow.add`/`follow.remove`;
      `network_provider.dart`'s follow-list reader cut to `follow.list`.
- [x] Dart: `twitter_friends_feed_provider.dart` becomes `follow.list` →
      `post.feed{authors: […]}`. The Friends tab shows posts of followed
      people — never of friends — matching the glossary.
- [x] The profile **network-graph tab is removed**, not stubbed (it currently
      renders hard-coded fake nodes — "mycelium_king", "fungi_zone" — after a 2 s
      timeout; a graph-read API is a design question, kept on the map's fog list).
      Its follow/unfollow buttons move or stay per existing layout; only the
      visualization dies.
- [x] Live round-trip test: (FFI round-trip done; the follow-list step is
      covered — the authored-post step runs as the Go post-module test
      TestPost_FeedFiltersByAuthors and the FFI round trip asserts the
      empty-authored filter instead, same mechanism from two sides) `follow.add` → `follow.list` shows the target →
      `post.feed{authors}` returns a post authored by them → `follow.remove` →
      `follow.list` empty.
      Verified 2026-09-20: the FFI round trip at
      `frontend/test/ffi_roundtrip_test.dart:543` runs add -> list (target
      present) -> authored-feed (empty for a followed-but-silent author) ->
      remove -> list (empty), all through the migrated
      BackendEndpoints.follow* constants; the filter-positive side is
      TestPost_FeedFiltersByAuthors at
      `backend/pkg/v3/modules/post/post_test.go:891`.
- [x] `test/ffi_roundtrip_test.dart` extended accordingly; `network_provider.dart`
      either reduced to what still exists or deleted with its last consumer.

## Comments

**Code review (two forks: spec + standards) — findings and fixes.**
Confirmed-major findings, all fixed before commit:
- Same-second remove diverged table from graph (DELETE `updated_at < ?`
  missed equal timestamps) — the SQL guard is now `<=` with the
  Go-level check unchanged (strictly-older is still the reject line);
  regression test TestFollowRepo_SameSecondReplaceApplies.
- Emptying a list reset Version to 0 (MAX over edge rows collapses when
  the edges are deleted), letting a stale pre-emptying replay resurrect
  removed follows — fixed with a `follow_lists` version-anchor row that
  survives edge deletion; regression test
  TestFollowRepo_EmptyListKeepsVersion.
- Nil-store panic at Provision (seed called f.follow before the
  Validate guard could run): seed is now guarded on `f.follow != nil`
  (module degrades graph-only, like every other storeless module);
  a hard seed read failure is now returned, not swallowed.
- Read-merge-commit race in add/remove/ingest (FFI dispatches per
  request goroutine): a module mutex serializes merge+commit — released
  before the publish, because a synchronous network (FakeNetwork)
  re-delivers our own edition into ingestEdition on the same lock.
- `twitterFeedGet` was `'feed.get'`; the v3 op is `feed` — both the
  friends provider and the main feed were silently erroring into an
  empty list. Constant fixed.
- Reputation tab fabricated a "2.5/5 General" radar after the dead
  trust.get_profile read — replaced with an explicit no-data state;
  reputation_radar_chart.dart deleted with its last consumer.
- publishEdition now uses the module clock (not nostr.Now()) so the
  table version and wire created_at agree.
- Dead authors map in post.feed's author path was actually a missing
  dedup — duplicate pubkeys would double-fetch and double-render; the
  loop now iterates the set.
Minor, also done: npub acceptance test; "friends" wording leftovers in
dm_home_screen; stale Run-method reference in a test comment.

## Comments

- Follow ops publish a kind-3 (NIP-02) replaceable event per edition;
  stale peer editions are rejected by created_at at both the repository
  (Go-level version check before writes — the SQL upsert guard cannot
  block a stale edition from inserting new edges) and graph reconcile.
- `post` subscriptions now ingest untagged kind:1 events (previously
  dropped as "pure waste" — a tag feed could never surface them). With
  the follow feed reading by author, untagged posts are first-class
  feed content, so the drop rule was inverting.
- Known-followers are seeded into the live graph at Provision (not Run —
  workers race the first Handle), so a restarted engine starts with the
  same FollowGraph it shut down with.
- `follow.list` returns `[]` (never JSON null) after the last follow is
  removed — nil-slice marshalling bit the Dart `as List` cast.
- Removed the follow row's fake "verifying/trusted" chip (leftover of
  the fabricated graph data; follow.list returns bare pubkeys).
- Reputation tab (`trust.get_profile`) is dead-by-design: no v3 op
  returns the per-tag radar axes. `rating.trust` is single-tag
  (tag+person -> score), so the radar cannot be fed honestly. The tab
  renders its empty state; the real cut is ticket 26 (trust vocabulary
  cutover) where rating.trust/setTrust get their Dart surface.
- The follow modal asks for an npub and passes it straight through as
  `pubkey`; follow.add/remove now accept both spellings (npub1... is
  decoded to hex, anything else is treated as hex — the same
  accept-both idiom identity.RestoreKey uses for nsec), so the modal
  is correct as labeled.
- `dm_home_screen.dart` cut to followsProvider (merged DM peers +
  followed people, no fabricated "network contacts").
