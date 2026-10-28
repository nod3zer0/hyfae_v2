# 02 - Exclude the author-gap cursor's own second from delivered notes

Type: task
Status: resolved

## Purpose

nostr timestamps are whole seconds, and the backfill's author-gap cursor
travels the wire inclusively (`Filter.Until = oldest`,
`pkg/v3/network/backfill.go:83,507`). A note the author publishes in the
**same second** as the cursor note passes `until` on the wire at any
engine's precision and is delivered and sunk. The follow/unfollow gate
caught exactly this: a post authored in the unfollow's own second rode
alice's author-gap page back to bob after his edge was closed — correct
wire semantics, wrong user-visible outcome ("I unfollowed and still got
her post"). The gate now spaces its post >1 s and the case is reported as
finding RL-S 4; this ticket closes the practical window.

## Approach

`paginate` already computes the strictly-older predicate for cursor
advance (`n.Timestamp.Before(until)`, `backfill.go:519`) — apply the same
predicate to **delivery**: on the author-gap path, sink only notes with
`Timestamp.Before(cursor)`, not merely `<= Until`. One-sided care: the
cursor note itself is already held (fetch/sink dedup covers it), so
strictly-older loses nothing that gap detection asked for.

## Definition of done

- A gate (or extension of `TestRelayFollowUnfollowCutOver`) where the
  post-cut post is authored in the SAME second as bob's oldest held note
  from alice and provably does not reach bob's modules.
- The >1 s spacing comment in the gate updated once the filter makes it
  unnecessary (or kept if still load-bearing for a different shape).
- Finding RL-S 4 marked fixed in `~/hyfsim_runs/relay-scale-status.md`.

## Comments

Implemented. `paginate` now sinks a note only when
`n.Timestamp.Before(gap.Until)` (zero cursor = unbounded pull, unchanged),
reusing the same strictly-older predicate the cursor advance already used.
Cursor note is already held, so no history is lost — only the
indistinguishable same-second tail. Pinned by
`TestBackfill_PaginateHoldsTheCursorSecond`; the relay follow-gate keeps its
>1 s spacing (so it still exercises the wire filter, not the client one),
comment updated to say so. Finding RL-S 4 marked fixed.
