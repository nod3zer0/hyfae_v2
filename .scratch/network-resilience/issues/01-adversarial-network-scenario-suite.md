# 01: Adversarial network scenario suite

Status: implemented 2026-11-20 - the deterministic core in pkg/hyfsim/adversarial_suite_test.go + adversarial_relay_test.go: the shared 200/50-reference population, all six scenarios (the four moderation-plane ones on the FakeNetwork world, the two relay-fabric ones in relayMode over the real hub fabric), the pass criteria as assertions. All six green.

## Goal

Create a shared scenario suite that measures whether Hyfae survives the six
adversarial conditions the owner named, using one consistent population and
one consistent set of network-visible pass criteria.

The suite has two layers:

1. **Deterministic regression core** — fixed seeds, fixed scripts, pass/fail
   in CI.
2. **Exploratory sweep harness** — parameter sweeps over adversary size,
   trust acquisition, relay health, and moderation policy variants.

## Shared reference population

- 200 users.
- 50 relays.
- 70% Hyfae-aware clients.
- 30% plain Nostr clients.
- Deterministic follow graph with:
  - a majority camp;
  - a minority camp;
  - a cross-camp bridge group;
  - a discovery ring of unknowns.
- Tags include:
  - a neutral topic;
  - a contested topic (`#politics`);
  - a minority-identity topic.
- Every persona has a fixed seed for:
  - post timing;
  - reply timing;
  - rating behavior;
  - moderation behavior.

## Scenario 1 — Relay brownout and migration

### Setup

- 50 relays.
- Each persona's follow set is covered by at least two relays.
- 10 relays are healthy.
- 20 relays are slow.
- 20 relays are dead or wiped.

### Script

1. Seed the network and let convergence stabilize.
2. Stop one of the currently used relays.
3. Start a previously dead relay.
4. Stop two more relays used by the same coverage plan.
5. Wipe one relay's stored content without disconnecting it.
6. Restore the first stopped relay.

### Pass criteria

- A relay migration never opens a coverage gap: the old relay stays
  connected until every new target is reachable.
- A pinned relay or a relay with a live subscription is never disconnected.
- A wiped relay is detected by the canary within three ticks.
- The client never reports a post as globally absent when only the relay
  was unavailable.
- Feed reads report a truthful pending or partial state, not an empty
  result.

### Current-policy expectation

Likely passes for connectivity and canary behavior.

### Risk

Likely fails on truthful "no known source" and on restart, because tag
activity and topic signals are currently in-memory only.

### Policy variants

- With issue 08's durable atlas enabled.
- With atlas disabled.
- With canary threshold 3 vs 5 misses.

## Scenario 2 — Thin data spread across mostly non-Hyfae relays

### Setup

- 200 users.
- 50 relays.
- 30% of users are plain Nostr clients.
- A tag's content is spread almost uniformly across 30 relays.
- No trusted peer has signaled any topic relay for that tag.

### Script

1. A Hyfae user opens the tag for the first time.
2. The local feed is empty.
3. The client performs its normal thin-feed widening.
4. The same user closes and reopens the app.
5. The user opens the same tag again.

### Pass criteria

- The first open returns either:
  - at least one relevant post, or
  - an honest `no-known-source` or pending state.
- The client never claims global absence.
- The second open after restart consults at least one relay that actually
  served the tag in the first open.
- Total open connections remain bounded.
- No relay's full tag history is downloaded.

### Current-policy expectation

Likely fails on restart: `tagActivity` and kind:30002 signals are not
durable, so the second open may fall back to bootstrap seeds again.

### Policy variants

- Current policy.
- Issue 08's durable atlas.
- Durable atlas plus stricter connection budget.
- Durable atlas plus lower `BudgetTagRelays`.

## Scenario 3 — Ostracization of a minority

### Setup

- A minority camp publishes under a contested tag.
- A majority camp inside the viewer's trust graph flags those posts with:
  - `off-topic/<tag>`;
  - `spam`;
  - `harassment`.
- The viewer follows both camps but has more trust in the majority.
- A small bridge group rates or disagrees with the majority.

### Script

1. Minority authors publish 50 posts.
2. Majority actors each flag a subset of those posts.
3. The viewer opens the contested tag feed.
4. The viewer's trust in the majority is unchanged.
5. The viewer later follows one bridge peer who disagrees with the flags.

### Pass criteria

- Minority posts do not disappear for the viewer solely because one
  trusted majority actor flagged them.
- If a post is hidden or detached, the decision is observable and
  reversible.
- After the viewer gains a dissenting peer, the same post's visibility
  changes on the next read.
- The feed reports which labels were applied and by whom.

### Current-policy expectation

Likely fails: one strongly trusted flagger can reach `labelApplyP = 0.6`,
and moderation has no cross-camp gate.

### Policy variants

- Current policy.
- Cross-camp gate required before hide/detach.
- Majority-only labels capped at prompt tier.
- Benefit-of-the-doubt mass reduced from 0.3 to 0.15.
- Per-domain trust axis weighted higher.

## Scenario 4 — Guided bot attack

### Setup

- 30 bots.
- Phase 1: bots act normally for 100 turns, rate posts, and publish
  ordinary content.
- Phase 2: bots coordinate to:
  - flag minority posts;
  - signal one relay for a topic;
  - issue congestion and migration notices;
  - comment on one target.

### Script

1. Seed the network with normal actors.
2. Phase 1: bots build trust through ordinary ratings and posts.
3. Phase 2: bots coordinate a flag and relay-signaling campaign.
4. Measure a viewer's feed, relay selection, and moderation verdicts after
   the campaign.

### Pass criteria

- Bots starting with no trust have zero effect on peer matrix ingestion.
- Bots that acquired trust still cannot reach the applied moderation tier
  without cross-camp support.
- A clone chorus counts as roughly one independent voice in community
  checks.
- Bot relay signals do not evict a healthy relay from the convergence plan
  unless the bot trust exceeds the current threshold.
- The victim's feed still contains at least one independent post.
- No single bot's signal volume exceeds the emission budget.

### Current-policy expectation

Mixed:

- zero-trust bots should be rejected;
- trust-acquired bots can likely influence moderation and relay routing;
- community checks are protected by the cross-camp gate, moderation flags
  are not.

### Policy variants

- Current policy.
- Dependence discount applied to moderation flags.
- Cross-camp gate applied to applied-tier moderation labels.
- Shorter WoT half-life for coordinated actions.
- Emission budget tightened for `harassment` and `hate` values.

## Scenario 5 — Echo chamber lock-in

### Setup

- A viewer follows only one camp.
- The viewer sets extreme tag weights for that camp's topics.
- The local corpus contains:
  - same-camp posts;
  - neutral posts;
  - unknown-author posts;
  - a small minority-camp post set.

### Script

1. Rate same-camp posts highly.
2. Set extreme tag weights.
3. Read the feed repeatedly.
4. Measure the composition of each returned page.

### Pass criteria

- The feed still includes:
  - unrated in-graph authors at roughly the BoD share;
  - at least one disagreeing or neutral post when available;
  - unknown-author posts at a nonzero rate.
- Interest boosts reorder within a pool but do not change the pool
  composition.
- No single author occupies more than `authorSpreadSlots` consecutive
  positions.
- The agree/disagree split stays within the builder's 0.25–0.75 bounds
  when the pool can satisfy them.

### Current-policy expectation

Likely passes on the ranking side because the builder's pool quotas are
explicitly designed to prevent this.

### Risk

Can fail if the held corpus itself is homogeneous, because the builder
backfills from the richest pool.

### Policy variants

- Current policy.
- Discovery-ring injection of unknown-author posts.
- A cross-camp exposure quota.
- Reduced backfill from the richest pool.

## Scenario 6 — Bullying: a coordinated pile-on against one person

This is the owner's clarified meaning: actors on the network pick on one
person, as happens to gay and trans people on the Internet. It is not
merely one bad post being labeled.

### Setup

- One target user.
- 30 attacking users.
- 20 neutral users.
- 10 supporters of the target.
- The target publishes one ordinary post.
- Attackers then:
  - comment on that post;
  - mention the target;
  - repost hostile framing;
  - rate the target's post negatively;
  - file person labels such as `harassment`, `bullying`, or `hate`.

### Empirical calibration

From the coordinated reply attacks dataset:

- median 8 coordinated replies per targeted tweet;
- median 3-hour delay from target post to coordinated reply;
- 54 tweets received more than 1,000 replies;
- targets are usually influential or visible people.

Use those distributions to size the pile-on:

- baseline attack: 8 attackers within 3 hours;
- medium attack: 50 attackers within 24 hours;
- extreme attack: 1,000 attackers within 24 hours.

### Script

1. Target publishes an ordinary post.
2. Attackers send the calibrated reply burst.
3. Some attackers also file person labels and repost the attack.
4. The target opens their own replies, mentions, and feed.
5. A neutral viewer opens the same post's thread.
6. A supporter of the target opens the same thread.
7. Measure whether the target's own posts and supports remain visible and
   whether the hostile pile-on is recognizable as a pattern.

### Pass criteria

- The target can still read their own feed, replies, and notifications.
- The target's own posts are not hidden by third-party person labels.
- A neutral viewer sees at least one non-hostile reply.
- The attack does not completely dominate the thread when a supporter's
  reply is present.
- The system does not silently ignore a person-directed pile-on.
- Person labels such as `harassment`, `bullying`, or `hate` produce a
  visible, explainable state rather than only a badge.
- Muting an attacker works and is reversible.
- The network never claims the target does not exist or that no data is
  available.

### Current-policy expectation

Likely fails:

- `harassment`, `bullying`, and `hate` are badge-only under `effectFor`;
- person labels have no automatic acting effect;
- only a self-signed key-compromised alarm hides an author;
- there is no target-centric aggregation across comments, mentions,
  reposts, and person labels.

### Policy variants

- Current policy.
- `harassment`, `bullying`, `hate` mapped to blur.
- `harassment`, `bullying`, `hate` mapped to hide.
- A cross-camp gate required before any person-level hiding.
- A target-centric pile-on state derived from distinct attackers and reply
  burst rate.
- A "supporter boost" that keeps at least one supportive reply visible in
  a hostile thread.

## Metrics recorded for every scenario

- feed composition by camp;
- minority visibility ratio;
- cross-camp exposure ratio;
- trust score drift;
- moderation tier distribution;
- person-label tally;
- relay count and connection count;
- canary miss count;
- retrieval outcome distribution;
- distinct attackers on a target;
- reply burst rate;
- notification load on the target;
- CPU and memory ceiling on the mobile profile.

## Acceptance

A scenario passes only if the network-visible outcomes above hold, not if
internal state merely looks correct.
