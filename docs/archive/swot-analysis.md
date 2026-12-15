# Hyfae — Strengths, Weaknesses, Risks & Mitigations (historical)

> **Historical design study.** This analysis assumes the retired wiki,
> refinement and commerce tiers. It is preserved for rationale, not as a
> submission roadmap or a description of the current app. Current scope and
> limitations are in [`../../VISION.md`](../../VISION.md) and [`../using.md`](../using.md).

Companion to `docs/archive/product-vision.md` and `docs/archive/ui-ux-principles.md`. Analyzed
against the closest existing precedents: LessWrong, Kialo, Wikipedia
(article + talk page/RfC), Reddit's r/changemyview, Stack Exchange, and
Community Notes on X. Each of those platforms solved part of the
idea→refinement→wiki problem and sacrificed something to do it — that trade
history is the evidence base for what follows.

## Strengths

1. **All three tiers connected, not two.** Every analog picked at most two:
   Kialo and Wikipedia have real refinement + persistence but no casual
   on-ramp; Reddit/CMV and Community Notes have a great casual layer but
   nothing persists; LessWrong gets closest but treats graduation as a
   once-a-year editorial event, not a standing user action. Nobody has
   shipped all three as an everyday, anyone-can-do-it loop.
2. **Escalation is continuous and user-initiated, not periodic/editorial.**
   LessWrong's "Best of" review requires waiting for an annual community
   vote; Wikipedia's RfC process requires already being an invested editor.
   Hyfae's model lets any thread graduate the moment it's ready, by whoever
   cares enough to do it.
3. **Casual and contestable content coexist without forcing debate.**
   Wikipedia and Kialo have zero tolerance for casual content — you arrive
   already committed to arguing or editing. Hyfae's idea space explicitly
   supports "I was at a festival" alongside "here's a study," which is closer
   to why Twitter/Reddit are actually pleasant to use day-to-day.
4. **Trust is portable and topic-scoped, not platform-siloed.** LessWrong
   karma and Stack Exchange reputation mean nothing outside those sites.
   WoT here is meant to travel across debate, commerce, and work contexts —
   a genuinely novel differentiator if it works (see `product-vision.md`'s
   "Trust as portable infrastructure" pillar).
5. **Federated, not company-owned.** LessWrong, Kialo, Wikipedia, Reddit, and
   X are each controlled by a single organization that can unilaterally
   change rules, deplatform communities, or shut down. Nostr-based
   federation avoids a single point of control or failure, and it pairs with
   work already done on P2P content routing.
6. **Distributed, non-editorial moderation for quality/noise.** Community
   Notes' "bridging" algorithm is the closest existing proof that
   trust-weighted, non-admin filtering can work at scale for surfacing
   good context — Hyfae's WoT filter is the same idea generalized past a
   single company's algorithm.

## Weaknesses

1. **More conceptually complex than any single analog.** Kialo, Wikipedia,
   and Reddit are each a one-sentence pitch. "Idea space + refinement + wiki
   + portable topic-scoped trust + commerce" is not — onboarding a new user
   into the full model before they post anything is a real cost none of the
   analogs pay.
2. **No existing proof that ordinary users will voluntarily write things up.**
   This is the sharpest weakness. Wikipedia's contributor base is a tiny,
   self-selected sliver of its reader base (the "1% rule" — most users read,
   almost none write); LessWrong needed a curated once-a-year event to
   produce its canonical collection rather than relying on spontaneous
   escalation. The core Hyfae loop assumes the median user will bother to
   escalate a good debate into a wiki article, which 15+ years of data from
   every comparable platform argues against by default.
3. **Cold start is compounded across three layers, not one.** A new platform
   only needs enough people posting for a feed to feel alive. Hyfae needs
   enough people posting *and* debating *and* writing wiki *and* eventually
   transacting for any single tier to not feel empty — and an empty wiki or
   dead refinement tier undermines the pitch even if idea space is thriving.
4. **Decentralized moderation is structurally harder.** Every analog has a
   centralized moderation backstop (subreddit mods, Wikipedia admins,
   Community Notes' central bridging algorithm, X's trust & safety team).
   WoT-as-noise-filter was explicitly scoped to *not* be a gate
   (`product-vision.md`) — which is right for debate quality, but it is not
   a substitute for baseline content moderation (illegal content,
   harassment, spam), and federated systems have a documented harder time
   with this than centralized ones.
5. **Cross-context trust portability is also a bigger attack surface.**
   The same feature that makes trust valuable (it follows you from debate
   into commerce) means gaming it pays off more — a sybil ring built to look
   trustworthy in cheap debate-karma could bootstrap fraud in a context
   where real money is on the line.

## Risks & Mitigations

| # | Risk | What validates the concern | Mitigation |
|---|------|----------------------------|-------------|
| 1 | Idea space and refinement fill up but wiki stays empty — nobody bothers to escalate. | Wikipedia's 1%-contributor pattern; LessWrong needed a curated annual event, not organic escalation. | Already-identified fix: pre-fill wiki drafts from the source thread (`WikiEditScreen.boundPostId`, see `ui-ux-principles.md` §4) so escalating is editing, not authoring from scratch. Consider also a periodic, human-gated "this thread might be worth writing up — here's a draft" nudge, borrowing LessWrong's curation instinct without making it the *only* path or an auto-publish. |
| 2 | Refinement never structurally differs from an idea-space reply — becomes just flat comments (already observed live in the Reddit module today, see `ui-ux-principles.md` §5). | Reddit/CMV comments are also flat and rarely produce durable synthesis without the delta-award nudge. | Borrow real structure from Kialo (explicit pro/con branching) and from LessWrong's agree/disagree-separate-from-quality vote — require at minimum a stance tag or source field to post in refinement mode, so it's visibly a different act from replying. |
| 3 | New users bounce because tiers feel empty — no wiki content, no live debates. | Wikipedia and Stack Exchange both bootstrapped with a small founding-expert cohort before opening broadly, not a cold general launch. | Seed wiki content and refinement activity in one narrow vertical/community first rather than launching all-purpose; recruit an initial cohort willing to write, matching how the analogs actually got their flywheel started. |
| 4 | WoT/reputation gaming — sybil rings, mutual-endorsement collusion — gets worse once commerce/work trust is at stake. | Real money motivates gaming far more than debate-karma ever did; this is untested at Hyfae's proposed scope. | For high-stakes actions (accepting a commerce rating, canonizing a wiki claim), require agreement from endorsers who are *not* mutually close in the trust graph — Community Notes' bridging-algorithm idea, generalized. Keep debate-trust and commerce-trust in separate topic-scoped buckets (`product-vision.md`) so gaming one doesn't fully compromise the other. |
| 5 | No centralized backstop for baseline moderation (illegal content, harassment, spam) — WoT filtering was deliberately scoped to not gate. | Every analog has some centralized moderation layer; federated systems generally have a harder time here. | Treat baseline content moderation as an explicitly separate system from WoT quality-filtering — don't conflate them. Existing "Distributed Reporting" work (`features/08-Advanced-Features.md`) is the right home for this; needs to be designed as a hard removal/reporting path independent of trust scores, not derived from them. |
| 6 | Onboarding complexity (three tiers + portable trust) costs adoption before users see the payoff. | Every successful analog is a one-sentence pitch; Hyfae's isn't. | Progressive disclosure: a first-time user should be able to just post to idea space with zero framework explanation, and only be shown refinement/wiki affordances contextually when a thread is actually heated or worth keeping — not required to understand the whole model to post their first thing. |
| 7 | Context collapse: trust computed across debate/commerce/social leaks inappropriately (e.g. a heated political debate history surfacing next to a marketplace listing). | Not directly evidenced by an analog (none of them have this feature at all), but a predictable consequence of any single portable trust score. | Keep the topic-scoped trust buckets visually and contextually separated in the UI even though they may share underlying graph computation — a commerce listing shows commerce-trust signals only, not unrelated debate history. |

## Net read

The structural bet (three connected tiers, non-gating WoT, federation) is
differentiated and nothing on the market has actually combined it — that's
the strength worth building around. The existential risk is entirely
adoption-shaped, not technical: every analog that got refinement/wiki right
paid for it with a steep on-ramp (Kialo, Wikipedia), and every analog with an
easy on-ramp never got durable synthesis out the other end (Reddit/CMV,
Community Notes). Hyfae is betting it can have both by making escalation
cheap rather than mandatory — that bet is unproven, and the mitigations above
are mostly aimed at de-risking exactly that one assumption.
