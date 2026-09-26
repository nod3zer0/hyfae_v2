# 05 - Discovery feed (bounded cold-start sampling)

Status: open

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
