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
prompt tier = tally >= 0.03 with the agree/disagree row; kind:8805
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
