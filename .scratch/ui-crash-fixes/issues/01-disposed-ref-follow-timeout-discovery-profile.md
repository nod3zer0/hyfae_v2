# 01 - Three user-reported runtime issues (2026-09-28)

Status: done (2026-09-28)

## 1. "Cannot use the Ref ... after it has been disposed" crash

Stack: `TwitterFriendsFeedController._requestInitialFeed` (line 200).
The autoDispose feed controllers fire `unawaited(_request...)` from
`build()`; the fetch outlives the tab being closed (two engine
round-trips, 4s timeouts each), and the first `state =` after the
dispose throws through the unawaited future as an unhandled
async error.

Fix: dm_provider's own guard pattern applied everywhere:
- friends controller: `ref.mounted` checks after each await + a
  `_refreshGeneration` counter (superseded refreshes dropped, so a
  page-size growth mid-flight cannot land a smaller page over it)
- AuthorPostsController: same, `_fetchGeneration`
- discovery controller + its `_onEvent`: `ref.mounted` guard (the
  subscription is cancelled in onDispose, but an event already
  delivered races the dispose)
- tag feed `_onEvent`: same guard

## 2. Follows timing out

`follow.add` blocked on `publishEdition` — a serial publish over the
bootstrap relays with a 10s WSS timeout per relay; on this host the
relays are unreachable (the same root cause ffi_test's three timeouts
had), so a follow took 30s+ while the app's own request timeout is 4s.
The local commit — the authoritative part — had long since landed.

Fix: the edition publish moved off the request path
(`publishEditionAsync`, its own goroutine, fresh context). The local
commit and graph write happen synchronously; `Published` now reports
the enqueue, not the send (wire contract change, documented on
AddResponse/RemoveResponse). A failed send is healed by the next
add/remove or a restart, both of which republish the complete list
(NIP-02's convergence property).

Two follow-on correctness fixes the async publish forced:
- `publishEdition` stamps `created_at` from the commit (passed in),
  never a fresh clock read at send time — a delayed goroutine could
  otherwise stamp an add's edition newer than a later remove's, and
  ingest's timestamp guard could not tell them apart.
- `ingestEdition` skips self's editions entirely: our own publishes
  echo back through the relays we subscribe to, and with the publish
  now async, a delayed echo could land after a *later* local commit
  and roll the graph back to the echoed (older) list within the same
  second. Self's list has exactly one writer now: the commit path.

Tests updated for the async publish (Eventually waits on the wire,
arrival order not assumed since the goroutines race).

## 3. Discovery strangers have empty profiles

User: "when I click on random users on discover I am not seeing their
posts on their shelf even tho they have posts in discover."

Cause: ticket 05 excluded `discovered = 1` rows from *every* read path
including the author-scoped ones (`ListByAuthor`,
`ListByAuthorAndTag`), which back the profile's Posts section and the
shelf. So the one place a sampled stranger's posts could show — the
profile you deliberately opened — was empty.

Fix: the author-scoped reads include discovery rows; the
timeline-style reads (ListNotes/ByKind/ByTag, the repobridge snapshot,
the tag census) keep the exclusion. The Friends tab is unaffected in
practice: discovery only samples strangers, and following one
unflagn their rows wholesale (the follow flip). Test updated —
ticket 05's assertion inverted deliberately, with the reasoning in the
test comment.

## Verification

- backend: full suite green (follow -count=10 for the race)
- frontend: 133 tests green, flutter analyze clean
- libhyfae.so rebuilt and copied (ffi tests against the new library)
