# Traction orders the default feed and resurfaces read posts

Date: 2026-10-20
Status: accepted

## Context

The fame5 overnight run exposed what pure recency plus ADR 0031's
read-once drop does to a discussion network: a claim's posts were
visible in exactly one snapshot window and then never again, flags
arrived after the audience had already rotated past the post, and a
thread that later filled with comments stayed invisible to everyone
who had already read its root. Real life is not like that — people
arrive at posts at various times, some first and some later; a reader
should be able to be early to new material AND late to a discussion;
and a post you interacted with that then took off should come back
with the new comments showing. The owner's requirements, verbatim in
substance: prioritize both new posts and posts with lots of ratings
and comments, and resurface an interacted post whose discussion
moved on — and hyfsim must be able to repost.

The verified starting point: all three `handleFeed` branches were
pure newest-first, engagement attached only *after* the cap
(`attachEngagement`), so it could not rank anything; comment counts
existed nowhere on the card; and the engine's repost support was
already complete (`post.repost`, the `post_reposts` table, kind:6
propagation, `RepostCount`/`RepostedBySelf` on the card) — hyfsim
simply never surfaced it.

## Decision

**The default feed order is a deterministic weave, not a score.**
The newest-first pool is interleaved with a "hot" list — two fresh
posts, then one hot one, deduplicated, remainder fills — so a reader
can be early (fresh posts keep the head slots) while active posts
earn slots past their recency moment. Nothing hot, or a pool too
small to weave, degrades to the exact input order: every pre-0032
ordering guarantee holds when a discussion has not actually
gathered. The `req.Rank` path (`buildFeed`, the composed ranking) is
untouched — the weave is the *default* ordering only.

**Traction is comments + ratings + reposts inside a 72-hour window,
floor 2.** Three grouped queries per feed call — one per axis, never
a per-id loop (an overnight sim store holds a thousand posts; a feed
call must not become a thousand COUNTs) — summed in Go into a
post-to-count map, intersected with the branch's own pool so tag
filters, `Exclude`, mutes, moderation verdicts, and discovery
exclusion all hold with zero extra query work. The floor of 2 is
what keeps one stray rating from ever reordering anyone's feed
(and what keeps the pre-0032 order-pinning tests pinned). Constants:
`hotWindow = 72h`, `hotFloor = 2`, `hotLimit = 50`.

**A read post whose discussion moved on resurfaces.** At most 2 per
page (`resurfacedPerPage`), and only when the requested page holds at
least 6 slots (`minLimitForResurfacing`); placement is behind the
unread block and ahead of the plain read fallback — a bounded
relaxation of 0031's "a read post never spends a visible slot ahead
of an unread one," which is precisely the requirement. A post
qualifies when comments newer than its `read_at` crossed the
threshold: **2 new comments, or 1 if this viewer interacted** (their
own rating row or their own comment on it — a thread you took part
in needs less new activity to earn your attention again than one you
glanced at). Ordering is most-new-comments first, then
latest-comment time, then a stable id order. Interaction checks are
point lookups on the resurfacing shortlist walk only, never a sweep.

**`read_at` records last attention.** `SavePostRead` keeps its
`ON CONFLICT DO NOTHING` (its `:execrows` keeps `Marked` counting
first impressions honestly); a new `TouchPostRead` updates `read_at`
only for ids whose insert returned 0. A resurfaced post the viewer
actually re-sees stops resurfacing until *newer* comments arrive —
re-attention ends the nag, or resurfacing would be forever. This
amends ADR 0031's timestamp half; the idempotency half stands.

**Comments-since-read is one join query** in the reads repo
(`ActivitySinceRead`): `post_reads` joined to kind-1111 notes newer
than `read_at`, grouped. The per-post thresholds differ (1 vs 2) but
`post_reads` is viewer-local — one user per store — so the join is
legitimate and the threshold comparison happens in Go on the
shortlist, not in SQL.

**The card says what came back.** `PostWithEngagement` gains
`commentCount` (filled in `attachEngagement` via one grouped
`json_each` batch, feed-path-only like `ReadSet`), `resurfaced`, and
`newComments`. All optional fields — wire-compatible additions.

**hyfsim's viewport renders the whole model.** The observation
decodes the new card fields and renders `[N comments]`,
`[N reposts]`, `[you reposted this]`, and
`[resurfaced: N new comments since you last saw it]` markers; a
resurfaced post renders its latest two comments inline (via
`comment.list`, the "with some comments showing" half of the
requirement). The turn prompt gains the `post.repost` example, and a
persona-local repost dedup saves turns (the engine is already
idempotent — one `post_reposts` row per post+reposter pair; the
dedup stops a model that keeps reposting the same post from spending
every turn on it). The morning report gains a per-persona engagement
ledger (`repostsCast`, `commentsPosted`) — the axes the weave ranks
on, so a run can say whether personas met each other in discussion
or only passed each other's feeds.

## Consequences

- Three grouped queries per default feed call (no N+1, no per-id
  loops), zero schema changes — `post_reads.read_at` already had the
  right shape. A `(kind, timestamp)` index on notes is held in
  reserve for the hot query; fine at sim scale without it.
- `Marked` still counts first impressions only; the `read_at` touch
  is invisible to it. A re-reported impression is still an honest
  no-op for counting purposes.
- Same-second granularity is accepted: `read_at` and comment
  timestamps are both second-granularity, and the comparison is
  strict `>` — a comment in the same second as the read that should
  have seen it is not "new". Both stores match.
- `CommentCounts` runs on the pool handle (not tx-safe, the
  `ReadSet` precedent) and fails open; every traction and resurfacing
  store read fails open to the pre-0032 behavior, never a failed
  feed.
- Frontend rendering of `commentCount`/`resurfaced`/`newComments` is
  a follow-up frontend ticket; the wire fields are optional so
  nothing breaks without it.
- Sim metrics gain a new reading: reach decay now measures rotation
  *plus* resurfacing, so a post visible in a later snapshot may be
  back by traction rather than never having left. Run evidence
  before/after this ADR is not comparable on that axis.
