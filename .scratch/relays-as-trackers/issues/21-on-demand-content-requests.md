# 21: wire on-demand want-list requests to real UI actions

Type: task
Status: done
Blocks: 14-standing-requests-ui.md (that ticket's on-demand list has
nothing real to show without this one)

## Context

This is the most important finding of the whole 2026-11-04 design-review
session. Walking through the user's stated worst-case resilience scenario
("all relays delete everything, you still have your copy offline, you
check someone's profile, client asks for newest posts... you open
comments, it starts asking them from other people... that's the
resilience") against the actual code found it **does not happen today**:

- `Backfill.RequestProfile` and `Backfill.RequestReplies`
  (`backend/pkg/v3/network/backfill.go`) — the exact machinery this
  scenario describes — are fully implemented and tested, but have **zero
  production call sites**. Confirmed by repo-wide grep: the only non-test
  reference is a comment in `post.go:1629` noting the reply-tree fetch is
  deliberately left to "the ordinary RequestReplies/wantlist machinery"
  once the root is held — machinery that is never actually invoked outside
  tests.
- Opening a profile calls `profile.fetch`/`profile.get`
  (`modules/profile/profile.go:232,340`) — a direct one-shot `Query` for
  kind-0 metadata only, never `RequestProfile`, never the person's actual
  post history.
- Opening a comment thread calls `comment.list`
  (`modules/comment/comment.go:304`) — **100% local**, `ListByRoot` against
  the local store, zero network activity of any kind.

Today the *only* thing that ever asks the network for missing content is
the 2-minute background sweep (`DetectGaps`) looking for dangling thread
references. Every other fix in this session's batch (canary, bootstrap
fallback, read-rebalancing, wiki backfill) protects content that a user
would need this exact wiring to actually go *ask for* in the first place.
Without it, the resilience story's first and most basic step is missing.

## Decision

- **Conditional ask, not unconditional.** If local data already looks
  up-to-date/complete, don't automatically fire a want-list — no need to
  ask the network every time something is opened. Reuse the same kind of
  signal `DetectGaps`/`widenThinArticle` already use for "is this actually
  incomplete" (dangling references / zero local content), not a new
  heuristic invented from scratch.
- **Explicit "ask network" / "load more" button when genuinely empty.**
  When a user reaches the bottom of what's locally available and nothing
  more loads (a thread with no further replies found, a profile with no
  more posts), surface an explicit button rather than silently
  auto-firing a want-list in the background. This keeps network chatter
  user-initiated for the "is there more" case, rather than automatic.
- **Tapping it fires the request** (`RequestReplies`/`RequestProfile`),
  tracked through the existing on-demand pending state
  (`Backfill.Pending()`'s `OnDemandIDs`/`OnDemandProfiles`,
  `backfill.go:928-968`) — this is the data ticket 14's standing-requests
  screen is already built to display; this ticket is what actually
  populates it from real usage instead of leaving it permanently empty.
- **Notify on completion.** When the requested content arrives, notify the
  user so they can return to it — don't rely on them still being on the
  same screen. Reuse the existing generic notification mechanism
  (`module.Notification`/`module.Notifier`, `module/context.go`,
  `module/module.go:148`) — confirmed reusable with no new plumbing: a
  module calls `ctx.Notify.Notify(ctx, module.Notification{Type: ...})`,
  which gets persistence, dedup, the notification-center list/unread API,
  and the live push event to Flutter for free (the exact pattern wiki's
  `wiki.revised` notification already uses, `wiki.go` `ingestRevision`,
  routed through `cmd/hyfae_ffi/engine.go`'s `sinkNotifier`).
  - One real design nuance, not a blocker: existing notification types are
    content-keyed for dedup (author+dTag, or a payload hash) because
    they're about *other people's actions* reaching a stakeholder. This
    notification is self-targeted and one-shot/request-scoped — include a
    request/session id in the payload so its idempotency hash doesn't
    collide with an unrelated identical-looking future fetch.

## Scope

- `backend/pkg/v3/modules/profile/profile.go`: `handleFetch`/`handleGet` —
  on a cold/thin profile (no posts held, or old enough to count as stale by
  whatever threshold matches the "looks up to date" check above), surface
  that state to the caller distinctly from "this profile has no posts" so
  the frontend can offer the ask-network affordance; wire the actual
  `RequestProfile` call to the explicit button action, not automatically
  on every fetch.
- `backend/pkg/v3/modules/comment/comment.go`: `handleList` — same shape
  for threads: detect "nothing more here" vs. "genuinely no replies exist"
  if those are distinguishable; wire `RequestReplies` to the button action.
- New notification type (e.g. `content.requestReady`) fired from wherever
  the on-demand fetch's completion is observed (`Backfill`'s own
  completion path for `RequestByID`/`RequestProfile`/`RequestReplies`, or
  the module that called it, once the awaited content lands in the local
  store).
- Frontend: the "ask network / load more" button at the bottom of an empty
  profile/thread view; wiring the notification to actually bring the user
  back to the relevant screen on tap.

## Out of scope

- The standing-requests screen itself — that's ticket 14, this ticket just
  gives it real data to show.
- Any change to `DetectGaps`'s own background-sweep behavior.

## Testing

Opening a profile/thread that looks complete does not fire a want-list.
Opening one that's empty/incomplete and tapping "ask network" fires the
request, shows up in `Backfill.Pending()`'s on-demand lists, and — once
satisfied — produces exactly one `content.requestReady` notification
(not a duplicate if the same request completes twice, not confused with an
unrelated separate request for different content).

## Comments

Implemented in full: backend wiring, completion notifications, and frontend
affordances.

**Backend — the trigger wiring:**
- `backend/pkg/v3/network/backfill.go`: `RequestReplies` now takes a
  reply-count baseline at request time (`replyWait{requestedAt, baseline}`,
  `pendingReplies` map); a new `checkRepliesReady` (called from `sweep()`)
  fires the completion notifier once the count rises past that baseline —
  the only place "did this open want actually work" gets decided, since
  `emitWant`'s own doc comment confirms an open want has no satisfied state
  of its own. `RequestProfile` takes an analogous baseline (`countByAuthor`)
  and fires its own notifier only when new author content actually lands,
  never merely because the goroutine finished. A timeout (`PendingTTL`
  elapsing) is pruned silently by `prunePending` in both cases — a
  notification promises something arrived, and a broken promise is worse
  than silence. `Pending()`/`PendingReadout` gained `OnDemandReplies`,
  parallel to the existing `OnDemandIDs`/`OnDemandProfiles` (ticket 14's
  future data source).
- `backend/pkg/v3/modules/relay/relay.go`'s `Host` interface was
  deliberately NOT widened with a `Backfill()` method — that would force
  every existing fake host in every module's tests to grow one. Instead,
  each consuming module (`post`, `comment`) defines its own narrow private
  `backfillHost` interface, the exact opt-in pattern `post.go`'s existing
  `followsHost` already established. `cmd/hyfae_ffi/engine.go`'s `relayHost`
  now satisfies it (`Backfill() *network.Backfill { return netBackfill }`),
  so production wiring needed zero interface changes elsewhere.
- `post.go`: `FeedRequest.AskNetwork` (single-author feeds only — a
  multi-author feed has no one subject for `RequestProfile` to chase) calls
  `Backfill.RequestProfile`; `FeedResponse.Pending` mirrors
  `IsProfilePending`. This is additive to the existing `Widen` one-shot
  relay query (unchanged) — `AskNetwork` is specifically the two-phase
  want-list path that still works when relays hold nothing at all.
- `comment.go`: `ListRequest.AskNetwork` calls `Backfill.RequestReplies`
  (via `resolveRoot`, so a wiki-revision-rooted or merge-request-rooted
  thread gets the right `Kind` on its want, not just plain posts);
  `ListResponse.Pending` mirrors `IsRepliesPending`.

**Backend — completion notifications:**
- A new notification type `content.requestReady`, payload
  `{kind: "profile"|"replies", target: <pubkey|parentID>, requestedAt}`.
  `requestedAt` rides the payload specifically so the dedup hash
  (`module+type+payload-bytes`, `sinkNotifier`'s own rule) never collides
  two different asks for the same target — this notification is
  request-scoped, unlike `wiki.revised`'s content-keyed (author+dTag) shape.
- Wired in `cmd/hyfae_ffi/engine.go` right after `startBackfill`: a second
  `sinkNotifier` value (cheap — it's two fields) is constructed there
  because these two callbacks fire from `Backfill`'s own goroutines/sweep,
  outside any module's `ctx.Notify`.

**Frontend:**
- `twitter_friends_feed_provider.dart` (`AuthorPostsController`): new
  `askNetwork()` method re-fetches with `askNetwork: true`; `TwitterFeedState`
  gained `networkPending` (default false, safe for every other feed that
  never sets it).
- `profile_screen.dart`: an "Ask network" button appears under an empty
  *other* author's profile (never your own — nothing to ask the network for
  about yourself), replaced by a loading line while `networkPending` is true.
- `twitter_post_screen.dart`: the same affordance under an empty thread,
  firing `_fetchPostAndReplies(askNetwork: true)`.
- `notification_center_screen.dart`: a `content.requestReady` row's tap
  target is the thread's post (the `replies` kind reuses the existing
  `String` → `TwitterPostScreen` path exactly like `post.commented` does)
  or a new tiny `_ProfileRequestRef` → `ProfileScreen` (the `profile` kind) —
  `WikiArticleRef`'s sibling, added because a bare pubkey `String` here
  would have collided with the post-id case.
- Four new l10n strings (`profileAskNetwork`/`profileAskingNetwork`,
  `threadAskNetwork`/`threadAskingNetwork`) plus two notification titles
  (`notificationsProfileReady`/`notificationsRepliesReady`) — English only;
  the Czech ARB file doesn't carry a translation for the structurally
  identical recent precedent (`notificationsWikiRevised`) either, so this
  follows existing practice rather than deviating from it.

**Deviation from the ticket's literal scope, noted and justified:** the
ticket named `profile.go`'s `handleFetch`/`handleGet` as the integration
point. Investigation showed that's wrong — those handle kind-0 metadata
(name/avatar) only, never a person's posts. The actual "open a profile,
see their posts" endpoint is `post.go`'s `handleFeed` with `Authors` set to
one pubkey (confirmed by that field's own existing doc comment: "profile-
style surfaces... opt in here"). Wired there instead; `profile.go` was not
touched.

**Verification:** `go build ./...`, `go vet ./...` clean across the whole
backend. `go test -p 1 ./...` clean except `pkg/erddoc`'s two ERD-freshness
tests, confirmed pre-existing (caused by the moderation voter-accuracy
ticket's `flag_votes` table, unrelated to this diff) — also regenerated
`pkg/v3/API.md` and `frontend/BACKEND_API.md`/`.json` (the new wire fields
required it) and fixed two exact-wire-shape round-trip tests in
`pkg/v3/modules/standard` that hardcoded the old JSON without `"pending"`.
New backend tests: 4 in `backfill_test.go` (profile/replies notifier
fire-once-on-new-content, replies-pending-times-out-silently,
`Pending().OnDemandReplies`), 2 in `post_test.go`, 1 in `comment_test.go`.
`flutter analyze` clean (frontend, whole project — only the 4 pre-existing
unrelated lints). `flutter test` on the touched/adjacent suites
(`notification_center_tap_test.dart`, `design_doctrine_guard_test.dart`,
`theme_contrast_test.dart`, `feed_profile_backfill_test.dart`,
`profile_tag_filter_test.dart`, and the rest of the profile/twitter/
notification suites) — all green, 79 tests total across the runs.

2026-11-07 follow-up: the implementation above did not fully deliver its
peer-recovery decision. `RequestReplies` used the root kind instead of
including unified kind-1111 comments, and `RequestProfile` performed only
the relay page walk without emitting a peer want. Both are corrected and
regression-tested in [ticket 24](24-on-demand-peer-want-shapes.md); the
combined focused and affected-package results are recorded there.
