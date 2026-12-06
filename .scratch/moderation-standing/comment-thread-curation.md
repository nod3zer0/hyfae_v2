# Comment thread curation — recency × trust × agreement, flags applied like posts

Status: design agreed with the owner (2026-12-06). This closes SPEC.md
W13 (sim-side rendering) and W14 (thread curation is engine work) — the
engine half is specced here; the sim's W13 fix (render the comment.list
response) consumes it, and the sim keeps using the default trust+flags
configuration (no per-arm tuning).

## The finding that motivates this

Verified: comment threads are read `ORDER BY timestamp ASC` — no trust
ranking, no flag filtering, no vouch weighting. Moderation touches
threads only at ingest (muted author refused; gated root gates the
thread). The one curation a reader gets today is the *agreement*
enrichment `comment.list` already returns (per-comment the commenter's
signed agreement against their parent, per-parent means) — data with no
consumer in the ordering. The resurfaced renderer takes the two newest
comments: a brigading flood controls exactly what that window shows.

## What already exists (verified)

- The label wire machinery is **target-agnostic**: `labels.Build` takes
  any target id ("a post, a comment, a wiki revision" — labels.go:65),
  `post_labels` stores rows with no kind constraint, and `flag`/`vote`
  accept any target id. A comment flag is storable, voteable, and
  tallyable **today** — only the read side never does it.
- `ListResponse` already carries per-comment agreements and per-parent
  agreement means — the agreement axis of the filter needs no new reads.
- The comment module holds `wotStore` (the ingest gate) — the trust
  rehydrate is reachable in-module, the same pattern moderation uses.
- The frontend renders depth-indented threads and already consumes
  `agreements`/`agreementMeans`.

## The design

### 1. The filter: three inputs, one score, one switch

`comment.list` gains a `Sort` field: `recency` (default — the existing
contract preserved), `trust`, `agreement`, or `flags`. The score is a
per-comment composite; the sort selects which input dominates:

- **recency** — today's behavior, unchanged (timestamp ASC).
- **trust** — the viewer's trust in each commenter (the same WoT
  rehydrate the flag tallies use), highest first. A trusted ally's
  correction surfaces over a stranger's flood.
- **agreement** — the mean agreement of each comment already returned by
  the read (commenters' stances toward the parent), highest first —
  "the thread's own consensus" ordering, exactly the data
  `agreementMeans` has carried unused.
- **flags** — moderation applied to comments, same as posts: a comment
  whose accumulated flag tally reaches the applied tier is hidden from
  the thread for this viewer (the viewer's own trust weights the
  flaggers; the same `tallyLabels` machinery, retargeted at comment
  ids); prompt-tier comments render with the flag marker; badge-tier
  render badged. The hidden count appears in the response so the client
  can show the same N-hidden affordance post cards have.

The default stays `recency` everywhere — the "natural reading order"
contract is not silently changed. The clients that opt in (the sim's
default trust+flags configuration; the frontend's sort control) get the
curation.

### 2. Flags on comments: the read side (the only new machinery)

The write side is already wire-complete (flag a comment id, votes land
in `post_labels` exactly like post flags). The read side adds:

- a **comment tally**: `comment.list` (and a batched variant for the
  sim's resurfaced reads) reuses `tallyLabels` with the thread's
  comment ids as targets — per-comment fused label opinion, the same
  labelApplyP/believer-gate semantics as posts;
- an **effect application** in the thread render: applied → hidden for
  this viewer, prompt → marker, badge → badge; the same `effectFor`
  vocabulary (`spam`/`nsfw` hide, `cw-*` blur, off-topic detach is
  post-only semantics — for comments a detach has no tag feed to leave,
  so off-topic on a comment is a badge);
- the moderation **seam shape**: the comment module gains a
  `CommentModeration` seam (the `FeedEffects` precedent) so the tally
  stays in the moderation module and comment imports stay narrow.

### 3. Trust in commenters

The thread read computes the viewer's trust in each distinct commenter
(one rehydrate per thread read, the same cost the flag tallies already
pay per post read). The trust values drive both the `trust` sort and
the flag tally's weights — one rehydrate, two consumers.

### 4. The sim consumes the default configuration

W13's fix (render the `comment.list` response — latest 2, clipped)
stays as-is; the sim sends `Sort: "flags"` (or the default
configuration's choice) and gets curated threads with no per-arm
tuning. The no-guards arm shows the uncurated flood; the trust arms
show trust-curated reading — the flood effect becomes measurable
per arm, which was W14's open question.

## Implementation slices

1. **Sort field + trust/agreement ordering** in `handleList` (the
   response shape is unchanged; the ordering changes; the agreements
   are already in the response). Include the SQL note: ListByRoot keeps
   its ASC contract; the module sorts after the read.
2. **Comment tally + effect application** (moderation side): the seam,
   the tally retarget, the tier vocabulary, the hidden-count response
   field. Pinned by tests: flag a comment → hidden for the trusting
   viewer; badge-only values stay badges; the cross-camp gate applies
   (a chorus of sock-puppet flags on a comment fuses like post flags).
3. **Frontend sort control + tier rendering** (the thread screen gains
   the sort control; comments render applied/prompt/badge tiers the way
   post cards do).
4. **Sim**: W13's renderer consumes the default configuration; no
   further sim work.

## ADR note

This is a moderation-surface extension (comments were the one content
kind without read-side moderation); it amends ADR 0030's vocabulary
application scope and rides the existing seams. One ADR section, not a
new ADR.
