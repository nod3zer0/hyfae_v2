# What a tag is, globally

Type: grilling
Status: resolved
Blocked by: 05

## Question

If every tag is a global topic-community — a subreddit with no admins, moderated by per-tag distributed WoT — then what exactly is a tag?

- **Flat or hierarchical? (reopened)** Live derives hierarchy from string prefixes on `/` — `tech/programming/dart` walks up to `tech` — with **no decay per level**, so trust in `tech` counts identically in `tech/programming/dart`. v3 has no hierarchy at all; tags are opaque map keys. And the live DB has a `tag(name, parent)` table that the walk **ignores** entirely. Rather than fix that, the direction is now in question: perhaps hierarchy is wrong and posts should simply carry several flat tags (`#tech`, `#dart`, `#programming`). Decide this first — the rest of this ticket depends on it. If hierarchy survives, it needs per-level decay and should be sourced from community structure, not from a slash a user can type.
- **Identity and namespace.** How are tags normalized? Can anyone create one, and what stops near-duplicates fragmenting a community?
- **Wire representation.** Plain NIP-12 `t` tags, or something richer? What does a stock Nostr client see when it reads a Hyfae post?
- **Feed assembly.** How is "the feed for tag X" built, and how does per-tag WoT rank it?
- **Namespace collisions.** The wiki `d`-tag slug namespace, the `tag`/`post_tag` tables, and the per-tag WoT keys are three namespaces today. One or three?
- **Moderation surface.** What does "WoT-moderated" concretely let a user do in a tag community — hide, downrank, flag, nothing?

**Now unblocked.** [Prior art: topic communities and topic-scoped relay discovery on Nostr](05-prior-art-topic-communities.md) is resolved and answers most of the wire-representation question: NIP-73 already defines a hashtag as an external content ID (`#topic`, `k`=`#`) and NIP-22 makes any `I`-tag a thread root, so "a tag is a place you post into" is expressible today as `["I","#tag"],["K","#"]` on a `kind:1111` — ownerless, relay-indexed, no new kind. NIP-32 `kind:1985` with `L:"#t"` covers signed third-party topic assignment. This ticket decides whether to adopt that encoding, and settles identity/namespace/normalization, which the prior art does *not* answer.

Outcome defines the `Topic`/`Tag` entry in `CONTEXT.md` and is the substrate for the rendezvous ticket.

## Answer

### The live tag system cannot store tags — a fact, not a decision, but load-bearing context

`post_tag.tag_name REFERENCES tag(name)`, foreign keys are on, and **no ingest, post, or relay path ever inserts a `tag` row** — only a 21-row hardcoded seed and an explicit admin-ish `core/tag.create` call do. Every other tag write fails the FK and the error is silently discarded (`_ = db.Q.InsertPostTag(...)`). Effective live vocabulary: **7 tags**. In-content hashtags are stored locally but never published on the wire at all. Hierarchy has never functioned for content — only for the seed data and `trust_evaluation` lookups. This is the strongest evidence yet that the rewrite is warranted, not an argument against the vision.

### Flat, not hierarchical

Hierarchy is dropped. No admin can own a taxonomy in a network with no admins, users won't agree on paths (`programming/dart` vs `tech/dart` vs `dev/dart` fragments one community three ways), and the inheritance a tree gave is already recovered by [The WoT model](02-wot-model.md): a rating credits every tag on a post, so `#tech #dart` builds trust in both without any declared parent. Relatedness between tags comes from **co-occurrence**, derived from actual usage, not declared structure.

### A tag is both a filter and a place — multi-membership, and posts can be found through several at once

A post carries multiple tags and is visible through each independently. Two wire mechanisms, for different jobs:

- **`t` tags on `kind:1`** for ordinary membership/filtering — a community feed is `REQ {"#t":["biology"]}`, and it stays readable by every stock Nostr client.
- **NIP-73 `I`-tag addressing** only where something must reference the tag *as an object* — a wiki article about a topic, a tag-repair label.

Users may also aggregate several tags into one view — informally named a **space** — but its mechanics (is it persisted, shared, or a private saved filter) are not decided; see Not yet specified.

### Normalization: minimal now; aliasing does the rest

One canonical `NormalizeTag` (lowercase, trim, strip `#`) replaces the five inconsistent behaviours found in the audit — critically, `postCreate` currently writes `req.Tags` raw and unnormalized to both the DB and the wire. Beyond that minimal normalization, near-duplicates (`#bio` vs `#biology`) are handled socially: when searching tags, a user sees similar tags and tags others have already aliased together, and can alias two tags manually. This is the same shape as tag-repair — social correction, not a mechanical rule — but the discovery UX (similarity search, alias visibility, trust-weighting) is not decided; see Not yet specified.

### WoT-moderation, for the least-viable product: ranking, collapsing, tag-repair — flagging deferred

Confirmed without objection. All three need no new primitives and are all filter-not-gate. Flagging (spam/NSFW/illegal content) cannot be filter-only — it has to actually remove things — and per `docs/swot-analysis.md` risk #5 must be a system separate from WoT quality-filtering, not derived from it. Spun out as its own ticket rather than smuggled in here.

**Correction to the WoT ticket**: tag-repair was described there as "half-built." The audit found it is storage-only — anyone may file one with no author gating, no WoT threshold, and no follow check, and there is no tallying, weighting, or promotion path from a suggested repair into `post_tag`. It will need real design when built, not adoption as-is.

### Wiki is tagged like any other content; article identity is the title, not the tag

Wiki articles carry tags the same way posts do — closing the contradiction where wiki trust was global while every other surface's trust is per-tag. A tag does not define or own an article; the article's name/slug is its identity, independent of whichever tags it carries. Articles may be aliased to each other or forked into new versions — reusing the existing NIP-54 fork/revision mechanism, not a new one.

Outcome supersedes ADR 0017 (topic-as-node + generic edge table, out of scope for this horizon) with a simpler shape: flat tags, dual wire representation, no new storage substrate beyond what modules already need.
