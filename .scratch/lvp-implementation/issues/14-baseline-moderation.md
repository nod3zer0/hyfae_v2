# 14: Baseline moderation

**What to build:** One flagging mechanism — not a separate track for "illegal" content with special handling — that lets a user mark a post as spam, off-topic, or otherwise bad, weighted by whoever's doing the flagging the same way any other trust signal is: flags from people you trust affect what you see; flags from strangers don't. Flagging only ever filters or collapses content in a viewer's own feed; it never removes anything from a relay, and no role or mechanism anywhere makes a removal apply network-wide. Alongside this, a surface that shows a user when a direct friend has been flagged by people they trust — the intended real enforcement is a user choosing to reduce their own trust in someone acting badly, and this surface is what prompts that choice.

**Blocked by:** 08

**Status:** ready-for-agent

- [ ] A user can flag a post; the flag is a signed event, not merely a local-only action.
- [ ] Whether a flag affects what another user sees depends on how much that user trusts the flagger — an untrusted stranger's flag has no effect.
- [ ] Flagging never deletes or removes a post from a relay, and no separate "report to operator" path exists.
- [ ] A user can see when one of their direct friends has been flagged by people the user trusts.
- [ ] No mechanism in this ticket allows a removal to apply for every user or every relay at once.
