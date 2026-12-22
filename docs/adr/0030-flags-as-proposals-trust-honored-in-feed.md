# Flags are proposals; every viewer's walk decides their effect

Date: 2026-10-19
Status: accepted (amends ADR 0022; writes the lifecycle decisions the readiness ticket cited as "ADR 0026/0027" but which were never written)

## Context

ADR 0022 shipped the moderation *write* half — anyone can flag anything
with a signed kind:1985 label, tallies rehydrate from the wire — and
ticket 02 added the trust-weighted tally with its tiers. What neither
ever gave the flags was a *consequence*: the tally's verdict was a
report you could query, and the feed read it nowhere. hyfae-sim proved
the gap empirically — run 2 produced 63/63 coupled ratings and flags
that propagated into label stores, and the flagged posts sat in every
honoring viewer's timeline exactly as before, because the feed path
never consulted a label store and `Known()` is sign-blind. A flag that
changes no one's walk is a complaint box, not moderation.

The readiness ticket's framing (which cited lifecycle ADRs that exist
only as that citation — the real ADR 0026/0027 are the WoT automerge
and the signer port) is the decision this ADR writes down: anyone can
flag anything; a flag is a **proposal, never enforcement**; a viewer
honors flags from accounts *that viewer* trusts; a flag's weight is the
flagger's moderation skin-in-the-game × domain-aligned judgment —
"skill and not reputation"; per-domain distrust accrues on
disagreement; the decision-maker is a weighted vote, never a raw sum;
everyone who votes accrues judgment skill; the walk is **per-viewer**.

## Decision

**The effect is computed per viewer, at read time, through a sibling
seam.** `post` resolves `ctx.Module("moderation")` to a locally
declared `feedEffectsProvider` interface — `FeedEffects(ctx, postID) →
(hidden, blurred, detached)` — exactly the pattern post already uses
for the detacher: no cross-module import, a missing sibling degrades to
no effects. There is no global takedown anywhere in this design: the
flag's wire form (1985), the tally, and the verdict report are all
unchanged; only the reader's walk bends. `post.get` still returns a
hidden post to anyone who asks for it by id — hidden means *out of
this viewer's timelines*, never deleted, and the kill-switch
(`setEffects`) turns every effect off while the verdict keeps being
reported (`TestModeration_EffectsKillSwitchStopsHiding`).

**A value-keyed effect base set, not a vocabulary.** The effect is read
from the label's *value* alone — namespace-gating it would sort
severity, not meaning (ADR 0022): `off-topic/<tag>` → **detach** the
misapplied tag from that tag's feed (pre-existing semantics, now
internally routed), `spam` and `nsfw` → **hide**, any `cw-*` →
**blur** (`PostWithEngagement.Blurred`, the card's warning chrome),
everything else → **badge**. Tomorrow's coinage `cw-whatever` blurs
without a code change, the same extensibility stance the frontend's
dart label table already takes — this decision converges the engine
with that table and, per the stakeholder's scoping call, *overrides*
ticket 02's draft of nsfw-as-blur: nsfw joins the hide set; `cw-*` is
the warning vocabulary.

**The apply rule is the tally's, unchanged.** A value applies for a
viewer iff its weighted tally reaches `flagThreshold` (0.1), or one
carrier of it is trusted past the flag threshold outright, or it is the
author's own claim (`appliesTally`); the prompt tier (0.03) prompts and
never applies — `TestModeration_PromptTierFlagIsProposalNotEnforcement`
pins that a flag nobody has co-signed moves no furniture.

**Weight = skin-in-the-game × domain alignment.** The flagger's price
is `wot.Blend(flag, flag:<value>, 0.7)` as before, and that product is
then blended 50/50 (`domainBlendWeight`) with the viewer's standing
toward that flagger *in the moderated post's domain* — a third axis,
`flag:tag/<primary-tag>`, disjoint from the value axes by construction
(`flag:spam` scores judgment about spam; `flag:tag/spam` scores
judgment inside the spam topic). Unrated flaggers keep the
graph-distance fallback. The headline is arithmetic: the same flagger
with the same value tallies opposite for the same viewer across two
domains whose history differs
(`TestModeration_DomainStandingRepricesTheSameFlagger`).

**Votes are votes, not gossip, and they vote on votes.** Endorsing or
dissenting from a flag moves the flagger's flag-trust by
`voteTrustStep` (0.2) on all three axes — and a *foreign* vote (the
1985 vote event arriving from another node) counts only if the viewer
trusts the voter past the flag threshold, at the weighted step
`voteTrustStep · foreignVoteScale(voterTrust)`, where
`foreignVoteScale(t) = 0.5 + clamp(t,0,1)/2`: the gate decides whether
a foreign vote counts, the viewer's trust in the voter decides how far
it moves the flagger. That is the weighted-vote rule applied recursively
to the votes-about-flags layer — never a raw sum of arrivals.

**Everyone who votes practices.** Each vote cast accrues `voteSkillStep`
(0.1) on the voter's *own* node, on the same three axes, positive-only
and unconditional — a dissent earns the practice of judging exactly
like an endorsement does, and the penalty side of a verdict stays on
the flagger (`TestModeration_VoterAccruesJudgmentSkill`). Skill is
recorded nowhere but the voter's self vector: foreign votes never
accrue a stranger's skill on the viewer's node
(`TestModeration_ForeignVoteAccruesFlaggerNotVoter`). Its outward
consumer is the ordinary self-vector share: skill travels ADR 0028's
gossip, gated by each receiver's own price of the voter.

**An applied verdict stays reversible.** `moderation.vote` remains legal after the label crosses the apply threshold: Agree → Disagree → Agree publishes each new signed kind:8825 verdict and accrues the corresponding flagger evidence, while every vote (including dissent) accrues positive voter practice. `moderation.postLabels` annotates each carrier with `voteEligible` and the viewer's latest persisted `viewerVote`; an applied badge therefore opens the same verdict controls instead of becoming an irreversible lock. Disagreement is not event deletion: the viewer's earlier agreed label and all signed votes remain in history, and the fresh per-viewer tally is recomputed on read rather than pretending the flag was globally removed.

**All accrual rides rating's live seam.** `adjustFlagTrust` writes
through rating's exported `ApplyTaggedTrust` when the rating module is
provisioned — live engine, store, recalculation, and the debounced
whole-vector trust share in one call. This matters because the
broadcast is change-triggered only: an accrual written straight to the
store would sit unrouted until some unrelated rating re-fired the
share, which is exactly how run 2's reporters went structurally mute.
Without rating the direct write still accrues, locally, unshipped but
never dropped (`TestModeration_FlagTrustAccruesWithoutRatingEngine`;
the propagation itself: `TestModeration_VoteBroadcastsFlagTrust`).

**Every feed branch pays, before the page budget.** All four
`handleFeed` branches and discovery run one weighted pass *before*
`capFeed` — hidden posts never spend a slot, so suppression cannot hide
the fact that it suppressed. The filterless All branch moderates too
("'No filter' never meant 'no moderation'"), and it is the branch the
home timeline and the sim's snapshots read — which is what makes the
thesis claim *a flag this viewer honors decays the author's reach*
measurable from run artifacts.

## Consequences

**No author exemption, and flaggers honor their own flags.** The
stakeholder's blunt rule ships as-is: your own walk honors your own
trusted input, including your own applied label — flagging your own
post spam hides it from you too (self-labels apply outright, so there
is no way to *not* see your own admission; retraction reverts). If
this reads harsh, the warning vocabulary is the exit: `cw-*` keeps the
post in your walk, warned. A carve-out is a per-viewer product setting
away, and the seam makes it a one-line predicate.

**The prune cliff is inherited, not new.** The WoT engine prunes
self-vector rows below 0.1 at materialisation, so a domain row
distrusted under 0.1 reads as *absent* — and `wot.Blend` then defaults
the weight back to the viewer's global flag price. A flagger
discredited in a domain exactly to zero stands where they stood before
the domain existed. That is the same shrinkage semantics the
`flag:<value>` axes already ship with; no special case papers over it.

**Wiki targets go quiet.** The domain leg reads the moderated post's
primary tag via `notes.Get`; for revision-rooted flags there is no note
row, so the tag resolves empty and the weight stays the pre-domain
blend. Known, deliberate: a wiki page has no primary tag to price
judgment in.

**Costs.** Every feed candidate costs a moderation read — one
tallyLabels pass per candidate post before capping. This is the price
of per-viewer honesty: the verdict cannot be cached globally because
it is not a global fact. The pass reuses the existing rehydrated
engine, and it replaced (did not add to) the detacher's own pre-cap
pass, so the untaged and multi-tag branches do one weighted walk where
they previously did a detach-only one.

**Scope held.** Only `fn:moderation-action` skill gets a consumer
here. `fn:contribution`/p2p expertise skill keeps accruing and keeps
feeding the profile radar, but nothing this ticket wired reads it —
the axis machinery is proven on the moderation axis first.

**Open design calls, on the record.** Two moves were discussed and
deliberately *not* wired pending the stakeholder's word: (a) a honored
flag decaying the *author's* rank (reach beyond the hidden set —
currently decay comes only from removal from honored viewers' walks);
(b) re-firing a trust share when a receiver's price of a sender crosses
the ingest threshold after the sender's vector froze (run 2/3's timing
latch: one-shot reporters are structurally mute). Both are ADR-shaped
decisions in their own right; this ADR's mechanism is what makes either
measurable.

**Evidence.** The per-viewer claim falsifies or confirms from hyfae-sim
artifacts: the harness shows each persona what its walk did (flagged /
blurred markers in the observation), scripts votes as first-class
actions, and the report's honored-flags section counts hides, blurs,
detaches and voter-skill rows per persona — the suppression
differential between a trusted flagger's targets and an untrusted
one's is the number the thesis points at.

## Amendment (2026-12-22): shared safety vocabulary and warning policies

The built-in report starter set now distinguishes hate, threats, doxxing,
scams, malware, impersonation, malicious bots, manipulated media,
non-consensual sexual content, and CSAM from the original broad categories.
`threat`, `doxxing`, `scam`, `malware`, `nonconsensual-sexual-content`, and
`csam` join the post hide set; `hate` blurs; misinformation and manipulated
media remain badges by default. Person-label hide-author behavior stays
limited to the existing spam/harassment/bot/impersonation set. Explicit local
effect preferences and trusted custom definitions still override these bases.

The old automatic `cw-* → blur` rule is replaced by a viewer-local
show/blur/hide action policy with a configurable default for unconfigured
categories. Local alias → canonical synonym mappings affect composition and
response resolution, not signed bytes or the evidence keyed by another client.
Self-authored warnings follow the same policy; there is no hidden self-label
settings write.

New public posts may carry NIP-36 `content-warning` plus qualified
`content-warning` NIP-32 `L`/`l` tags on the signed kind-1 event itself. Hyfae
parses those categories as author-native warnings and applies the same local
action policy without manufacturing a separate community label or vote. NIP-32
kind-1985 labels remain the after-the-fact and community-proposed warning path.
