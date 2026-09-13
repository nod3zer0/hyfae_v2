# Baseline moderation: flagging spam, NSFW, and illegal content

Type: grilling
Status: resolved

## Question

Split out of [What a tag is, globally](03-what-is-a-tag.md). WoT-moderation for a tag community is ranking, collapsing, and tag-repair — all filter-not-gate, all decided. Flagging cannot be filter-only: illegal content has to actually be removable, and per `docs/swot-analysis.md` risk #5 this must be a system separate from WoT quality-filtering, not derived from it, since federated systems generally struggle here without a centralized backstop.

This is the old "Distributed Reporting" idea (`Distributed Reporting.md` was an empty placeholder, deleted during the ADR conversion pass) and has no design anywhere.

Decide:

- Who can flag, and what happens on a flag — does the client hide content locally, does the relay refuse to serve it, or both?
- Is this WoT-weighted at all (a flag from someone you trust counts more), or is it deliberately WoT-independent so it cannot be gamed the same way content trust can?
- Is there any role that can make a removal stick network-wide, or is every removal necessarily local-only (since there is no admin and no central relay)?
- Does this need to exist for the one-month least-viable product at ~10 friends, or is it deferrable — 10 trusted testers may be a low-risk-enough environment to ship without it.

Outcome may produce a new ADR; there is nothing to supersede since no prior doc designed this.

## Answer

### One flagging mechanism, not two — rejected the relay-operator path mid-session

**Relay operators are not moderators and have no special power.** This was a real inconsistency in the first draft of this ticket: routing illegal-content reports to relay operators as an authority who can act on them is itself a form of the network-wide-removal capability the no-admin thesis rules out. Withdrawn.

**The actual mechanism is uniform**: a single WoT-weighted, filter-only flag (spam, NSFW, illegal — no category distinction in the mechanism itself), reusing the exact `kind:1985` NIP-32 label pattern already used for tag-repair and wiki endorsement. If your trusted contacts flag something, it collapses or is hidden in your view. **Good WoT is the actual moderation** — a well-connected user with trustworthy contacts should rarely see bad content at all, because it gets filtered before it reaches them.

### Enforcement is personal responsibility, not a system role

The mechanism that actually removes a bad actor's influence is not the flag itself — it's **you choosing to reduce or withdraw trust in whoever vouches for or posts bad content**. "If your trusted contact starts acting weird, it's your obligation to act" — by adjusting who you trust, which is already how [How trust propagates](15-trust-propagation-model.md) is wired (your own trust weight directly gates how much a friend's opinions influence what you see). No new mechanism is needed for this half; it's the existing trust model doing its job.

### New requirement: a UI surface for flags near your direct friends

A view showing flagged content from or near your direct friends specifically — the signal that prompts the personal-responsibility action above. This is a concrete new requirement, not yet designed in detail (which flags qualify as "near," how prominently it surfaces) — connects to the [Notifier](12-substrate-contract.md) as a plausible delivery mechanism, but the UI itself is implementation, appropriately left undecided here.

### In scope for the LVP — confirmed, not deferred

Reversed from the original draft's lean toward deferral: **wanted specifically for the user test**, to observe how real testers actually use flagging. Cheap regardless, since it reuses existing `kind:1985` machinery rather than inventing new plumbing.

### No mechanism ever makes a removal stick network-wide — confirmed, and now consistent throughout

A flag causes local collapsing for whoever sees it, filtered through their own trust graph. There is no role, now or later, that removes something from every relay at once — this is a permanent architectural boundary, not a scope-timing question, and this ticket's own rejected first draft is a live example of how easy it is to accidentally reintroduce exactly this kind of central authority while trying to solve a real problem.

### Separate, minor finding: relays currently accept everything unconditionally

Not part of the flagging model — this is an infrastructure/legal-compliance gap, unrelated to moderation-as-a-product-concept. The one real relay implementation (`testbench/localrelay`, khatru-based) never wires khatru's `RejectEvent`/`RejectFilter` hooks, so there is currently no way for whoever operates a relay to comply with, say, an actual legal takedown demand. This is a `Store`/infra concern, not a `Notifier`/WoT concern, and is logged as fog rather than decided here, precisely to avoid re-blending "operator can technically remove something from their own infrastructure for legal reasons" with "operator is a moderator" — the distinction this ticket exists to protect.
