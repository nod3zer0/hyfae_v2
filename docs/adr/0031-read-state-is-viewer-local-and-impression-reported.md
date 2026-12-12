# Read state is viewer-local and impression-reported

Date: 2026-10-19
Status: accepted

## Context

The feed served the same posts to the same viewer forever: nothing
recorded what a user had already read, so every fetch re-presented the
same newest-first page. The user's framing was blunt and correct —
viewing a post more than once makes no sense; the network should not
re-serve it. hyfae-sim made the failure measurable: in the fame4-short
run every persona re-read the same top-10 every turn while new posts
churned underneath — attention that never moved, votes that never had
a window (the vote affordance renders on a flagged post's feed row,
and the same ten rows crowded out everything else).

The near-miss design is tempting and wrong: mark posts read when the
feed *serves* them. The FFI composition root disproves it by
construction — its boot warm-up issues `post.feed {Authors, Limit: 1}`
before any human has seen anything (engine.go's friends-feed warm-up),
so delivery-implied read state would poison every feed with a
phantom first impression before the app even renders.

## Decision

**Read state is written only by an explicit impression report.**
`post.markRead` takes a list of post ids — the posts the client
actually rendered in its viewport — and records them idempotently
(first impression wins, the `note_origins` discipline; a re-report
returns `Marked: 0`). An empty list is a no-op, unlike
`notification.markRead`'s empty-means-all: reporting what was seen and
clearing a badge are different acts. Feed delivery never writes read
state, in any branch.

**Read state is per-viewer local.** One table per user store
(`post_reads`, note-id-keyed, no FK — attention history outlives the
note, and relay backfill pruning must not erase the record that a
pruned post was once read), never a wire event. There is nothing to
federate: your having read a post is a fact about you, not about the
post.

**Every feed branch drops read posts at the same pre-cap seam the
per-viewer moderation drops use** (ADR 0030's seam, cloned): after
fetch/sort/widen, before the cap, in the authors, "All", and tag
branches alike — a read post never spends a visible slot ahead of an
unread one. **With a fallback**: when the unread pool cannot fill the
requested page, read posts come back behind the unread ones, in their
existing ranking order, stamped `Read` on the card, rather than the
feed going empty. A starved feed was rejected as the harder failure —
the rule is "don't re-serve read posts while you have something new,"
not "never show anything twice." `FeedRequest.IncludeRead` opts a
consumer out entirely (the profile-page shape: "everything by this
author" is a different question than "what's new for me").

**hyfae-sim's observation is the viewport.** The LLM prompt renders
ten posts; that render *is* the persona seeing them, so `observe`
reports the rendered ids to `post.markRead` and the next turn serves
the next page. Snapshot, report, and MCP feed reads never mark —
they measure what the persona is served; they do not attend.

## Consequences

- The fallback interacts with the widen gates by design: the
  staleness gates see the pre-filter pool, so an all-read feed fills
  via fallback rather than triggering a network widen. Accepted — the
  widen exists for thin local storage, not thin unread state.
- The op is additive and the feed fields (`includeRead`, `read`) are
  optional — wire-compatible for every existing consumer; all
  pre-existing feed tests pass untouched because none of them report
  impressions.
- The Dart contract gains the `postMarkRead` endpoint constant. FeedScreen
  reports cards that remain at least 90% visible for 500ms, batched into
  one command per dwell window; fast scroll-bys do not count, and repeat
  reports are idempotent.
- Sim reach-decay metrics change meaning: `feedTopIds` now rotates
  once observations mark. That is the honest attention model — but
  run evidence must come from a build that includes this ADR, never
  a mid-series comparison against the pre-rotation short run.
- The read-set lookup is a raw `json_each` batch query (sqlc's
  analyzer cannot resolve bind parameters inside `json_each`, the
  `notesReferencingSQL` precedent); the write loop is the
  `MarkNotificationRead` per-id discipline.
- Fail-open everywhere on the read path: a store error degrades the
  feed to unfiltered (the `isMuted` precedent), never a failed feed.
- Amended by ADR 0032: a re-reported impression now *touches*
  `read_at` (the row records last attention, not first), so a
  resurfaced post the viewer actually re-saw stops resurfacing.
  `Marked` still counts first impressions only, and the
  read-once drop itself is unchanged — 0032 carves a bounded,
  card-flagged exception for posts whose discussion moved on.
