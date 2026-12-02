# 07: Make surface routing observable and standing topology stable

Type: task
Status: open

## Change

Make per-display legs prove their actual connection path. `SurfaceLegs.Stand` already rides `ConnectionManager.Subscribe`, so retain the single planner→dial route and return/report `Subscription.Relays` plus attempted and failed endpoints. `handleSurfaceStand` currently discards `Stand`'s result/error and can silently succeed with no network leg; remove that behavior in the FFI op and frontend state. Distinguish author-outbox/tag-origin plans from pin/bootstrap fallback.

Add source-scoped surface replan: a profile learning a material new author outbox, a tag learning a material new source, or a referenced note acquiring a better origin can replace only that display leg. Do it make-before-break, carry the display watermark, and do not replay the screen from zero or tear down unrelated surfaces. Ordinary standing-pump replans still leave surface legs alone.

Separate stable topology from content-source exploration:

- Preserve our declared inbox/outbox home set as persistent anchors for publish, coordination, and relevant stable reads; convergence/coverage cannot evict these anchors.
- Give automatic non-home targets an incumbent/minimum-residence rule, default one hour, with named test-shrinkable timing. Ranking jitter, one successful query, or a fresh equal-quality candidate cannot evict an incumbent. Explicit pins/list updates and sustained failure/congestion bypass the hold; replacement remains make-before-break and subscription-lease-aware.
- Do not fire standing `replanNetPump` merely because a one-shot maintenance or display query dialed/scored a relay. Health/query evidence can inform a later materially better plan under the hold, not trigger churn by itself. Incidental connections alone cannot promote a relay to stable-automatic.
- Track an explicit in-flight query lease or equivalent protection so convergence cannot disconnect a direct read midway.

Followed authors' remote outboxes remain per-read source information; “stable home” applies to OUR advertised/read/publish anchors, not a requirement to keep every followed author's relay connected forever.

## Acceptance

- Profile/tag/thread surfaces show and use the intended author-outbox/tag/origin relay; no source uses the declared fallback visibly and honestly.
- All-dial-failed and all-subscribe-failed surface stands return errors and show no false live state. Partial success names exactly the accepted relays.
- An outbox discovered after a profile opened adds/replaces only that profile leg, with overlap and cursor preservation; another visible surface and all stable legs remain undisturbed.
- Repeated successful maintenance queries and equivalent ranking recomputes for an hour produce zero stable-pump replans and zero incumbent evictions.
- A materially better eligible plan replaces make-before-break after the hold; sustained failure/congestion escapes sooner; explicit home/pin changes apply immediately.
- One-shot discovery dials do not accumulate stable-automatic advertisements merely because they succeeded three times.
