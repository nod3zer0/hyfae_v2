# 02: Trust-weighted flagging and the vote tally — moderation's missing middle tier

Type: grilling
Status: resolved

## Question

Absorbs next-horizon issue 04 (trust-weighted flagging) — re-charted
here because the readiness check made it ship-blocking.

Today a single trusted flagger (trust ≥ 0.1, the flagThreshold in
moderation.go) applies a label that renders as a badge on the post
card. There is no vote accumulation and no "needs more votes" tier:
moderation either fires on one trusted flag or stays invisible, so for a
test group it over-fires (one flag = labeled) and under-fires (strangers
never accumulate into anything).

Decide the way forward. The absorbed ticket carried drafted
recommendations that were never confirmed — they are input, not
decisions:

- **Tally rule**: trusted flaggers apply by default; stranger flags
  surface as votes that change ordering, never visibility. What is the
  stranger-vote threshold for the middle tier, and what does the middle
  tier *do* (badge variant? count shown? demotion in feed rank)?
- **Per-namespace effects** (from the absorbed draft): spam →
  hidden-behind-reveal; NSFW → blurred; off-topic → demote-in-rank
  only. Confirm or redesign — note the read-modification UI for
  hidden/blur does not exist yet (badges only).
- **Undo semantics**: does ignoring a friend's flag write a negative
  signal event, or stay client-local? (Draft: recorded both ways —
  client-local immediately, plus a first-class negative-flag signal
  event as evidence about the flagger's judgment.)
- **Shared label code**: three hand-rolled kind:1985 constructions exist
  (wiki endorse/debunk, twitter tag-repair, moderation). Extract a
  `pkg/v3/labels` package? Widen the label table's target with a
  target-kind column in the same migration?
- **The `appreciation` namespace**: exists in the CHECK constraint with
  zero writers and zero readers. Keep and wire, or remove (ratings are
  the positive signal, labels the negative)?

Boundary (common-vision, settled): no admin moderation, no
network-wide removal, filter-only WoT flags — the design lives inside
these walls.

Ship-blocking by the settled triage.

## Comments

## Answer

**Resolved 2026-09-29, grilling rounds 1-2 (user answered every question;
/implement invoked as final confirmation):**

**1. The tally — weighted, not counted.** Replaces the binary
trusted/untrusted split of handlePostLabels:
- A flagger at/above flagThreshold still applies a label outright.
- Below threshold, labels accumulate per (post, value) with weight:
  the flagger's per-tag trust **in the tag being flagged**, boosted by
  prior flagging-endorsement (this node or its friends agreed with
  their flags before), plus **benefit of the doubt**: unscored people
  inside the follow graph get a small nonzero weight scaled by graph
  distance (closer = heavier; a direct friend-of-friend's lone flag
  never applies a label, but three of them reach the middle tier).
- Low-trust flags surface interactively: "someone flagged this as
  'spam' — agree / disagree?" Agree casts a signed vote (label applies
  for the voter, the vote's weight counts), and **raises the flagger's
  trust-for-flagging and their trust in the tags they flagged**;
  disagree lowers both. Votes are published events — distributed
  collaborative scoring.
- The middle tier IS the agree/disagree prompt with the flag count.

**2. Effects — value-based, extensible base set.** nsfw -> blurred;
off-topic -> the tag detaches from the post at read time (the post
leaves that tag's feed — edits what the tag is); spam ->
hidden-behind-reveal; unknown values -> badge only. Poster self-labels
allowed for own-content values (nsfw, future spoiler etc.), never
off-topic. Settings kill-switch for acting effects.

**3. Undo — distributed, not device-local.** The user: "as answered in
q6, its distributed collaborative system this is needed." Dismissal is
the disagree vote: a published event that decrements the flagger's
flagging-trust and the tags-they-flagged trust. (Supersedes the
absorbed ticket's both-ways draft and my client-local recommendation.)

**4. Shared label code — yes.** Extract pkg/v3/labels (NewLabel/Parse),
migrate the three hand-rolled kind:1985 call sites (moderation flag,
wiki endorse/debunk, tag-repair); no table widening (scope stays with
post/revision targets).

**5. appreciation namespace — stays.** The user wants versatile labels;
future positive labels possible. Current purpose: moderation, content
warnings, content improvement.

**Map impact**: ticket 05 (functional-expertise trust axis) unblocks
with a NARROWED scope — the agree/disagree flagging-trust accrual IS
moderation-expertise accrual and lands with this ticket's
implementation (minimal viable schema: per (viewer, flagger) and per
(viewer, flagger, tag) flagging-trust); ticket 05's remaining question
is the general schema (seed/leech contribution behavior, combination
rules, visibility) built around what the flagging accrual establishes.

## Implementation (2026-09-30)

Landed end to end: `pkg/v3/labels` extracted (Build/Parse over
kind:1985, namespaces ugc/annotation/appreciation); the weighted
tally in moderation (labelWeight = max(overall WoT, flagging-trust
axis) + `flag:<value>` axis, plus graph-distance benefit of the doubt
at 0.03/distance for unscored in-graph flaggers, clamped [0,1]);
apply tier = any trusted carrier OR tally >= 0.1 OR self-label,
prompt tier = tally >= 0.03 with the agree/disagree row; kind:8825
vote events (tags e/p/L/l, content `{"agree":bool}`) with trust
accrual ±0.2 on both axes persisted in the WoT self vector
(SaveSelfRating), foreign votes gatekept on the voter's WoT score >=
flagThreshold (IngestBulk philosophy); value-based effects (nsfw and
cw-* blur, spam hide-behind-reveal, `off-topic/<tag>` read-time tag
detach in the post module's feed assembly via the sibling
DetachedTags seam, unknown = badge) with the settings kill-switch
(moderation.effects) and a moderation_sheet tag picker for
`off-topic/<tag>`; wiki labels migrated onto the shared package.

**Deviations from the resolution, ruled by the user mid-implementation
(2026-09-30 live test):**

- **Label multiplicity**: answer 4's "no table widening" referred to
  target kinds (post/revision scope); the user found one label per
  (post, labeler) actually replaced the previous — "e.g. you can have
  multiple CWs" — so post_labels' PK was widened to (post_id,
  labeler_pubkey, namespace, value) with a data-preserving rebuild
  migration (ensureLabelValueColumn: existing rows keep all their
  labels). Same-value relabels stay latest-wins with the
  stale-replay guard.
- **CW is value-based blur**: the user extended the effect set —
  every `cw-*` value blurs like nsfw (these values evolve quickly;
  no code change per new warning). moderationEffectFor on the
  frontend.

Alongside the ticket-02 work the user's same live test prompted the
ticket-01 regression fix recorded in ticket 01's file, and charted
tickets 08 (aliasing) and 09 (load-more wantlist buttons).

**Code-review fixes (2026-09-30, /code-review over both overnight
commits):** (1) The self-label rule only rejected off-topic — an
author could self-label their own post `spam` at weight 1; community
verdict values (spam, illegal) are now rejected for self-labels too,
with a message explaining self-labels are for own-content warnings.
(2) A vote row whose labels read raced empty sent an empty labeler to
the backend (guaranteed rejection); it now stays quiet for a retry.
(3) The stale "this module never hides anything on its own" comment
corrected (DetachedTags is the documented exception, behind the
kill-switch). Interpretation kept, recorded here for review: the
flagging-trust axes key on the label VALUE (`flag:spam`,
`flag:off-topic/golang`), reading the ticket's "per-tag trust in the
tag being flagged" as the label's l-tag (NIP-32 labels are tags; the
off-topic value already encodes the flagged tag) — per-value
subsumes per-tag for the one value where the tag matters.

## Implementation (2026-10-19, engine lifecycle — ADR 0030)

The ticket's other half — flags *bending the walk* — landed engine-side
after the sim proved the blindness (hyfsim runs 2/3: flags propagated
into label stores, feeds unchanged). Recorded in
`docs/adr/0030-flags-as-proposals-trust-honored-in-feed.md`:

- **Per-viewer effect seam**: post resolves moderation's
  `FeedEffects(ctx, postID) → (hidden, blurred, detached)` beside the
  existing DetachedTags seam; all four handleFeed branches and
  discovery run one weighted pass **before capFeed** (hidden posts
  never spend a page slot), including the filterless All branch — the
  one the home timeline and the sim snapshots read, which makes
  honored-flag reach decay measurable. `post.get` by id is untouched;
  the kill-switch now stops hiding while the verdict stays reported.
- **Effect base set keyed on the value alone** (namespace would sort
  severity, not meaning): `off-topic/<tag>` detach, `spam`/`nsfw`
  hide, `cw-*` blur via the new `PostWithEngagement.Blurred` wire
  field, anything else badge. Per the stakeholder's scoping call this
  **overrides the 09-30 frontend stance of nsfw-as-blur**: nsfw joins
  the hide set; `cw-*` is the warning vocabulary. Frontend table
  convergence is follow-on work.
- **Domain-aligned judgment**: a third trust axis
  `flag:tag/<primary-tag>` (disjoint from value axes), blended 50/50
  into the flagger's weight — the same flagger, same value, opposite
  tallies across two domains
  (`TestModeration_DomainStandingRepricesTheSameFlagger`). Wiki
  targets have no primary tag and keep the pre-domain weight.
- **Votes vote on votes**: foreign votes now move the flagger at
  `voteTrustStep · foreignVoteScale(voterTrust)`,
  `foreignVoteScale(t) = 0.5 + clamp01(t)/2` — gate decides whether a
  foreign vote counts, trust decides how far. This deliberately
  re-pinned `TestModeration_ForeignVoteGatedOnVoterTrust` from the
  full 0.2 step to the scaled value.
- **Voter skill**: every vote cast accrues +0.1 on the voter's own
  three axes (positive-only, unconditional — a dissent earns practice
  too); recorded only on the voter's node, never on a stranger's
  behalf, consumed outward through the ordinary self-vector share.
- **Live-seam routing**: `adjustFlagTrust` writes through rating's
  exported `ApplyTaggedTrust` when provisioned (live engine + store +
  debounced whole-vector trust share — the broadcast is
  change-triggered only, and run 2's mute reporters were the
  evidence); without rating the direct write still accrues, locally.
- Ruled semantics, on the record: no author exemption (your own walk
  honors your own trusted input; retraction reverts), flaggers honor
  their own applied label, the 0.1 prune cliff means a domain row
  distrusted under 0.1 reads absent and the weight defaults back to
  the global price.

Tests: `TestModeration_HonoredFlagHidesFromFeed`,
`_CwFlagBlursNotHides`, `_PromptTierFlagIsProposalNotEnforcement`,
`_EffectsKillSwitchStopsHiding`, `_VoterAccruesJudgmentSkill`,
`_ForeignVoteAccruesFlaggerNotVoter`, `_DomainAxisIsolatesJudgment`,
`_DomainStandingRepricesTheSameFlagger`, `_VoteBroadcastsFlagTrust`,
`_FlagTrustAccruesWithoutRatingEngine` (+ in-package
`moderation_internal_test.go` for the pure helpers).

## Comments

- **2026-11-21, live review finding — the apply path is broken on main.**
  The full backend suite (`go test -tags sqlite_fts5 ./...`) fails ~10
  moderation tests, all with the same signature: a trusted tally that
  should apply never does — `TestAppliesTallyRule`,
  `TestModeration_VoteEqualsFlagInRowMass` ("two trusted flags never
  applied"), `TestModeration_ExcludedVotersVerdictWeighsNothing`,
  `TestModeration_ThinAxisEvidenceStopsDraggingTheWeight`,
  `TestModeration_BoDAlonePromptsButNeverApplies` ("the scored
  believer's row never applied"),
  `TestModeration_CoFlagRingDiscountsButLoneFlaggerDoesNot`,
  `TestModeration_PostLabelsBatchMatchesSingle`,
  `TestModeration_CommunityTagsTrustProvenanceAndBatch`,
  `TestModeration_EffectPreferencesRetuneVerdicts`,
  `TestModeration_AppliedHideLogAndShowAnyway` ("the applied spam
  verdict did not hide the post"), and the media-label family.
  The Prompt tier still computes (Tally values render in the failure
  dumps); the step that promotes a prompt to an applied verdict does
  not fire. Downstream product effect: wayfinder ticket 02's hide,
  ticket 12's applied-hide log, and every acting effect are inert on
  main. Not a verdicts regression — the block-and-report ticket 03
  work touches neither the tally nor the apply path; this predates it.
  Needs its own ticket with a bisect against the last green run.
