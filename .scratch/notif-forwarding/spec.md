# Post-notice relay coverage (notification forwarding)

Status: amended 2026-12-02 — owner settled immediate notice resolution and notify-after-ingest; see `.scratch/subscription-liveness/spec.md`

Superseding correction: post notices are delivery hints, never a completeness oracle. Every matching notice immediately resolves its referenced event through direct and/or two-phase content recovery. Notify-only mode is removed rather than preserved. A normal user-facing `notice.post` notification is emitted only after that event passes ordinary module ingestion; an unresolved item exposes pending/degraded health instead. Watched threads additionally keep a durable content-shaped root want independent of this notice optimization. Closing a display drops only its Attention lease, not durable watched-thread/profile work.

## Goal

Fewer standing relay connections per node at equal content coverage: co-followers of an author forward **post notices**, so not every follower needs a standing connection to the author's relay. **Complement role**: Notice leases exist only while forwarder coverage is proven and fresh; direct replay and durable content recovery remain the safety nets. Content is never carried by a notice — on receipt it is automatically resolved from usable origin-relay and peer sources, then ingested before an ordinary notification is shown.

Headline metric: standing-connection reduction at equal notice-delivery ratio (measure and report, no fixed bars). Verified in an interactive hyfsim session.

Terminology: the wire event is a **notice**; the in-app **Notifier** (CONTEXT.md: never delivers anything over the network) is untouched. Subscriptions extend the single existing mechanism (retention interests), never a parallel one (CONTEXT.md: one editable list, not two).

## Decisions (grilling 2026-11-24, rounds 1–6)

| Round | Decision |
|---|---|
| 1 | Designated forwarders; separate notice-trust score; signed presence with TTL; hash-existence audits; want = subscription; content always pulled from origin relay |
| 2 | Complement role; signed claims (kind:30002 signal pattern); K=2 overlapping forwarders; fetch+sampling audits; all three subscription types (person, tag, thread); negotiate→plan→wants→fulfill→replan loop |
| 3 | Two events (presence + claims); wants-as-subs negotiation; replaceable-latest notices; trust as WoT axis with asymmetric evidence; subscriber-local replan; thread = participant claims |
| 4 | Notice carries latest post ID + stamp; accept trust-share auto-propagation; standing notice REQ; acks via new coordination kind (revised round 6); presence lists relays held; headline = connection savings |
| 5 | Coverage integration one level above the greedy (revised round 6); retention table + want projection; trust defaults accepted; full UI pass; measure-and-report acceptance |
| 6 | Exclusion + additive leg (audit-corrected); dedicated subscription-ack kind (owner choice over Have-based); wire event named **post notice** |

## Design

### Event kinds (four new)

1. **Presence** — signed publication, TTL, lists the relays the node currently holds standing connections to. Republished on a cadence; stale after TTL. Consumers cross-check claims against it. Public activity disclosure accepted. **It is the family's single periodic emission** — discovered during ticket 01: per-subject claim republication on a timer would burn any per-sender emission tier for a forwarder serving many subjects, so claims are static while the relationship holds and *borrow their freshness from the claimant's presence* (a claim without a fresh presence edition is stale). One presence per node at the 5-minute cadence = 12/hr, under `EmissionBudgetPresence`=24.
2. **Forwarder claim** — parameterized-replaceable per (signaler, subject). d-tag encodes subject type + id: author pubkey / tag / thread root. Content: "I hold a standing connection serving this subject and will forward its notices". Published when the relationship starts, retracted (`Retracted` edition) when it ends, never republished on a timer. Adoption weighted by the reader's WoT trust in the claimant (the kind:30002 relay-signal pattern), fail-closed when no trust reader is installed. **Demand-driven (ticket 05 refinement)**: "the relationship starts" = the first subscription want for a subject the node can actually serve arrives — a want for a subject the node has no content path for is ignored, so hostile or random wants cannot inflate a claim set, and the claim set stays bounded by real demand.
3. **Post notice** — replaceable-latest per (forwarder, author). Carries: author pubkey, latest post ID, timestamp, kind/tags hint. Bursts collapse into one event; the watermark machinery (kind:30006, 24h refresh) is the completeness net for anything missed between republishes (collapse gaps healed ≤ 24h + propagation; identity-critical kinds faster via canary).
4. **Subscription ack** — dedicated coordination kind (owner choice; markers assert *delivery* and cannot acknowledge a subscription — requester arithmetic treats unbacked marker claims as false, `ParseHave` rejects empty Haves, marker caps count only previously-served requesters). Content: subject served + addressed subscriber; case in `Subscriber.ingest`; own `EmissionBudget*` row. Anti-gaming: an ack without actual forwarding is caught by audits (trust penalty) and by absence of arriving notices (silent renegotiation).

Kind numbers, TTLs, and budget constants: named constants in `budgets.go` per ADR 0048 ("every emission rate is a named constant, never a literal"), with the test that quotes each constant.

### Active subscriptions

> Amended 2026-12-03 (subscription-liveness ticket 04's cutover): notify-only is
> retired as a product mode. Every notice subscription is one resolved-content
> state — the notice is a hint, content resolves on arrival, and the
> notification fires only after the referenced post passed ordinary ingest.
> The `notify_only` column, the `notifyOnly` op field, the plan chip, and the
> `fetchPlan*` copy are gone; `.scratch/subscription-liveness/issues/04-notices-resolve-before-notification.md`
> records the cutover. The scope kinds below stand; the durable `thread-content`
> watch (subscription-liveness ticket 03) joins them as the fourth kind.

- **Local source of truth**: `retention_active_interests` extended with notice scopes — `person-notice`, `exact-tag-notice`, `thread` (new scope kind keyed on thread root ID; `Note.ReplyTo.Root` is the thread key). Same single mechanism CONTEXT.md defines.
- **Wire projection**: persistent wants, `Kinds=[noticeKind]` plus `Authors` / `Tags` / `RefEvents=[rootId]` — existing `WantList.Match()` already expresses all three shapes; no new matching machinery.
- **Want lifecycle carve-out** (audit): open wants are never auto-retracted, so a persistent subscription want survives by design — but it needs a dedicated ledger + cadence in Backfill (the `fillSavedArticleGaps` outstanding-check pattern), published **once per change** (each re-publication burns `EmissionBudgetDiscovery`=10/hr at every responder), and a **Retracted edition on change/unsubscribe** (retraction is the supersede mechanism; relays otherwise answer Haves against stale wants forever).

### Negotiation loop

1. Subscriber's plan decides which subjects to seek coverage for; publishes subscription wants (once per change).
2. Forwarders discover wants via the `requestRelayLists` pattern; keep a local matcher (subject → interested followers).
3. Ack: forwarder emits the subscription-ack kind. Subscriber records coverage evidence; ack timeout → renegotiate with the next claimant ranked by trust × freshness.
4. Subscriber-local replan: claims fresh and ≥2 → subject covered; count drops → converge back. Notifier-loss kicks convergence via the `SetKick` seam; shrink paths re-plan the pump through `replanNetPump` (growth-only `OnConverged` does not fire on trims).

### Covered-set computation (before the greedy)

Pure function of already-ingested state, evaluated at plan build (5-min tick or Kick):

1. Claims and presence events ingest into `NetworkView` (claim index: subject → [(claimant, event timestamp)], mirroring `SetDiscoveredRelaysByTag`).
2. `covered(subject)` = ≥2 claims with age < freshness window ∧ claimant `fn:notifications` trust ≥ 0.6 ∧ presence cross-check (claimant's presence relay set ∩ subject's outbox relays ≠ ∅ — they can only forward what they are connected to see).
3. Coverage leg's author input = follows − covered; the greedy covers only what remains. The notice-REQ leg targets claimants' outbox relays from their NIP-65 lists.

Stale plans self-correct on the next tick/Kick; staleness bounded by TTL.

### Relay plan integration — exclusion + additive leg (audit-corrected)

- `selectByCoverageLocked` is pure marginal-gain greedy over real relays from `relayLists` (no cost function; zero-gain candidates can't win; every selection becomes a dialed endpoint; grow-only composition contract). Virtual candidates cannot live inside it.
- Therefore: **covered authors are excluded from the coverage leg's input** (they stop competing for `BudgetCoverageRelays`=4 slots, freeing slots for uncovered authors), and the **notice REQ is an additive leg** (same shape as the tags leg) in `GetOptimalRelays` and `targetRelaysFor`.
- Trust gates the exclusion; it never enters the set-cover scoring. The `SetCoverageWeight` seam stays unwired for future tuning.

### Budget arithmetic (audit finding)

No aggregate standing-connection ceiling exists: the plan is a union of legs — coverage ≤4, ≤2 per tag leg, pins uncapped, NIP-11 `WithinSubCap` per-relay, rankEndpoints ordering. The "4+3" memory maps to `BudgetCoverageRelays=4` + per-tag legs; the only 3 is `BudgetCapabilityRelays` (announce cap). The notice REQ leg joins this union; it pins its relays via `SubCount > 0` protection (never dropped while the leg rides; temporary/demoted re-tier but never force-disconnect). Claim staleness tears the leg down, after which convergence trims reapply.

### Delivery

- Standing notice-kind REQ from the claim-set (K=2 per subject), held on relays already in the plan (forwarders' outboxes). Consolidation: distant author relays dropped, notice relays mostly already stood.
- Content resolution on demand via the existing store-and-forward path; `GetHistoricalRelays` for origin relay discovery.
- Intake (audit): notices are ordinary events — a module `Subscription{Filter}` routes them; pump reader dedups by event ID across legs; stores are idempotent upserts. `EmissionBudgetSocialSignal`=20/hr per unknown sender fits replaceable-latest (bursts collapse); trusted senders uncapped is the load-bearing property. Blocked-tag gate tombstones at storage — no notice leaks about blocked content.

### Trust

- Axis `fn:notifications` in the WoT engine, written via `ApplyTaggedEvidence`; global trust untouched. Axes are free-form tag strings (precedents: `fn:fact-checking`, `fn:contribution`, `fn:wiki-editing`, `fn:aliasing`); no schema or enum changes.
- Confirmed fake notice → W×5; verified true → R×1 (asymmetric evidence already expressible; per-axis priors/half-life would need a `Config` refactor — out of scope, global 180-day decay reused).
- Claim adoption gate: `ServingTrustLine` (0.6). Below → claims from that node not adopted.
- Writes must go through `ApplyTaggedTrust`/`ApplyTaggedEvidence` so the axis rides kind:8803 shares (accepted: peers inherit co-followers' forwarder verdicts).
- Audit = hash-existence, three triggers converging on one verdict funnel (`applyAudit`, once-per-edition dedup): **arrival** (a referenced post reaching the pump by any pump-delivered path audits every held notice pointing at it — a post arriving signed by someone other than the claimed author is the false-attribution lie, fake immediately; a backfill-fetched post skips pump delivery and is caught by the sweep's local-first resolver), **random sampling** (Bernoulli re-check per sweep at `NoticeAuditSamplingRate`=0.05), and **resolve-on-act** (the `noticetrust.audit` op carries an explicit resolve outcome). Unresolvable past `NoticeAuditTTL` (24h) → fake; inconclusive (resolver error) is never evidence; stale-but-real ≠ lying; claim/presence mismatch → stale claim, ignored, not penalized. The production resolver (`relayHost.ResolvePost`) is three-valued end to end: local store → bounded relay query against the author's outbox → answered-empty = definitive absence, query error = inconclusive.
- Auditor is the subscriber; sampling rate a named constant.

### UI (full pass, aligned with subscriptions-ui spec)

- Tags screen = the durable subscription home (grilling 2026-11-20 settled: state + activity summaries; Home stays aggregate reading view).
- "Subscribe" splits into the labeled effects (inventory / Home contribution / subscription) — one subscription state, labeled "Subscribed" on every surface (the amended plan states above are gone).
- Thread subscription surfaces wherever replies are listed; thread subscriptions are a new backend concept, so a new surface state.
- Design doctrine gates apply: token tiers, WCAG pairs from real token values (`theme_contrast_test.dart`), no raw colors/fontSize (`design_doctrine_guard_test.dart`), screenshot harness review pass (PNGs looked at, not goldens).

### Verification (interactive)

- hyfsim world driven interactively (MCP overseer pattern), scenarios: forwarder churn sweep + adversary sweep (planted fake notifiers; watch trust decay → adoption loss → renegotiation).
- Report: standing-connection count vs baseline at equal notice-delivery ratio; fake-notifier penalty curve.

## Collision audit — resolved outcomes

| Question | Outcome |
|---|---|
| Total connection ceiling | None exists — union of legs with per-leg caps; notice REQ joins as additive leg |
| Virtual candidate in set-cover | Rejected by audit — candidates must be dialable relays; exclusion + leg instead |
| Persistent want survival | Safe: open wants never auto-retracted; needs ledger/cadence carve-out + retraction-on-change + publish-once-per-change |
| Marker as ack | Unusable — asserts delivery, ignored for untracked handles, caps exclude strangers → dedicated ack kind (owner choice) |
| Intake path | Module Subscription filter for notice kind; ack kind needs `Subscriber.ingest` case; `EmissionBudgetSocialSignal` tier |
| Tags REQ coexistence | Coexists — wants ride the coordination plane; pump dedups by event ID across legs |
| Watermark healing | ≤24h refresh + propagation catches collapse gaps; canary faster for identity kinds |
| Convergence pinning | SubCount>0 protects notice legs; temporary/demoted re-tier only; claim staleness tears legs down |

## Open defaults (named constants, tunable, set at implementation)

- Presence TTL 30 min (`PresenceFreshnessWindow`), republish 5 min (`PresenceRepublishCadence` — mirrors relay-list cadences); claim freshness borrows from presence, no separate claim window
- K=2 forwarders per subject
- Random audit sampling rate ~5% (named constant, landing with ticket 02)
- Notice emission tier: `EmissionBudgetSocialSignal` (20/hr unknown-sender)
- Ack-kind budget row magnitude: `EmissionBudgetCoordinationSignal`-class
- Notice REQ leg relay cap: `BudgetNoticeLegRelays` (ticket 06, scale of the coverage budget)
