# Subscription liveness and pool coverage

Status: settled — grilling rounds 1–5 completed 2026-12-02; ready for implementation tickets
Context: materialized-pools revision `84885fd3`; ADR 0015, ADR 0054, ADR 0048; `.scratch/notif-forwarding/spec.md`

## Outcome

Delete the implicit assumption that every subscription means “collect the complete peer-world history.” Each plane has an explicit delivery target, recheck ceiling, repair shape, and acceptance oracle.

| Plane | Delivery target | Healthy-network ceiling | Repair shape | Completeness claim |
| --- | --- | --- | --- | --- |
| Followed authors | Per-author representation in the trusted pool | 1 hour per author maintenance turn | Live author pump + local pool-deficit check + bounded scoped relay replay; latest-observed and weekly counts are hints | Enough recent candidates for that author's pool representation, never an archive |
| Pinned tags | Fresh useful material from selected relays | 1 hour per tag | Live tags pump + direct bounded replay on each selected tag relay, latest 100 maximum per bootstrap/page sequence | Results from selected relays; no parity with arbitrary peers |
| Watched threads | All eligible new comments referencing the root from subscription start | 15 minutes per watched root | Latest-100 bootstrap, resumable forward paging, durable content-shaped want + two-phase Have/fetch | Exact eligible root coverage from subscription start, while sources retain/serve the events |
| Post notices | Referenced content fetched and ingested | Immediate resolution on notice arrival; request retries visible | Content ID resolution through direct fetch/want-list; dedup with all other ingestion | A hint only; never a completeness oracle |
| Opened profiles | Everything obtainable for that author from planned relays and peers | Recent page responsive immediately; exhaustive work continues in background | Automatic direct relay pagination plus author content want; resumable across navigation/restart | All content those sources can serve; source exhaustion/errors named, no invented global certainty |
| Saved posts | Custody of the exact immutable event | None | One fetch on save if not held | Saving does not watch its thread |

Wiki is retired and is not a subscription plane.

## Role-scoped relay leases — owner-agreed 2026-12-02

[Draw.io architecture diagram](../../docs/subscription_lifecycle.drawio)

Four logical lease roles share one physical connection pool. They are not four independently managed sockets to the same relay: a relay serving Home and Attention has one socket with reference-counted role/query leases.

| Role | Lifetime and initial measurement budget | Work | Replacement driver |
| --- | --- | --- | --- |
| Home | Persistent; target two independent stable inbox/outbox anchors | Own inbox/outbox, DMs/control, coordination, own relay list | Explicit configuration or sustained failure, never coverage scoring |
| Attention | Visible screen plus short navigation grace; start by measuring at most four source leases | Current Home/profile/tag/thread streams and the foreground side of explicit profile gathering | Screen intent or a material source change; surface-local, make-before-break, cursor-preserving |
| Notice | Claim/presence/ack validity plus grace; retain the existing notice-relay budget initially | Opportunistic post-notice forwarding | Coverage health, not notice traffic volume; quiet authors do not expire a healthy leg |
| Maintenance | One bounded work unit plus short idle timeout; start with 1–2 concurrent queries | Author-pool turns, tag replay, profile pages, Have→fetch, exploration | Freely source-directed replanning only within this role; lowest priority |

Priority is **Home/control > visible Attention > healthy Notice coverage > Maintenance/exploration**. Maintenance can be postponed or preempted while idle to serve a screen; it cannot evict an active surface. Budgets limit sources/concurrency, not archival coverage: a profile gather visits all required sources over successive bounded rounds.

Rendezvous remains source-directed. The I2P analogy governs bounded exploratory lease classes, not blind random relay rotation. A general role/query lease manager counts uses of each physical relay connection, protects in-flight reads, observes NIP-11 subscription limits, and closes an idle connection only after its final lease ends. Durable watched-thread wants, profile progress, per-scope cursors, next-due/health state, and pending delivery/retraction outlive every display lease.

## Settled decisions

1. **Pool coverage supersedes author completeness.** Revision `84885fd3` makes materialized pool coverage the follow-feed goal. Every followed author gets a fair maintenance turn and enough recent candidates for trusted-pool representation. Do not fetch the author's remaining backlog merely because it exists. Exact pool depth/reserved minima belong to `.scratch/materialized-pools/spec.md`, not this scheduler.
2. **Profile entry changes intent.** Opening a profile automatically gathers everything obtainable, without requiring the separate Ask Network tap. Render the first recent page promptly, then continue direct pagination and peer recovery in the background. Existing deep-history limits of 100 items, four pages, or seven days do not bound this explicit operation.
3. **Tags are deliberately non-exhaustive.** Fetch what selected relays serve and maintain each pinned tag's own attempt/success schedule. Do not maintain standing archive wants for every tag and do not claim that arbitrary peer-held tag content is complete. Opportunistic notices may still cause matching items to be resolved.
4. **Watched threads are durable content subscriptions.** A content-shaped `WantList{RefEvents:[rootID], Kinds:[...]}` is authoritative for peer recovery. Cover direct and nested replies, publish under one stable handle, persist reconciliation state, and retract that exact handle on unwatch. A post notice want cannot replace this.
5. **Noticing means fetching.** A received post notice immediately starts resolution of its referenced event. Notify-only is not a product mode: remove its UI/API/storage branching as this cutover lands. A normal in-app notification is emitted only after referenced content has ingested. Before then expose pending/degraded request health, never an ordinary link to an empty post.
6. **Save and watch remain separate.** Saving preserves one immutable post. Watching a thread is an explicit separate action; unsaving does not remove an explicitly created watch.
7. **Bootstrap is bounded, continuation is not lossy.** New scoped subscriptions begin with at most the latest 100 eligible items, or fewer when the follow pool target is met. Forward catch-up must page through backlogs larger than 100 with resumable progress. Latest 100 cannot restart from the latest item each pass and silently skip the middle.
8. **Replay first for scheduled maintenance.** Authors and tags use scoped relay reads, not a fresh want broadcast every two minutes. Threads keep their durable content want. Profile entry deliberately opens both direct and want-list recovery. Existing latest-observed/current-and-previous-ISO-week counts are useful follow hints, not an archive contract.
9. **Bounded adaptive scheduling.** Healthy-network maximum recheck ages are 1 hour for each followed author and pinned tag, 15 minutes per watched root. Activity may cause earlier checks and pressure may pace bursts, but scans remain fair and overdue state visible. At the declared 1,000-follow + 100-tag + 100-thread workload, the average maintenance evaluation rate is approximately 25 scopes/minute.
10. **No gap caused by local bookkeeping.** Persist per-scope start, cursor/progress, last attempt, last successful source response, next due, outstanding handle where applicable, and last error. Restart and eight days offline due outstanding work immediately. An actual network outage is reported as stale/degraded; it is not rewritten into a successful freshness check.
11. **Publication intent is not delivery.** The current in-memory delivery queue can lose a recorded want or retraction at restart. Recording a handle must not permanently suppress another attempt when no relay accepted it. Persist or reconstruct delivery-pending editions and retry the same handle idempotently until accepted or renegotiated. Do not mint duplicates merely because delivery is unconfirmed.
12. **One bounded visit per scope per scheduler pass.** All-day-zero follows, fewer than eight eligible follows, follow-list shrink/growth, and mixed quiet/high-volume authors must terminate each pass without repeats. High local activity cannot crowd another scope out of its maintenance turn. The current `rotateAuthorFreshness` day-zero loop and duplicate-emission cases are defects to remove, not behavior to preserve.
13. **Every ingress path is idempotent.** Live pump, direct replay, Have/fetch, profile gathering, and notice resolution single-flight/dedupe by event and subject as appropriate. Moderation, alias matching, and ordinary module ingest remain authoritative. Unwatch invalidates pending completion and retracts its want after restart as well as while running.
14. **No unified sync protocol.** Keep ADR 0054's per-plane policies. Share storage/dedupe/retry primitives where useful, but do not flatten pool representation, relay sampling, watched-thread coverage, and profile archives into one sync semantic.
15. **Content maintenance is not topology churn.** Our two target Home inbox/outbox anchors are persistent in the standing publish/coordination plan and are never displaced by coverage scoring. Attention, Notice, and Maintenance change only under their own lease rules above: foreground intent/material source changes, coverage validity plus grace, and bounded work completion respectively. Replacements preserving an existing role are make-before-break and lease-aware; a background role never forces Home/Attention churn.
16. **Display routing is real and observable.** `SurfaceLegs` becomes the Attention lease surface over the shared `ConnectionManager.Subscribe` → `Rendezvous.GetOptimalRelays` → concrete dial path: profile author outboxes, topical activity-discovered relays, and referenced-note origins. An empty source plan may use pins/bootstrap, but that is reported as fallback, not proof the correct source was reached. `surfaceStand` must return its accepted-relay set/errors instead of discarding them. Learning a material new source can re-stand only the affected surface, make-before-break with its own cursor; it must not replan other roles or surfaces. Closing a display cancels only its Attention lease after the short navigation grace, never a durable gather/watch.
17. **Incidental reads do not promote or replan other topology roles.** One-shot maintenance/display dials may record health and query outcome, but connection success alone may not promote a relay into Home/stable-automatic, evict an incumbent, or fire `replanNetPump`. Role configuration/intent, sustained source failure/pressure, or a material source change allowed by that role's lease policy drives its transitions. Direct reads hold a temporary query lease so convergence cannot disconnect an in-flight read.

## Acceptance model

The release oracle is consumer-visible local content and per-scope health, not “a want was emitted.” Assertions differ by plane as the table specifies.

### Mandatory scenarios

- **Follows:** all day-zero authors; fewer than eight eligible authors; exactly eight; 1,000 follows with quiet and firehose authors mixed; each author receives a bounded maintenance turn within one hour; no same-pass duplicates or stuck sweep; enough fetched candidates for pool representation; unread backlog intentionally remains unfetched; profile entry then removes that intentional limit.
- **Tags:** 100 pins, accepted alias/case normalization, live subscription miss, selected-relay success/error/legitimate-empty cases, one-hour per-tag maintenance, latest-100 bound, no arbitrary peer corpus assertion, and no fresh aggregate-tag watermark hiding a stale individual tag.
- **Watched threads:** direct and nested comments; more than 100 new comments; live push missed; peer-only comments; duplicate Have/replay/notice arrivals; unwatch with outstanding work; restart before initial want delivery; restart before retraction delivery; eight days offline; every eligible post-subscription comment eventually matches the authoritative serving set.
- **Notices:** immediate resolution is single-flight; content present on origin relay and peer-only; duplicate and collapsed notices; normal user notification only after ingest; failed resolution remains pending/degraded; unwatch before completion produces no normal notification.
- **Profiles:** day-zero profile, more than 100 historical items across several pages/weeks, missing live events, direct relay plus peer-only holes, navigating away and returning, restart and eight days offline, exact union of items the declared serving sources hold, and explicit source-level failures instead of a false “everything” claim.
- **Scheduler:** follow-list and subscription-list changes during a pass, process restart, resume after suspend, relay pressure, capacity below declared workload, and missing production wiring fail visibly rather than silently disabling a plane.

### Scale and measurement

Run the full 1,000-follow + 100-tag + 100-root scenario once as the integrated acceptance gate after focused fast tests. Record per-scope overdue age, attempt/success/error counts, open/pending wants, duplicate suppression, bytes/events fetched, and time to pool representation. Do not convert approximate averages into freshness guarantees by rounding up.

## Contract amendments to land with implementation

- ADR 0054: rename the posts-completeness row to trusted-pool representation and record the tags/threads/profiles rows above. Per-plane bounded maintenance remains; complete author archives are explicitly rejected for ordinary follows.
- ADR 0015: subscribed watched threads retain automatic two-phase backfill; tags are relay-scoped and profiles become exhaustive on entry; remove retired wiki references.
- `.scratch/notif-forwarding/spec.md`: supersede resolve-on-demand/notify-only with immediate resolution and notify-after-ingest. Notices remain optimization hints, not the content-completeness substrate.
- `.scratch/materialized-pools/spec.md`: its read-side “never miss” language means fair presentation of held trusted-pool candidates; the ingest-side stopping rule is per-author representation defined here.
