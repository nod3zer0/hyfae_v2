# Notes retrieval — current architecture and simplification analysis

Filed 2026-11-16, for the owner's decision. Scope: how notes get INTO the node (wire → store → feeds), not how they render.

## The two modes the owner named

- **Continuous**: standing gathering from a few selected relays.
- **On-demand**: fetches fired by user action (opening a tab, profile, comments).

## What exists today (inventory)

### Standing wire subscriptions — one pump, three REQs, replanned on every follow/pin/convergence gain

The pump (`cmd/hyfae_ffi` `startEventPump`) stands three subscriptions per replan:

1. **Posts REQ** — kinds [1, 6, reaction] with `Authors = [self] + follows`, watermark'd since-cutoff, on the GraphScoped plan (followed authors' outbox relays via the coverage set-cover + pins; bootstrap seeds at day zero). This is the ONLY standing source of ordinary feed rows. With zero follows it delivers self's posts only.
2. **Discovery REQ** — kind 1, global (no authors), feeding the bounded discovery RING — its notes are stored `discovered=1` and deliberately **excluded from ordinary feeds** ("a stranger's discovery sample is not held activity").
3. **Control-plane REQ** — GraphScoped, kinds = the union of every module subscription. Notably the **post module's own subscription is unfiltered** (`Kinds: [1]`, no authors) — the engine would happily ingest any kind-1 it is handed; the AUTHORS filter lives on the wire REQ, not in the module.

Notable: **no standing REQ is tag-scoped anywhere.** A stranger's tagged post reaches the store only through (a) being a followed author, or (b) the ring, or (c) a one-shot widen query.

### On-demand query paths — one-shot REQs over `conn.Query`

- **Feed widening** (`widenThinTagFeed` / `widenAuthorFeed`): a feed that is empty or staler than 15 minutes fires relay queries — tag feeds consult the atlas relays (top-2 by decayed activity) + monitor/peer-adopted relays + bootstrap fallback; author feeds consult outboxes. The TAG slice re-opens with `widen: true` every build (the autoDispose rebuild); Home's tags request NEVER widens.
- **Profile fetch** (`profile.fetch`): kind-0 backfill for authors the node lacks metadata for — fired by the identity gate when rendering feed rows.
- **Shelf history** (`RequestShelfHistory` + paginate): older pages by author on the profile surface.
- **Search**: local FTS + optional network asks.

### The two-phase want protocol (peer-to-peer, NIP-HR)

`Backfill` (2-minute sweep, gap detection, watermark gap-fill) + `Fulfiller` — broadcast kind-30008 wants (author/tag/replies/content-search shapes), Have id answers, capped verbatim fetch over transports. Recently extended: follow-observed reports close gaps via author wants or (09) negentropy reconciliation. This is the peer mesh complement to relays — strangers-at-scale retrieval that relays alone don't give.

### Maintenance/background (not retrieval proper)

Convergence (coverage set-cover, reconnects), watermark gap detection, canary/self-redelivery, my boot backfill (one-shot 10002+30166+30002), capabilities/negentropy exchange.

## Where the owner's simple model and reality diverge

**The continuous mode is author-shaped only.** The one gap that matters: subscribed TAGS have no standing delivery. Everything else in "continuous" exists and is roughly the few-selected-relays model already (coverage set-cover caps at `BudgetCoverageRelays = 4` + pins + adopted tag relays).

**The on-demand mode is complete but compensating.** Widen-on-open exists precisely because standing delivery doesn't cover tags; it makes tab opens slow (query relay round-trips before the first row) — bug 02. And Home's tag read never widens at all — so with zero follows, Home is empty no matter what tags are subscribed — bug 01.

**The discovery ring is a second, parallel continuous mode** — a global kind-1 sample that feeds no surface except the Discover tab (and people/tag activity observation). It overlaps with what a tags-scoped standing sub would do.

## The simplification the owner hypothesized, made concrete

Standing REQs become: **kinds [1] on the GraphScoped plan (unchanged posts sub) PLUS a tags-scoped REQ (`Kinds: [1], #t: subscribedTags`) on the same plan** — one continuous mode with two shapes, both on the few selected relays, both watermark'd. Strangers' tagged posts land in the store as ordinary rows (module subscription already accepts them), feeds compose from local state instantly, and:

- **Bug 01 fixed at the delivery layer**: Home's tags request finds local rows; unknown-rating rows rank via the existing WoT prior (benefit of the doubt — signal not gate, per doctrine).
- **Bug 02 shrinks**: tab opens read the store first; widening becomes the staleness fallback rather than the primary path on every open.
- The discovery ring could be FOLDED into the same standing set (its global kind-1 sample is the degenerate case of "no tags subscribed"), or kept as-is if the bounded-sample semantics are wanted for Discover.

What this REMOVES or de-emphasizes: widen-on-open as the primary tag path (stays as fallback), the ring as a separate sub (optional), and eventually the special-casing of tag-slice re-entry (`widen: true` on every build).

What it does NOT touch (deliberately): the want protocol (peer mesh, gap-fill, reconciliation — complements relays, not duplicated by them), convergence, watermarks, the on-demand profile/shelf fetches (they ARE the on-demand mode the owner wants).

## Options for the owner

**A. Minimal fix (bugs only, no architecture)**: home's tags request gains widen; providers lose autoDispose (instant re-entry). No new standing sub. Cost: tab opens still do relay round-trips when stale; the "continuous gathering" model stays author-only.

**B. Tags standing sub (the simplification)**: add the `#t`-scoped REQ to the pump; feed tags read local-first; keep widen as staleness fallback; fix provider lifecycle (still needed for bug 02). Cost: a replan trigger on tag subscribe/unsubscribe changes (the pump replans on follows/pins already — same seam), one more REQ per selected relay.

**C. B + fold the discovery ring**: the global kind-1 sample rides the same standing set. Cost: changes Discover's bounded-sample semantics (ring eviction, exclusion from feeds) — needs its own decision.

Recommendation: **B**, with 02's provider-lifecycle fix (keep-alive or last-page cache) regardless of A/B/C. B is the owner's stated model exactly: continuous gathering from few selected relays for both follows and tags, on-demand widening only when the user acts on a stale surface.

---

# UPDATE 2026-11-16 (post-implementation): the current architecture

Option B shipped (tags-scoped standing REQ + boot backfill + capabilities/negentropy). This is how notes retrieval works NOW, re-mapped against the two modes.

## Continuous mode — now two delivery shapes on the same few relays

One pump, up to four REQs per replan, each watermark'd independently, all on the few selected relays (coverage set-cover ≤4 + pins + adopted tag relays, bootstrap at day zero):

1. **Posts REQ** — kinds [1,6,reaction], `Authors = self + follows`. Followed people's live tail.
2. **Tags REQ (new)** — kind [1], `#t: subscribedTags`. Strangers' posts carrying followed tags, as ORDINARY rows. Re-plans on tag follow/unfollow (retention's OnInterestsChanged).
3. **Discovery REQ** — global kind 1 → bounded ring, excluded from feeds.
4. **Control REQ** — the module-kind union, GraphScoped (coordination plane: relay lists, topic signals, verdicts, capabilities, frames...).

Plus the **boot backfill**: one query per seed per boot (10002 + 30166 + 30002, 30d/500) — a fresh node inherits strangers' relay lists, monitor reports and the pooled tag-routing map before any follow exists.

Base-relay compatibility: REQs 1–2 are pure NIP-01 (kinds 1/6 + #t) — they work on ANY relay. REQ 4's custom kinds (2100x/30002/30009...) need custom-kind-accepting relays — the relay map's monitor `k` tags (implemented) now tell the node which of its relays accept them before it publishes. The split is inherent: stock relays carry the content plane, hyfae-capable relays (or hyfae's own EmbeddedRelay) carry the coordination plane.

## On-demand mode — unchanged in shape, demoted in role

- **Feed widening** is now the cold-start/staleness FALLBACK, not the primary path: Home/tags widen only on first open; continuous REQs keep the store fresh afterwards.
- **Profile fetch / shelf history / pagination** — the user-actuated fetches, as the owner's model prescribes.
- **Peer mesh** (wants, Have, capped fetch, negentropy reconciliation, follow-observed gaps) — retrieval beyond what relays carry; complements, not duplicates.

## What is now simpler than before, and what is still more complex than the two-mode model

Simpler: tag content is continuous (was widen-on-open only); Home is local-first (was network-round-trip-gated); a fresh node inherits network knowledge at boot (was weeks of observation).

Still more complex than the two-mode ideal — three candidates, each its own decision:

1. **The discovery ring** — a third continuous REQ whose rows are deliberately excluded from feeds. With the tags REQ delivering strangers' tagged posts directly, the ring's remaining role is the tag-less Discover tab's bounded sample. Option C from the earlier analysis (fold it in, or repoint Discover at the tags REQ's rows) is still open.
2. **Four REQs per relay** — Nostr's filter model forces one sub per distinct filter (authors vs tags vs kinds-union), so the count cannot drop below three without changing what is delivered. The count is bounded and each is watermark'd; consolidation beyond this is a protocol-model change, not a cleanup.
3. **Widen paths** — now fallback-only. They could shrink further (Home could drop its widen entirely once the tags REQ is trusted to deliver within the session), at the cost of the first-open experience on a node whose relays are slow.

## Decision points

- **C (fold or repoint the ring)**: simplifies the standing set to three REQs and makes Discover read continuously-gathered rows; costs the ring's bounded-sample semantics.
- **Home widen removal**: one-line revert of the cold-start fallback once the tags REQ proves itself in the live app.
- **Nothing else**: the two-mode model is now the architecture. The remaining machinery (convergence, watermarks, canary, peer mesh) serves delivery QUALITY, not retrieval shape.
