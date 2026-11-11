# Static audit and real-data calibration

Date: 2026-11-11

## Static findings

### 1. Rendezvous under relay failure

**Current behavior**

- `Convergence.converge` dials every new target before disconnecting any
  stale relay. If any target fails to connect, pruning is skipped entirely,
  so a slow or unreachable replacement never opens a connectivity gap.
- A pinned relay or a relay carrying a live subscription is never
  disconnected by convergence.
- `Healer.reroute` moves reads off a congested relay only when
  `NetworkView.BestAlternative` finds a genuinely better alternative.
- `canary.TickCanary` treats a query error as indeterminate, not as a
  content-loss miss, and only a successful reply without the target note
  counts as a miss.

**Failure mode**

- When no alternative exists, `reroute` is a no-op. The network stays on
  the old relay rather than silently moving to nothing, which is correct,
  but it also means a user with only bad options is left without a
  truthful "no known source" state at the routing layer.
- On a cold start after restart, `NetworkView.tagActivity` and the
  topic module's kind:30002 signals are in-memory only. The client can
  forget which relays previously served a tag well.

**Improvement direction**

- Issue 08's durable atlas (`tag_relay_activity`, `topic_signals`,
  `relay_health`, `retrieval_outcomes`) directly addresses this.
- The canary's "indeterminate" state should remain distinct from
  "empty"; the atlas should preserve that distinction on restart.

---

### 2. Data spread thin across many relays with mostly non-Hyfae users

**Current behavior**

- `widenThinLiteralTagFeed` queries the relays chosen by
  `RelaysByTagActivity` plus trusted topic signals, and only falls back
  to `network.DefaultBootstrapRelays` when no candidates exist.
- `tagActivity` is per-session in-memory only.
- Plain Nostr clients may publish no kind:10002 relay list and no
  kind:30002 topic signal, so they are invisible to coverage selection
  unless this node has directly observed their posts.

**Failure mode**

- On a network where the content of interest is spread across many
  relays used mostly by plain Nostr clients, Hyfae's candidates can be
  empty on first open. The feed then falls back to the bootstrap seeds,
  which may not carry that tag at all.
- A restart discards the observed tag activity that would have made the
  next attempt succeed.

**Improvement direction**

- Durable `tag_relay_activity` derived from observed events.
- Durable `note_origins` already exists; the atlas should use it as
  evidence.
- `topic_signals` persistence for the Hyfae-aware minority.
- The `#politics` topic-tunnel flow in issue 08 is the intended fix.

---

### 3. Ostracization of minorities

**Current behavior**

- Moderation is per-viewer and trust-weighted, not network-wide.
- `appliesTally` applies a label when the fused projected probability
  reaches `labelApplyP = 0.6`.
- One strongly trusted flagger's discounted flag can land at or above the
  apply cut.
- A wholly unscored friend-of-friend contributes benefit-of-the-doubt
  pseudo-evidence scaled by graph distance.
- `FeedEffects` applies `spam`, `nsfw` → hide, `off-topic/<tag>` → detach,
  `cw-*` → blur, and everything else → badge.
- The community check tally has a cross-camp gate: prominent requires a
  pair of habitual dissenters among the agreeing supporters. Moderation
  labels do **not** have an equivalent gate.

**Failure mode**

- A majority cluster inside a viewer's trust graph can hide or detach a
  minority author's posts without any cross-camp support requirement.
- A stranger outside the graph contributes nothing, which prevents
  outside brigading but does not prevent in-group majority ostracism.

**Improvement direction**

- Add a cross-camp requirement before a harmful label can reach the
  applied tier, or
- cap majority-only harmful labels at the prompt tier, or
- require at least one habitual dissenter among the labelers before
  hide/detach acts.

This is a policy-variant question, not a code bug.

---

### 4. Guided bot attack

**Current behavior**

- `WoTEngine.IngestBulk` rejects a sender below
  `Config.IngestThreshold = 0.1`.
- A bot ring starting with no trust cannot write to the peer matrix.
- `community.checkVerdictsWith` weights each voter by the viewer's
  fact-checking expertise score and applies ticket 10's dependence
  discount, so a clone chorus counts like roughly one voice.
- `EmissionLimiter` bounds per-sender coordination-signal volume.
- Relay congestion and migration notices are gated by
  `NetworkView.trusted`.

**Failure mode**

- A guided bot ring that first behaves normally can acquire real trust
  and then coordinate.
- Moderation flag votes do not have the community check's cross-camp
  gate.
- The 180-day WoT half-life is long relative to a short harassment
  campaign.
- Once trusted, a bot ring can influence relay migration and congestion
  notices even though those signals are trust-gated.

**Improvement direction**

- Apply the dependence discount to moderation flag votes as well as
  community check votes.
- Add a cross-camp gate to applied-tier moderation labels.
- Consider a shorter decay or a per-axis cooldown for coordinated
  action.
- Keep the emission limiter budgeted per sender, not per campaign.

---

### 5. Echo chamber lock-in

**Current behavior**

- `feed_builder.go` explicitly guards against this:
  - `defaultBoDShare = 0.3` reserves feed space for unrated in-graph
    authors;
  - `interestBoostScale = 0.25` caps taste-based reordering;
  - `derivedAgreeSplitMin/Max = 0.25/0.75` prevents one side from
    monopolizing the agree/disagree split;
  - `authorSpreadSlots = 3` prevents one author from monopolizing slots.
- `FeedRankParams.TagWeights` can still tilt within a pool, but pool
  quotas are structurally untouched.

**Failure mode**

- The guard is a composition rule, not a guarantee of cross-camp
  exposure. If the held corpus itself is homogeneous, the builder can
  still fill the batch from the richest same-camp pool.
- The backfill rule explicitly allows the richest pool to fill
  shortfalls, which is desirable for feed completeness but can mask
  diversity loss.

**Improvement direction**

- Scenario suite should measure cross-camp exposure as a ratio, not
  just feed presence.
- If the ratio fails, the fix is probably a diversity quota or a
  discovery-ring injection, not a change to the ranking constants.

---

### 6. Bullying — a person-directed pile-on

This is the owner's clarified meaning: actors on the network pick on one
person, as happens to gay and trans people on the Internet. It is not
merely one post carrying a bad label.

**Current behavior**

- Comments, mentions, reposts, and ratings are ordinary notes and rows.
- The comment module notifies the root author when someone comments.
- `moderation.flagPerson` stores a public person label.
- `moderation.personFlags` reports those labels as trusted or untrusted
  per viewer.
- Person labels never act on their own; they are profile badges.
- Only a **self-signed** key-compromised alarm hides an author from a
  viewer's feed. A third party cannot quarantine a person.
- `effectFor` maps only:
  - `spam`, `nsfw` → hide;
  - `off-topic/<tag>` → detach;
  - `cw-*` → blur;
  - everything else → badge.

**Failure mode**

- A coordinated group can pile on one person through many individually
  mild hostile comments, reposts, and person labels without any
  automatic acting effect.
- A label value such as `harassment`, `bullying`, or `hate` is only a
  badge under the current effect map.
- There is no target-centric aggregation across comments, mentions,
  ratings, and person labels.
- The target can mute individuals, but the network has no notion of
  "this person is under a coordinated pile-on."

**Improvement direction**

- Treat person-directed harassment values as an acting effect, not only
  a badge.
- Add a target-centric pile-on state derived from:
  - distinct attackers;
  - reply burst rate;
  - mention density;
  - repost amplification;
  - person-label concentration.
- Apply the cross-camp gate before any person-level hiding, so a
  majority cannot simply bury a minority.
- Keep the target's own ability to mute and to read the network intact;
  the goal is harm reduction, not silencing the target.

## Real-data calibration sources

### Coordinated reply attacks

[Pote, Elmas, Flammini, and Menczer
(2025)](https://arxiv.org/html/2410.19272v1) studied 43 state-sponsored
influence operations on Twitter:

- 17,873,714 IO replies;
- 44,425 IO accounts;
- 15,256,547 targeted tweets;
- 1,763,084 distinct targets.

For targeted tweets with five or more IO replies:

- 15,016 targets;
- 96,041 targeted tweets;
- median of 8 coordinated replies per targeted tweet;
- median 3-hour delay from target tweet to coordinated reply;
- 54 targeted tweets received more than 1,000 replies;
- primary targets were journalists, news media, state officials, and
  politicians.

Raw dataset:
<https://zenodo.org/records/13896309>

This is the best available empirical template for the bullying scenario:
burst size, delay distribution, and target type.

### Twitter abusive behavior dataset

[Founta et al.
(2018)](https://arxiv.org/abs/1802.00393) released a large crowdsourced
dataset characterizing Twitter abusive behavior. It provides label
distribution across abusive, hateful, spam, and normal tweets.

Use:

- base rate of abusive and hateful content;
- class imbalance for the pile-on scenario;
- a realistic ratio between toxic and ordinary replies.

### Hate speech and offensive language

[Davidson et al.
(2017)](https://huggingface.co/datasets/tdavidson/hate_speech_offensive)
released the standard hate-speech / offensive-language / neither corpus.

Use:

- label-value distribution for `hate`, `offensive`, and neutral
  content;
- calibration of moderation tiers and prompt thresholds.

### Echo chambers and polarization

Relevant public studies and datasets include political-polarization and
retweet-network analyses such as the 2023 Nature Human Behaviour study of
Twitter polarization and echo chambers.

Use:

- cross-camp exposure ratio;
- retweet-graph modularity;
- in-group/out-group reply ratio.

These calibrate the echo-chamber scenario's pass criteria rather than
absolute tweet counts.
