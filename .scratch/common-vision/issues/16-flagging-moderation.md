# Baseline moderation: flagging spam, NSFW, and illegal content

Type: grilling
Status: open

## Question

Split out of [What a tag is, globally](03-what-is-a-tag.md). WoT-moderation for a tag community is ranking, collapsing, and tag-repair — all filter-not-gate, all decided. Flagging cannot be filter-only: illegal content has to actually be removable, and per `docs/swot-analysis.md` risk #5 this must be a system separate from WoT quality-filtering, not derived from it, since federated systems generally struggle here without a centralized backstop.

This is the old "Distributed Reporting" idea (`Distributed Reporting.md` was an empty placeholder, deleted during the ADR conversion pass) and has no design anywhere.

Decide:

- Who can flag, and what happens on a flag — does the client hide content locally, does the relay refuse to serve it, or both?
- Is this WoT-weighted at all (a flag from someone you trust counts more), or is it deliberately WoT-independent so it cannot be gamed the same way content trust can?
- Is there any role that can make a removal stick network-wide, or is every removal necessarily local-only (since there is no admin and no central relay)?
- Does this need to exist for the one-month least-viable product at ~10 friends, or is it deferrable — 10 trusted testers may be a low-risk-enough environment to ship without it.

Outcome may produce a new ADR; there is nothing to supersede since no prior doc designed this.
