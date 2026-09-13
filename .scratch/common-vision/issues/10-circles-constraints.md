# What "Circles later" forbids today

Type: grilling
Status: resolved
Blocked by: 01, 02

## Question

Circles are a future addition, but today's design "should be in mind that it will be part of it". Turn that into concrete constraints.

Decide which decisions taken now would make Circles expensive or impossible to add later, and which of those must be pre-empted versus knowingly accepted. Candidates:

- Do events carry a scope/visibility field from day one, or is that retrofittable?
- Can the WoT model express circle-scoped trust, or does it assume a global graph?
- Can the v3 repository schema hold encrypted / gift-wrapped content without a migration?
- Can relay selection be scoped to a member set, or does it assume public relays?

Outcome likely reduces ADRs 0009 (two circle security models) and 0010 (policy-registry governance) from full designs to a short constraints note — they describe a system with zero code and no near-term build.

## Answer

**"Circles later" turns out to forbid almost nothing today.** Of five candidate constraints raised by the audit, only one is real; the rest are either not needed at all or belong to a different ticket.

### Trust stays global — no schema change, no circle-scoped WoT

`trust_evaluation`'s `UNIQUE(subject_pub, tag)` does hard-code one global trust value per subject-per-tag, and widening it to `(subject, tag, scope)` would have been nearly free while this storage is already being redesigned for the substrate. **Declined**: no identified use case for circle-scoped trust exists — a Circle restricts *who can see* content, not *how trust is computed* from it. If a real need surfaces later, it's an ordinary schema addition at that time, not a pre-emption problem, because nothing about the current model actively contradicts it — it simply isn't needed.

**Consequence**: no scope-aware gate is needed in the tag-credit aggregation pipeline either, for the same reason — there is nothing to guard against if trust never scopes to a circle in the first place. The "leak" the audit flagged only mattered under a circle-scoped-trust model; without one, a rating on any content simply contributes to the rater's normal global trust computation, circle or not.

### Restricted/private relay routing: confirmed as fog, not a constraint

No `EmbeddedRelay`-type concept exists in production and none is needed for the LVP. It is a *new* relay-selection mode alongside the existing public one, not a replacement — genuinely additive, so nothing decided now needs to be undone later. This was mis-scoped onto this ticket during charting; it belongs in `Not yet specified` until Circles becomes real work, not here.

### Sealer/gift-wrap duplication: real, but not a Circles-specific finding

`pkg/friendship` hand-rolls its own encrypt/gift-wrap sequence instead of reusing the `messaging.PublishEncrypted` primitive already built for exactly this, and ADR 0004's `Sealer` boundary is specified but has zero implementation anywhere. Real duplication cost, same shape as [What a module author needs](11-module-author-research.md)'s findings — but it's a module-ergonomics problem independent of whether Circles ever ships. **Routed to [The substrate contract](12-substrate-contract.md)** rather than resolved here.

### Net effect

ADRs 0009/0010 are confirmed as reducible to a short constraints note rather than full designs, and that note is now nearly empty: Circles, whenever built, needs its own privacy/routing work but does not require anything decided for the LVP to be unwound first.
