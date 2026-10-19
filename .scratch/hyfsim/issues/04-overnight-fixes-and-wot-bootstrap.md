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
- OPEN: `reachDecay` tracking claim posts via a direct read
  (`post.get`/authors-filtered feed) rather than top-page occupancy,
  which organic volume dominates; moot until flags can gate feeds.
