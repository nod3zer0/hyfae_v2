# Materialized pools — trust-first pool design

Status: IMPLEMENTED — pool axis cutover completed 2026-12-09 (redesign 2026-12-02; supersedes the first-draft pool set in history only)
Owner directive context: 2026-12-02 design session on feed building from the pools.

## Problem

The feed builder (`backend/pkg/v3/modules/post/feed_builder.go`, `buildFeed`)
rebuilds its pools from scratch on every feed request, and — the deeper
problem found in the 2026-12-02 review — its pool axis is wrong:

- **No trusted pool.** Pools classify by rating state, not author
  relationship. A followed, trusted author's new post competes in `bod`
  (30% share) with unknown in-graph accounts; trust only tiebreaks. New
  posts from people we follow and trust can go unseen.
- **BoD semantics inverted.** Today `bod` = unrated in-graph, `stranger` =
  unrated out-of-graph (backfill only, effectively invisible in composed
  tag feeds). Original intent: benefit of the doubt belongs to STRANGERS
  in tag feeds — people we have no data on. Showing their posts is how
  they get rated and enter the graph; the rating-system loop needs
  strangers visible, not hidden.
- **No frequency normalization.** The only anti-flood mechanism is the
  3-slot author-spread window. A firehose account still fills most of a
  page; an occasional poster gets no advantage. Desired: an occasional
  poster's post outranks a frequent poster's surplus.
- **Complexity without payoff.** The stance model's per-(tag, author)
  prediction exists mainly to assign unrated posts to agree/disagree
  pools — work that dissolves when unrated posts route by relationship.
- Plus the original materialization problems: per-request `wot.Rehydrate`
  and full recompute; scroll past page one leaves the pools entirely
  (no cursor over composed pages); content older than the window is
  permanently outside the pools.

## Principles (from the owner, 2026-12-02)

1. WoT trust is the primary signal — use it more, not just as a tiebreak.
2. Never miss new posts from followed/trusted authors.
3. Benefit of the doubt = strangers with no data, in tag feeds.
4. Pools exist to mix the feed correctly; normalize posting frequency
   between authors.
5. Simplify: the current builder is complex for what it delivers.

## Design

Materialized pools at write time; surfaces filter and compose at read time.
(Unchanged from first draft — see Write/Read path sections.)

### The pools — author-relationship axis (4 post pools + asks, replaces the 6)

1. **trusted** — the author is followed, or WoT trust ≥ threshold
   (default 0.5, resolved over the POST'S OWN tags). All their posts,
   rated or unrated; never gated by a quality floor — we chose to hear
   from them, and rating their posts ourselves is how their quality
   vector calibrates. Rank: trust desc, then recency desc.
   Fixes "we may miss new posts from people we follow and trust".
2. **rated** — posts with external ratings, author outside the trusted
   set. Rank: WoT-projected quality (crowd mean as fallback) × light
   trust weight. The floor dial splits this pool into visible and
   backfill portions (soft floor, unchanged). Agree/disagree LEAN is
   not a pool here — it is an interleave alternation ratio (below),
   which keeps the echo-chamber guarantee the adversarial suite
   asserts (scenario 5) without a dedicated pool.
3. **bod** — unrated, NO data on the author (not followed, never rated
   them, absent from the graph): strangers in tag feeds. A capped share
   (the trust/BoD dial) reserved so strangers are visible and rateable —
   the loop that grows the graph. Frequency-normalized and
   campaign-cluster-checked so it cannot be bought by Sybils.
4. **backfill** — rated below the floor, actively distrusted authors
   (< 0.15), and BoD overflow. Fills remaining slots only when the
   pools above cannot; distrusted ranks last inside it.
5. **asks** — items awaiting the viewer's input (owner decision,
   2026-12-02): person-flag verdicts (agree/disagree on a flag), alias
   prompts, feed-tuning prompts, and other "the system asks YOU"
   rows. Pool rows are polymorphic serveable items: the four post
   pools hold posts (author/trust/rate fields), the asks pool holds
   typed request rows (kind + reference id + asked-at + resolved
   flag). Rules:
   - bounded per page (default ≤ 1 slot), placed EARLY (the page's
     first slots — today's flag card already renders at the top of
     All; the pool makes that a composed rule on every surface);
   - answered/resolved at write time: the answer event removes or
     resolves the row — a resolved ask never re-serves;
   - rank: oldest-first (FIFO — old questions must not starve behind
     new ones); grill an expiry (a verdict asked weeks late may be
     worthless);
   - the asks pool is NOT dial-driven — attention asks are not
     composition taste. Quota: fixed small share, capped per page.

### Author fairness — replaces the spread window

Within each pool, candidates interleave AUTHOR-LEVEL: one post per author
per sweep, authors ordered by their best candidate; an author's later
posts wait for later sweeps. A rate multiplier (observed posts/author/day
from the store) tilts author ordering so an occasional poster's single
post outranks a frequent poster's surplus — "when someone posts
occasionally we want to see their post more than someone who posts
multiple times a day". The 3-slot spreadByCampaign author rule is
subsumed; the campaign-cluster check (normalized 80-char prefix across
DIFFERENT authors — astroturf) stays as a slot filter.

### Dials — remapped to the new model

- quality → the soft floor on the rated pool (unchanged meaning)
- agreement → the agree/disagree alternation ratio inside the rated
  pool's interleave (0.5 = even); the derived-AgreeSplit clamp machinery
  dies with the disagreeing pool
- trust → the trusted pool's share (replaces BoD share)
- recency → the READ HORIZON: how deep into each pool's ranked rows the
  surface read reaches (tight dial = newest-first slice of each pool,
  loose dial = full stored depth). A per-request filter, never store
  maintenance — candidacy is eviction's job, taste is the dial's.
- The `req.Quotas` explicit map stays as the extension point for future
  axes (ticket 04 answer 7) — ~10 lines, kept.

### Comments — excluded from pools by construction (pinned 2026-12-02)

Comments are kind 1111, posts kind 1; every pool-feeding read is
kind-scoped in SQL (ListNotesByTag and the census queries — "a comment
copies its root's tags for rating credit, so a plain tag-only query
would mix comments in"). The redesign keeps this: pools are posts.
Comments affect pools only INDIRECTLY, as signals about the root post:
rating credit via the tag copy (commenting generates WoT-relevant
data), resurfacing (comments-since-read pulls a read post back),
traction (the 72 h hot list), moderation-gate inheritance (a gated
root gates the thread; a muted author's comment gates it too), and
post.commented notifications. Comments have no pool, no quota, no
surface that composes them — threads open from the post card. If
conversation is ever to be a first-class feed element (e.g.
"discussed-by-your-graph" slots with thread previews), that is an
explicit extension — new row type or pool + quota — never a silent
widening of the kind scope.

### All feed — REMOVED (owner decision 2026-12-02)

The All surface (unscoped "everything this node holds", recency-first,
deliberately never composed) is removed. Dependency map and cutover:

- **UI slice** (`_AllSlice`, rail chip, `twitterFeedProvider` cache key):
  deleted. Home becomes the default landing slice.
- **Cold-start rule** "Home with no subscriptions IS All" is rewritten:
  a fresh node with no pins and no follows lands on DISCOVERY (the
  bounded stranger sample — the surface that already exists for
  exactly that state), with the interest-picker and discover-people
  doors. An empty feed must remain a way out, never dead silence
  (spec Q21's rule survives the surface change).
- **`twitterFeedProvider` hosts `createPost`/`deletePost`** — those are
  generic post ops, not feed reads; they re-home (compose screen calls
  them through the provider). The provider dies only after its ops move.
- **Backend unscoped branch** (`handleFeed` with no tags/authors,
  post.go ~2862): dies with the pools cutover. Its ~30 test call sites
  (`FeedRequest{}` as the "did my effect land" probe in post/moderation/
  read/blocked-sender tests and the FFI push test) migrate to scoped
  reads (tag or authors) — every effect those tests assert (mutes,
  verdicts, read filter, discovery-ring exclusion) is observable on a
  scoped feed too. The discovery-ring non-leakage assertion keeps its
  force by asserting on the home-union read (follows + tags) — a
  stranger's ring row must not surface there either.
- **Sim personas / snapshots** that read the unscoped list re-point at
  the home union or tag reads.
- What All uniquely provided — "see everything the node holds" — is NOT
  reproduced: the design stance is that an unfiltered firehose of every
  held post is a cold-start crutch, not a product surface. Deep history
  remains reachable per-tag (the pool cursor) and per-author (Shelf).

### The cold-start ladder (owner statement 2026-12-02, mechanics verified)

Base idea: a new user opens hyfae, sees Discovery (no data yet — the ring
feeds from whatever the pump samples), and as they pin, follow, and rate,
the feed becomes progressively personalized. The ladder stages:

0. **Fresh node** — no follows, no pins, no ratings. Home is empty;
   Discovery is the landing surface (post-All-removal). The ring fills
   from the wire (discoverySink, bounded 150, trimmed per ingest), every
   card evaluable: the compass works on strangers (spec Q22) — rating
   what you see is the ignition.
1. **First signals** — ratings create stance/quality data about stranger
   authors; pins shape Home's tag union and carry tagWeights; visits
   build the interest profile.
2. **Graph growth** — following someone PROMOTES their discovery-ring
   rows to first-class notes (clearDiscoveryFor on follow-changed:
   unflag → ordinary note → pool candidate). Their new posts land in
   the trusted pool. Rating strangers in tag feeds' bod slots grows the
   graph the same way.
3. **Composed feed** — the pools do the rest: trusted pool carries the
   follows, rated pool ranks by the WoT projection the user's own
   ratings built, bod keeps feeding new strangers into the loop.

Personalization levers, one per pool axis: follows → trusted pool;
ratings → quality projection + stance data; pins → surface union +
within-pool interest; visits → interest profile. No lever requires a
server: every signal is device- or node-local, consistent with the
profile's nothing-on-the-wire stance.

Design rule this ladder pins (amended by the reworked stranger model
below): the ring's discovered flag historically kept the sample out of
pool reads ("never silently mixed"). Under the reworked model the pools
ADMIT unknown authors through bod by definition, so the old rule is
restated: the firehose tail does not bypass composition — posts from
unknown authors are pool candidates through bod (capped share,
frequency-normalized, campaign-checked), and Discovery is the
stranger-only VIEW of the same candidate set. The cold-start gap to
fix in implementation: the landing-slice rule (_slice is hardcoded to
Home) needs the empty-state redirect — no follows AND no pins → land
on Discovery.

Discovery vs BoD — REWORKED (owner decision 2026-12-02, supersedes the
ingress-path split above): ONE stranger category, TWO surfaces.

- BoD pool = EVERY unknown: any post from an author we have no data on
  (not followed, never rated them, absent from the graph), regardless
  of how it arrived — deliberate tag fetch, relay push, whatever. The
  bod pool is the single channel through which strangers enter the
  personalized feeds.
- Discovery = the same unknown posts, surfaced as the pure-stranger
  surface: "truly discovery — people we have NO data on yet." As the
  user follows/pins/rates, Discovery thins out (its authors now have
  data and migrate to pools) and the home feed gets more and more
  personalized. Discovery is a VIEW over the unknown, not a separate
  store lane.
- Consequence for the discovered flag: the flag stops being a
  permanent provenance stamp and becomes a DERIVED STATE — "this
  author is still unknown to us." Implementation shape: either drop
  the flag and define Discovery as the bod pool's stranger-only
  filter (authors with no data), or keep the flag but clear it on
  EVERY data-creating event (follow via clearDiscoveryFor — exists;
  module Save ingest of the row; any rating involving the author).
  The ladder stays: rating a stranger creates data WITHOUT following —
  under this model that too moves the author out of "unknown," so
  their next posts surface in pools (bod→rated when rated), not on
  Discovery. Discovery then shows "people we have no data yet" with
  increasing strictness as the graph grows, which is exactly the
  owner's intent.
- The promotion gap above is subsumed: there is no special
  "promotion" — any data-creating event re-classifies the author's
  posts from unknown→known, and the pool assignment (trusted/rated/
  bod) follows the same stored columns as every other post.
- Moderation gates unchanged: blocked-tag/author verdicts gate both
  the ring's ingest and the pools' reads (the same gate runs in both
  paths today).

### Tag interest — pins and the device-local profile (verified 2026-12-02)

Interest in tags is accounted for via the DEVICE-LOCAL interest profile
(`interest_profile_provider.dart`, 0..1 weight per tag), fed by: explicit
PINS (the strongest signal, base weight 0.6 — "subscriptions are
statements", yet still below the ceiling so visit frequency can catch
up), tag-slice visits, ratings given, and feed-tuning prompt answers
("show less" HALVES, never zeroes — decay, not a block; the tag-block
verdict is the only mechanism that removes a tag, and it lives in the
backend store). Nothing on the wire except rank params — no server to
profile anyone.

Backend contract (`FeedRankParams.TagWeights`): the weight of a post's
STRONGEST carried tag rides its within-pool rank, capped by
interestBoostScale 0.25 — interest is a signal with teeth, never a gate;
pool quotas are structurally untouched (the echo-chamber guardrail).
Empty map / unknown tags are exact no-ops. The NODE NEVER DERIVES a
profile for anyone — the caller computes its own.

Placement in the target design:
- Interest stays a READ-TIME rank input, per request — pool rows do NOT
  store interest weights (device-local purity survives the redesign).
- Pins as SURFACE selector (Home = the pinned union, tag rail,
  subscriptions) stays surface-layer; pins as ORDERING signal rides
  within-pool rank, same cap. A pin never moves a post between pools.
- The tuning-prompt feedback loop survives the asks-pool move: answers
  still update the device-local profile.
- Eviction interplay (grill item): pinned tags' pool rows deserve a
  depth reservation the same way pools have per-pool minimums — a pin
  is a standing statement that the tag's content must not silently age
  out.
- Verified gap, kept deliberately: single-tag feeds do not send
  tagWeights today (the page IS the tag context); only the multi-tag /
  home-union requests carry them. The backend contract supports
  everywhere; keep the current sender set.

Thread ordering (verified 2026-12-02): ListByRoot orders timestamp ASC —
the schema's only ascending List*, deliberate ("the natural reading
order for a discussion"); the client builds a depth-indented tree,
siblings oldest-first, indent clamped. Per-reply agreement (the
replier's stated stance toward their parent) and per-parent means ride
the response as display badges, never as order keys. Threads stay
chronological: turn-taking is semantics. Possible explicit extensions,
not pool work: trust in the replier surfaced on the badge row; a
"best of thread" summary header over a chronological tree.

### Recency — the five jobs (pinned 2026-12-02)

Recency plays five distinct roles; the design names each so none silently
absorbs another's job:

1. **Ingest order / age column** — every pool row carries created-at.
   Not a rank by itself anywhere.
2. **Trusted-pool rank** — trusted ranks by trust desc, then **recency
   desc**: within the people we chose to hear from, newest first. This
   is the one pool where recency is a first-class sort key ("never miss
   new posts from people we follow").
3. **Tiebreak in every stable sort** — equal score keeps recency order;
   a trust-neutral or rate-neutral graph degrades to recency order
   everywhere (deterministic, same as today).
4. **Fairness multiplier** — the rate multiplier uses recency-weighted
   posting rate (recent posts/author/day, not lifetime): a burst last
   week does not suppress an author forever; the window is the same
   grill item as the eviction window.
5. **Freshness of the asks pool** — asks rank FIFO by asked-at, and
   expiry (if grilled in) is an age rule.
   NOT recency jobs anymore: the 30-post window (replaced by eviction,
   candidacy is store state) and the hot-window traction blend
   (orderFeed's 2-fresh-1-hot weave runs on the recency PATH only; if
   heat is wanted inside pools it enters as a pool axis + quota per
   ticket 04 answer 7, not as a hidden second ranking).

### What is deleted (no compat, per owner directive 2026-11-22)

- `stanceModel`'s role in pool assignment (prediction): unrated posts
  route by relationship; strangers have no history by definition,
  trusted authors don't need one. ADR 0033 amendment notes the retirement.
- The `disagreeing` and `distrusted` pools (folded: lean → interleave
  alternation; distrust → backfill tail).
- `stranger`-as-backfill-only rule (inverted: strangers ARE the BoD pool).
- `byPrediction` sort, derived split clamps, the 3-slot author spread.
- `wot.Rehydrate` leaves the read path entirely.

### Write path (pool maintenance — as first drafted)

Four event kinds upsert scored rows: note ingested; rating ingested or
revised (latest-valid-revision); WoT cell merged (recompute projection
AND trusted-set membership); moderation label applied/detached. Row
content: facts (tags, author, timestamp, rated flag, per-rater rows,
own rating, campaign key), crowd avgQuality, WoT-projected quality,
lean (post's own tags), trust (post's own tags), inGraph, **author
posting rate** (for the fairness multiplier). Degradation at write
time: a failed projection leaves facts-only rows; the feed never blanks.

### Read path

1. Surface filter: tag page / home (follows) / All, plus mute,
   verdict-hidden, read filter — read-time facts, never order keys.
   Asks: surface-gated the way today's chrome is (flag prompts
   currently render on All; alias prompts per their cadence) — the
   surface filter decides WHICH asks are eligible, the compose places
   them.
2. Dials → floor, alternation ratio, trusted share, depth.
3. Derive the 4 pools from stored columns (first-match: trusted gate
   first, then rated, then bod, then backfill).
4. Compose: quota-weighted round-robin with author-level sweeps,
   cross-pool backfill (targets, not gates — "full feed beats pure
   composition" preserved), campaign-cluster filter. The asks pool
   interleaves here: its items take the page's first slot(s), capped
   per page, FIFO.
5. Overlay interaction: today's client-side cards that become asks-pool
   rows (feed-tuning prompt, person-flag prompt) MOVE from
   feed_interleave.dart into the pool; the pure display cadence cards
   (TagActivityCard / ObjectActivityCard) stay client-side overlay.
   One prompt stream, one dedup authority — no double-render between
   pool and overlay.
6. Pool cursor: per-pool served state as the continuation token —
   loadMore asks for the next composed page; scroll never falls through
   to time-ordered wantlist backfill. Cursor state includes the asks
   served-set so a prompt is never re-served on the next page.

### Read × resurfacing interaction (grill before implementation)

Read posts stay excluded from pools (unchanged); resurfacing (ADR 0032:
2 new comments, or 1 if the viewer interacted; ≤ 2 per page) keeps
running as a read-time overlay. The pool cursor must not re-serve a
resurfaced post on the next composed page.

### The overlay layer — non-post rows in the feed (verified 2026-12-02)

The feed's non-post content is TWO separate mechanisms, neither of which
touches pool quotas:

1. **Client interleave** (`frontend/lib/modules/twitter/feed_interleave.dart`,
   pure, test-pinned) — synthetic cards woven INTO the composed page:
   - `TagActivityCard` ("Active tag #x — N recent posts in your network",
     count from `post.trendingTags` = held posts per tag in a window) and
     `ObjectActivityCard` (link/media census rows): eligible at count ≥ 2,
     not already subscribed, not blocked; inserted after every 6th post,
     one cursor shared tags-then-objects.
   - `FeedTuningCard` ("You keep coming back to #x. Add it to Home?"):
     at most one per page, placed after the 3rd post (end of short pages).
   - Silence rule: nothing eligible renders nothing. Deterministic.
2. **Fixed chrome** (slivers, never between posts): top — tag rail,
   alias suggestion, backfill pill ("Querying network… (N found)" /
   "History found (N)", counts from rendezvous backfill_status events),
   people header, person-flag prompt + alias prompt (All slice),
   cold-start doors (empty feeds); bottom — wiki teasers (All slice),
   hidden-feed affordance + per-mute undo rows.

Design rule for the target architecture: the pool cursor advances over
POST slots only — the client interleave runs per page on the composed
result and consumes no quota; overlay dedup (an answered prompt, a
subscribed tag) is the overlay's own state, not pool state. Pool rows
stay posts-only; cards have no author/trust/rate fields by design
("honest about being one: no author, no avatar, nothing rateable").

### Eviction (open grill — unchanged from first draft)

Pools are materialized and bounded. Default stance until grilled:
global depth bound (~10× batch), age-eviction, per-pool reserved
minimums. The fairness multiplier needs rate windows — decide the
window with the eviction policy.

### Rebuild backstop

Full re-derivation from the store; corruption recovery and the one-time
cutover migration. ADR 0033 amendment lands in the same change.

## Open decisions (grill before tickets)

1. Trusted-set definition: follow list ∪ WoT trust ≥ 0.5, or WoT only?
   Default in this spec: the union (follows are explicit intent; WoT
   adds earned trust).
2. Echo-chamber guarantee: kept as the rated pool's alternation ratio —
   confirm the adversarial suite's scenario 5 assertions still hold
   under interleave alternation (they assert pool quotas today).
3. Eviction policy + rate window (above).

## First-draft pool set (superseded, kept for context)

The first draft kept the six day-one pools (ratedGood / disagreeing /
ratedBad / bod-in-graph / stranger / distrusted) and moved only
lean+trust anchoring to the post's own tags. The 2026-12-02 review
replaced the axis itself: rating-state pools → author-relationship
pools, per the principles above.

## Cutover record (2026-12-03)

The All-feed removal landed end to end: the backend unscoped branch is
an error (`post.feed` with no tags/authors), `listByKindObserved` died
with its only caller, and every migrated caller (post module tests, the
FFI boot-feed assertion, the demo seed's counters read and its test
helpers, the discovery-ring non-leakage probes) now asks a scoped read
— the home union shape (authors ∪ tags, two reads merged by id) where
the assertion needed "everything held", a fixture tag where it needed
one feed. `demoseed.ScenarioTags` enumerates the scenario's own tag set
so no consumer hand-copies a list that could drift from the acts. The
frontend half (`_AllSlice`, rail chip, `feedRailAll`, the unscoped
`FeedController` and its provider, the re-homed `createPost`/`deletePost`,
the Home-repointed invalidations, the profile-backfill move into
`FeedControllerBase`) landed in the same change.

## Cutover record (2026-12-09): the pool axis landed

The materialized pools themselves are live end to end:

- **Schema**: `feed_pool_posts` (one scored row per kind-1 note: rated,
  crowd/projected quality, lean, own agreement, trust, in-graph,
  followed, unknown, posting rate, campaign key, repost count) and
  `feed_asks`, in schema.sql.
- **Projection**: `pkg/v3/repository/sql/feed_pools.go` — full re-derive
  at boot (`Rebuild`), write-time refreshes debounced (2 s window; a
  burst of ingest coalesces into one rebuild; a read never serves stale
  rows — the dirty mark forces the rebuild inline), triggered from
  notes, follow, ratings, reposts, and WoT mutations.
- **Composition**: `pkg/v3/modules/post/feed_builder.go`
  (`composeFeedPage`) — first-match pool assignment, author-level
  sweeps, agree/disagree alternation, tag-weight reorder within pools,
  asks interleaving, cursor served-set.
- **Wiring**: `post.feed` with `rank` present routes through the
  composed path (`handleFeed` → `composedFeed`); the frontend always
  sends rank params (neutral maps to the backend's defaults explicitly).
  The recency contract (`rank` absent) survives for the backfill-merge
  path; discovery stays the bounded ring sample by design.
- **Eviction**: `boundPoolRows` — the hard global cap (600 rows) with
  per-pool (60) and per-tag (12) reservations competing by recency. The
  spec's "open grill" on eviction is answered by this shape; the rate
  window for the fairness multiplier is `feedPoolRateWindow` (7 days).
- **Guarantee check**: the adversarial suite's scenario 5
  (echo-chamber) runs green against the new axis
  (`TestSuite_Scenario5_EchoChamber`) — minority and neutral posts stay
  reachable without a dedicated pool.
- **Decision record**: ADR 0033 gained the 2026-12-09 amendment
  (author-relationship axis, stance prediction retired, agreement as
  alternation ratio) the "Rebuild backstop" section called for.
- **Stance model**: the per-(tag, author) prediction code is retired
  from the read path (routing unrated posts by relationship now); its
  data survives in ratings for the crowd means.

The migration this record completes had no legacy `feed_pool_posts`
rows to carry — the table was born with the cutover, so the one-time
backstop is the boot rebuild itself.
