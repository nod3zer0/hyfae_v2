# 07: Explicit targeted profile/history retrieval beyond the coverage budget

Status: retrieval design approved; assisted-discovery notification scope still being finalized (2026-11-10). Implementation is separate and must not claim these refinements are already verified.

## Additional owner requirement: assisted discovery for common follows

The system should have two complementary retrieval intents:

- **Any Nostr client (reactive or user-selected):** explicit profile/thread/history
  requests use bounded ordinary outbox/target queries even with zero WantList
  support. Returning data does not depend on altruistic fulfiller relays.
- **Hyfae-aware assisted reconciliation:** peer nodes may share compact
  availability/provenance hints across their common-follow graph: which signed
  event ID arrived at which relay, at what time and from which author. This
  lets another client skip redundant candidate-path probes instead of checking
  dozens of relays itself.

The hint is an availability/seen source, not a social recommendation, factual
validation, viewport history or a full queued repost. It should be delivered by a
normal named coordination mechanism with bounded freshness, submission budget,
normalized (author,event,-origin) deduplication, and only **actually observed**
availability. Non-responsive users should not compete to emit the same hints.

The goal is for one peer's successful lookup to become a cheap lead for another,
not for every peer to mirror every event. A hint recipient still fetches and
verifies the original signed content through normal Nostr requests and bounded
fulfillment. A peer-aware discovery must not broadcast every user's entire follow
list or activity profile to all contacts, friends-of-friends or relays.

The main remaining design choice is whether assisted discovery consists of
minimal availability hints (preferred for mobile cost) or whole-event replicas.
When the hint cannot be answered, the independent plain-Nostr query path always
remains mandatory. Return to it without misdescribing silence as confirmed absence
or author nonexistence.


## Owner decisions (round 3)

- **Retry policy:** try diverse candidate sources before any identical retry.
  Apply bounded backoff and an approximately five-minute cooldown per normalized
  target/query shape for identical empty/no-result responses. Fresh handles may not
  bypass deduplication or amplify a root’s memory lessly after root noise.
- **Navigation + refresh:** the display wait may finish, but accepted retrieval may
  continue and contribute signed events. Reader position must never jump when
  metadata or later history arrives.
- **Freshness / migrations:** take the newest valid outbox declaration for future
  reads, retaining previously served origins as fallbacks. Keep valid signed
  history visible as last seen rather than purging it on source conflict/outage.
- **Acceptance evidence:** require an actual loopback WSS experiment with the
  target beyond the default greedy-four coverage plan and no WantList-capable peer.
  The target metadata and first history page must arrive through bounded ordinary
  Nostr requests with explicit outcome distinctions, while source failure is
  distinguishable from unknown author/content, and reader anchor is preserved.


## Owner decisions (round 1)

- **Completion:** profile metadata + a bounded first Shelf/history page, not implicit
  full author-history harvesting.
- **Source order:** actually-served origins first, then author outboxes, then a
  bounded index/discovery fallback as necessary.
- **Work model:** few persistent connections combined with on-demand, short-lived
  targeted lookups. Do not expand the ordinary convergence plan by default to 100
  standing connections. Exact per-mode concurrency still requires an owner decision.
## Owner decisions (round 2)

- **Cadence:** automatic reconciliation is event-driven (startup, follow/outbox
  changes) plus bounded recovery checks, not full-history scans each convergence
  cycle. New-history reads should use incremental contours/watermarks, not redownload.
- **Connection ownership:** a shared bounded connection manager is used by the
  persistent rendezvous and temporary target lookups. A lookup does not by itself
  authorize a second separate subscription fleet or a changed long-term plan.
- **Fallback sources:** after origins and outboxes fail, use a limited metadata /
  index fallback, not an unlimited relay fan-out.
- **Outcomes and cached state:** valid cached content stays visible with an
  explicit last-seen source/freshness state. Offline now is not equivalent to no
  author, no posts, or an empty archive.



This is **not** ticket 06. Ticket 06 is the explicit, consented Find-more-context /
reference pull wave, with bounded SeenOn → outbox targets, request coalescence,
orphan limits, freshness rules and reading-anchor preservation. This note asks a
broader retrieval question that can block **an arbitrarily named profile or
older author history even when no peer speaks WantList**.

## The actual defect

`NetworkView.BudgetCoverageRelays = 4` and a repeated greedy set-cover keep
bounded coverage useful, but cannot cover an arbitrarily fragmented graph. They
are not a global discovery or historical-completeness algorithm.

For a 100-author, 100-outbox case, a four-relay graph budget can cover only a
fragment. Another five-minute reconciliation under identical inputs need not
choose anything different. Selecting up to two additional topic-active relays
per tag still does not guarantee coverage or help when all history is outside
the plan and all queried relays are silent.

A fixed cap is not the root problem. The absence of a target-specific retrieval
contract is. The current `profile.fetch` asks for missing kind-0 metadata with
bootstrap fallback, but still uses generic planning and only returns a count.
It cannot tell the user whether this is:

- no local profile/outbox mapping yet;
- an unreachable selected relay;
- a relay that holds no matching author event;
- incomplete workspace retrieval/history;
- previously seen metadata that is now stale;
- or genuinely unknown author/content.

Those states must not collapse into `fetched: 0`, an empty Shelf, “nothing
found”, or a timeout.

## What Nostr does to address this (primary checks)

### NIP-65 outbox mapping

[NIP-65 • Relay List Metadata](https://nips.nostr.com/65)

- kind **10002** is a replaceable outbox/inbox declaration.
- Clients SHOULD use an author's **write relays** to download that author's work.
- Mentions can instead be served by the addressee's **read relays**.
- A kind:10002 should also be included in publication fan-out.
- The specification recommends keeping lists small (2–4 per category) and
  publishing the declaration to naturally public indexer relays as viable.

Outbox metadata is a routing hint and migration mechanism, not proof that the
full archive is retained or retrievable. A client still has to issue the matching
query against a reachable relay holding the events.

### NIP-19 direct links / relay hints

[NIP-19 • bech32 identifiers](https://nips.nostr.com/19)

`nprofile`, `nevent` and `naddr` can carry optional relay hints for locating a
profile or event. That is another input to targeted retrieval, especially links
an author/application hands directly to a reader. It is not a signed outbox
replacement or a proof of completeness.

### Amethyst source implementation

The current `OutboxRelayLoader.kt` maps authors out of observed kind:10002
information and can also use cached hints or the app's event-finder relay
fallback:

https://github.com/vitorpamplona/amethyst/blob/main/commons/src/commonMain/kotlin/com/vitorpamplona/amethyst/commons/model/topNavFeeds/OutboxRelayLoader.kt

This is a concrete per-author resolution rather than one globally cheap set
limit. Loading write relays is bounded by available addresses/fallbacks, not
restricted to one universal generic social-graph coverage subset. The file also
filters explicitly blocked relay candidates instead of blindly querying all of
them.

Amethyst also distinguishes unknown configuration from an **explicitly empty**
relay list, preventing accidental default lists from overriding a user's choice:

https://github.com/vitorpamplona/amethyst/blob/main/commons/src/commonMain/kotlin/com/vitorpamplona/amethyst/commons/defaults/RelayListDefaults.kt

### Broader client comparison

A Nostrability review across client implementations contrasts greedy set-cover,
NDK priority selection, direct author mapping and multi-phase retrieval. It also
makes an essential distinction: **coverage-optimal is not event-recall-optimal.**

https://github.com/nostrability/outbox/blob/main/analysis/cross-client-comparison.md

The linked analysis articulates what follows from the client examples: generic
background replication plans are often strongly budgeted, but profile/event/
thread lookups can add per-author or hybrid outbox resolution, cached hints,
fallback relay lists and independent health/recall tracking.

Those ideas are not a mandate to adopt matrix factorization, continuously reconnect
to hundreds of relays, or treat every indexed name as a guaranteed current profile.

### Existing Hyfae seams worth keeping

- `profile.fetch` already explicitly requests missing kind-0 metadata and allows
  bootstrap fallback. Correct direction, insufficient route source/outcome detail.
- `post.feed` with one author and `askNetwork` explicitly requests Shelf history,
  preserving author/tag scope and pagination.
- `network.Backfill` ordinary historical queries do not require fulfillment to
  read a relay that already holds the wanted events.
- Want/Have/Fetch remains useful additional recovery, not proof that history is
  complete and not a mandatory dependency for plain Nostr retrieval.
- Existing convergence connects new targets before dropping old ones and avoids
  pruning when the replacement cannot connect. This is not a round-robin archive
  enumeration strategy.
- The ticket-06 owner already chose SeenOn-first bounded reference pulls, explicit
  consent, request coalescence, no automatic refresh-driven repositioning of the
underlying query failures, and pending-content states. Preserve those contracts rather than
reopening them as generic-profile policy.

## The recommended design: target-retrieval overlay (bounded jobs, not swarm)

There should be two different retrieval intents.

### A. Background follow/tag rendezvous

Retain the bounded default policy:

- greedy set-cover for follows and selected topics;
- tag-hint allowances;
- connect-before-disconnect and do not prune on failed replacements;
- periodic replanning plus event-triggered replanning;
- no rotation to every possible relay simply because reconciliation repeats.

It optimizes useful background coverage under a cost budget, not exhaustive
history. That limit is acknowledged rather than hidden.

### B. An explicit targeted-profile / named-history route

When the user selects a **specific** author/event/action:

1. **Cache first.** Read stored profile, posts and the freshest matching
   outbox declaration. Display held content immediately; fetching is not a
   precondition for seeing it.
2. **Resolve candidate relays in a bounded rank order**, with no generic
   coverage-limit veto:
   - direct NIP-19 hints when supplied;
   - the author's declared/freshest outbox relays;
   - previously observed origins that actually served that author;
   - a small optional discovery/index fallback list (pending an owner decision).
3. **Issue ordinary Nostr queries, not broad relays-only mirroring.** Fetch kind
   10002 if needed to learn the outbox, then kind-0 metadata and the explicitly
   requested kind-1 history for the author.
4. **Bound concurrency**, jobs and pages. Use short-lived targeted queries with a
   small in-flight limit (probably 2–4), rather than keeping 100 background
   sockets open. Query another candidate only if the current source fails,
   until the bounded candidate list is exhausted or the requested intent is met.
5. **Report target-specific completion**, including `complete-current-intent`,
   `pending`, `partial`, `no-known-source`, `source-unavailable`, and
   `no-match-at-queried-source`. A no-match here is not global nonexistence.
   A timeout is a retrieval failure, not a signature/identity verdict.
6. **Continue into the explicit Shelf/backfill action** for older history rather
   than treating initial metadata as proof of full-profile completeness. A first
   page of posts is not the whole profile history.

This preserves the ordinary Nostr path in the complete absence of WantList
support. Want/Have/Fetch can later help at the edges, but is never the only way
to get basic NIP-01 metadata, a named author, or explicit older records from an
available outbox.

## The unavoidable boundary

No design can return every historical event if the user/public relays have
deleted them or no record is reachable anywhere. The backend must not turn that
into falsely complete profile results. Reading from a replica can complete a
requested query, but cannot restore a lost original and cannot prove an overall
arbiter of truth. See also the recommended clock: freshness of one declaration
is not freshness of the entire author archive.

### Completed-target scope is crucial

A credible completion claim might be:

> “The current profile metadata and the latest N posts were retrieved when an
> available matching outbox was reachable.”

It must not be:

> “I found and downloaded this person's entire history across the network.”

Unless completion criteria say so explicitly, target-source unreachable, no
matching events, unknown source and malformed/stale metadata are **partial or
failed**, not global absence.

# Grilling round 1 — the four contract-defining choices

## Q1 — What is the retrieval completion promise for an explicit profile open?

1. Latest kind-0 profile and a first bounded Shelf page only (recommended; older
   history stays explicitly paged).
2. Latest profile plus the full author-history scan through all target outboxes.
3. Only metadata, without any history.

Recommended: option 1. Do not claim the author’s whole network history as the
completion contract for a normal profile open. First-page retrieval should use
ordinary outbox/Nostr lookups and should not trigger WantList/AMP receipts.

## Q2 — In what order should lookup sources be tried?

1. NIP-19 hint → freshest outbox → actually served origins → small index fallback.
2. Actually served origins first → declared outboxes → index fallback (closest to
   ticket 06's owner decision).
3. Nearest friend hub first, then any public metadata index regardless of target.
4. Generic set-cover first, with no target-specific overlay.

Recommended: option 2. It retains artifact evidence and the ticket-06 direction;
option 1 is for name/link-driven discovery where no served origin exists. An
index hint is discovery data, not a proof of global existence or freshness.

## Q3 — What is the concurrency/work unit instead of a bigger relay budget?

1. Small concurrent lookup jobs combining author + kind/page + relay, capped at
   2–4 in flight; iterate candidate outboxes and stop on result/deadline.
2. Connect to every candidate outbox at once until all 100 channels finish.
3. Only enlarge the standing convergence budget to 100 but keep the same
   ordinary query intents.

Recommended: option 1. Use pipelined targeted queries rather than a persistent
socket swarm. Startup cost is capped by intent, not hidden in long-lived relays.

## Q4 — Must every profile open have an explicit consent grant?

1. Opening an explicit named profile or explicit history action counts as the
   user’s request, with a new per-identity/session option for the rest.
2. Automatically chase all outboxes of every followed publisher in background at
   all times, even if the user only opened `/` and did not select a target.
3. Only after showing a relay-index disclosure warning before any Nostr lookup.

Recommended: option 1. Explicitly targeted display/history lookups can borrow
existing Shelf-style scoping, but must not turn mere app opening into 100-wide
background harvesting. Want-index retrieval has privacy implications to settle
before turning it on.

# Frontier for the next round (depends on choices above)

5. Should stale-but valid last-seen relay metadata be permitted as an explicit
   fallback, or only live outbox hints? How is freshness recorded and exposed?
6. Can app-default indexer relays be queried for kind 10002/0/3 and unknown
   author posts, and if so how many against a target? What relay hints are
   obtained (no checkbox/hidden network call consent), and how do we record who
   returned what?
7. Should select/dead-failure endpoints ever leave the convergence plan while a
   targeted query attempts reconnection elsewhere? Which low-level events must
   remain strictly connect-before-disconnect?
8. Does opening a profile outbox or viewing one page change home plan or
   manage the entire audience before any additional want? (Recommendation: only
   if metadata genuinely indicates a needed new route, otherwise short query jobs
   must not churn a working standby setup.)
9. How many retries and what deadlines/offline backoff govern named lookups, and
   can navigation cancel them? Ticket 06 already says display waiting/navigation
   does not cancel ingestion. Does that hold for profile requests too?
10. What should per-identity/session retention and freshness semantics be for
    cached profiles, relay lists, `Empty` pages and No Known Source answers?
11. What non-goals/exclusions apply to contradictory migrations? A health hint
    should not hide a fresh valid source or revoke visible cached content.
12. What exact figure/proof/test set is required: >4 coverage relays with a valid
    target on an excluded relay, an outbox migration to a new target, normal
    post/history completion inside a bounded attempt budget, no WantList support,
    concurrent lookup < some cap, and truthful unreachable/absent/no-known-source
    diagnostics? How is the real WSS failure injected and asserted?
13. Does `fetched: 0` remain? (Recommendation: replace it with richer explicit
    result and completion metadata, with all frontend/backend/HYFSIM/API callers
    migrated, not silently reinterpreted as failure.)
14. Which current fetch route should be kept versus removed so there aren't two
    independent profile resolvers? (Must reuse `NetworkView`/index hints and avoid
    a second ad hoc relay-ranking convention or generic “go everywhere” path.)

## Acceptance evidence owed before this is called a solution

1. A named author on the fifth outbox, outside greedy-four's live plan, loads
   kind-0 and first-page history over ordinary Nostr, without WantList support.
2. History is progressively paged through the targeted outbox/hints with no
   `send-everything-everywhere` fan-out and no every-page absolute completion
   claim unless records support it.
3. Blocking a target outbox produces a truthful unavailable/partial report rather
   than `fetched: 0` masquerading as no author.
4. An unknown author with no known source returns `no-known-source`, not a fancier
   “not found”.
5. Replacement relay failure preserves old working connections just like ordinary
   convergence; only a successful replacement enables plan migration.
6. Output demonstrates each emitted query sequence, bounded in-flight work and
   actual partial/full result, plus verified original signatures, amplitude caps,
   and reading-anchor stability.
7. The complete API/schema call-chain is refreshed consistently (no hand-edited
   fake compatibility shim): backend, API docs, frontend models and HYFSIM
   consumers/tests share the same retrieval semantics.

The actual task should be gated on the owner’s answers. I do not yet have approval
to raise budgets, add indexers, change freshness policies, or promise complete
history.
