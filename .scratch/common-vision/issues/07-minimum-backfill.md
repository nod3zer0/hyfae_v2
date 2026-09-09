# Minimum backfill for a working wiki

Type: grilling
Status: resolved

## Question

Backfill is essential, not optional: without it the wiki does not work on a Nostr-like system, because no single relay retains full history.

Decide the minimum:

- **Which protocol.** The live want-list form (kinds 21000/21001 in `pkg/rendezvous/wantlist.go`) or v3's two-phase discovery/fetch (21000 discovery, 21003 have, 21004 fetch, 21001 marker, 21005 reject)?
- **Kind collision.** The two trees give kind `21001` different meanings — `KindWantRefsResponse` live versus `KindFulfillmentMarker` in v3. Whichever protocol wins must settle this explicitly.
- **How much anti-amplification** is warranted at 10-friend scale, given layers 2–4 are already out of scope.
- **What the wiki specifically needs backfilled**: article revision history, merge requests, endorsements — all of it, or a subset?

Outcome revisits ADRs 0013 (no requester-named destination) and 0014 (two-phase split).

## Answer

### Scope: convergence-set only, not the internet at large

Backfill recovers content from relays and peers already in your convergence set (friends, bootstrap relays) — not arbitrary strangers' relays. At 10 friends staying connected to a small, converged relay set, there is no realistic scenario where content survives only on a relay none of you has ever touched. This removes the need for NIP-HR's full anti-amplification design (budgets, transport tiers, `SeenOn`-only delivery) — none of it defends against a threat that exists at this scale.

### Protocol: pre-settled by the migration route, not an open choice

[Migration route](01-migration-route.md) already decided `pkg/rendezvous` is not ported — `pkg/v3/network` replaces it entirely. v3 already implements the two-phase discovery/fetch protocol with real, automatic gap-detection (`DetectGaps`: dangling-ref scan + per-author oldest-cursor scan). So "which protocol" resolves to whichever kinds ship with the surviving tree, which is v3's. The kind-`21001` collision (`KindWantRefsResponse` live vs. `KindFulfillmentMarker` in v3) is resolved for free, since only one tree ships.

### A structural finding that raises the stakes: wiki's kind choice actively destroys history

Wiki articles are kind `30818`, in Nostr's parameterized-replaceable range. Confirmed against real relay behavior (`eventstore/slicestore`'s `ReplaceEvent`): a relay deletes the previous revision **the instant** a new one is published for the same `(kind, pubkey, d-tag)`. A fork pointing at a superseded base revision points at bytes that no longer exist on any relay — this is not a retention-tuning problem, it is guaranteed by the protocol. The only place the old revision survives is a peer's local store, if they happened to be online when it was current. This makes backfill not a convenience but **the only possible recovery path for wiki history** as currently designed — confirming, precisely, the concern that motivated this ticket.

**Resolved: wiki revisions move to a non-replaceable kind.** A fresh, immutable event per revision, with the d-tag/author-coordinate carried as an ordinary reference rather than the NIP-33 identity. "Current head" becomes a query over retained revisions, not something the protocol enforces by deleting the rest. This does not eliminate the need for backfill — a relay can still prune old events for other reasons, and peers still need to recover what they missed — but it removes the *guaranteed, immediate* deletion NIP-33 forces today. **This is ADR-worthy**: hard to reverse once articles exist on the wire under the old kind, surprising (most readers would assume "current head" means "the one relays kept," not "the one relays were forced to keep by deleting the rest"), and a genuine trade-off against NIP-33's addressable-event convenience.

**Consequence for the fulfiller**: regardless of kind choice, the responder side must gain the ability to serve a specific historical wiki revision by event id — today's fulfiller only serves current heads or `post`-table rows, never `wiki_article`. This is a concrete substrate requirement, not a design question.

### Automatic vs. triggered: split by whether the content is subscribed

Not a single answer — the two cases genuinely differ:

- **Subscribed content** (forked articles, subscribed articles/threads, subscribed tags) gets **automatic** background backfill. The user has already declared standing interest; gaps should fill without action.
- **Cold browsing** (a random profile, a new article, an unopened comment section) gets **on-demand, triggered** backfill on open — matching today's existing UI-triggered pattern (thread-open, profile-scroll, tag-search), now extended to wiki, which has none of it today. Paired with a specific UX requirement: a visible "still loading — will notify when more is found" state, with results surfaced later via notification if they arrive after the user has moved on, rather than a silent or blocking fetch.

### Also recorded

- Wiki's live subscription today has no `Since`/`Limit` filter and no retry — it relies purely on catching things live. This is superseded by the above, not layered under it.
- v3's `DetectGaps` + two-phase protocol is the adopted substrate, not "inspiration to harvest" — the earlier framing (harvest ideas from a tree not being adopted) was imprecise; per the migration route, this *is* the tree being adopted for networking.
