# 16: Direct-mode fetch and source selection

**What to build:** The ability to ask a specific, already-connected friend directly for content, instead of only going through relay-based backfill (ticket 13) — useful when a friend is online and reachable and asking them directly is faster than a relay round-trip. Any connected friend holding the requested content can answer, not only the content's original author. Deciding whether to use a relay or a direct ask is a standing capability, not a one-off choice each feature makes for itself — it considers things like whether a relay already has active peers who know the target, whether there's already a live connection to a useful peer, and how capable/stable that peer's device is. A friend who can't or won't answer may optionally point to someone else who might have it. This selection logic should be built as an extensible seam — easy to add smarter scoring to later — not hardcoded, one-off logic.

**Blocked by:** 13, 15

**Status:** ready-for-agent

- [ ] A client can fetch content directly from an already-connected friend, without going through a relay, when that's the better option.
- [ ] A friend other than the content's original author can successfully answer a direct request if they hold the content.
- [ ] The choice between relay-based and direct-mode fetching is made by one shared decision point, not duplicated per feature.
- [ ] A friend declining to answer can optionally suggest another peer who might have the content.
- [ ] No per-request budget or anti-amplification machinery (rate limits, transport tiers) is added — explicitly out of scope here.
