# Implicit endorsement and cold start

Spec origin: user proposal (grilling session, 2026-02), converging 22 questions.
One coherent cold-start package: implicit endorsement -> per-tag trust, a
RetroShare-style retention policy, and a bounded discovery feed.

## Problem

Hyfae's trust model only ingests first-person compass ratings. Most of the
nostr world will never use the compass: mirror bots repost content from
celebrities and news stations, and ordinary users express judgment with plain
reposts (NIP-18 kind:6) and reactions (NIP-25 kind:7). A hyfae node with a
small user base therefore has no signal for most accounts, and its users
cannot collaboratively judge the rest of the network. Separately, cold start
is broken in two ways: an empty follow graph means the feeds show nothing
(and the old global firehose behavior that filled that gap was the freeze
bug), and local cache growth is unbounded.

## Decisions (locked in grilling)

Q1  Implicit support = plain kind:6 repost + kind:7 with content "+" or
    empty. Implicit opposition = kind:7 with content "-". All other reaction
    contents (emoji etc.) are ignored - no sentiment guessing.
Q2  Both mechanisms, A as foundation. A: a reposter's implicit signals
    become their (derived) ratings, feeding per-tag trust for the reposter.
    B: derived ratings flow through the existing peer-weighting path, so
    trusted friends' reposts weight content judgments - collaboratively
    judging the rest of the internet.
Q3  Only accounts connected to our graph (self, follows, peers via
    wot_peers) can accumulate implicit-derived trust. Unconnected bots get
    nothing. Implicit signals are damped vs compass ratings and
    implicit-derived per-tag trust is capped below what explicit ratings
    can build.
Q4  No direct trust credit for the reposted post's author. The author only
    rises through peer weighting (Q2's mechanism B).
Q5  Visible in the UI: counts on post cards, derived rows marked in history
    surfaces, per-person "supports X in tag T" view as follow-up.
Q6  NIP-09 deletes retract the derived signal (delete row, recompute).
    Event age is not a cutoff; the ratings-table created_at guard
    discipline applies.
Q7  Derived signals are rows in the existing ratings table with a new
    source column (compass | repost | reaction). One recompute/collapse/
    retraction path. Local-only rows: never published in the self-vector
    broadcast.
Q8  Derived rows never enter our broadcast self-vector. Each node derives
    locally from the public wire (kind:6/7 events are public); friends'
    aggregates still reflect derived influence through the trust values
    they receive.
Q9  Tag attribution: the target post's tags, all of them, at implicit
    weight - identical to a compass rating on that post, just damped. When
    the original post is not held, parse tags from the raw event embedded
    in the kind:6 content.
Q10 Wire split: follow-scoped authors sub carries kinds [1, 6, 7]. Global
    other-kinds sub drops kind:6 entirely (stranger reposts are noise we
    do not derive from; net smaller pump despite adding kind:7). Kind:7
    never rides the global sub.
Q13 Frontend computes page size from viewport (fit + buffer, e.g. 15 fit
    -> ask 20); backfill asks for the next page of the same size. Backend
    keeps a hard ceiling clamp (100).
Q14 Count-based retention budgets: default ~100 posts per friend, ~200
    per subscribed tag. Global defaults, per-scope overrides supported in
    the schema from day one.
Q15 Eviction never touches own posts or posts you rated (compass or
    derived) or commented on. Evictable: others' posts, others' comments,
    others' compass ratings, derived rows. Orphan sweep after eviction:
    comments/ratings/derived rows whose target post no longer exists are
    deleted.
Q16 Backend owns the retention policy (retention.get / retention.set
    ops); eviction runs opportunistically at startup and on scope changes
    (follow add/remove, tag subscribe/unsubscribe). Frontend gets a Storage
    settings section: two numeric fields for the defaults, cached-posts
    readout.
Q17 (superseded in part by Q20) Follow-scoped sub [1, 6, 7] plus global and
    discovery subs because of cold start.
Q18 Eviction order within an over-budget scope: oldest first.
Q19 Settings keys: retention.defaults (JSON {per_friend, per_tag}) and
    retention.overrides (JSON map "friend:<pubkey>" | "tag:<tag>" ->
    count). First-cut UI edits defaults only; per-scope override wiring is
    schema-ready, UI-deferred.
Q20 Discovery feed: kind:1 only, live-tail since (one cycle back), stored
    in notes flagged as discovery, bounded ring (~150 newest posts, oldest
    first trim, no protection rules). It can never freeze the app: the
    frontend pages in bounded chunks.
Q21 Discovery surfaces as a dedicated tab, always available; an empty-ish
    All feed shows a "discover people" pointer card, never silently mixed
    strangers.
Q22 Discovery posts live in the main notes table (flagged), so existing
    community-average and wot-weighted read paths evaluate them - strangers
    may already be rated by friends or friends-of-friends. Evaluation data
    arrives through the existing global ratings sub (8801-8804).

## Non-goals / deferred

- Emitting kind:7 ourselves or a lightweight endorse gesture: future
  ticket, may implement later (Q12).
- Per-person "supports X in tag T" view (Q5c): follow-up UX design round.
- Per-scope retention override UI (Q19): deferred, schema-ready.
- Sentiment inference on arbitrary reaction content: out of scope.

## Implementation notes (settled from code during implementation)

- Damping constant 0.5 of a compass rating; implicit-derived per-tag
  trust cap 0.5. Both tunable in wot.Config.
- Follow-scoped authors sub gains kinds 6 and 7 alongside 1.
- Global other-kinds sub drops kind:6 from its kind list.
- Derived ratings: source column on the ratings table; derive hook on the
  ingest path for kind:6/7 events from followed authors (followed = the
  only derivable set per Q3).
- Trust recompute paths unchanged: derived rows are ordinary rating rows
  once written.
- Ratings sub (8801-8804) is stranger-legitimate and unchanged: it is what
  makes Q22 evaluation of strangers possible.
- Storage of discovery posts: flag on the notes table (source? discover?)
  - pick from code; ring trim by created_at oldest-first; excluded from
    feeds' ranked queries by default (feeds read non-discovery only).
- Frontend page-size computation: viewport height / min card height + 5
    buffer; same size for backfill pages; hard backend ceiling 100.
- apidocgen regeneration after new ops (retention.get/set, discovery
  queries) - TestAPIDoc_IsUpToDate must stay green.
