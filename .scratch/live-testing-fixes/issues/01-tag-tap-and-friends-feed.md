# 01 - Tag taps do nothing on the profile; friends feed renders empty

Status: done (2026-10-11)

Two bugs reported by the user 2026-10-11, both reproduced with a
failing test before the fix.

## 1. "When clicking on tags in the expertise tab on user profile
it does nothing. It should show posts from those tags."

Root cause (frontend wiring, not the filter): the tag chips on the
Reputation tab write `selectedProfileTagProvider` — but that
provider is watched only by `_AuthorPostsSection` on the *Posts*
tab, which is off-screen at the tap. The write landed, the posts
list re-queried on an invisible tab, and the user stayed staring
at the Reputation tab: a wired-looking but behaviorally dead
gesture. The provider chain itself was already correct and tested;
the missing leg was navigation.

Fix (`profile_screen.dart`):
- ProfileScreen is now a ConsumerStatefulWidget owning a
  TabController (a DefaultTabController can't be reached for a
  cross-tab `animateTo`).
- The chip's onTap selects the tag (tap-to-toggle preserved) and,
  when the tap *selected*, calls `onTagSelected` — a callback wired
  `_ExpertiseSection` -> `_ReputationTab` -> ProfileScreen, where
  it is `_tabController.animateTo(0)`. The user lands on the Posts
  tab with the tagged feed and the filter banner already visible.
- The clear path (tapping a selected chip again) deliberately
  stays on the Reputation tab: the Posts tab's own banner owns
  the un-select gesture there.

Pinned by `frontend/test/profile_tag_filter_test.dart`: Reputation
tab -> tap `#myco` chip -> the engine received a tagged
`post.feed` query (`authors: [author], tag: myco`), the banner
shows "posts in #myco", the narrowed post renders on the Posts
tab, and clearing the chip (back on Posts) re-queries untagged.

## 2. "the home feed is empty although I have some friends in
follows. Idk if there are shown only new posts but still its weird
to show just empty page."

Root cause (three stacked gaps, the tag feed had the widen and the
authors path didn't):
- The FFI pump's standing subs carry `since = now - 1 minute`
  (live tail only — older is history the Backfill owns).
- The Backfill's gap detection is anchored at the OLDEST note
  already held: a fresh host that follows people but holds no
  notes from them creates no author gaps, so their history never
  arrives either.
- `handleFeed`'s authors branch had no stale-widen counterpart to
  `widenThinTagFeed`: an empty feed answered empty, forever.

Fix:
- **Widen at the read** (`post.go`): the authors branch now applies
  the tag path's staleness gate — an empty feed or a newest note
  older than the staleness window (or `req.Widen` forcing past it)
  triggers `widenAuthorFeed`: a recent-mode ConnectionManager query
  for the follow set, kinds `post.Kind`, bootstrap fallback on
  (day zero), `maxFeedLimit` cap; fetched events re-parse through
  the same `noteFromEvent` + `notes.Save` the subscribed path uses
  (ingest is bit-identical), `ErrBlockedTag` skipped as user
  verdict, then the feed re-reads from the store. ConsultedRelays
  reports the relays the widen actually touched (via a new
  `ConnectionManager.Plan(filter)` — the endpoints a query would
  dial, without issuing it).
- **Boot warm-up** (`engine.go`): a best-effort goroutine next to
  the relay-list backfill fires one `post.feed` for the follow set
  (limit 1) at boot, so the widen happens before the user first
  opens the feed instead of on their first pull.

Pinned by `TestPost_AuthorsFeedEmptyWidensToNetwork` (an empty
local feed dials the followed author's advertised outbox relay and
serves their remote note, ConsultedRelays honest) and
`TestPost_AuthorsFeedFreshStaysLocal` (a fresh local post dials
nothing).

## Comments
