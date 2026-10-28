# Sybil posture: permissive membership now, strictness one gate away

Date: 2026-10-29
Status: accepted
Number: 0043

## Context

ADR 0009 deferred Sybil defence ("nothing in the relevant literature is
non-vacuous below roughly 10⁴ nodes"). The deferral was right for
detection, but the subjective-logic effort (ADR 0039) made a neighbouring
decision in code without recording it: the ingest gate
(`wot.isSenderTrusted`, fed by `IngestBulk`) admits a sender's evidence
once this viewer's fused trust in that sender clears the threshold on
any tag, or on explicit self-trust. The trust walk's peer set is
therefore "everyone this reader rated and came to trust" — not
"accepted friendships". That is a membership rule; membership is where
Sybil attacks are paid for; an unrecorded rule is a decision nobody
owns.

At this network's scale the literature's graph-partition defences
(SybilGuard, SybilLimit) presuppose a sparse honest/attacker cut that
does not exist in a friend graph (Yu et al., 2008). The only Sybil
lever that means something at tens-to-hundreds of nodes is edge cost:
whose testimony is allowed into your walk at all.

## Decision

Keep membership permissive. Anyone the reader's own ratings produce
trust in joins the walk; being rated does not require an accepted
friendship. The reason is growth: a protocol whose trust graph admits
only vouched circles taxes every honest join with the vetting effort
of a private club, and at this scale the binding risk is an empty
network, not a gamed one.

The premise is recorded, not hidden: lenient membership plus the
corrections the calculus does give — discounting bounded at two hops
(ADR 0028/0039), `dis()` scaling trusted-correlated voices toward
their independent share (ADR 0039), and revocation the reader can see
and exercise — keeps coordinated rating games costing more than they
return. The measured campaigns (subjective-logic ticket 11) show where
the line sits: a ring the reader has already trusted is priced at
exactly the trust given — the engine hands out what the reader bought.
No arithmetic protects a reader who trusts a ring; what ships is
containment (the vouching edge is visible, the chorus is scaled, the
trust is revocable), and the thesis says containment, not resistance.

If the premise fails in the field, the fallback is recorded and cheap:
restrict the walk's peer set to mutually accepted friendship edges —
the ADR 0028 edges that already carry trust sharing. The attack would
then require personally deceiving every member of the viewer's graph,
at the price of slower growth. This is membership at the gate
(`isSenderTrusted`, peer selection in `computeTag`); discounting and
fusion are untouched by tightening it, and the scripted astroturf
campaign (`runs/sl-astroturf`) stands as the regression gate the
strict mode would have to pass.

## Consequences

- Documentation and thesis claim containment, not resistance; the
  limitation is stated in the concluding chapter, not only here.
- Membership logic stays where it is, in the ingest gate and the walk's
  peer selection — the strict-mode test writes against the gate, not
  around it.
- ADR 0009's Sybil paragraph is superseded by this record: the posture
  is now a decision with a named price on both sides and a named
  trigger to revisit it, not an absence.

## Alternatives considered

- **Strict from day one** (friendship-only walk): rejected for the
  growth cost above; retained as the reversal path, which is what makes
  the rejection reversible rather than fatal.
- **Detection machinery from the large-scale literature** (random
  walks, partition tests): vacuous at this size (Yu et al.), pure
  cost; the 0009 deferral of detection stands unchanged.
- **Raising the ingest threshold globally** as "being stricter":
  rejected — a threshold is a dial on trust, not graph structure. It
  starves exactly the new-population evidence cold start is thinnest
  in, while a ring's accumulated trust still clears it.
