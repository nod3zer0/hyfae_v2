# Subscription liveness: planes over shared leases

Date: 2026-12-03
Status: accepted

## Context

The subscription planes (follows, tags, watched threads, notice
subscriptions) each grew their own recovery half before the lease model
existed: the freshness rotation re-asks followed authors, the per-tag
maintenance replays selected relays, `RequestReplies` pages a thread's
home, and the notice-subscription want ledger publishes standing wants.
Four cadences, four retry ladders, and no shared statement of who owns a
socket, for how long, or what happens when a one-shot answer arrives
after the listener that asked for it went away. The recurring failure
shape was the same in every plane: an answer that reaches the node after
the listener expired is dropped on the floor, and the request silently
re-issues — or worse, never does, because the durable ledger says the
want is already outstanding.

## Decision

**The plan is disposable; the underlying interests are durable.** A
standing preference (follow, tag, thread watch, notice subscription)
lives in the store and is re-read at every replan or sweep; the wire plan
it produces at any instant is a rebuild, never a registry. This is the
invariant every plane now shares (ADR 0015's backfill, the pump's
per-stand filters, the retention want ledger, and the response lease all
re-read their sources; nothing caches a plan across a change).

**Role-scoped leases over one physical pool.** Home (two declared
anchors, persistent, never evicted by content coverage), Attention
(live screen legs, bounded, navigation grace), Notice (claimant-hub
leases by claim/presence/ack coverage, not by traffic volume), and
Maintenance (bounded concurrent queries, idle timeout) share
`ConnectionManager`'s sockets through reference-counted leases
(`relay_lease.go`). A connection closes only after its final lease ends;
NIP-11 caps count requested as well as live subscriptions; a higher
priority may preempt only idle Maintenance.

**Wants own their response half.** Every coordination request
(kind-30008 want, 21004 fetch, 21009 frame) carries a handle, and the
response broker listens for exactly that handle's coordination replies
plus the requested IDs on the endpoints that actually accepted the
publication — plus the Home anchors, which coordinate even when they did
not accept. Acceptance is never inferred from the plan (`markResponseAccepted`
confirms per relay; a total-dial failure leaves the accepted set empty,
never guessed). One aggregated listener per physical relay multiplexes
every outstanding handle; completing one handle never disturbs the
others; the idle session expires after `WantResponseQuietPeriod`.
Accepted publications are journaled (`request_response_leases`) so a
restart reattaches coverage for the same edition instead of minting a
duplicate handle; a retraction releases the journal rows and the
listener interest unconditionally, even when the retraction edition
itself failed to sign.

**Thread wants ride the thread home.** A `RefEvents`-shaped want (the
durable thread watch, `RequestReplies`) stamps the root's
`note_origins` into the published note's relay hints, so the ask lands
on the hub the replies actually live on, not only the requester's own
audience. A lost hint degrades to the plain audience plan — a routing
optimization, never a correctness dependency.

**Follow evidence carries observation summaries, not just timestamps.**
The kind-30009 report's per-author stamp adds week-keyed per-kind counts
(`"ISOweek|kind"` keyed by the event's own timestamp; at most the
current and previous ISO week retained, anchored at the author's newest
observed event so a backfill cannot wipe fresh weeks). Zero and absent
stay distinct (observed-and-quiet vs. no evidence). The counts are
comparative context for the hub reconciliation batch; the batch's
per-author verdicts (`fresh` / `peer-ahead` / `unsupported` /
`no-evidence` / `failed`) come from the frame exchange itself — count
equality is never accepted as set equality.

**The hub batch bounds itself.** One follow-roster reconciliation pass
opens at most eight child frames over at most four Home-connected capable
co-followers, round-robin; the rest of the roster is next pass's work,
never silently starved. Incapable peers degrade the roster to real
author-shaped plain wants in the same pass.

## Consequences

- A want answered after a restart is not lost: the journal reattaches the
  listener for the same handle, and the answer lands through the ordinary
  ingest the first delivery would have used.
- A quiet thread watch holds no permanent socket: the listener expires on
  the quiet period and the ledger keeps the scope outstanding for the
  next reconcile to re-cover.
- The 30009 report grows by one map per stamp; the 1,000-entry report
  budget (`FollowObservedMaxEntries`) already bounds the payload, and the
  two-week window bounds each stamp's growth.
- The batch's fresh verdicts are cheap evidence with a TTL, not proof:
  the one-hour follow window re-evaluates, and a later profile still runs
  its own exhaustive gather regardless of what the batch concluded.

## References

- `.scratch/subscription-liveness/spec.md` (the parent plan)
- `.scratch/subscription-liveness/issues/08-want-response-lifecycle.md`,
  `09-home-follow-cooperation.md`, `03-durable-watched-threads.md`
  (the three this record consolidates)
- ADR 0015 (the backfill), ADR 0054 (per-plane maintenance policies)
