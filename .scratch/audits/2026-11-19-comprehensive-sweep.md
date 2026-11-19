# Hyfae v2 comprehensive sweep — 2026-11-19

Read-only sweep of the codebase covering security, protocol, performance,
code quality, and UI/UX. Three agent audits + an in-session UI/UX review.
Builds on the 2026-11-18 audits (moderation, protocols, quality-performance)
— findings already reported there are NOT repeated here.

## UI/UX review

Scope: the primary surfaces the user interacts with — the feed screen,
post cards, moderation sheet, settings, notification center, flagger
roster/detail, hidden-content log.

### Scorecard

| Dimension | Weight | Score | Notes |
|---|---|---|---|
| Visual Hierarchy | 20% | 8/10 | Clear focal points; the moderation prompt row and burst badges are visually distinct; the edition grouping collapses duplicates cleanly |
| Consistency | 20% | 8/10 | Token compliance enforced by design_doctrine_guard_test.dart; HyfaeTokens/HyfaeColors/HyfaeText used consistently; minor raw fontSize literals in post card + notification center |
| Accessibility | 20% | 7/10 | WCAG contrast enforced by theme_contrast_test.dart; CopyableErrorText for error display; progressive onboarding empty states; 9 icon sizes below 24px across settings/profile/trust screens (Minor — most inside larger tappable rows, needs manual verification) |
| Usability | 20% | 8/10 | Undo/redo via the existing undo ops; moderation sheet has agree/disagree/retract; the empty states are progressive onboarding (FeedGatheringCard, TagAskCard, InterestPickerCard, DiscoverPeopleCard) |
| Responsiveness | 10% | 7/10 | Mobile-first layout; the notification center renders pubkeys as short fragments rather than resolved names in some rows |
| Performance | 10% | 7/10 | The screen watch deletion (ticket 05) fixed the profile-patch rebuild; the batched tag read (ticket 03) and per-author pushdown (ticket 01) fixed the backend N+1s; the remaining post.go size (~4000 lines) is the build-method complexity driver |

**Overall: 7.5/10** — good, minor polish needed.

### Findings

| # | Severity | Category | Location | Finding | Recommendation | Heuristic |
|---|---|---|---|---|---|---|
| 1 | Minor | A11y | identity_state_section, flagger_widgets, storage_*, rating_source, feed_screen, friend_split_badge | 9 icon sizes below 24px (12-18px) — WCAG 2.5.8 Target Size Minimum | Verify each is inside a larger tappable container; if decorative, mark with Semantics(excludeSemantics: true) | — |
| 2 | Minor | Consistency | twitter_post_card, notification_center | Raw `fontSize: N` literals (12, 9, 10, 13, 11) instead of HyfaeText tokens | Migrate to HyfaeText.caption/body/bodySmall where the size matches | H4 |
| 3 | Minor | Usability | notification_center | Person-flag rows show the raw short pubkey for subject and flagger — the name resolution exists (ProfileScreen navigation) but the primary label is still a key fragment | Watch authorProfileProvider for the subject/flagger pubkeys and show the resolved nickname, falling back to shortPubkey | H6 |
| 4 | Enhancement | Usability | moderation_sheet | The sheet opens with the reason picker but no context about the post being flagged — a preview of the post's first line would help the user confirm they're flagging the right post | Add a collapsed post preview header | H1 |
| 5 | Enhancement | Aesthetics | moderation prompt row | `Icons.help_outline` is a generic icon — a flag/report icon would better communicate the action's severity | Replace with `Icons.flag_outlined` or `Icons.report_problem_outlined` | H8 |

### What is already strong (do not change)

- The progressive onboarding empty states (FeedGatheringCard, TagAskCard,
  InterestPickerCard, DiscoverPeopleCard) are well-designed and documented
- CopyableErrorText is used consistently for error display across surfaces
- The design doctrine guard test enforces token compliance, no emoji,
  no raw colors, no off-scale text — automated accessibility enforcement
- The theme contrast test enforces WCAG ratios
- The moderation prompt row surfaces the dispute count (ticket 09) so the
  viewer votes informed
- The hidden-content log and flagger roster are one-tap-reversible
- Timer cleanup is handled via ref.onDispose in all three Timer providers

## Security + protocol findings

### High

**H1 — The trust oracle is never installed in production: every "trust-gated" peer relay signal accepts strangers**
- `engine.go:2127` (`newNetworkPublisher` builds the one production `netView` and never calls `SetTrustOracle`), `netview.go:1211-1216` (`trusted()` returns true for everyone when `v.trust == nil`), consumers at `netview.go:1223-1243` (`RecordCongestion`), `netview.go:1246-1258` (`RecordMigration`), `verdicts.go:97-117` (`RecordRelayVerdict`).
- Failure: one stranger's congestion notice immediately demotes any relay (a zero `ExpiresAt` is **permanent**) and promotes an attacker-chosen `SuggestedRelay`; two colluding sybil keys reach K=2 and mark relays `wiped-content` or `dead`, firing the healer's churn.
- Fix: wire a WoT-backed `TrustOracle` in `newNetworkPublisher` (the `wotStore` already exists at that composition point), and require a bounded, non-zero expiry on parsed congestion notices.

**H2 — Kind:5 deletion events: unbounded e-tag lists drive O(tags) synchronous DB work in three ungated modules**
- `post.go:3922-3988`, `moderation.go:2350-2358`, `endorsements.go:369-415` — kind 5 rides the global control sub with no emission gate on any of the three handlers.
- Failure: one kind:5 event carrying ~400k e tags costs ~1.2M SQLite queries inside a single synchronous `DeliverEvent`, stalling the subscription leg.
- Fix: cap the e tags honored per deletion event (first 256), put kind:5 behind the coordination-signal emission gate for unknown-trust senders.

**H3 — No application-level event size cap: count-based emission budgets have no byte dimension**
- The only ingest-path size checks are the chunk-manifest caps and feed/read `limit` clamps — nothing bounds `nostr.Event` content/tags. The effective ceiling is go-nostr's 33 MiB websocket read limit.
- Failure: an unknown-trust sender gets 5 wiki revisions/hour, each up to 32 MiB — stored twice → ~320 MiB/hour/sybil key of durable rows.
- Fix: enforce a local maximum event size at the engine ingest seam, bound label value/reason lengths at parse, consider a byte-denominated window alongside each count budget.

### Medium

**M1 — DM ingest has no trust/emission gate**: any non-muted peer writes unbounded `dm_messages` rows + notifications. Fix: apply `EmissionBudgetSocialSignal` to foreign gift-wrap senders.

**M2 — Comment ingest has no trust/emission gate for strangers**: unbounded note rows + one notification per comment. Fix: apply the same unknown-trust emission gate.

**M3 — HTTP media fetch: unbounded download before verification + SSRF-shaped URL control.** Fix: clamp with `http.MaxBytesReader`, validate scheme/host (reject loopback/private CIDRs).

**M4 — Sybil-scale ingest has no aggregate ceiling**: per-key budgets don't bound total unknown-sender volume. Fix: add a node-wide unknown-trust ingest ceiling per window.

**M5 — Relay-list (kind 10002) ingest: no entry cap.** Fix: cap advertised relays per list (64 is generous).

**M6 — Signature verification lives entirely in the library, unasserted at the engine seam.** Fix: verify once in `DeliverEvent`, or add a pump test refusing unsigned events.

### Low / protocol good practices + efficiency

- **L1**: `Subscriber.seen` grows without bound (latent leak)
- **L2**: `QueryRecent` relay queries without `Limit` over-fetch
- **L3**: Gift-wrap REQ has neither `Since` nor `Limit` — first boot pulls the whole history
- **L4**: `parseEvent` JSON payloads unbounded (bounded only by 33 MiB read limit)
- **L5**: Double serialization on the hot ingest path (`NoteFromEvent` re-marshals every event into `Raw`)
- **L6**: Negentropy capability label (`negentropy-v1`) is a custom protocol, not NIP-77 — rename to `hyfae-reconcile-v1`

### Verified clean

- SQL injection: every hand-written query binds parameters; FTS5 input quoted/escaped
- Path traversal: media blob paths require CID decode first
- NIP-44/59 crypto: standard library, no hand-rolled crypto; `From` always stamped from the verified signer
- Authorization on deletions/retractions/aliases: kind:5 handlers all check own-author
- Relay URL canonicalization: repairs/rejects malformed input
- Notification cross-user leak: production sink drops `For != localPubkey`; rows content-id deduped
- go-nostr relay loop verifies event signatures by default

### Suggested fix order

1. H1 (one-line oracle wiring + congestion expiry validation)
2. H2 (e-tag cap + emission gate on kind:5)
3. H3 + M4 (size cap + aggregate unknown-trust ceiling)
4. M1/M2 (extend the emission-gate pattern to DM and comment ingest)
5. M3/M5/M6, then L items

## Performance findings

### High

**H1 — Wake primitive self-deadlocks on wasm (new, from perf-hardening ticket 06)**
- `main_js.go:41-58` + `hyfae_worker.js:157,173`: `enqueueEventJSON` invokes the `onEventsReady` callback **while holding `eventQueueMu`**; the callback calls `hy_poll_event_json` → `drainEvents` → `eventQueueMu.Lock()`. Go mutexes are not re-entrant → same-goroutine re-lock → the wasm tab hangs on the **first event enqueued after boot**.
- Fix: copy the callback ref, unlock before invoking; safer still, defer the wake to the event loop (`js.Global().Call("setTimeout", cb, 0)`).

**H2 — "All"/discovery feeds still do per-note `FeedEffects` (the M8 batch fix missed them)**
- `post.go:2832` (`moderateUntagged`), call sites at :2539 and :3135 — loops `p.effects.FeedEffects(ctx, n.ID)` per note (each a full rehydrate), and on the "All" path it runs **before capFeed** over the unbounded result.
- Fix: route through `p.effectsBatch.FeedEffectsBatch` — the same pattern the tag feeds already use.

**H3 — `tallyLabelsWith` has no early exit for label-less posts**
- `moderation.go:985-999`: when `ListLabels` returns zero rows it still runs `postAuthor`, `postTags`, `followGraph`, and `ListFlagVotesForPost` — ~5+follows queries for the overwhelming majority of unlabelled posts.
- Fix: early-return when `len(rows) == 0`.

**H4 — Follow graph rebuilt per post: 1+follows queries per tally**
- `moderation.go:1470-1505`, called per post from `tallyLabelsWith`. A 30-post page × 150 follows ≈ 4,500 queries; the flagger roster can hit ~150k queries.
- Fix: hoist the graph per batch (extend the `tallyLabelsWith` seam).

**H5 — O(C²) `CoFlagStats` pair queries per row per post (ticket 15 amplification)**
- `moderation.go:1053-1072`: the pair memo is local to one `tallyLabelsWith` call; a 20-flagger ring costs 190 pair queries per post; a ring flagging 100 posts → ~19,000 queries per feed read.
- Fix: memoize pairs per batch, or one grouped prefetch.

**H6 — Frontend runs one full moderation tally per post card**
- `twitter_post_card.dart:447-448` + `post_labels_provider.dart:266-278`: every visible card watches `postLabelsProvider(post.id)` → full `tallyLabels` — 20 tally passes on top of the feed's own `FeedEffectsBatch`; autoDispose re-fetches on scroll.
- Fix: page-level provider issuing one `postLabelsBatch`; keep per-post for the detail sheet.

### Medium

**M1** — `assembleEngagement` issues `RatingsForPost` per rated note (N+1). Fix: batched `RatingsForPosts(ids)`.
**M2** — Tag census counts alias groups with unbounded per-member `ListByTag` scans. Fix: one grouped `COUNT(DISTINCT post_id)`.
**M3** — Author feed multiplies queries by alias-group size; per-author mute lookups. Fix: author + `tag IN` query; load mute set once.
**M4** — Up to five trust-graph rehydrates per feed page (FeedEffectsBatch, loadEngagementBatch, CommunityTagContributors, AttachmentVerdictsForPosts, buildFeed). Fix: request-scoped engine or TTL cache.
**M5** — `Subscriber.seen` grows without bound (every content note ever delivered adds a 64-char id). Fix: cap it.
**M6** — In-memory `tagActivity` maps never pruned. Fix: drop past-horizon entries during flush.

### Low

- **L1**: Note read twice per tally (`postAuthor` + `postTags` each call `notes.Get`). Fix: one Get.
- **L2**: Triple alias-group resolution per feed read. Fix: resolve once.
- **L3**: `handleFriendFlags` unbounded per followed author. Fix: cap.
- **L4**: `labelSuppressionsFor` per post inside FeedEffectsBatch. Fix: batch with json_each.
- **L5**: repobridge `Snapshot` scan (documented, but a counted push-down would remove the scan cost).

### Positive verifications from recent tickets

The following prior-audit items were confirmed fixed and landed: per-author limited reads + Before cursors (notes.sql), embed burst guard + input cap (suggest.go), effect prefs/cw hoisted per batch, postLabelsBatch batch rehydrate exists, dropFrozenAuthors and mediaTagVerdicts batched per page, the screen-level profile-version watch and fixed browser pump both deleted.

### Suggested fix order

H1 (trivial unlock/deferral) → H3+H2 (early exit + seam reroute) → H6 (frontend page-batch) → H4/H5 (batch-scope graph and pair stats) → the Mediums.

## Code quality findings

Baseline health (what came back clean): zero TODO/FIXME/HACK in backend, no commented-out code blocks, no setState-after-await without a mounted guard, every controller/timer/subscription traced to dispose, no Dart import cycles, error strings uniform across modules.

### Medium

**M1 — Dead code: the shelf read path in the frontend is unreferenced**
- `shelf_list.dart:14` + `shelf_provider.dart:14,35`: zero references anywhere. Stranded with them: l10n keys `shelfLoadFailed`/`shelfEmpty`/`shelfEmptyTagged` and `BackendEndpoints.postShelf`.
- Fix: delete both files + the l10n keys + the constant (the backend `post.shelf` op stays — headless surface).

**M2 — `_ResumeObserver` app-resume plumbing copied three times with drift**
- `dm_provider.dart:255` (×2 registration blocks), `notification_provider.dart:200` (comment admits the copy). Drift already started: `with` vs `extends`, catch clauses differ.
- Fix: one shared helper taking `onResumed` + `ref.onDispose`.

**M3 — Doc drift: `shared/engine/README.md` describes notification plumbing that does not exist**
- States a "single notification filter + app-resume observer owned by main.dart"; reality is five per-surface subscriptions + three resume observers (M2's sites). Masks M2.
- Fix: rewrite to describe the real shape.

**M4 — Stacked doc comments on moderation's apply rule**
- `moderation.go:917-920` and `:943-953`: two generations of doc comment stacked on `tallyRow` and `appliesTally` — the first describes the retired `flagThreshold`-on-raw-trust rule and omits the believer gate, contradicting the code. A reader stopping at the first comment believes a lone trusted flagger can still apply a label.
- Fix: delete the stale paragraphs.

### Low

**L1 — `SHA256ToCID` implemented twice with identical logic**
- `media.go:991` and `chunkstore/cid.go:15` — byte-for-byte identical, no shared test. Fix: move to a build-tag-free file, have media import it.

**L2 — Test-only exported surface in the media module**
- `NewSourceFunc` + `SumFixture` exported only for tests. Fix: `SumFixture` to `export_test.go`; `NewSourceFunc` needs a doc line.

**L3 — Layering inversion: shared layer imports the modules layer**
- `person_flag_inbox_provider.dart:5` imports `modules/profile/mutes_provider.dart`. No cycle today, but it is the seam that would turn circular. Fix: move `mutes_provider` to shared/providers/.

**L4 — Vote JSON parsed twice with opposite policies on one ingest path**
- `moderation.go:2413` swallows the parse error (malformed reads as disagree), computes trust delta from the misread value; `applyVote` re-parses and does propagate the error. Net benign, but one chain parses the same JSON twice.
- Fix: parse once at the top, pass the parsed verdict down.

**L5 — The tree's single TODO is a design-intent note, not rot**
- `wiki_edit_screen.dart:23` — the selection-anchored editing direction. Correctly scoped.

### Checked and clean

- Dart dispose/lifecycle: every controller/subscription/observer traced to teardown
- Dead Dart public classes: only ShelfList/shelfProvider (M1)
- Go exported symbols: spot-checked across modules — all referenced
- Convention consistency: backend error prefixes uniform, best-effort discards commented, module registration test-gated


## Addendum — post-rebase status (2026-11-19, relay-resilience merged first)

The relay-resilience branch rebased onto main and resolved (relay tip
`kqzymzuq` = "relay-resilience: rebased onto main + conflict resolutions";
frontend conflicts resolved in BACKEND_API.json, app_en.arb, and the two
conflicted test files; all ffi + understood-languages tests pass).
Findings status after that rebase:

- **Security M5 (relay-list cap): FIXED by relay-resilience** —
  `rendezvous.go ingestRelayList` clips learned routes at
  `maxLearnedRoutesPerPeer` (relays-as-trackers ticket 03).
- **H3, M1, M2, M3, M4, M6**: still open on the merged tree. Note the
  codebase documents M1/M2 as a *deliberately deferred* limitation
  (comment.go: "no trust/volume gate exists yet"), and relay-resilience
  added per-sender intake budgets (`BudgetIntakePerSenderMinute`,
  `BudgetSignalPerSenderMinute`) that bound one sender's coordination
  intake — the aggregate-across-senders ceiling (M4) remains open.
- **Perf H2-H6 + M1-M6**: unchanged — the relay branch did not touch
  moderation.go, post.go, or the repository layer; its Go overlap with
  v2-next is confined to network/{backfill,netview,events}.go.
- **Wiki module removal (owner decision 2026-11-19, engine.go:428)**:
  wiki and community modules are deleted from the engine boot
  unconditionally ("operations are absent, not hidden-only"). The four
  wiki FFI round-trip tests the relay branch dropped were dropped
  intentionally; the merge resolution keeps them out.

## Addendum 2 — implementation status (2026-11-19, sweep-fix batch)

Grilling round 1 settled (see .scratch/sweep-fixes/spec.md). Landed in
v2-next on top of the rebased perf stack:

- **Security tickets 01-06, all implemented and tested**: the 256 KiB
  event size cap at DeliverEvent (+ the 1 KB label field cap), the DM
  ingest gate, the comment ingest gate (both EmissionBudgetSocialSignal,
  per-sender + the new node-wide BudgetAggregateIngest), the HTTP fetch
  hardening (scheme/loopback/private gates + 128 MiB cap, sim-tier
  AllowPrivate opt-out), and DeliverWireEvent (id + signature check) on
  all three production wire seams.
- **Performance tickets 07-11, all implemented and tested**:
  moderateUntagged batched, tallyLabelsWith early exit (labels AND
  votes), the follow graph and CoFlagStats pair memo hoisted per batch
  across five passes, and the frontend card tier reading through a
  coalescing page batch (PostLabelsStore) whose items carry the carrier
  rows and the page-constant kill-switch.
- **Ticket 12**: M1 (batched page ratings) and M4 (one-second TTL engine
  cache in the post module) implemented; M2 (tag census grouped count)
  and M3 (author-feed alias multiplier) deferred with design notes —
  the census count must reproduce ListByTag's mute exclusion, and the
  alias query must preserve ticket 01's per-author cursor contract.
- **Ticket 13 (code quality), all four implemented**: dead shelf code
  deleted, the shared AppResumeObserver extracted, the README
  notification-ownership paragraph rewritten, the retired doc-comment
  blocks deleted.

Remaining open: moderation-ux ticket 04 (interactive evidence
selection), perf-hardening tickets 04/08 (H1 snapshots, boot gate —
now unblocked for scoping against the merged backfill.go).