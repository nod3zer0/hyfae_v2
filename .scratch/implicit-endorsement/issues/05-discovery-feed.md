# 05 - Discovery feed (bounded cold-start sampling)

Status: resolved

Blocked by: (none)

## Problem

Spec Q20/Q21/Q22: cold start with an empty follow graph means nothing to
see and no one to follow. A bounded global discovery sub samples strangers'
kind:1 posts; discovery posts live in the main notes table (flagged) so
existing community/WoT read paths can evaluate them (strangers may already
be rated by friends or friends-of-friends via the global ratings sub).

## Work

Backend:
- Discovery sub: global, kind:1 only, live-tail since (one cycle back,
  same discipline as the other subs), no authors filter. Third REQ in
  startEventPump's fan-in.
- Storage: flag on notes (e.g. `discover` boolean or a source flag) -
  pick the exact column from code; discovery posts are excluded from the
  friends/tag feed queries by default (feeds read non-discovery only).
- Ring trim: keep newest ~150 discovery posts, oldest dropped, no
  protection rules. Runs with the opportunistic retention pass (ticket
  04's timing).
- New op `discovery.feed` (paginated, honors FeedRequest.Limit and the
  same hard ceiling) returning discovery posts enriched with the same
  engagement/rating readouts as ordinary feed posts - this is what makes
  a stranger's post evaluable (Q22).
- apidocgen docs regenerated.

Frontend:
- Dedicated Discovery tab (always available) rendering the paginated
  discovery feed with viewport-computed page size (ticket 06's page-size
  helper, shared).
- Discovery cards carry the community compass readout (existing rating
  read paths work because discovery posts are ordinary notes).
- All feed: when the follow graph is empty (or near-empty), show a
  "discover people" pointer card instead of silence; never silently mix
  strangers into the All feed (Q21).
- Follow action from a discovery card: existing follow flow; backfill
  want handles repopulating their timeline; the discovery flag on their
  previously-sampled posts - decide from code whether following flips
  them into the normal set (recommended: yes, they're now first-class
  followed-author notes) or clears the flag.

## Acceptance

- Test: pump with discovery sub ingests stranger kind:1 as flagged rows;
  ring trim keeps the budget; friends/tag feed queries exclude them.
- Discovery op paginates and honors the ceiling.
- Frontend: Discovery tab renders; empty follow graph shows pointer card
  on All feed.

## Answer

Done, backend + frontend, all suites green.

Backend:
- `discovered INTEGER NOT NULL DEFAULT 0` on notes (schema.sql +
  ensureColumns data-preserving migration). SQL-level exclusion
  (`discovered = 0`) in ListNotesByAuthor, ListNotesByKind, ListNotesByTag,
  ListNotesByAuthorAndTag, CountPostsPerTag — every consumer of the
  ordinary read paths gets exclusion uniformly, and the census counts
  powering the tag rail never see stranger posts.
- Third pump REQ: global kind:1-only live-tail sub (Since one minute
  back), identified in the reader goroutine by `Authors == nil &&
  kinds == [1]` — the author-scoped sub always carries non-nil Authors,
  so the discrimination is exact. Its events bypass DeliverEvent and go
  straight to `discoverySink.ingest`. The shared note-id dedup map means
  a note a module sub saw first is an ordinary note; the ring only ever
  receives the strangers' copy.
- `SaveDiscoveryNote` upsert forces `discovered = 1` on conflict, so a
  re-save can't unflag a ring row. Ring trim runs per-ingest (not on
  retention's timing) via `TrimDiscoveryRing(150)` — the sub's rate is
  low enough that a per-note DELETE with a NOT IN (top-150) subquery is
  cheap, and it keeps the ring bounded without waiting for the next
  retention pass.
- Follow flip: `ClearDiscoveryForAuthor` promoted from the follow
  module's `OnFollowsChanged` in the FFI composition root — following a
  sampled stranger unflags their rows, so their previously-sampled posts
  become first-class followed-author notes (the recommended option,
  decided above). Backfill want then repopulates their timeline.
- `post.discoveryFeed` op: ListDiscoveryNotes → capFeed →
  attachEngagement, so it paginates like every feed (DefaultFeedLimit
  default page, maxFeedLimit ceiling). API.md/BACKEND_API.md/json
  regenerated; ADR 0024's inbound paragraph documents the third REQ.

Frontend:
- Discovery surface is a chip in the feed screen's existing `_TagRail`
  ("Discover", after Friends) rather than a new bottom-nav tab — the
  rail *is* the feed's tab bar, and the slice architecture
  (`_DiscoverySlice extends _FeedSlice`) makes it a first-class peer of
  All/Friends/tags. Satisfies Q21's "dedicated tab, always available".
- `twitterDiscoveryFeedProvider` mirrors the other feed providers
  (viewport page size via setPageSize, degrade-to-empty-not-stuck on
  send failure — a real bug the new test caught: the provider initially
  swallowed the failure and stayed on the spinner).
- Empty All feed shows a `_DiscoverPeopleCard` pointer (travel_explore
  icon) that jumps to the Discovery slice; only on the All slice, so a
  tag or friends empty state doesn't advertise strangers.
- Compass readouts work unchanged: discovery posts come back through
  the same PostWithEngagement shape, and the backend evaluates strangers
  through the ordinary rating read paths (Q22).

Tests: 3 post-module tests (ring rows excluded from ordinary feeds,
limit/ceiling honored, trim keeps newest + follow flip promotes), 1 pump
test (stranger note through a real store lands in the ring, stays out of
the ordinary feed, surfaces via discoveryFeed), 2 frontend provider
tests (query shape + parse, failure degrades not stuck). flutter analyze
clean (pre-existing infos only), full backend + 129 frontend tests
green.

Design decisions worth keeping:
- Ring trim per-ingest instead of on retention timing: simpler, always
  bounded, and the trim query is cheap at the sub's rate.
- Rail chip over bottom-nav tab: see above.
- Promotion (unflag) over deletion on follow: the sampled posts are
  real notes from a now-followed author; deleting them would make the
  backfill want re-fetch what's already local.

## Post-review fixes (self-review pass over the committed change)

Two bugs found by re-reviewing the landed commit:

1. **Followed-author race in the pump readers.** The discovery sub is
   global, so a followed author's (or self's) kind:1 arrives on it as
   well — and all reader goroutines share one dedup map. Whichever
   reader saw the id first owned it: if the discovery reader won, the
   note was stored `discovered = 1` and the authors sub's copy dropped
   as a dup, silently excluding a followed author's post from every
   ordinary feed. Fix: the discovery branch checks the note's author —
   self or a followed author takes the ordinary `DeliverEvent` path
   regardless of which sub delivered it (Save's upsert makes the later
   copy harmless); only strangers' copies reach the ring. Regression:
   `TestStartEventPump_DiscoverySubDropsFollowedAuthorCopy`.

2. **Snapshot leakage.** `repobridge.Source.Snapshot` builds on the
   unfiltered `ListNotes`, so ring rows were (a) advertised to peers by
   `Fulfiller.matchingIDs` — a stranger's sampled post offered as this
   node's content — and (b) treated as held history by
   `Backfill`/`DetectGaps`, plus (c) counted in the retention settings
   readout. Fix: `ListNotes` excludes `discovered = 1` like every other
   ordinary read path; the ring's only exits are `discoveryFeed`, the
   trim, and the follow flip. Regression: the List-exclusion assertion
   in `TestPost_DiscoveryFeedPagesTheRingAndOrdinaryFeedsExcludeIt`.

3. **SaveDiscoveryNote flagging an ordinary row.** A stranger's post
   can already exist as an ordinary row: a followed friend's kind:6
   repost materializes the embedded original through `Save`
   (rating/endorsements.go), and the pump's dedup map never saw that id
   because it entered storage through the engine, not a sub reader.
   The old `ON CONFLICT ... SET discovered = 1` then flagged the
   friend's reposted target, pulling it out of every ordinary feed and
   under the ring trim. Fix: the upsert's DO UPDATE now carries
   `WHERE notes.discovered = 1` — an ordinary row stays ordinary; the
   ring only ever owns rows it created. Regression:
   `TestPost_DiscoverySaveNeverFlagsAnOrdinaryRow`.

Also checked and found safe: `ListNotesByRoot` (thread views) can't
match ring rows — `NoteFromEvent` never sets `ReplyTo`, so a stranger
reply's `root_id` is NULL and the `WHERE root_id = ?` filter excludes
it. And `SaveNote`'s own upsert leaves `discovered` untouched, so a
ring row re-saved through the ordinary path (the follow-flip promotion
followed by backfill re-save) never silently un-flags.
