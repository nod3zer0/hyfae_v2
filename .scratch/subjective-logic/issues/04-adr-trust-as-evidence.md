# 04 - ADR 0039: trust as evidence, opinion as view

Type: task
Status: resolved
Blocked by: 01

Write `docs/adr/0039-trust-as-evidence-opinion-as-view.md` **before
ticket 02 lands** (0037 is the current top; numbering follows).
Precedent for doing this job: ADR 0008 (multi-tag credit), 0009
(never derive agreement).

## Content

- **Context**: scalar point estimates everywhere; confidence was
  implicit; the SL audit's finding (structural alignment, absent
  calculus) — cite ticket 01's page refs, not the audit prose.
- **Decision**: store Dirichlet evidence counts (r, w) per
  (viewer, target, axis); the opinion ⟨b, d, u⟩ is derived at
  compute time with prior W; P = b + 0.5·u is the single projected
  read; manual trust is pseudo-evidence at strength E; forgetting is
  decayed counts; dependence between raters is corrected with the
  first-person `dis()` heuristic, not with a formal α-operator.
- **Consequences**: u becomes representable (confidence displays,
  benefit-of-doubt as threshold, cross-camp requirements all get a
  carrier); every future writer adds counts instead of setting
  scores (a writer that *sets* a score is now structurally wrong,
  not just discouraged); W/E/λ live in one config place with ticket
  01's justifications; the wire carries (r, w).
- **Alternatives considered and why rejected** (from the grilling,
  map.md decisions 2-3): stored triple (invariant maintenance, W
  baked into rows, no canonical decay); on-the-fly derivation per
  read (perf); hard-override column (second storage path every
  consumer must know; recorded as the fallback if user testing says
  people mind their stated trust diluting).
- **Divergences from the book, stated plainly** (the honesty the
  thesis framing depends on): cross-tag composition is a modeling
  choice the formalism doesn't make (mean of P, decision 7); the
  dependence correction is a heuristic where the book specifies a
  consensus operator (decision 10); agreement stays first-person and
  never fuses (0009 — *stronger* than the book's advisory-trust
  default practice, say so).

## Acceptance

File exists, references 0008/0009/0030/0033/0034 where they
interact, linked from `map.md`; 02 can then land against a written
decision rather than a chat log.
