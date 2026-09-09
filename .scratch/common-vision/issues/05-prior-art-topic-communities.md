# Prior art: topic communities and topic-scoped relay discovery on Nostr

Type: research
Status: resolved

## Question

Survey how the Nostr ecosystem already models topic communities and topic-scoped discovery, so the tags-as-global-communities design reuses what exists rather than reinventing it.

Cover at least:

- **NIP-72** — moderated communities.
- **NIP-29** — relay-based groups.
- **NIP-51** — sets and lists.
- **NIP-12 / `t` tag** conventions as used by real clients.
- **NIP-65** inbox/outbox, specifically how it interacts with *topic*-scoped rather than *person*-scoped discovery — is there any established way to answer "which relays carry tag X"?

For each: what it models, what it assumes about moderation authority, whether it requires relay-side support, and whether a stock client can read it.

Report what a tags-as-global-communities design can **reuse** versus what it must **invent**.

Findings go to `.scratch/common-vision/research/05-nostr-topic-communities.md`.

## Answer

Full findings: [05-nostr-topic-communities.md](../research/05-nostr-topic-communities.md).

**Verdict: nearly every data shape Hyfae needs already exists. The one real gap is routing.**

**Reuse verbatim.**

- **NIP-73** defines a hashtag as an external content ID (`#topic`, `k`=`#`), and **NIP-22** makes any `I`-tag a thread root. So "a tag is a place you post into" is already expressible as `["I","#tag"],["K","#"]` on a `kind:1111` — ownerless, relay-indexed, and already queried by Amethyst. This is the single most important find: tags-as-places needs **no new kind**.
- **NIP-32** `kind:1985` with `L:"#t"` is signed third-party topic assignment. Amethyst ships this today, fetching labels from *each follow's outbox relays* — which is Hyfae's thesis at trust-depth 1, already in production.
- Also reusable: **NIP-51** (`10015`/`30015`/`10000`-`t`), **NIP-85** (`30382`/`30385` + `10040`), **NIP-56**.

**Adapt.** NIP-72's `kind:4550` approval event says *anyone* may issue one — swapping the aggregation rule from moderator-list to WoT fits Hyfae directly. But reject `kind:34550` itself: it is addressed `kind:pubkey:d`, so a community has an owner, which contradicts ownerless tags. Note NIP-72 is officially marked `unrecommended` (commit `5491bd5`) and Coracle dropped it.

**Invent — two things, and only two.**

1. **Topic→relay discovery.** NIP-65 is person-keyed by design. welshman has no topic route at all (topic feeds fall back to `userInbox` at weight 0.2); Amethyst uses the union of follows' outboxes; NIP-11's relay `tags`/`posting_policy` fields were *deleted* in Feb 2026 as unused; NIP-66's `t` is monitor-asserted and advisory. Recommendation: build it from WoT-aggregated `kind:30002` relay sets — **zero new kinds required**.
2. **`rank(pubkey, topic)`.** Nothing in Nostr scopes reputation to a topic. This is genuinely unprecedented and is Hyfae's actual novel contribution.

**Avoid.** NIP-29 — relay-sovereign and undiscoverable off-relay, the wrong authority model entirely.
