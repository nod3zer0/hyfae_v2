# 14: Baseline moderation

**What to build:** One flagging mechanism — not a separate track for "illegal" content with special handling — that lets a user mark a post as spam, off-topic, or otherwise bad, weighted by whoever's doing the flagging the same way any other trust signal is: flags from people you trust affect what you see; flags from strangers don't. Flagging only ever filters or collapses content in a viewer's own feed; it never removes anything from a relay, and no role or mechanism anywhere makes a removal apply network-wide. Alongside this, a surface that shows a user when a direct friend has been flagged by people they trust — the intended real enforcement is a user choosing to reduce their own trust in someone acting badly, and this surface is what prompts that choice.

**Blocked by:** 08

**Status:** open — queued at the end of the backend chain, after ticket 19 Group B and before ticket 17 Phase B remaining (tracker-reconciliation review, `.scratch/tracker-reconciliation/issues/03-ticket-14-disposition.md`).

- [ ] A user can flag a post; the flag is a signed event, not merely a local-only action.
- [ ] Whether a flag affects what another user sees depends on how much that user trusts the flagger — an untrusted stranger's flag has no effect.
- [ ] Flagging never deletes or removes a post from a relay, and no separate "report to operator" path exists.
- [ ] A user can see when one of their direct friends has been flagged by people the user trusts.
- [ ] No mechanism in this ticket allows a removal to apply for every user or every relay at once.
- [ ] A flag is a `kind:1985` NIP-32 label carrying a namespace: `ugc` (warnings), `annotation` (neutral — content notes such as `cw-violence`, `cw-gore`, `cw-animal-abuse`, `cw-sexual`, `missing-source`, `outdated`), or `appreciation` (positive — `well-sourced`, `good-faith`). The namespace is the severity; consumers subscribe to and render the namespaces they support. (Shape set by the tracker-reconciliation review; amends ADR 0022's "no mechanism-level category distinction".)
- [ ] The label-value vocabulary is a starter set, open to extension: an unknown value under a known namespace is valid and renders generically ("flagged: \<value\>") rather than being rejected.
