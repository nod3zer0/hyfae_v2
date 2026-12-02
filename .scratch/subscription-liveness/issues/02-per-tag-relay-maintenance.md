# 02: Give every pinned tag its own relay-maintenance schedule

Type: task
Status: open

## Change

Keep the live all-tags pump as the fast path. Add per-tag persistent attempt/success/next-due/error state for the 100-pinned-tag workload and due replay against the tag's selected relays. Recheck every tag within one hour on a healthy network rather than treating the aggregate tags-pump watermark as proof each tag is fresh.

A scheduled tag read is a bounded latest-100 relay operation, not exhaustive peer-world synchronization and not a recurring open want. Respect accepted-tag expansion, normalization, moderation, and existing local ingest. Empty responses are successes only when the selected relay actually answered; relay failures remain errors. Preserve direct scrolling/history reads as separate intent.

Pin/unpin changes reconcile immediately. Restart/resume processes due tags fairly; burst pacing cannot quietly turn into indefinite skip.

## Acceptance

- Two tags sharing a lively aggregate pump watermark still have independent stale/success state.
- Every pinned tag is attempted within one hour; quiet and high-volume tags cannot crowd one another out.
- Selected-relay responses appear through ordinary local ingest, while peer-only arbitrary corpus parity is intentionally not asserted.
- Errors versus empty results, accepted aliases, case normalization, blocked tags, unpin during replay, restart, and resume are covered by focused tests.
- No scheduled tag pass mints open-want handles.
