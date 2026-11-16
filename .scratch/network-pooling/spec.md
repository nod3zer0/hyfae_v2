# Network pooling — sharing and consuming Nostr network knowledge

Status: drafted
Date: 2026-11-15
Research: two read-only investigations (tag-activity atlas + exchange-surface inventory) and a Nostr-ecosystem survey (NIP-66, NIP-11); findings summarized in Background.

## Problem

Each hyfae node builds a high-quality private map of the Nostr network — which relays serve which tags (`tag_activity`, write-behind flushed by the Healer's 1-min tick), which people are active in which tags, per-relay usefulness (`RelayRanker`), liveness, and wiped verdicts — but this map dies with the process (except the durable atlas rows) and is **never shared**. Meanwhile third parties already publish exactly this class of knowledge on Nostr (NIP-66 monitor events) and over HTTP (NIP-11 relay info documents), and hyfae reads neither at runtime.

Consequences today:

- A fresh node cold-starts on `DefaultBootstrapRelays` and pays weeks of observation before its atlas is useful (`subscription_plan.go:21-37` fallback).
- The only tag→relay wire signal (`kind:30002`, topic module) is **manually published** — the automatic atlas never reaches peers.
- Relay capability knowledge (does this relay accept kind 30008/2100x? how many subscriptions per connection? what page limit?) is learned only by failed publishes.
- `Signaler` — the surface named for network negotiation — is an empty stub (`network/signaler.go:49-51`).

The want-list plane (NIP-HR) already solved "how to exchange coordination data safely" — bounded budgets, trust gating, one-hop-only, no re-gossiping. This feature reuses that discipline for network-knowledge exchange. **The binding constraint from the owner: relays must not be DDoSed with data nobody is interested in. Exchange must be want-list-grade safe.**

## Goals

1. Consume third-party network indexing (NIP-66 monitor events, NIP-11 info docs) into `NetworkView`, trust-weighted, additive-only.
2. Pool hyfae nodes' own atlases through the existing kind:30002 mechanism, interest-gated and bounded.
3. Exchange relay verdicts (dead, wiped) as one-hop trust-gated notices.
4. Expose the resulting map in the UI as an interactive Nostr map surface.
5. Every new emission fits the existing anti-spam machinery (emission budgets, cardinality caps, replaceable events, no gossiping).

## Non-goals

- No gossiping / multi-hop forwarding of any network knowledge (the referral rule: no hop counts, `subscriber.go:318-325`).
- No exchange of anti-spam ledgers (emission windows, PeerRanker, netstate counters — local accounting only).
- No exchange of raw latency/RTT measurements (topology-dependent, don't transfer; NIP-66's are consumed only as monitor-vouchsafed claims).
- No relay-server changes; hyfae stays a client.

## Background — research results (documented here)

### What is exchanged today

| Signal | Nature | Receiver action |
|---|---|---|
| kind:10002 NIP-65 list | public replaceable; ingested for everyone, directory data | persisted (`node_relay_lists`) + write-through to view |
| kind:30002 topic→relay | one-hop, WoT-weighted per reader, **manual** | top-2 adoption, additive after local observation |
| kind:21007 referral | point-to-point answer, 3 relays, TTL-clipped | author-hint map, FIFO-bounded |
| kind:21002 congestion / 11002 migration | one-hop, trust-gated, emission-budgeted (3/h) | planning penalty / list rewrite |
| NIP-HR wants/haves/markers/rejects | point-to-point | content discovery |

### What stays local (the gap)

relay-kind `tag_activity` atlas (30-day rows), peer/serve records, `RelayRanker` credit, liveness/sub-count/wiped verdicts, request-history dead-ends, want-track silence costs.

### External sources available

- **NIP-66** (https://nips.nostr.com/66): kind 30166 relay-discovery events by monitors — `d`=relay URL, `rtt-*`, `n` network type, `N` supported NIPs, `R` requirements (`!auth`, `!payment`), **`t` topic tags** (externally-maintained tag→relay map), **`k` accepted kinds**; kind 10166 monitor announcements (frequency, checks). Its own risk-mitigation section prescribes multi-source + WoT filtering — hyfae's doctrine verbatim. Live ecosystem: nostr.watch, BigBrotr, mattn/nip66-reporter.
- **NIP-11** (https://nips.nostr.com/11): HTTP `Accept: application/nostr+json` on the relay URL — `supported_nips`, `limitation.max_subscriptions`, `max_limit`, `auth_required`, `payment_required`, `min_pow_difficulty`. Currently only `cmd/relayprobe` (standalone CLI) reads it; bootstrap findings are hard-coded comments in `network/bootstrap.go`.

### Safety machinery any design must reuse

EmissionLimiter windows (`emission_limiter.go`), per-kind budgets in `budgets.go`, referral ledger/FIFO bounds, have-answer budgets (8/want/relay), delta suppression, jitter, `ServePolicy` rungs, `SeenOn`-only attribution, additive-only plan integration (`relay.go:68-75`, `convergence.go:316-323`), user-disabled relay exclusion.

## Design

### A. Consume third-party indexing (read-only, no new relay load)

**A1. NIP-66 subscription.** One new subscription leg for kinds 30166/10166 on relays already in the connection set (rides the existing coordination-plane standing subscriptions; no new dials, no new relays). Ingest into `NetworkView`:

- relay facts (network type, requirements, supported NIPs) land in a new `RelayFacts` field of `RelayHealth`-adjacent state, keyed by relay ID;
- `t` topic tags fold into the **existing kind:30002 ingestion path** (`modules/topic` `ingestSignal`) as one additional signal source — they get the same WoT-weighted, `maxAdoptedRelays=2`, additive-only, created_at-guarded treatment as peer signals;
- `k` kind tags feed a relay-accepts-coordination-kinds bit used by `GetPublishRelays` to skip relays that reject kinds 30008/2100x.

**Multi-source rule (NIP-66's own mitigation):** a relay fact from a single monitor never changes a plan by itself; adoption requires agreement of ≥2 independent monitors or ≥1 monitor whose pubkey the reader trusts at the WoT `minTrust` threshold (the `TrustOracle` seam). A monitor's own 10166 announcement does not count as agreement.

**A2. NIP-11 fetch on dial.** One HTTP GET per relay, only when the relay enters the connection set (dial success), cached in `RelayHealth` with a 7-day TTL and exponential backoff on failure. Never fetched speculatively for relays not in a plan. Consumed fields: `limitation.max_subscriptions` (bounds subscription fan-out per relay in `ConnectionManager`), `max_limit` (page caps for `paginate`/`widenThinTagFeed`), `auth_required`/`payment_required` (skip in publish plans, surface in map UI).

### B. Interest-gated atlas pooling (the hyfae-native exchange)

The relay-kind atlas's per-tag top-`BudgetTagRelays` (2) relays publish as **kind:30002 param-replaceable editions** — the mechanism already exists (`modules/topic` `publishEdition`); what changes is that the node's own atlas becomes a signal source, with the following gates so no relay ever receives data nobody wants:

| Gate | Rule | Precedent |
|---|---|---|
| Interest gate | Only tags the node has *publicly engaged with* (posted, quoted, or held a standing Subscription for ≥ N days) ever get an auto-edition. The atlas never bulk-publishes. | posting tagged content already discloses the same interest |
| Cardinality cap | ≤ `maxAutoSignaledTags` (10) concurrent auto-editions; eviction = least recently observed | `maxAdoptedRelays=2`, referral ledger bounds |
| Payload cap | ≤ 2 relay hints per tag (matches `BudgetTagRelays` / `BudgetReferralsPerWant=3`) | budgets.go |
| Cadence | One edition per tag per 24 h, and only when the top-2 set actually changed (content-hash comparison); unchanged editions are not re-published | 10002 reconcile cadence, watermark per-week shape |
| Replaceable | d=tag param-replaceable: one live edition per tag on the relay — the stored set cannot grow with time | 30002/30006/10002 all replaceable |
| Receiver side | unchanged: WoT-weighted, additive-only, adoption cap 2, user-disabled exclusion | `topic.go:430-500` |

**Privacy note:** publishing "tag X lives on relay Y" reveals reading interest in X. The interest gate restricts this to tags already publicly disclosed through posting/subscribing; a "quiet mode" (opt-out in settings) suppresses auto-editions entirely. Recorded as a ticket decision.

### C. Verdict exchange (dead / wiped notices)

One new ephemeral coordination kind (`RelayVerdict`, family of 21002 congestion): payload `{relayID, verdict: dead|wiped-content|wiped-identity, since}`, one-hop, trust-gated by the existing `TrustOracle` seam, emission-budgeted (3/h, the coordination-signal budget), TTL 30 days. A verdict only applies to the sender's own observation scope and is applied by receivers only after **K=2 independent senders** agree (the NIP-66 "median over monitors" rule); a single hit clears it (canary discipline). Wiped verdicts never mark a relay globally unusable — they only deprioritize it in *publish* plans (retention quality), never remove read coverage (a relay that lost one author's content may hold others').

### D. Network map UI

New destination in the existing navigation menu sheet: **"Network map"** — an interactive, local-truth view of everything `NetworkView` + atlas + new facts (A1/A2) hold.

Data: one new readout op (`network.map`) aggregating: known relays (ID, transport addresses, liveness state, sub-count, latency class, wiped/congested verdicts, NIP-11 facts), per-tag atlas top relays + observation counts, adopted (30002/NIP-66) vs locally-observed distinction, RelayRanker readout, connection state. All reads, no new emissions.

Layout and behavior (design-doctrine compliant — tokens only, no raw colors, `Semantics` labels, ≥48dp targets, ARB i18n):

- Force-directed graph on a `CustomPainter`: own node fixed center-left, relay nodes sized by observation mass, **state carried by token color + shape** (alive `--success`, congested `--warning`, wiped/dead `--error`, unknown `--muted`; congested nodes also render smaller — two signals, not color alone).
- Edges: own connections (solid, accent), trust-weighted signal sources (weighted opacity from WoT score).
- Filter rail: the existing tag-chip rail pattern — filter to one tag shows only that tag's atlas relays and their observation counts.
- Tap relay → bottom sheet (the scroll-controlled 0.8 pattern): liveness, latency class, sub-count, NIP-11 facts (supported NIPs, limitations), wiped/congested verdicts with scope framing, your own content there (publish targets), contribution readout.
- Header copy is honest about scope: "what this node knows" (the ui-ux-principles rule — UI must not lie about behavior; local truth, never a global claim).

## Safety analysis (the want-list-grade constraint)

Emission surface added by this feature:

| Emission | Volume bound | Why a relay can't be flooded |
|---|---|---|
| A1 NIP-66 subscription | 0 new events | read-only leg on already-connected relays |
| A2 NIP-11 GET | 1 request / relay / 7 days | only on dial, backoff, no speculative fetch |
| B auto-30002 editions | ≤ 10 tags × 1 replaceable event / 24 h | replaceable (no growth), interest-gated, change-gated |
| C verdict notices | ≤ 3 / h, ephemeral, TTL | same budget as congestion notices |
| UI map | 0 | pure local readout |

Worst case per relay per day from one hyfae node: 10 replaceable events + ≤72 verdict notices (budget-capped; honest traffic far under) + one HTTP GET. For comparison, the existing want-list sweep already emits on a 2-minute cadence. The "data nobody is interested in" risk is killed at the source: interest gate (B), multi-source adoption (A1/C — uninteresting data doesn't change plans), and replaceable storage (no accumulation).

## Tickets

- `issues/01-nip11-relay-facts.md` — A2 fetcher + RelayHealth facts
- `issues/02-nip66-monitors.md` — A1 subscription + adoption rules
- `issues/03-auto-topic-signals.md` — B interest-gated auto-editions
- `issues/04-relay-verdicts.md` — C verdict notices
- `issues/05-map-readout-op.md` — D backend readout
- `issues/06-network-map-ui.md` — D Flutter surface + screenshot artifact
- `issues/07-atlas-recency-decay.md` — decayed relay-atlas ranking (prerequisite for pooled-signal quality)
- `issues/08-follow-observed-timestamps.md` — per-follow latest-observed stamps, exchangeable for instant gap detection (observer-side complement to the watermark)
- `issues/09-negentropy-wantlists.md` — NIP-77 set reconciliation for phase-A discovery (O-difference Have answers; composes with 08's who-then-what)
- `issues/10-capabilities-publish.md` — kind-11004 person-document, the universal planner gate (09's dependency; the fourth person-document)
- `issues/11-boot-network-backfill.md` — one-shot boot query on the seeds for 10002+30166: the day-zero half of relay convergence (open: awaiting go/no-go)

## Open questions

1. Auto-30002 default on or opt-in (privacy tradeoff in B) — ticket 03 decision.
2. Should `k`-tag knowledge (relay accepts coordination kinds) also skip relays in *read* plans, or publish-only? Publish-only is the conservative first cut.
3. Map layout: force-directed vs radial-by-tag — prototype in ticket 06.
