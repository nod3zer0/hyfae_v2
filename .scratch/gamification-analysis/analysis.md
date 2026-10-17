# Gamification and abuse analysis: how the network rewards, how it can be gamed

Status: analysis complete, awaiting user read. This is Q4's
deliverable — a threat model plus a positive-incentives read, no
code. Every code claim below was verified against the tree on
2026-10-17 (file:line pinned where it matters).

The framing both halves share: hyfae has **no points, badges,
streaks, or engagement counters anywhere in the codebase** — the
Compass (per-tag trust) is the only score, and it is reader-local:
your trust in an author is YOUR vector, computed from YOUR ratings
and YOUR friends' shared vectors. That changes the entire
gamification calculus, because the thing a troll can usually farm
(a global, visible number) does not exist here. What exists instead
is a set of LOCAL read-side verdicts. The question this analysis
answers: what can a bad actor still achieve, and what does the
network give good actors in exchange?

---

## PART 1: The threat model — what a troll can and cannot do

### T1. Self-praise: rating your own posts

**The vector.** `handleRate` (rating.go:674) validates only the
axis ranges; there is NO author==self check — you can rate your own
post quality 1.0. The rating lands in `ratings` and feeds
`AverageQualityForAuthorTag(rater=self, author=self, tag)`.

**Why it mostly doesn't work.** The trust that matters is in the
RATER's vector: your self-ratings raise your trust IN YOURSELF
under that tag — a claim nobody else's engine reads. Your trust in
you is not my trust in you: my engine computes my vector from MY
ratings and my friends' shares. A troll's self-praise is a private
delusion, not a public score. (ADR 0008's separation of rater-side
trust from author-side trust is the structural defense.)

**Where it leaks.** Two places:
1. **The feed builder's stranger pool** (feed_builder.go:53): an
   unrated stranger gets benefit-of-the-doubt placement in tag
   feeds — the troll's fresh posts surface to strangers regardless
   of self-ratings, but ALSO equally regardless of them. Self-
   ratings don't help here; the stranger pool is placement, not
   score. Actual exposure is bounded by the reader's own quota
   dials (PoolStranger share).
2. **Cross-device restore**: the self vector travels to your other
   devices, carrying the self-praise with it. Still private.

**Residual risk: LOW.** The one honest gap: the kind:6/7 ingest
guard exists ("self-repost is noise," endorsements.go:142) because
reposts DO travel publicly — self-reposts could otherwise fake
social proof. That guard is in place; rate-your-own-post has no
guard because it needs none (private vector).

### T2. Trust-circle capture: sybils friending the target's friends

**The vector.** Trust propagates exactly 2 hops (ADR 0009, revised
in common-vision 15): my trust in a friend, weighted against their
directly-shared opinion. A sybil farm that befriends the right
people could shape what those people's friends see.

**Why ADR 0009 deferred sybil defense.** "Nothing in the relevant
literature is non-vacuous below ~10⁴ nodes" — at thesis scale, the
attack costs more than it returns. This is a recorded decision, not
an oversight, and the analysis endorses it for the current
lifecycle.

**Residual risk: LOW today, grows with network size.** The tripwire
to watch: when the network's real-user count makes friend-graph
ingress cheap (a signup wave), the 2-hop bound stops being a
defense by itself. Re-open then, with the tripwire metric being
"friends-per-account distribution" — sybil farms have a
recognizable shape (many edges, few rated opinions).

### T3. Rating brigades: coordinated low-quality/downvote floods

**The vector.** N identities all rate one author's posts 0.0
quality, or mass-dispute their posts in one tag.

**What stops it structurally.**
- The victim's trust is per-rater: a brigade's N ratings only
  enter MY vector if I trust the raters. A stranger brigade's
  ratings arrive through... the untrusted side (flagThreshold
  0.1 — moderation.go:114 and the same split personFlags uses).
  Their flood lands as untrusted flags that never render.
- Wrongful disputes cost the disputer: `disputePenaltyFactor 0.5`
  (rating.go:87) — resolve-invalid halves the DISPUTER's trust in
  that tag. A dispute brigade that files garbage against a good
  author burns its own members' standing with anyone who resolves.
- Ratings are one-per-(post, rater) — PK (post_id, rater_pubkey),
  schema.sql:108 — so volume requires volume of identities, and
  each identity is worthless until trusted.

**Where it still hurts.**
- **Attention is the real target.** A brigade doesn't need to move
  trust; it needs the victim to SEE the flood. Notifications
  (notification module) currently notify per event; a harassment
  wave is 100 notifications, not 1. Mitigation candidates (all
  read-side, all local): rate-limit per-source notification
  delivery (a muted sender already produces zero — dm.go's
  handleIncoming returns nil; the generalization is a per-author
  notification budget), and collapse-by-source in the notification
  center (one row per brigader, expandable). Both ride existing
  machinery.
- **The friend-scoped share inverts**: if the victim's OWN friends
  are the brigade (the realistic harassment shape — people you
  know), the ratings ARE trusted. Nothing mechanical stops a
  friend-turned-troll; the tools are the person-verdict layer
  (unfollow → their shares leave your vector; mute → their words
  leave your reads). This is by design — the network cannot
  distinguish "brigade" from "my friends genuinely turned on this
  person," and pretending to would be a central-authority claim.

**Residual risk: MEDIUM for the attention-flood half, LOW for the
trust-manipulation half.** The flood half is the one worth a
ticket now (per-author notification budget).

### T4. Tag-feed spam floods (the meme-spam case)

**The vector.** The same image or garbage post posted under #go a
hundred times by fresh identities; tag feeds become landfill.

**Existing teeth.** The feed builder's quota interleave with author
spread (authorSpreadSlots=3, feed_builder.go:36) means one author
cannot fill a feed even before ratings — the flood is interleaved
into the stranger-pool share. Blocked tags and mutes remove whole
topics/authors from the reader's feeds.

**Incoming teeth (already specced).** Media-flags ticket 02: a
trusted spam flag on the hash excludes posts carrying it from tag
feeds. This is precisely the cross-sharer signal spam needs — the
flood's one weakness is that it reuses the same object.

**Residual risk: LOW once media-flags 02 lands; MEDIUM in the gap
before it.**

### T5. Engagement farming via controversy (outrage economics)

**The vector.** The classic: post something enraging, harvest
disagreement ratings and quote-reposts. Outrage is the default
gamification of every network with a public engagement counter.

**Why hyfae's shape blunts it.** There is no public counter. A
post's "engagement" visible to ME is: my own compass view, my
friends' shared agreement (only if they chose to share), repost/
reaction counts (kind:6/7 are public wire facts — this IS a
counter, see leak below). Quality is not a like-button: rating
something low-quality is a judgment that goes into my private
vector, not a public downvote. The troll's harvest is structurally
smaller: no ratio to screenshot.

**The leak.** Repost counts and reaction counts ARE public and
render on cards (attachEngagement). Controversy-farming can still
chase reposts. Mitigation candidate (decision for you): rank tag
feeds by quality-weighted ordering (the builder already does —
PoolRatedGood/Disagreeing/Bad are quality pools, not engagement
pools) and keep engagement counts de-emphasized or hideable per
user. The builder's pool architecture already puts low-quality and
outrage-bait in the right pools when ratings land; the gap is
pre-rating (stranger pool) — bounded by quota dials.

**Residual risk: LOW-MEDIUM.** The one real change worth
considering: whether engagement counts should render at all, or
whether per-user "hide counts" is a cheap, local reading choice
that removes the farmer's only scoreboard.

### T6. The Compass's own score being gamed: quality-inflation rings

**The vector.** A ring of mutually-trusting accounts rate each
other quality 1.0 in every tag, then their posts surface high in
each other's — and any outsider's — tag feeds.

**What stops it.** The ring only controls THEIR vectors. For an
outsider's feed, the ring's authors carry trust = whatever the
outsider's engine computes from the outsider's own ratings and
friends — the ring's self-love is invisible to it. For the ring's
own members, they've built a mutual echo chamber, which is its own
punishment (their feeds fill with their own propaganda — the
network doesn't owe them diversity).

**Where it leaks.** The escalation path: ring members can also
dispute legitimate disputes against ring posts... and lose 0.5x
trust per wrongful resolution. And wiki escalation (quality >
0.3 → suggest merge) can be ring-driven — the wiki's own
revision/endorsement gates apply there (out of this analysis's
scope; recorded as a wiki-side follow-up question if you want it
examined).

**Residual risk: LOW.** The ring is an echo chamber, not an
amplifier — because amplification requires the reader's trust, and
the ring has no way to buy it.

### T7. The notification/attention channel as the target (cross-cutting)

Every vector above shares one thing: the troll's cheapest win is
not trust manipulation, it is ATTENTION. Attention in hyfae flows
through: tag feeds (quota-bounded, quality-pooled, blockable),
the notification center (currently unbounded per-source — see T3),
DMs (muted at save, listed muted as of today's fix, refused both
directions), and mentions (backlinks — a mention flood into
notification is the same per-source budget question as T3).

**The single highest-leverage mitigation in this whole analysis**:
a per-source notification budget (e.g. N notifications per author
per day, excess collapsed into one "more from X" row). Local,
read-side, no central authority, rides the existing notification
module + the mute gate's precedent.

---

## PART 2: The positive half — what good actors get

The mirror question: an empty incentive landscape is itself a
gamification failure. What does hyfae give the good contributor
today, and what should it?

**Today's honest answer:**
- **Real, valuable**: rising per-tag trust in the vectors of
  everyone who rates you well — the network's actual currency.
  Your posts surface in the feeds of people whose trust you've
  earned, ranked above stranger-pool content. This is the deep
  reward, and it's the right one: influence flows from judgment,
  not volume.
- **Thin, visible**: trust is currently nearly INVISIBLE to its
  holder. The profile shows reputation (radar chart, wot history)
  — the trust-surfacing effort already noted this gap. A
  contributor cannot easily see "I am now trusted in #go" — the
  reward lands but doesn't announce itself.
- **Missing**: any moment of "this rated well" feedback for the
  AUTHOR (the rater gets compass confirmation; the author gets
  nothing unless they look). No milestones, no streak-shaped
  anything (good — streaks are the troll's friend too), no
  contribution surface.

**Recommendations for the positive half (decisions for you):**
1. **Surface the trust the holder earns** — the trust-surfacing
   effort's own territory; this analysis only endorses it as the
   highest-value positive-incentive work, because the reward
   already exists and is merely invisible.
2. **An authored-post quality digest, NOT a live counter**: a
   local, periodic roll-up ("this week, your #go posts averaged
   0.8 from people you trust") — private, no public number to
   farm. This rides notification.raise's local-filed shape.
3. **Deliberately NO public counters beyond engagement counts**:
   every public number is a gamification surface. If any new
   public metric is ever proposed, the bar is "can a troll farm
   it?" — engagement counts (T5) are the existing borderline case
   and the hide-counts reading choice is the standing mitigation.

---

## Part 3: Ranked mitigations (all within the standing architecture)

| # | Mitigation | Rides | Effort | Priority |
|---|---|---|---|---|
| M1 | Per-source notification budget (collapse flood into "more from X") | notification module + mute precedent | small | **high** — the one unbounded attention channel |
| M2 | Media-flags ticket 02 (trusted spam flags exclude from tag feeds) | already specced | specced | **high** — closes T4 |
| M3 | Hide-engagement-counts reading choice (per user, local) | post card render | small | medium — removes T5's scoreboard |
| M4 | Trust-visibility surfacing (the holder sees their earned per-tag trust) | trust-surfacing effort | medium | medium — Part 2's main gap |
| M5 | Authored-posts quality digest (local, periodic) | notification.raise | small | low-medium — nice, not urgent |
| M6 | Sybil tripwire (friends-per-account distribution watch) | none — analysis-only now | none | deferred per ADR 0009 — revisit at scale |

**Explicitly rejected as out-of-architecture**: global bans,
proof-of-personhood, centralized rate limits, public reputation
scores. The network's stance is that every verdict is personal and
every enforcement is read-side; the analysis found no threat that
justifies breaking that stance.

## Follow-up (same session): transparency and confidence

The user's follow-up asks ("users know what posts are being hidden,
who tagged and why"; "not scared but encouraged to rate"; "small
contributions can be a huge help") grew into the companion spec at
`.scratch/transparency-and-confidence/spec.md` — Part 2's fleshed-
out form plus M1's interlock resolved (a silently-collapsed
notification flood is auditable in the hidden-content log, so
silence in the moment does not mean invisibility). The impact-digest
design (M5 grown) lives there. See that spec for the settled trees.

## What I need from you

1. Read Part 3's ranking — confirm or reorder.
2. T3's open design question: should the per-author notification
   budget be silent (excess simply collapsed) or visible (a
   "muted-volume" indicator)? My recommendation: collapsed
   silently — the troll gets nothing, including the satisfaction
   of knowing they were throttled.
3. T5's open decision: hide-engagement-counts as a per-user
   reading choice — in, or backlog?
4. Whether M1 (notification budget) should be ticketed now or ride
   the next UX pass.
