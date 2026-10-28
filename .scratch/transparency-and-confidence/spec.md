# Transparency and rating confidence

Status: spec draft (grilling closed 2026-10-17; awaiting the user's
confirmation before ticketing). Grown out of the gamification
analysis session: "users should know what posts are being hidden,
who tagged and why the tags are there" (transparency tree) and
"people should not be scared but encouraged to rate" (confidence
tree), plus the standing principle the user stated mid-grilling:

> People should feel they are not discouraged from voicing their
> opinion, that it matters, that small contributions (tags, cw,
> fixes, wiki) can be a huge help.

## Tree 1: Transparency — hidden content and tag provenance

### Hidden content: inline affordance + central log (both)

Wherever a verdict hides something, the surface shows a minimal
"N posts hidden" affordance that expands to WHAT was hidden and
WHY (which verdict, whose); every such affordance links into one
central hidden-content log screen listing everything the user's
verdicts have excluded across feeds — muted authors, blocked tags,
trusted-flag-excluded posts (media-flags 02 when it lands) — with
reasons and one-tap undo (unmute, unblock tag, unflag).

Verdict-by-verdict shape:
- **Blocked tags**: today's tombstone is the per-instance
  explanation; the log adds the reviewable whole.
- **Muted authors**: no tombstone (a person verdict is a standing
  choice, not a per-post event — the recorded ticket-01 decision
  stands); the LOG is where mutes become reviewable: one section,
  "hidden by your mutes," every muted author, unmute from there.
- **Media-flag exclusions** (media-flags 02): the feed's inline
  "N hidden" row is REQUIRED for this verdict — silent exclusion of
  trusted-flagged posts would be the anti-transparency failure the
  user flagged. The row expands to the excluded posts and the
  flag/flagger behind each. This applies to M1's notification
  budget too (see the gamification analysis): a collapsed
  notification flood shows in the hidden log as one row, so the
  silence is never invisible — silent in the moment, auditable in
  the log.

### Tag provenance: who tagged and why

- **Post labels** (the "why is this flagged" panel): the existing
  trusted/untrusted postLabels split surfaced as an expandable
  panel on the post — the person-flags badge row's shape, the same
  trusted-side-only rendering rule.
- **Community tags** (the user's distinct-color requirement): a
  community-added tag is a public label event on the POST target
  (the label machinery's e-target form, a tag-shaped value),
  trust-evaluated by every reader exactly like every other verdict
  — the user's own correction of the "private overlay" draft:
  public on the wire, evaluated by each reader's trust, applied at
  read time. The author's tags and community tags merge at read
  (attachTags today merges the author's stored set; community tags
  join through the label read) and render DISTINCTLY — a different
  color/marker so "the author's tag" and "the community's tag" are
  never confused. Below the reader's trust threshold in the tagger:
  not rendered at all (the standing untrusted-never-renders rule).
- **Attribution**: a community tag renders with its strongest
  contributor's provenance on tap ("added by X" — the labeler the
  reader trusts most among that tag's adders).
- **Ratings**: deliberately NOT a rater-list wall — ratings render
  as the aggregate compass (the gamification analysis's
  no-public-counter rule; the events are public wire facts anyone
  can inspect, the card shows the reader's own aggregate view).

## Tree 2: Rating confidence — encouraged, not scared

The verified starting fact: rating.rate publishes a signed public
kind:8801 event (agreement+quality, post and author tagged); the
trust VECTOR share is friend-scoped, but the raw events are
fetchable by anyone. The decisions:

### What we say (b): honest framing, in the rating sheet

One plain line in the rating sheet's UI: a rating is your judgment
for your feed that travels publicly and feeds the trust your
friends see. No pretense of anonymity; no scary legalese either —
the network's honesty IS the confidence builder. Deliberately NOT
offered: anonymous/private rating mode (the user chose (b)+(c) —
non-attributable ratings would gut the endorsement machinery and
the troll defenses the gamification analysis documented).

### How it pays (c): the reward loop

- Rating recomputes your trust → your feeds and rails genuinely
  improve (the similar-posts backlog's whole mechanism; the feed
  builder's pools re-classify). The UI should make the causality
  visible: post-rating confirmation points at what changed
  ("updated your trust in X under #go").
- Education: the compass's two axes get a first-run explanation
  (agreement = did they convince you, quality = was it well made —
  the axis meanings in one line each, once).

### Impact feedback (the user's mid-grilling addition, Q5)

A LOCAL impact digest through notification.raise (private, no
public counter, nothing farmable): "your cw flag on that image is
now shared by 4 people you trust," "your suggested tag was
adopted," "your wiki fix was endorsed." The count is adoption BY
PEOPLE THE CONTRIBUTOR TRUSTS, never raw volume — a troll's ring
adopting its own contributions does not register, because the ring
is not in the contributor's... wait, it IS in the ring members'
trust for their own contributions — the guard is that each digest
counts only adoption by accounts the CONTRIBUTOR's own trust graph
accepts, so a ring reading its own members' contributions sees
its own echo (acceptable: they're the only audience it reaches
anyway, the echo-chamber-not-amplifier result) while a REAL
contributor's digest counts only genuine, trusted adoption.

### What this tree deliberately is not

- No anonymous ratings (would break endorsements + troll defenses).
- No public contribution counters or badges (the gamification
  line: every public number is a farmable surface).
- No author-facing rating visibility beyond the existing radar/
  reputation surfaces (aggregate, viewer-relative).

## Ticketing sketch (after confirmation)

1. **Transparency vertical**: the hidden-content log + inline "N
   hidden" affordances (blocked-tag tombstones link in, mutes gain
   their review surface, media-flags 02's exclusions and M1's
   collapsed floods land in the log when those land).
2. **Community tags**: the e-target tag-label form, read-path
   merge with distinct rendering + provenance, trust-gated.
3. **Confidence pack**: the rating-sheet honesty line, the
   post-rating "what changed" confirmation, first-run compass
   education, the impact digest (notification.raise).

## Comments

- 2026-10-25, subjective-logic grilling: the confidence tree's
  "your small contributions matter, and here is how much" now has a
  formal carrier — the uncertainty dimension u of the opinion
  calculus lands as code in `.scratch/subjective-logic` (ticket 02
  ships the read: one rating collapses u from 1 toward the prior
  weight, forty barely move it). **Display decisions stay owned
  here** — when the Confidence pack is built, the honest arithmetical
  answers ("your first rating moves this author's trust a lot
  right now") come from u, not from invented counters; and the
  farmability rule holds untouched: u is the viewer's own, never a
  public number. See `subjective-logic/map.md` decision 14.
