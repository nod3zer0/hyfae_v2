# 10: Tag rail

Type: task
Status: resolved
Blocked by: 01, 02, 03

The sketched tag rail: a horizontal rail of tags with counts and follow
state. Backend support exists unwired: `topic.candidates` (relay-routing
tag candidates). The audit found a tags-UI gap in the current app — there
is no tag browsing surface at all today.

## Scope

- Tag rail per sketch: horizontal scroll, per-tag chip with count and
  follow/unfollow affordance.
- Data from `topic.candidates` for discovery plus the existing tag
  subscription/follow machinery (tag-scoped trust, ADRs 0008/0010's flat
  tags) for state.
- Placement: the sketch places it in the feed chrome (above/at the top of
  the feed) — final placement decided during implementation against the
  feed rework (03).
- Per the map's decision on tags in the ui-ux principles: the rail is
  entry into the idea space, not a moderation statement — the rail never
  implies endorsement, only counts.

## Done when

Rail renders tags with counts and follow state from live data, `topic.candidates`
wired for discovery, entry into tag-scoped feeds works, tokens from 01.

## Answer

Status: resolved

The rail itself already existed (ticket 03: All/Friends/pinned chips +
pin state + tag-scoped feed entry). What the ticket actually asked for
beyond it was counts, discovery data, and topic.candidates — and the
real gap was that **no backend op could enumerate tags at all**.

**Backend: new `post.tagCounts` op (the tag census).** A GROUP BY over
the note_tags junction joined to notes, kind-scoped to posts (the same
reason handleFeed is: comments carry their root's tags for rating
credit and would inflate every count a discussion touches), prefix-
filterable for the tag browser's search box, most-used first. Layer by
layer: sqlc query `CountPostsPerTag` (ASCII-only comments — the sqlc
lexer rule), `TagCount` value type + `NoteRepository.CountPostsPerTag`
method, `post.tagCounts` handler. `repository.TagCount` is the wire
row. Test: `TestPost_TagCountsCensusAndPrefixFilter` (ordering, kind
scoping via a comment on a tagged post, prefix filter). Manifest
regenerated (`BACKEND_API.json` + `pkg/v3/API.md` — the freshness gate
caught the latter).

**Frontend:**

- `tagCountsProvider` (FutureProvider.family keyed by prefix): the
  census read; `tag_counts_provider.dart`.
- `topicCandidatesProvider` + `TopicCandidateView`:
  `topic.candidates` registered in the endpoint contract (conformance
  covered) and read for one tag — relay, WoT weight, signaler count.
- Rail chips carry counts: `_TagRail` takes a `tagCounts` map (from
  the unfiltered census) and renders `#tag · n`; pinned-but-unheld tags
  render without a count rather than a misleading 0.
- Tag browser reworked from recents-only to census-driven discovery:
  `_TagBrowserSheet` is a ConsumerWidget family-read on the prefix, so
  the search box hits the backend filter directly; census tiles show
  post counts as subtitle + Join/Leave follow affordance (pin state);
  recents ride alongside census-absent tags (a tag you used is
  pinnable even when this node holds no posts carrying it — free-text
  tags have no registry); typed-query-is-new still pinnable first.
- `_CandidatesLine` in the browser: for the exact searched tag, the
  WoT-weighted relays trusted peers signalled (routing info — how the
  feed reaches beyond local posts), rendered as trusted-signal count +
  per-relay signaler lines. A signaler count is entry into the idea
  space, never a moderation statement (the map's tags rule, and the
  provider's doc comment says so).

**Tests:** backend census test; frontend `tag_counts_provider_test.dart`
(census mapping, empty census, candidates mapping incl. weight and
signaler count). 124 frontend tests pass, backend suite green
(including the API-doc freshness gate), analyzer at the 10 pre-existing
infos, debug APK builds.

**Honest deviation recorded:** the ticket named `topic.candidates` as
"backend support exists unwired" for discovery — but candidates is a
per-tag relay-routing read (input: one tag), not a tag enumerator. The
census op is the new discovery substrate; candidates is now wired as
the routing info it actually is.
