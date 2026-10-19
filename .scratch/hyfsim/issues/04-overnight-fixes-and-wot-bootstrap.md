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
- **`forcePostEvery: 10`**: at ~5 s/turn, a famous persona idle-paths
  its way to a post every ~5 min; the forcing clock guarantees a post
  even for a stubborn commenter. MaxTurns 400 ≈ 35–60 min wall-clock
  with the 4-slot LLM semaphore.

Open questions specific to this experiment:

- Decay is measured through feed-slot counts, not through any explicit
  reputation score — if the report needs a per-author reach curve
  beyond what `post.feed` pages show, that is a report.go addition,
  not a world change.
- The trio cannot be followed, so "fame" here is pool width +
  authorship volume. When the sim gains a follow action (needs a
  create-follows user identity story), the trio should gain followers
  to make the `Known()` pool switch and ADR 0028 shares bite directly.

## Next

The fame run (`runs/fame/`, resumable with `hyfsim resume`) is the
acceptance run for this ticket. Morning-report checklist: posts > 0
(tens), comment-coupled rating acts > 0 (`"harness":"comment-coupled"`
markers in the event log), nonzero trust entries in peer matrices of
at least one follower persona, flag counts ≤ personas×posts, the
famous trio's feed-slot share decaying with their flag count.
