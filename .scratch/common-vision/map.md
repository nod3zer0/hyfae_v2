# Common Vision

Label: `wayfinder:map`

## Destination

A root `VISION.md` plus a replacement ADR set that state, without contradiction, what Hyfae is and what it takes to bring `pkg/v3` from unwired rewrite to the **least-viable product** — WoT, tag-based social network, wiki, rendezvous, P2P — reconnected to the Flutter frontend and usable by ~10 friends on mobile and desktop.

Decisions only. No implementation, no migration.

## Notes

**Domain.** Hyfae is a decentralized social network on Nostr: a Go backend (thin FFI + HTTP frontends over `pkg/engine`) and a Flutter app.

**The thesis (settled).**

- *Why*: debate-rot — conclusions never persist, so the same argument is re-fought forever with no memory of the last one.
- *What*: a tag-based social network where **every tag is a global topic-community moderated by per-tag distributed WoT**, not by admins. Users post, comment on any object, and escalate durable conclusions into a federated wiki.
- WoT filters and ranks; it never gates escalation between surfaces.
- WoT is **strictly per-tag**, two axes, LessWrong-style: **agree/disagree** and **quality**.
- Refinement is not a third surface — it is comments-on-any-object.

**Two trees.** `pkg/v3` (network, wot, social, repository) is a deliberate bottom-up backend rewrite, currently imported by nothing. The live tree (`pkg/engine` + `pkg/router` + 16 modules) has the working feature surface but an unusable backend: rendezvous never converged, WoT could not compute anything, and multi-relay / CID / Yggdrasil handling was broken. v3 is therefore **on the critical path** — the user-test workflow cannot run on the live tree as-is.

**Skills.** Every session calls `grilling` and `domain-modeling`. The dev steers every decision: no ticket resolves AFK except pure fact-finding (`research`).

**Standing preferences.**

- ADRs `0001`–`0019` were all written 2026-09-09 and may be freely rewritten, renumbered, or deleted.
- `docs/product-vision.md` leads with a three-surface model that is now wrong; it needs rewriting around comments-as-refinement.
- Deadline is soft: roughly one month to a testable build, and postponable.

## Decisions so far

<!-- one line per resolved ticket: name, link, one-line gist -->

- [Prior art: topic communities and topic-scoped relay discovery on Nostr](issues/05-prior-art-topic-communities.md): tags-as-places already exists (NIP-73 `I`-tag + NIP-22 root, no new kind) and NIP-32 `L:"#t"` gives signed topic labels; only **topic→relay discovery** and **`rank(pubkey, topic)`** must be invented — avoid NIP-29, reject NIP-72's owned `kind:34550` but adapt its `kind:4550` approval to WoT aggregation.
- [Comments as the refinement mechanism](issues/04-comments-as-refinement.md): refinement is commenting, **no structure required at write time** — structure lives in escalation (a pre-filled wiki draft with free human synthesis), not the comment schema. Correction mid-session: there are **three** parallel reply mechanisms, not two; resolved to **unify on `pkg/comment`** everywhere (including today's twitter replies) and extend `post_tag`/`RecordPostRating` to reach comments, since only the twitter-style path currently participates in tagging/WoT. Supersedes ADR 0015 — there is no third surface.
- [What a tag is, globally](issues/03-what-is-a-tag.md): the live tag system **cannot store tags outside a 7-word seeded vocabulary** (every other insert fails a foreign key, silently). Design going forward: **flat**, not hierarchical — relatedness comes from co-occurrence; a tag is both a filter and a place, using `t` tags for membership and NIP-73 `I`-tags only when referencing a tag as an object; near-duplicates handled by **social aliasing**, same shape as tag-repair; WoT-moderation for the LVP is ranking + collapsing + tag-repair, with flagging split out; wiki articles are tagged like any content, with the article title/slug — not a tag — as identity.
- [The WoT model: axes, derivation, hierarchy, backends](issues/02-wot-model.md): ratings attach to **content**, per-tag person-trust is a **derived aggregate** with a manual override; two axes (agree/disagree signed, quality unsigned) run as **one engine instance each**; a multi-tag post credits **all** its tags, corrected socially via tag-repair rather than mechanically; scores must be **normalized** so they compare across users. Propagation and hierarchy deliberately deferred.
- [Minimum rendezvous: relay convergence and gossip](issues/06-minimum-rendezvous.md): real working discovery is required for the LVP — a shared fixed relay list was explicitly rejected as failing to demonstrate the product's resilience. Kept as-is: the greedy set-cover relay selector (`selector.go`/`SelectByCoverage`) is real, already wired in production, and drives active dynamic switching to better-coverage relays as a client learns about friends — the actual differentiator vs. other Nostr clients. Fixed: a hardcoded bootstrap seed (day-zero ignition only; `relay.bootstrap` is currently a no-op stub) plus **`kind:30002` WoT-aggregated relay-set signaling** (confirmed free) as the one new mechanic — social "I find this relay useful for this tag" signals, filtered through WoT, same pattern as tag-repair/aliasing. Tag content discovery reuses plain NIP-12 `#t` queries against any relay — no new protocol. Friend-to-friend relay-map exchange (vs. reading back off public relays) is named as real future work, deferred now. Direct P2P friend-reachability (Yggdrasil) is explicitly [P2P layer scope](issues/09-p2p-scope.md)'s question, not this one.
- [Prior art: distributed trust propagation algorithms](issues/14-trust-propagation-prior-art.md): anonymity and loop-safety are **not reconcilable** — aggregates are invertible even at n≈10, so the framing was wrong from the start. Damping is the only mechanism of the three considered that is a proven theorem. Recommended: damped weighted-**average** (not sum) propagation, seeded at the observer, 2 hops, **quality axis only** — agreement (signed) must take one hop and never iterate, since signed propagation can make a user distrust himself through a cycle. This falsifies ADR 0016's assumption that both axes share one algorithm.
- [Minimum backfill for a working wiki](issues/07-minimum-backfill.md): scoped to your convergence set, not the open internet — removes any need for NIP-HR's full anti-amplification design at this scale. Protocol is **pre-settled by the migration route**: `pkg/rendezvous` isn't ported, so v3's two-phase discovery/fetch (with real automatic gap-detection) is simply what ships, resolving the kind-`21001` collision for free. **Structural finding**: wiki's kind `30818` is NIP-33 parameterized-replaceable, so relays **delete** a revision the instant a newer one publishes — backfill is the *only* recovery path for wiki history today, confirming the concern that motivated this ticket. Resolved: **move wiki revisions to a non-replaceable kind** (ADR-worthy). Automatic backfill for subscribed content (articles/threads/tags); on-demand with a "still loading, will notify" UX for cold browsing.
- [Friend-bridge notifications: in or out?](issues/08-friend-bridge-scope.md): FriendBridge is **out for the LVP, rescoped rather than deleted** — its real purpose is bridging users isolated on *different transports* (Tor/I2P ↔ clearnet), not general convergence-lag, and those transports aren't built. Surfaced its own new scope: **there is no notification system anywhere in Hyfae** — reactions emit nothing to the UI, comments fire unconditionally with no author check. A basic **in-app Notifier** (comment/reaction/friend-accept, no OS push) is now in scope for the LVP, decoupled from FriendBridge, registered through whatever [The substrate contract](issues/12-substrate-contract.md) settles.
- [What a module author needs](issues/11-module-author-research.md): **43% of the four in-scope modules (1,497/3,454 executable lines) is substrate plumbing**; top primitives by LOC removed are typed operation dispatch (624), a domain-typed storage port (331), an event codec with tag accessors (224) and a publish pipeline (154). Recommended contract is Caddy-shaped: one `HyfaeModule() ModuleInfo` method, optional capability interfaces, generic `Op[Req,Resp]`, **subscriptions returned as data** rather than registered by side effect, and `init()` into a pure catalogue so adding a module never edits the engine.
- [Migration route: does v3 grow up, or does live swap under?](issues/01-migration-route.md): **Route A, scoped** — v3 grows upward, superseding the live tree module by module; the router *pattern* survives but is re-cut so lifecycle and subscription registration stop leaking into `engine.go`. Nothing is frozen, including the FFI contract. Slice order friendship → twitter → comment → wiki; reddit/market/stories dropped, bazaar kept as a modularity showcase. No module ports until the substrate exists.

## Not yet specified

- What happens to existing local SQLite data when the live 47-table schema gives way to the v3 model — migrate, discard on upgrade, or accept that testers start fresh.
- Media/blob handling: CID/content-addressing was named as broken, but the target design is unclear.
- **Spaces**: whether aggregating several tags into one view is persisted, shared, or a private client-side filter.
- **Alias discovery UX**: how tag similarity is surfaced at search time, how visible others' aliases are, and whether alias declarations are trust-weighted.

## Out of scope

- **Reddit module** — out entirely; hardcoded communities are superseded by tags-as-communities. Dropped from the backend and from the app's nav.
- **Market** — dropped alongside reddit and stories.
- **Stories** — dropped.
- **Bazaar is *not* out of scope.** Kept deliberately as an indicator of "what's to come" and a demonstration of the app's modularity — and so as the cheapest available test of the new module contract.
- **Circles implementation** — a future addition. Today's design must not preclude it (see the Circles constraints ticket), but nothing is built now.
- **Topic-as-node + generic signed edge table** (ADR 0017) — substrate refactor with no user-visible payoff inside this horizon.
- **NIP-HR anti-amplification layers 2–4, direct mode, transport tiers** — far beyond what a 10-friend test needs.
- **Implementation and migration itself** — this map produces decisions; building is a separate effort.
