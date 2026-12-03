# Moderation standing: the structural axis, roles, and the two walls

Date: 2026-12-03
Status: accepted

## Context

The moderation stack already has the fast-removal half landed per-viewer:
person flags act (`.scratch/network-resilience/issues/anti-abuse-newcomer-envelope-and-fast-removal.md`
— `person_block.go`, `FeedAuthorsFlagBlocked`, the sender-standing ingest
gate), a strongly trusted flagger's person label applies outright (the
`labelApplyP` anchor), and the cross-camp gate keeps a co-voting ring from
acting alone on applied-tier labels. What none of it prices is **how fast
influence can be minted**: a ring that behaves normally, accumulates real
trust, then coordinates is network-resilience ticket 04's scenario, and the
180-day opinion half-life is the only thing slowing it. Separately, the
follow list conflates two statements ("I read this person" and "I back
their judgment"), there is no cold-start way for a real newcomer to be
vouched by their real friends, and the blast-radius question for the
lone-carrier rule (one trusted flagger hides an established account's
entire feed presence) was left open when person flags shipped.

A VRChat study (trust ranks, per-rank viewer-side Safety Settings,
Friends/Nuisance overrides) supplied the shape, adapted to this network's
boundaries: viewer-local rendering policy is exactly this architecture's
posture; platform-assigned ranks, capability gating and central bans are
not (ADR 0022). PGP supplies longevity as a signal; RetroShare's
peer-gate posture is already shipped (trust-shares, ADR 0050; the ADR 0043
strict-mode fallback).

## Decision

### 1. One WoT kernel; a new structural axis; never a second engine

A separate "moderation WoT" is rejected — ADR 0039 already rejected the
two-storage-path shape (the hard-override column) and a parallel kernel is
that at larger scale: two trust truths that can disagree, two decay
clocks, two ingest gates. Instead the one kernel grows an evidence type.

The **`structure` axis** carries structural facts, a different category
from the opinion axes (judgment about behavior):

| Statement | Category | Axis | Carrier |
| --- | --- | --- | --- |
| "spammer / bot / scammer" | opinion | `flag:<value>`, `flag:tag/<domain>` | kind:1985 label + 8825 votes, trust-weighted per viewer |
| "long-standing, present, embedded" | structural fact | `structure` | nothing on the wire — derived locally |

The axis is fed only from **recomputable wire facts**: earliest
observation of the pubkey, continuous presence, kind diversity. No graph
input — if who-trusts-whom fed structure, a follow ring *is* its own graph
position and the axis is as fakeable as the opinions it rigidifies.
Evidence is **r-only** (no negative structural evidence): "went quiet" is
decay's job, discontinuity is absence, and a `w` here would let opinion
write structure (a mislabeling campaign could strip a real newcomer's
structural standing — a troll weapon). Slow decay (year-scale half-life,
vs the opinion axes' 180 days). It is a read-time view like every derived
quantity (ADR 0039); the only new storage is the local first-seen record.

**The coupling is one-directional: structure constrains influence; opinion
decides everything else; opinion never writes structure.** Recovery from a
wrong flag is disagreement, never re-earning an unbuyable axis.

### 2. The structure-scaled carrier rule (benefit of the doubt, exit fast)

Entry stays ungated (ADR 0043's permissive membership; the structural axis
never gates presence or ingest). What structure scales is the **acting**
rule for person verdicts — how much corroboration a removal needs:

| Target's structural standing | Single honored (computed-trusted) flagger | `vouch`-role flagger | Corroborated tally |
| --- | --- | --- | --- |
| **Thin** (newcomer, high u) | applies outright | applies outright | applies |
| **Established** | visible, never acts alone | applies outright | applies |

A fresh troll flagged by one person from your trusted network vanishes at
the next read; an established account's acting effects wait for
corroboration or your personal vouch, which is what protects real people
from single-flag erasure. **Corroborated** means the row's total evidence
mass minus the single largest non-vouch carrier contribution reaches the
engine's own materialisation threshold (`Config.Threshold`, 0.1) while the
row's fused P reaches the existing acting cut — a second voice (another
carrier, an agreeing vote, BoD mass) that the engine itself would
materialise unlocks the ordinary arithmetic; a flagger's own agree-vote
never counts as their own corroboration. The lone visible-but-inert label
still renders in the profile badge and the person-flag inbox. The
emergency path for established accounts is the compromise alarm (ADR 0041
— a hijacked established key is a different problem with its own
mechanism). Disagreement in the person-flag inbox reverts instantly. The
viewer's own person label applies outright at any standing — intent, not
borrowed judgment. This amends the landed lone-flag fusion for
established targets; it composes with (does not replace) the cross-camp
gate.

### 3. The role layer: consumer-side policy, never evidence

A role is a setting about *whose judgment I borrow*, consulted at read
time above the weighting legs — the generalization of
`flaggerExclusions`, which is already a one-member role map. It writes
nothing into the engine (ADR 0039's rejected hard-override path stays
rejected; pseudo-evidence at E=4 remains the recorded fallback, unused).

| State | Set how | Public? | Effect |
| --- | --- | --- | --- |
| `vouch` | explicit | yes — kind 11005, one replaceable list | the person's labels are outright carriers for this viewer, **no structural floor** (a manual vouch of a real-life newcomer is the day-one path) |
| `listen` | derived: followed ∧ ¬vouch | yes (the follow list already is) | standard arithmetic — legibility only, the follow list stops implying judgment-endorsement |
| absent | default | — | standard arithmetic |
| `excluded` | explicit | **no — device-local** | zero weight, uniform across post flags, person flags, and attestation weighting |

Precedence: verdict (ADR 0052) > role > derived bucket. Verdicts stay off
this vocabulary entirely — "I stopped reading you" is not a role. The
public vocabulary is positive-only: absence of vouch needs no explanation,
so there is no ladder, nothing to be embarrassed by, nothing to grind.

Wire: **kind 11005** (`KindVouchList`, public regular replaceable — one
current list per author, follow-list-shaped). Roles do not ride the 8803
trust-share; config is not evidence.

Enumerated non-consumers (each a boundary, not an oversight): agreement
and stance (never blended, ADR 0009/0039), feed ordering (wall below),
vote skill accrual and `adjustFlagTrust` (arithmetic stays arithmetic),
the serving policy (deferred — a role→serve grant is as cheap to fake as
the follow signal `TrustGated` already names as its soft input).

### 4. The two walls

**Wall 1 — structure and roles never enter feed ordering.**
`trustInAuthor`, pool assignment, stance prediction, `DistrustFloor` stay
opinion + interest only (ADR 0033). Structure answers nothing about
content quality, and it is nearly viewer-invariant — fed into ordering it
smuggles a global rank back into the feed ADR 0033 made per-viewer end to
end. Roles are about judgment of others, not content; a role must not
become a ranking boost, or it reintroduces the status ladder through the
back door.

**Wall 2 — moderation effects never enter ordering arithmetic.** An
honored person flag hides an author from honoring viewers' feeds; it never
demotes them for anyone else and never writes the opinion axes (the
coupling from §1, stated in both directions).

Boundary table:

| Surface | Inputs |
| --- | --- |
| Feed ordering | opinion axes + interest only |
| Flag weights, carrier rule, person effects, badge | opinion × role policy, floored by structure |
| Serving policy | opinion only (unchanged) |
| Verdicts | user intent only |

### 5. The real-person badge is the ADR 0041 machinery on new values

A `verified_real_person`-class claim is an `annotation`-namespace label
value on a `p` target, tallied from signatures the viewer received —
never from a claimed count — with the denominator display ("9 of the 12
people you trust most"), through the viewer's walk (direct evidence plus
two-hop damped propagation). Never a gate for anything. A quarantined
key's self-attestation counts zero; attestations are permanent public
linkability statements (all ADR 0041, unchanged). Role weighting applies:
`excluded` attesters weigh zero, `vouch` attesters weigh at full standing.

## Consequences

- New local storage: per-pubkey first-observation record (ingest side).
  Nothing new on the wire for the axis itself — it is recomputable, which
  is what makes it honest under ADR 0049 by construction.
- `PersonBlockValues` and the effect-preference machinery are unchanged;
  the acting predicate gains the structure-scaled rule once, and both
  consumers (feed seam, sender-standing ingest gate) follow.
- The two walls are pinned by tests, not comments: structure/role inputs
  in `feed_builder` scoring fail; a person flag writing an opinion axis
  fails; a role appearing in the 8803 vector fails.
- Parked, on the record: a structural `w` for *provable* contradictions
  (a trust-share that demonstrably does not derive from the sender's own
  published ratings) — the one negative structural fact that can exist in
  principle; ADR 0049's posture holds, build on a real incident. The
  serving-policy role consumer parks with the same Sybil note.

## Alternatives considered

- **Separate simplified moderation WoT** (PGP/RetroShare/VRChat blend as
  its own engine): rejected — the two-kernel shape above; everything the
  blend was after is achieved by one new evidence type in the one kernel.
- **PGP-style web-of-signatures as ranking input**: rejected — quadratic
  maintenance, dead at this scale; only longevity and continuity carry.
- **Hard attestation gate** (direct-trust attestations only): rejected —
  kills day-one (a newcomer's attesters overlap your walk at hop 2),
  re-decides ADR 0043's membership question in disguise, and one
  infiltrated edge silently defeats a gate while weighted-and-visible
  degradation shows its own manipulation.
- **Manual tier ladder beyond vouch/excluded** (VRChat's five ranks):
  rejected — the graded middle already exists as the WoT; a visible
  ladder reintroduces the grind and the pressure this vocabulary exists
  to avoid.
- **Structure as a feed-ordering input**: rejected — Wall 1.
