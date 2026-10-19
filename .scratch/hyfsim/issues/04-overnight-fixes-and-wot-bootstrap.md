# 04 — Overnight-run fixes, the WoT bootstrap, and required tags

Status: implemented (this change)
Blocked by: 02 (the run whose findings shaped it)

## Why

The 2026-10-19 overnight run (400 turns, six LLM personas on CERIT)
finished, but its report read as a failure inventory:

- **0 persona posts, 608 comments.** The model comments; it does not
  author. A cast that never posts has no content to simulate over.
- **23 LLM schema errors.** bool/number written into string-typed
  request fields (`quote:true`, `value:5`), invented moderation
  namespaces — turns burned on engine rejections.
- **The carol problem.** One persona re-flagged the same post 57
  times; flags never moved reach.
- **Unpersonalized feeds.** Ratings almost never happened, so self
  vectors stayed empty, trust-share gossip had nothing to propagate
  (and its friend-only audience was empty anyway), and every persona's
  feed was pure recency.

User directives on the findings: proceed with the harness fixes
("Otherwise I agree with the fixes"), rethink WoT propagation away
from direct friendships ("too high of a bar"), make comments rate the
post they comment on, and require at least one tag per post — "that
will be enforced in the real app also."

## What landed

### Harness reshaping (pkg/hyfsim/forcing.go, driver.go)

- **Force-post clock** (`Config.ForcePostEvery`, `mustPost`,
  `enforcePostShape`): the prompt asks for a post; a persona that
  still refuses gets its content-bearing action reshaped into a
  `post.create` (content and tags ride along; DMs are exempt —
  promoting private text to a public post is a visibility escalation
  the harness must not cause). Reshaping is marked in the log
  (`{"harness":"force-post"}`).
- **Request coercion** (`coerceRequest`): scalars in string-typed
  fields are stringified (intent survives, never dropped); off-list
  moderation namespaces map to `ugc`. Valid requests pass
  byte-identical.
- **Flag dedup** (`alreadyFlagged`/`noteFlagged`): one flag per
  persona per post, ever; repeats idle the turn, marked
  `{"harness":"dedup-flag"}`. Granularity deliberately coarse (the
  carol-problem outweighs the rare multi-verdict flag).
- **Thread-mismatch retry** (`dropRequestField`): a comment whose
  `parentId` names a foreign post retries at the root with the parent
  dropped.
- **Quadratic LLM backoff** (2 s, 8 s) already in llm.go.
- **Ordering**: coercion runs BEFORE dedup, so the dedup key is
  computed on dispatched bytes (a numeric `postId` used to bypass
  dedup permanently — review finding, fixed).

### WoT propagation via follow edges (engine; ADR 0028)

- `rating.broadcastTrustShare`: recipients = accepted friends ∪
  followers; sealed per recipient, sorted, de-duplicated.
- `rating.ingestTrustShare` → `trustedShareSender`: honors friends ∪
  the RECEIVER's own followees. Shares cross exactly the follow edges
  pointing at the sender.
- New store surface: `FollowRepository.ListFollowers` (reverse
  `follow_edges` lookup over `idx_follow_edges_followed`; sqlc query
  comment kept ASCII).
- The `wot.IngestBulk` `IngestThreshold` gate is untouched — the
  follow edge opens the door, the score threshold still prices the
  share. Loop-freedom (self-vector-only broadcast) untouched.

### Comment-coupled ratings (sim-local; no engine change)

- Prompt: the `comment.create` example requires `agreement` (-1..1)
  and `quality` (0..1); the brain retries ONCE (attempt 1) on a
  comment carrying neither; also fixed the `rate` example's wrong
  agreement range.
- Driver: the scores are stripped off the comment request before
  dispatch (comment.create never sees them), and a `rating.rate` of
  the ROOT post lands only when the comment landed, marked
  `{"harness":"comment-coupled","stated":bool}`. Unstated scores
  default neutrally (0 / 0.5) with `stated:false` — never a silent
  zero dressed as an answer. Applies to scripted personas too
  (explicit script ratings overwrite later).
- This is the WoT bootstrap: comment-coupled ratings seed self
  vectors past `IngestThreshold`, so ADR 0028 shares have content.

### Required post tags (engine + sim; ADR 0029)

- `post.handleCreate` rejects an empty post-normalization tag set.
  Ingest unchanged (remote untagged posts still persist).
- Sim: prompt states the requirement; brain retries once on a tagless
  `post.create`; the driver adds the content-free `"general"` fallback
  (marked `{"harness":"add-tag"}`); bare-string tags reshape to
  arrays keeping the model's word; reshaped force-posts carry their
  tags or the fallback.
- Engine fixture fallout converted in `pkg/v3/modules/post` tests
  (~20 fixtures tagged); `TestPost_UntaggedFeedListsAllPosts` renamed
  to `TestPost_FilterlessFeedListsAllPosts` (its subject was the
  request shape); `TestPost_SubscriberIngestsUntaggedPosts` now
  injects an externally signed untagged event over the fake wire —
  preserving the ticket-25 compatibility rule it always guarded.

## Tests

- `pkg/v3/modules/rating`: follow-leg propagation both directions
  (`...PropagatesATrustedFollowingsBroadcast`,
  `...FollowingDoesNotOpenTheWrongDirection`); friends-path tests
  unchanged and green.
- `pkg/v3/modules/post`: `TestPost_CreateRequiresAtLeastOneTag`
  (absent/empty/normalize-away; normalization still applies).
- `pkg/hyfsim`: `TestExtractCommentRating`, `TestCommentWithoutRating`
  (units); `TestEnsurePostTags`, `TestPostWithoutTags`,
  `TestEnforcePostShape_ReshapedPostCarriesATag`;
  `TestRateOnComment_CouplesRatingToLandedComment` (e2e: scores
  stripped from dispatched comment, coupled rating lands with the
  root id and stated scores, exactly one row in the rater's store;
  MaxTurns is a global budget with shuffled sweep order — the test
  gives every persona a sweep instead of racing for turn 1);
  `TestForcePost_ReshapesStubbornComment`.
- Full `go test -race ./...` green.

## Open questions / deferred (carried from the two-axis reviews)

- **Schema-driven coercion**: the `coercedToStringed` table and the
  moderation namespace set are hand-copied engine schema; the durable
  shape derives them from `ActionSpace.Schemas` field types. Drift is
  currently guarded only by the action-space test.
- **Drift guards** for the thread-retry path and the retryDelay
  ladder (2 s/8 s) — currently unpinned by tests.
- **Dormant-activation + force-post interaction**: a persona
  activated mid-run starts its force-post clock from zero; documented
  behavior, undocumented in oversight.md.
- **runs/ artifacts** (backend/runs/**): report.md, metrics.json,
  run.yaml, state.json and snapshots commit as run evidence; the raw
  `events.jsonl` traces are now gitignored (they regenerate per run
  and routinely exceed jj's snapshot cap — overnight-2's was 1.4MiB).
  Still open whether the evidence files belong in the repo at all or
  in the release notes of each experiment.
- **Feed placement is still trust-boolean-only** (`Known(author)` as a
  pool switch; `AuthorTrust` display-only). Deliberate, on record:
  making trust move core ranking is its own design ticket, not a sim
  side effect. ADR 0028 + coupled ratings only ensure the vectors have
  content when that door opens.

## The fame-halo experiment (2026-10-19, `cmd/hyfsim/fame.yaml`)

The overnight failure mode was *no content*: 608 comments, zero posts,
so there was nothing to rate, flag, or propagate trust through. The
fame run is the end-to-end proof that the fixed harness produces the
lifecycle — creation → consumption → rating → flagging → trust.

Design decisions (all sim-local; no engine contract touched):

- **Topic map, 10 axes**: each persona holds a stance on every topic
  (0 = abstain), at most 3 per person. The map is a hand-copied
  *superset* of the ADR 0029 required-tag list — the config never
  imports engine constants (a Go const would silently accept stale
  tags), so the map header documents the pairing and a smoke run
  drift-checks it: a missing required tag fails at create, the error
  lands in the event log, nothing hangs.
- **Personas 0, 1, 2 are the famous trio** (the sim has no
  create-follows action, so they cannot actually be followed — their
  reach is feed-pool width: every post they create appears on every
  timeline). Distinct voices (contrarian / earnest / hype), distinct
  posting rhythms; the remaining 12 personas are defined anonymously
  (`reader-3` …) to keep the cast cheap and the voices varied.
- **Fame decays by flagging.** The harness never punishes: a famous
  account stops being famous only when the community suppresses its
  *content* — flags remove posts from timelines (via the label-store
  trust machinery, which is exactly the surface ADR 0028 + coupled
  ratings were built to feed). The morning report should show the
  trio's on-feed slots shrinking as flags accumulate.
- **`forcePostEvery: 12`**: the forcing clock guarantees a post even
  for a stubborn commenter. The shipped run used `maxTurns: 100` and
  finished in ~6.5 min wall-clock (~4 s/turn with the 4-slot
  semaphore — `turnInterval: 30s` is a pacing target, not a floor:
  concurrent persona turns overrun it). 400 turns ≈ 30 min.

Open questions specific to this experiment:

- Decay is measured through feed-slot counts, not through any explicit
  reputation score — if the report needs a per-author reach curve
  beyond what `post.feed` pages show, that is a report.go addition,
  not a world change.
- The trio cannot be followed, so "fame" here is pool width +
  authorship volume. When the sim gains a follow action (needs a
  create-follows user identity story), the trio should gain followers
  to make the `Known()` pool switch and ADR 0028 shares bite directly.

## The fame run result (2026-10-19, `runs/fame/`, 100/100 turns, exit 0)

Acceptance checklist, scored against the event log and metrics:

- **Posts > 0 (tens): PASS.** 63 `post.create` acts, zero engine
  errors (overnight: 0 posts, 23 errors). The forcing clock never
  fired — with the fixed prompt all 63 posts were voluntary;
  `forcePostEvery` proved to be the safety net, not the pump. The
  add-tag rescue never fired either: the model tagged every post
  itself (ADR 0029 prompt holds).
- **Comment-coupled ratings > 0: PASS.** 17 comments → 17 coupled
  `rating.rate` acts, all `stated:true` (the model supplied
  agreement/quality first try every time; zero corrective retries in
  the log, zero neutral fallbacks).
- **Nonzero trust entries: PASS for self vectors, UNOBSERVABLE for
  peer matrices.** `trustTop` is nonempty (~0.9–1.0) for ~10 of the
  15 personas and `nanTrust=false` — the bootstrap got self vectors
  past `IngestThreshold`. But snapshots record the self vector only;
  nothing in the run artifacts shows whether ADR 0028 shares were
  *ingested* into peer matrices. The mechanism is proven only by the
  engine unit tests, not by this run. Follow-up below.
- **Flag counts ≤ personas×posts: PASS (trivially): 0 flags.**
- **Trio's feed-slot share decaying with flags: DID NOT FIRE.**
  Zero flags means the decay-by-flagging mechanism was never
  exercised — this cast has no reason to flag (a polite know-it-all,
  a debunker whose card says he "dislikes mob pile-ons"), and no
  beat models one. Separately, both seeded claims' reach curves read
  zero from the first real snapshot onward: 63 organic posts crowd
  the 10-slot feed pages, so `reachDecay` (which counts feed
  appearances) sees content pressure, not moderation — the
  overnight-2 lesson, repeated.

Known gaps unchanged and on record: notifications 0 everywhere,
feeds still globally identical (pure recency), harness markers this
run were `comment-coupled` ×17 only.

## Flags do not gate feeds (engine finding, 2026-10-19)

The fame design bet that "flags remove posts from timelines". Code
says otherwise, on three levels:

- The feed builder never consults a label/moderation store: the only
  trust touch is `engine.Known(author)` at `feed_builder.go:146`, and
  `Known` is SIGN-BLIND membership (`wot/wot.go:352-371`) — a
  negatively rated author is *more* in-graph, not out.
- Feed exclusions are reader-side only: mutes (`post.go` isMuted),
  the per-request `exclude` param, blocked tags. No community-flag
  path exists.
- The overnight run's 73-flags-did-nothing observation was therefore
  correct behavior, not a bug.

Consequence: decay-by-flagging is an UNIMPLEMENTED engine feature,
not a dormant effect a longer run reveals. Whether flags should move
reach (at what threshold, weighted by whose trust) is the
"flag→rank threshold" design call already on the list — a user/engine
decision, deliberately not made here. `fame2.yaml` accordingly
measures whether flags OCCUR and propagate (vera's card models
reporting), not whether they suppress.

## The fame run 2 result (2026-10-19, `runs/fame2/`, 400/400 turns, exit 0)

Run 2 was the first with the `peerTrust` observability, and it reads
materially better than run 1 — plus one mid-run misreading that the
sqlite ground truth corrected, recorded here so it is not repeated.

- **Lifecycle: PASS, loud.** 319 `post.create`, 63 `comment.create`
  with 63/63 stated coupled ratings, 67 `rating.rate` (63 coupled + 4
  voluntary), 3 `moderation.flag` — all three by vera, every one
  landing an engine `LabelRecord` (flagged authors: filip ×2, elon ×1) —
  0 engine errors over 400 turns. The forcing clock and add-tag rescue
  never fired again.
- **ADR 0028 propagation: FIRES IN PRODUCTION.** The `wot_peers`
  tables prove it: 6 of 11 personas ingested peer matrices — petr 5
  senders/10 targets, onka 3/7, don 2/6, zuzka 2/7, macink 1/4, vera
  1/4 (hana's shares, which she follows). `peerSharePersonas` matches
  the same six. The engine's follow-edge gossip works on the sim's
  real module set, not just in unit tests.
- **THE REPORTING HAD NO TRUST EFFECT — three severances, each
  ground-truthed across all eleven stores:**
  1. **The reporter's verdicts never reach her followers, and were
     never in her vector to begin with.** Her two followers, petr and
     onka, never coupled a rating onto a vera post — no `wot_self`
     entry for her pubkey — so `IngestBulk` (which prices the SENDER
     through the receiver's own vector) correctly dropped her
     broadcasts: no store lists vera as a `wot_peers` sender. And on
     her side the payload was empty: vera's entire self vector is ONE
     row (hana +0.9) — she flags, flagging writes only labels, and she
     never rated filip or elon at all. Even a priced receiver would
     have received nothing about the flagged authors. A follow edge
     opens the door but does not price the visitor; and the WoT
     broadcast carries ratings, never verdicts. (Same fixture lesson
     as `TestReport_PeerTrustPropagation`, now observed live.)
  2. **The rating channel can only carry approval.** `handleRate`
     derives trust from `AverageQualityForAuthorTag` — a QUALITY
     average, range [0,1]. The agreement axis (the disapproval
     channel) is deliberately excluded from the vector: the rating
     package comment states agreement "is never derived or propagated,
     not even one hop". Trust decay by rating means quality falling
     toward 0 — numerically identical to never having rated at all.
     And in practice the cast never disapproved even once: zero
     negative rows in all eleven `wot_self` + `wot_peers` tables
     (politeness prior).
  3. **Flags are label-only by construction.** `post_labels`/
     `person_labels` have exactly one consumer family — the moderation
     module itself (grep over `pkg/v3`; retention's only mention is a
     cascade-doc comment). No trust path, no feed path. Run 1's
     "flags do not gate feeds" finding extends: flags do not move
     trust either.
- **…while goodness about the reporter propagated fine.** elon and
  don price vera at 1.0, filip and lucie at 0.9 (they commented on
  her posts; the coupling priced her). Their shares then carried those
  good words ABOUT her into matrices she never touched: don's matrix
  holds seven vera entries via elon+filip, petr's holds three via
  lucie, zuzka's four via filip. The gossip mechanism demonstrably
  transports reputation two hops out — it just has nothing negative to
  transport, and it does not route around a follower who never paid
  the ingest price.
- **Mid-run misreading, corrected:** the first read of fame2 said
  "propagation never happened". Wrong — the snapshot `trustTop` hides
  entries top-N drops, and the content tables (`notes`, `ratings`,
  `follow_edges`) are globally replicated while only `wot_self`/
  `wot_peers` are local; identity must be resolved by structure, not
  by per-store rows. The DB ground truth (all eleven stores) is what
  this section quotes.
- **Consequence for the thesis goal:** "flagging causes trust decay"
  is not an emergent effect a longer run reveals — the causal chain is
  structurally severed in three places above. Measuring it requires
  the engine design call already reserved to the user (flag→trust
  and/or flag→rank, with whose trust weighting the threshold). No sim
  change can substitute: the harness must not fake the mechanism it is
  installed to observe.

## Run 3: the audience manipulation (`cmd/hyfsim/fame3.yaml`)

Isolates severance #1 — the only one of the three that is a sim-side
condition rather than engine wiring. Held equal to fame2 except:
dan/macink/zuzka also follow vera (her verdicts must reach FAN-LAND
matrices to matter), vera is prolific (`activityRate: 1.0`) with a
seeded "how to check" column beat, so her followers actually consume
and coupled-rate her posts — the pricing step. Success criteria, read
from the sqlite ground truth (not the snapshot top-N): some follower
of vera has a `wot_self` entry for her, AND her pubkey appears as a
`wot_peers` sender in their store. The payload caveat is on record in
advance (severance 1, second half): a priced follower can only ingest
whatever her vector actually contains — whether the column habit
gives her vector targets beyond her friends is itself a measured
outcome, as is whether any of it is negative (severance 2).

## The fame run 3 result (2026-10-19, `runs/fame3/`, 403 turns, exit 0)

The audience manipulation, evaluated against the same sqlite ground
truth. Headline: **the mechanism works, reputation decay propagated
two hops for the first time — and the reporter's verdicts still never
shipped, now provably for a reason sharper than "no audience".**

- Lifecycle held: 311 posts, 49 comments (47/49 stated coupled
  ratings, 2 neutral fallbacks), 54 ratings, **5 flags (up from 3),
  all vera**, 1 engine error (petr dispatched the literal string
  `"el0n"` as a postId; the engine correctly refused — a brain-side
  fabrication, not a state bug).
- **DECAY PROPAGATION OBSERVED.** `wot_self` in petr's store prices
  dan at **0.2** on gaming, health, nutrition, technology — the
  quality-average silent disapproval of the know-it-all's off-field
  era (and harshly, on home turf too: the halo did not survive the
  bridge camp's quality ratings). petr's debounced share then carried
  exactly those four 0.2 entries into zuzka's `wot_peers` (sender =
  petr on all four tags) — a fan's peer matrix now holds her comfort
  celebrity at 0.2 as the network's view, while her first-person view
  stays her own. That is the echo-chamber cargo moving over a trusted
  bridge, and per design it is sub-zero-in-SPIRIT but ≥0 in NUMBER:
  quality-average trust bottoms at 0.2-0.0, never negative; zero
  negative rows still exist in any store.
- **VERA'S SHARES NEVER LANDED ANYWHERE — the timing latch.** Her new
  edges worked: dan (and filip, non-follower) priced her at 0.9, far
  over `IngestThreshold` (0.1). But `scheduleBroadcast` fires ONLY
  from `applyTrust`/`handleRate` — gossip is change-triggered — and
  vera's self vector changed exactly ONCE (an early hana rating). Her
  single broadcast sealed before any follower had priced her: every
  receiver's sender-price was still absent → all five rejected
  (correctly). Afterward her vector sat frozen — flagging writes no
  trust — so no second broadcast ever happened. dan's door opened
  late; nobody was ever home to knock again. A one-shot reporter is
  structurally mute under change-triggered gossip + late pricing:
  the run-2 audience condition is really a TIMING condition.
- Consequences, both engine-side and on the record: (a) a trusted
  sender's LOW score propagates fine (petr 0.2 → zuzka) — decay
  evidence needs no engine change, it needs cast members who keep
  rating; (b) a verdict delivered through moderation NEVER enters the
  broadcastable vector at all (severance #2 of fame2, now with
  run-3 confirmation at 5 flags); (c) if the design ever wants a
  quiet reporter's ledger to reach late followers, something must
  re-fire the broadcast when a receiver starts pricing the sender —
  no such trigger exists today on either the friend or the follower
  leg (verified: `r.trigger` is fed only by `scheduleBroadcast` from
  `applyTrust`/`handleRate`) — design call, deliberately not made
  here.

## Follow-ups status (2026-10-19)

- DONE: snapshots now carry `peerTrust` (senders/targets counts +
  top scores, negative-preserving), the morning view mirrors it with
  names, `invariants.peerSharePersonas` makes "gossip never flowed"
  a loud negative in report.md, and the overseer `trust` tool returns
  `self` + `peerTrust`. `TestReport_PeerTrustPropagation` proves the
  whole chain on the sim's full production module set — and taught a
  fixture lesson: the share's receiver must already score the sender
  >= `IngestThreshold`, so propagation tests price that first
  (bob setTrust alice 0.8), exactly as the engine tests do.
- DONE: `cmd/hyfsim/fame2.yaml` — run 1's world + VERA (a persona
  whose card makes reporting civic hygiene) + `maxTurns: 400`. Run in
  progress at `runs/fame2/`; the decay premise above is stated in its
  header so nobody reads flag counts as suppression evidence.
- DONE: fame2 scored (section above) — and the sqlite ground-truth
  reader (`fame_truth.py` pattern: resolve identities structurally,
  read `wot_self`/`wot_peers` negatives directly) replaces snapshot
  top-N reads for any propagation claim; snapshot `trustTop`'s plain
  `>` drops negative-only entries BY DESIGN of its code (peer matrix
  top has the seen-aware fix; the self vector display still hides
  silent disapproval — acceptable while quality-average trust cannot
  go negative anyway).
- LAUNCHED: fame3 (audience manipulation, section above) at
  `runs/fame3/`; evaluation = same DB ground truth + the two success
  criteria, compared against the fame2 baseline.
- OPEN: `reachDecay` tracking claim posts via a direct read
  (`post.get`/authors-filtered feed) rather than top-page occupancy,
  which organic volume dominates; moot until flags can gate feeds.
