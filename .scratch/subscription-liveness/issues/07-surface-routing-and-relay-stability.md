# 07: Make surface routing observable and standing topology stable

Type: task
Status: open

## Change

Make per-display legs prove their actual connection path. `SurfaceLegs.Stand` already rides `ConnectionManager.Subscribe`, so retain the single planner→dial route and return/report `Subscription.Relays` plus attempted and failed endpoints. `handleSurfaceStand` currently discards `Stand`'s result/error and can silently succeed with no network leg; remove that behavior in the FFI op and frontend state. Distinguish author-outbox/tag-origin plans from pin/bootstrap fallback.

Add source-scoped surface replan: a profile learning a material new author outbox, a tag learning a material new source, or a referenced note acquiring a better origin can replace only that display leg. Do it make-before-break, carry the display watermark, and do not replay the screen from zero or tear down unrelated surfaces. Ordinary standing-pump replans still leave surface legs alone.

Separate four role-scoped lease classes over the existing physical connection pool, per the parent spec and `docs/subscription_lifecycle.drawio`:

- **Home:** target two independent declared inbox/outbox anchors for publish, coordination, and relevant stable reads. Persistent; only explicit configuration or sustained failure replaces an anchor. Coverage cannot evict Home.
- **Attention:** `SurfaceLegs` owns these live screen leases, with at most four source leases as the initial measured budget and a short navigation grace. Replan only when display intent or its material sources change; make-before-break with cursor transfer.
- **Notice:** opportunistic claimant-hub leases live by claim/presence/ack coverage plus grace, not by post-notice traffic volume. Quiet authors do not expire healthy coverage.
- **Maintenance:** one bounded work unit plus short idle timeout, initially 1–2 concurrent low-priority queries. These leases follow the due content scope to its current best sources; they are replaceable without affecting any other role.

All four roles share sockets through a role/query reference-counted lease manager. Home + Attention on one relay is one connection, not two. A connection closes only after its final role/query lease ends. NIP-11 caps consider requested as well as live subscriptions. An explicit in-flight query lease prevents convergence from disconnecting any direct read midway.

Priority is Home/control > visible Attention > healthy Notice > Maintenance/exploration. Foreground demand may postpone/cancel idle maintenance, never the reverse. A profile's budget bounds simultaneous sources, not the sources visited over its durable archival rounds.

One-shot maintenance/display dial success may update measurements but must not fire standing `replanNetPump`, evict Home, or promote a relay to stable-automatic. Health evidence can inform later decisions within that role; it is never a global topology transition by itself.

Followed authors' remote outboxes remain per-read source information; “stable home” applies to OUR advertised/read/publish anchors, not a requirement to keep every followed author's relay connected forever.

## Acceptance

- Profile/tag/thread surfaces show and use the intended author-outbox/tag/origin relay; no source uses the declared fallback visibly and honestly.
- All-dial-failed and all-subscribe-failed surface stands return errors and show no false live state. Partial success names exactly the accepted relays.
- An outbox discovered after a profile opened adds/replaces only that profile leg, with overlap and cursor preservation; another visible surface and all stable legs remain undisturbed.
- Repeated successful maintenance queries and equivalent ranking recomputes for an hour produce zero stable-pump replans and zero incumbent evictions.
- A materially better eligible plan replaces make-before-break after the hold; sustained failure/congestion escapes sooner; explicit home/pin changes apply immediately.
- One-shot discovery dials do not accumulate stable-automatic advertisements merely because they succeeded three times.
- A relay serving Home + Attention + Notice uses one physical socket with independent role leases; dropping Attention leaves the other roles connected, and releasing the final lease permits close.
- Background pressure postpones/preempts idle Maintenance without dropping Home or Attention; a burst of foreground work cannot starve Maintenance forever once it ends.
- A quiet Notice subscription loses no lease merely for producing no notices; stale/retracted coverage expires after its grace while live coverage renews.
- Closing and immediately reopening a screen during navigation grace reuses its lease without socket/REQ churn; durable profile/watch work survives the final display drop.
