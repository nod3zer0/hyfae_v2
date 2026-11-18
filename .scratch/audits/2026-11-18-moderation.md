# Hyfae v2 moderation audit — 2026-11-18

Read-only design analysis of the moderation mechanism: flagging (post /
person / media labels) and the places trust orders outcomes (label tallies,
prompt/apply tiers, inbox and roster ordering, feed effects). No code changed.
Line numbers refer to `backend/pkg/v3/modules/moderation/` unless noted.

**Resolved 2026-11-18** — every finding went through grilling (rounds 1–3);
decisions and the ticket list live in
[.scratch/moderation-ux/spec.md](../moderation-ux/spec.md) § Moderation
hardening. Corrections landed here: M4 (agree label-write ruled a bug),
M5 (settings-driven), M7 (facts corrected — wiki/community retired, act-count
self-accrual has no Jøsang grounding; ruled: delete self-write + extend
alignment to tag-trust comparison), H4 override (show-anyaway flow).

Mechanism recap (what is true today): one flag = one `flagEvidenceMass` (1.0)
assertion discounted by the viewer's fused trust opinion of the flagger
(higher-P of overall/`flag` axis → 0.7 shrink toward `flag:<value>` → 0.5
blend with `flag:tag/<primary-tag>`); unscored in-graph flaggers get
benefit-of-doubt pseudo-evidence 0.3/graph-distance (≤2 hops); self and
author self-labels apply at weight 1. Row P ≥ 0.6 applies, ≥ 0.55 prompts,
else badge-only. Votes (kind:8825) accrue the flagger on three axes; the
voter accrues positive-only skill; voter alignment is scored against the
viewer's own vote (subjective-logic ticket 14). Exclusion gate zeroes an
excluded flagger everywhere (moderation-ux ticket 05).

## High

### H1 — A label opinion has no disbelief side: nothing can un-apply a verdict
- Affected: `labelContribution` (moderation.go ~1014) returns R-only evidence
  on every branch (`DiscountOpinion(bT,dT,uT, {R:1})`, BoD `{R:…}`, self
  `{R:1}`); `tallyRow.evidence.Add` accumulates belief only; `appliesTally`
  cuts at P ≥ 0.6. `wot.DiscountOpinion` (wot/wot.go:543) produces W only from
  the *reported* claim's disbelief — a flag is a pure assertion, so W is
  always 0.
- Failure: a (post, value) row's P is structurally bounded below by the 0.5
  prior. A disagree vote never touches the row — it only decrements the
  flagger's axes, which shrinks *that flagger's* discount on later re-reads.
  Concretely: one unscored direct-follow flag (R = 0.3, P = 1.3/2.3 ≈ 0.565)
  pins the post in the prompt tier permanently; no quantity of disagree votes
  on that flag can move the row below 0.55. The only exit is the flagger's
  standing collapsing — which wrongly reprices *all* their flags, not the
  contested one. A trusted viewer who actively disagrees but doesn't cast a
  counter-label contributes exactly nothing to the verdict they dispute.
- Improvement options:
  1. Disagree votes add W mass to the (post, value) row at the
     voter-discounted mass (`Discount(voterTrust, {W: 1})`) — the row becomes
     a real two-sided opinion; agree/disagree become symmetric testimony.
     Safe under Thm-12.2 (adds uncertainty-weighted counts, no fabricated
     certainty). `flag_votes` already persists every vote (subjective-logic
     ticket 14), so the data exists at read time.
  2. Minimum: carry a dispute count on the row and render "N trusted viewers
     disagree" on the prompt row before the viewer votes blind.
- Test: disagree votes from trusted viewers drop a prompt-tier row below
  0.55 and an applied row toward the prompt band; a distrusted voter's
  disagree contributes ~0.

### H2 — Fixed-weight axis blends let thin opinions swing real weights
- Affected: `labelContribution`'s value shrink (0.3/0.7) and domain blend
  (`domainBlendWeight = 0.5`, moderation.go:181) mix opinions componentwise
  regardless of how much evidence each axis carries.
- Failure: a domain opinion built from ONE disagree vote (⟨b 0, d 1/3, u 1/3⟩)
  blends at the same 0.5 weight as one built from thirty. Worked example:
  flagger overall ⟨b .7, d 0, u .3⟩ → lone-flag contribution P ≈ 0.617
  (applies). Blend in one thin domain disagree: blended ⟨b .35, d .167,
  u .317⟩ → contribution P ≈ 0.570 — the post drops out of the apply tier.
  Two thin domain disagrees ≈ 0.559 — a strong flagger is effectively
  neutralized in that domain by two cheap votes. Symmetrically, one thin
  domain agree inflates a weak flagger. The ticket-15 lesson applies
  verbatim: blend weight should scale with confidence c = 1 − u.
- Improvement: weight each leg by c = 1−u (confidence-weighted mixture, the
  same shape ticket 15 proposes for quality fusion); re-cut constants, don't
  share. Domain and value legs stay whole when absent (unchanged).
- Test: thin-axis immunity — N thin disagree votes move the weight less than
  the same disagreement expressed with thick evidence; anchors in the
  `labelPromptP` comment survive.

### H3 — Benefit-of-doubt is the cheapest hide lever on the board
- Affected: `benefitOfDoubtMass = 0.3` ÷ graph distance (moderation.go:142),
  fired whenever the flagger has no trust evidence anywhere; the follow graph
  is 2 hops (`followGraph`).
- Failure: distance-2 membership (one friend's follow) is 0.15/flag with zero
  earned standing. Seven distance-2 accounts flagging one post: R = 1.05 →
  P = 2.05/3.05 ≈ 0.67 → applied hide for that viewer. One distance-1
  unscored account prompts alone (0.565 ≥ 0.55) — and per H1 that prompt row
  never decays away on its own. Flood-control caps emission volume, not the
  viewer's decision load: each prompt is an interactive row competing for the
  viewer's attention.
- Improvement options (stackable):
  1. Cap BoD's share of a row: BoD mass may not exceed half the row's
     evidence, so apply always requires at least one scored believer.
  2. Scale BoD by edge quality (follow age, reciprocity) instead of raw
     distance.
  3. Per-flagger prompt budget (N prompt rows surfaced per session/day);
     aggregate the rest into one "K low-trust flags" row.
- Test: adversarial scenario — 7 fresh distance-2 accounts cannot apply a
  label on a viewer with zero scored evidence; with one scored believer the
  arithmetic changes; prompt budget caps surface rows.

### H4 — Community-applied hides are invisible
- Affected: `FeedResponse.hidden` counts mutes + blocked tags only
  (transparency-and-confidence ticket 01 resolution); `moderateUntagged`
  (post/post.go:2759) drops hidden posts before the cap with no tombstone,
  no count, no log entry. `hiddenLog` lists only the viewer's *own* verdicts.
- Failure: the applied-tier hide is the strongest thing moderation does, and
  it is the only hiding action with no trace: blur wears a badge, mute is in
  the log, a trust-applied hide is silent. The viewer cannot ask "why don't I
  see this post?", and cannot notice a flagging campaign against an author
  they follow. The data exists (`postLabels`, `FeedEffects` already computed
  it before dropping the row).
- Improvement: extend the feed hidden summary and `hiddenLog` with
  applied-tier rows — which value(s), carrier count, their trust — linking to
  the post's `postLabels` read. Decide the override story: flagger-level
  exclusion exists; a post-level "show anyway" local verdict is new design
  surface (owner call). Cross-ref transparency-and-confidence ticket 02.
- Test: a post hidden by an applied spam tally produces a hidden-summary row
  and a log entry; kill-switch off restores it and the row updates.

### H5 — Flags can be neither retracted nor outlived
- Affected: the op list (moderation.go:580+) has flag/flagPerson/flagMedia
  but no withdrawal; latest-wins is per (post, labeler, ns, value), so a
  flagger who changed their mind can relabel to another value but never
  remove one. No decay: rating's author history has a 180-day half-life
  (rating/decay.go); label evidence is eternal.
- Failure: a wrong or outdated flag is permanent force. The tally re-reads
  current trust, so discounting drifts, but the row's R mass never ages and
  never retracts; a post improved via the improve-flow keeps its old flags
  on the original forever with no re-review path.
- Improvement: signed label retraction — the repo already has three
  precedents (rating's NIP-09 `ingestDeletion` for derived rows, kind:8805
  alias withdrawal, topic's re-issue edition). Cheapest consistent shape:
  kind:5 deletion naming the label event, honored like rating's. Plus
  per-label age decay on evidence mass (same half-life convention as
  rating/decay.go) or a stale-applied re-confirm prompt ("this spam flag is
  8 months old — still right?").
- Test: retraction removes the flagger's evidence from the next read without
  erasing history; decay halves a stale flag's contribution per period.

## Medium

### M1 — Inbox ordering drifts from the settled design and evicts under flood
- Affected: `ListAllPersonLabels` orders `created_at DESC` cap 30
  (repository/sql/queries/person_labels.sql:38); moderation-ux ticket 03
  settled "unresolved-first, then most-trusted flagger".
- Failure: a burst of newer low-trust labels buries older unresolved ones;
  emission caps bound what a stranger can *store*, not the inbox surface.
  The trust-ordered decision surface was the point of the ticket.
- Improvement: implement the settled ordering (viewer-vote state is already
  computed per row); add the per-row vote split from `flag_votes` (exists
  since ticket 14) so the viewer sees "3 agreed, 1 disagreed" before voting.

### M2 — No independence discount on tallies (machinery already exists)
- Affected: tally fusion adds discounted evidence per flagger; the
  co-rating dependence machinery (`CoRatedStats` → `independenceWeight`,
  `discountedSum`) is used for friend testimony and check votes
  (subjective-logic/dependence-and-rank.md) but not here.
- Failure: a ring that always flags together counts ~linearly; H3's Sybils
  and camp-uniform pile-ons both read as independent corroboration.
- Improvement: pairwise co-flag discount inside the row loop or
  `labelContribution` — n = posts both flagged, c = conflicting values, same
  smoothed `(c+1)/(n+2)` shape, floor at thin history (= 1). Local data
  (`post_labels`, `flag_votes`) suffices; no new ingestion.
- Test: N identical-ring flags with high co-flag correlation fuse to
  materially less than N independent ones; thin-history pairs unaffected.

### M3 — Displayed trust is not the weight that acts
- Affected: wire `FlaggerTrust` = overall engine score; the acting weight is
  the fused blend (overall/`flag` max → 0.7 value → 0.5 domain). Ticket 06
  adds flag-axis standing to the roster; the inbox and profile moderation
  tab still show overall only.
- Failure: a flagger acting hard through the value axis with mediocre overall
  trust (or the reverse) reads inconsistent to the viewer managing them.
- Improvement: surface the per-label contribution `Weight` (already computed
  on `TrustedLabel`) wherever a flag row shows a number next to an effect.

### M4 — Agree = full-strength co-flag (policy call)
- Affected: `applyVote` on agree writes the voter's own label row — weight-1,
  undiscounted, identical to having flagged it themselves.
- Failure: one click both endorses the flagger and asserts the label at full
  evidence. A viewer who agrees "that's spam-ish, good catch" without wanting
  to carry the flag is recorded as a carrier.
- Improvement options: split endorse (vote mass only, sub-unit mass, no label
  row) from co-flag (explicit second action), or keep and document — this was
  the ticket-02 resolution ("the label applies for the voter"), so it is an
  owner decision, not a bug. If kept, consider making the voter's own row
  decay-readable as vote-derived rather than a first-class flag.

### M5 — An author's own nsfw warning hides their post
- Affected: self-labels allow nsfw at weight 1 (TestModeration_SelfLabelRules)
  and `effectFor(nsfw) = hide` (ADR 0030 re-pin); cw-* is the blur vocabulary.
- Failure: the author warning their own content gets it *hidden* from every
  effects-on feed, not blurred — the own-warnings case reads as self-censorship
  by the warning mechanism. Community-carried nsfw hiding is intended;
  self-carried warnings arguably follow the cw rule.
- Improvement: key the effect on carrier kind (self → blur) or steer
  own-content warnings to cw-* values. Owner call.

### M6 — The domain leg is whichever hashtag the author listed first
- Affected: `postPrimaryTag` returns `n.Tags[0]`.
- Failure: the author's tag ordering decides which domain prices the
  flagger's judgment; multi-tag posts ignore the rest; untagged posts skip
  the leg entirely (a flagger's earned domain distrust is invisible there).
- Improvement: for `off-topic/<tag>` values use the flagged tag as the domain
  (it is in the value); otherwise blend across the post's tags or use the
  reading context's tag when the read has one.

### M7 — Self-attested skill accrual (corrected in grilling round 3)
- Affected: `voteSkillMass` (0.5, positive-only) self-write in `applyVote`'s
  self branch — evidence about the voter themselves on the `flag` axes,
  inert locally (the engine tracks no self-edge) and consumed only through
  the self-vector share, discounted by each receiver's trust.
- Correction: the "cross-module convention" framing is dead — community
  (`checkVoteSkillMass`) and wiki (`wikiEditingSkillMass`) are retired
  modules (quality-performance audit H4), leaving moderation the only
  writer of act-count evidence about itself. No Jøsang mechanism supports
  positive-only accrual from act count; observational accrual already
  exists (subjective-logic ticket 14's `scoreVoterAlignment`). Cold start
  does not need the self-row: `labelContribution`'s max(overall, flag axis)
  weights a trusted-but-unobserved flagger through the overall leg.
- Status: open — owner direction is to drop it absent a Jøsang reason,
  with tag-trust comparison raised as the possible accrual source (that
  reverses ticket 14's settled no-implicit-verdicts rule and is a separate
  call). Resolution pending.

### M8 — Per-note trust rehydration on every feed pass
- Affected: `moderateUntagged`/`detachOffTopic` call `FeedEffects` per note;
  each call runs `tallyLabels` → `wot.Rehydrate`. The batch seam
  (`tallyLabelsWith`, `postLabelsBatch`) exists; the feed leg doesn't use it,
  while the media leg already batches per page (`mediaEffects`).
- Failure: one engine rehydrate per candidate post per feed read (the fame
  sweep lesson: 210K rehydrations timed out), and each note's verdict reads a
  slightly different trust snapshot within one page.
- Improvement: batch the page — one rehydrate, one exclusion load, per-post
  tallies over it; matches `postLabelsBatch`'s existing shape.
- Test: feed read issues exactly one rehydrate; verdicts identical to the
  per-note path on a fixture.

## Low / owner questions

- Effect granularity: one kill-switch (moderation.effects). A per-effect
  preference (never hide / blur only / always ask) is cheap and matches the
  cw settings precedent.
- Cross-camp visibility: flag tallies can be camp-uniform; fact-checks
  ticket 12 adds a bridging signal for checks. Minimum for moderation:
  display-level diversity hint on applied/prompt rows; M2's discount is the
  structural version.
- Retaliation is bounded by design (a foreign vote moves the flagger only on
  nodes that trust the voter; a disagree on my flag costs the dissenter
  nothing on my node) — record as a property, no action.
- Person flags and votes are public wire events; the flagged subject can
  enumerate their flaggers (`personFlags` on self) and no notification fires
  for person labels (verified). Decide deliberately that this stays
  (notifying targets invites pile-ons; not notifying hides attacks — the
  detection half is network-resilience ticket 05).
- `hiddenLog`'s spec names an "unflag" undo that no op provides; with H5's
  retraction it becomes real — otherwise drop the name from the spec.

## Already covered elsewhere (do not duplicate here)

- Rater-weighted quality aggregation and confidence weighting: subjective-logic
  ticket 15 (feeds the same `0.7·avgQuality + 0.3·authorTrust` rank).
- Voter accuracy scoring: subjective-logic ticket 14 (done).
- Flagger exclusion gate, roster, detail, profile tab: moderation-ux 05–08.
- Person-directed pile-on aggregates: network-resilience ticket 05.
- Adversarial scenario suite: network-resilience ticket 01 (H3/M2 scenarios
  belong there).
- Community tags and confidence pack surfaces: transparency-and-confidence
  tickets 02–03.
- Emission budgets on labels/votes: flood-control ticket 01.

## Verification plan

Each improvement lands with an adversarial test at the tally seam: W-mass
un-apply (H1), thin-vs-thick axis evidence (H2), BoD cap (H3), hidden-row
accounting (H4), retraction/decay (H5), ordering (M1), ring discount (M2),
single-rehydrate feed pass (M8). hyfsim scenario reruns for H3/M2 against
the existing attack baselines (8 attackers / 3 h, 50 / 24 h).
