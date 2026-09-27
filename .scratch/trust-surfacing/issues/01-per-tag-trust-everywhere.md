# 01 - Per-tag trust surfaced everywhere (radar chart, tag chips, own profile)

Status: done (2026-09-28)

## Answer (implemented)

Backend (all full-suite green):
- `rating.trustForPerson`: person + tags → `{trust: {tag: score}}`,
  only found tags present (viewer's GetScore per tag, never a fake 0).
- `rating.friendTrustOf`: no args → `{tags: [{tag, score, peers}]}` —
  the average and count of accepted friends' peer-matrix reports for
  *self* per tag; the axis set is every tag any friend reported self
  under (`WoTEngine.PeerTagsFor`, derived from the matrix itself, so
  no separate "what am I known under" bookkeeping exists to drift).
  Both ops live behind `wot.Rehydrate` on the caller's engine snapshot
  path — the same cold read every other rating op takes.
- `PostWithEngagement.AuthorTrust`: the viewer's per-tag trust in the
  post's author, filled in `attachEngagement` — one `wot.Rehydrate`
  per feed batch, one `GetScore` per (author, tag) behind a
  per-author memo, then a per-post copy carrying only that post's own
  tags' entries (`omitempty`, so unrated posts carry nothing at all).
- New engine reads: `PeerTrustIn(tag, target)` (mean + count over
  senders' rows) and `PeerTagsFor(target)` in wot.go.

Frontend (133 tests green, analyze clean):
- `lib/shared/widgets/radar_chart.dart`: dependency-free CustomPainter
  (RadarAxis {label, value 0..1, peers?}), reference rings at
  0.5/1.0, spoke labels `#tag` + value*5 + optional peers caption,
  accent-filled value polygon.
- Reputation tab, other profiles: `_TrustRadarCard` over
  `expertiseProvider` — one spoke per tag the viewer has trust in the
  author under (history-derived axes, `trustForPerson` enrichment
  batched in the same provider fetch; a failed trust fetch degrades
  to no radar, not a broken cloud). The tag cloud stays below it
  (the ranking view).
- Reputation tab, own profile: `_TrustRadarCard` over the new
  `friendTrustProvider` (friendTrustOf) — "How your friends trust
  you", per the user's decision. Shows only when data exists; no
  card at all otherwise ("if not, don't put it there" — it is
  computable, so it's there).
- Tag chips: `TagChip` gained an optional `trust` (0..1 wire scale,
  shown as x.x on 5 with ★/?/✗ icon and green/amber/red grade — same
  thresholds as WotScoreBadge); the post card passes
  `post.authorTrustPerTag[tag]`. Absent when unrated, never zero.
- Star badge: unchanged (post's own aggregate), per the user's
  decision.
- Feed filter trust axis: now ranks on the mean of the post's
  `authorTrustPerTag` values (0..1 wire scale) — the previously dead
  axis (post.author.wotScore was always null on the wire).
- Staleness: `ContentRatingMixin.submitCompassRating` now invalidates
  `expertiseProvider` after a successful rate, so the profile
  radar/cloud refetches instead of showing pre-rating numbers until
  the screen is re-entered.

Tests: backend (trustForPerson batching, friendTrustOf aggregation
over 2 peers, PeerTrustIn/PeerTagsFor unit tests, feed carries
authorTrust per tag with the viewer-rater framing — rated tags only,
unrated tag absent); frontend (serializer carries authorTrust /
absent-omitted, trust-axis ranking + neutral-zero,
expertiseProvider trust enrichment + degrade-to-empty, ffi_test
hermetic fix). API docs regenerated (both forms), freshness tests
green.

## Post-implementation note (environment, not this ticket)

`frontend/test/ffi_test.dart`'s three tests were failing on this
host before any of this ticket's changes mattered: the test init
didn't pass `disableBootstrapRelays: true` (ffi_roundtrip_test did,
lvp-finishing ticket 02), so the engine dialed real bootstrap relays
and the whoami result raced real connection backoff past the 5s
timeout. Fixed by giving ffi_test the same hermetic flag — worth
knowing that a network-restricted host turns that omission into
timeouts, not skips.

## Problem (reported by the user, 2026-09-27)

The backend computes exactly the right trust model — rating a post
recomputes the author's trust under every tag the post carries, from
every rating the rater has ever given that author under that tag
(handleRate → AverageQualityForAuthorTag → applyTrust). But almost none
of it ever reaches a screen:

1. **Post cards only show the post's own aggregate.** The star badge
   renders avgQuality of that one post's ratings; other posts by the
   same author look unchanged after a rating. The feed filter's
   "trust" axis ranks nothing (post.author.wotScore is always null in
   the wire shape; the code comment admits the axis is dead).
2. **No expertise chart.** The user's sketch has a radar/skill chart
   on the profile. What exists is a tag cloud (sketch-gaps 02),
   viewer-relative only, other profiles only, hidden in the
   Reputation tab, and never invalidated after rating (stale until
   re-entering the screen).
3. **Own profile has nothing** — lvp ticket 26 deferred the radar
   because no per-tag read op existed.

## User's decisions (2026-09-27)

- **Radar chart on profiles**: axes = tags, value = the viewer's trust
  in that author per tag (other profiles). On the own profile: how
  *friends* trust *me* per tag — if computable; if not, don't put it
  there.
- **Star badge**: shows the post's total score (as today — no change).
- **Next to tags on a post card**: show the author's expertise (the
  viewer's trust in the author) in that tag.

## Feasibility (verified in code)

- Viewer's per-tag trust in an author: `wot.WoTEngine.GetScore(tag,
  person)` — already materialized; the post module already has the
  wotStore handle and the Rehydrate-per-call pattern
  (handleGetContext).
- Friends' trust in me: the peer matrix holds friends' trust-share
  vectors (ingestTrustShare → IngestBulk → BatchSavePeerRatings;
  LoadPeerMatrix tag→sender→target). An average over friends'
  reported trust for self per tag is computable from the engine's
  peerMatrix — needs a read path (self's scores are not in
  e.scores[...] as a target; peers' rows are).

## Work

Backend (rating module):
- New op `rating.trustForPerson` (or extend `rating.trust`): person +
  tags in → per-tag trust found/score map. Batched, not one op per
  tag.
- New op for the own-profile radar: `rating.friendTrustOf` — the
  average of accepted friends' peer-matrix trust in *self* per tag,
  tags derived from... what self is known under (every tag any friend
  reported) — the peer matrix walk.
- Post module: `PostWithEngagement` gains per-post author trust under
  the post's own tags (attachEngagement consults the engine once per
  feed, one GetScore per (tag, author) with an author-level memo) —
  this is what the tag chips read and what the feed filter's trust
  axis finally ranks on.

Frontend:
- Radar chart (CustomPainter — no fl_chart dependency in the project;
  keep it dependency-free): axes = tags, 0..1, on other profiles in
  the Reputation tab above/instead of the tag cloud (cloud stays for
  the ranking; the chart shows the numbers). Own profile: friends'
  trust in me per tag, only when accepted friends exist.
- Tag chips on post cards: author's trust in that tag shown as a
  number/x.x next to the chip when found (color-graded like the
  badge), absent when unrated.
- Feed filter trust axis: wire post.author.wotScore (serializer fills
  it from the new engagement field) — the axis finally ranks.
- Radar/cloud data providers invalidated after a rating (the staleness
  bug).

## Acceptance

- Rate a post → author's other posts' tag chips update (same author,
  same tag) after feed refresh; star badge unchanged (post's own
  aggregate).
- Other profile: radar chart with per-tag trust axes; still viewer-
  relative framing.
- Own profile: friends' trust in me per tag, when friends exist;
  honest empty state otherwise.
- Feed filter trust dial ranks by author trust.
