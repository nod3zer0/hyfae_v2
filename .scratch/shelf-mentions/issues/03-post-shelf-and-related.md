# 03: Post module — shelf + related operations

**What to build:** Two new read operations on `post`, the seam Shelf and
the related-posts rail share (no new module, no new ingestion —
`post.Subscriptions()` already ingests every tagged kind:1 event
network-wide, so these are pure read/rank queries over local data):

- `shelf {author, tag?}`: lists a specific author's kind-1 posts,
  optionally filtered by tag. Tagged path backed by the new
  `ListByAuthorAndTag` (ticket 01); untagged path = `ListByAuthor` +
  module-level kind filter, exactly like `handleFeed`'s author branch
  does today. Response carries posts with the engagement attachments the
  feed already produces (`attachEngagement`), so a shelf renders with
  the same compass/repost counts as the feed.
- `related {tags: [...]}`: given the tags of the post being composed or
  viewed, return other posts sharing a tag (or a tag in the same Alias
  group, per ticket 02's `aliasesFor` — declarations weighted/discardable
  by trust at this call site) authored by someone in
  `social.FollowGraph.Following(self)`, ranked by the MAXIMUM per-tag
  trust score across any shared/aliased tag — not an average: an author
  who is a recognized authority in one shared tag is not penalized for
  being unranked in another. Trust lookup via the module's existing
  rehydrated `wot.WoTEngine` (the `attachEngagement` path already builds
  one) — `engine.GetScore(tag, author)`, not a new WoT surface and not
  `rating.averageTrust` (that helper exists to order a single post's
  friend-agreements and is deliberately not reused here). Non-followed
  authors are excluded entirely (spec: "scoped to people the viewer
  Follows"). The composing post itself / the requesting author's own
  posts are excluded from their own related rail.

FollowGraph access: the post module does not hold one today. Resolve it
from the `relayhost` pseudo-module the same way `Provision` already
resolves Conn/View (extend the relay.Host interface with `Follows()`,
which the FFI root's relayHost already implements), staying
optional-by-design (nil graph → `related` returns empty, same
pre-ticket-20 shape as the feed's optional conn).

Alias consultation: `related` (and only where the spec says so — shelf's
tag filter matches the literal tag only, NOT its aliases) expands each
input tag with its alias group before matching. Multiple declarations on
the same pair all apply; the caller-side trust weighting for
discarding low-trust declarers is THIS module's read-time decision to
make (the spec's user story 11: a stranger's alias claim doesn't pollute
matching). v1 rule: a declaration is used only if the declarer's
author-level trust (GetScore("", declarer)) is > 0, else discarded —
record this in the ticket when implemented if a different rule lands.

**Spec reference:** Implementation Decisions — the three post operations
(shelf here, related here, mentions in ticket 04), the max-not-average
ranking rule, Follow scoping, trust via the existing engine; user
stories 2, 3, 4, 5, 6, 7, 8, 9, 11.

**Verification:** module tests per the spec's Testing Decisions: `shelf`
(author+tag filtering), `related` (Follow scoping, max-trust-across-
shared-tags ranking — a high score under one shared tag beats a
middling average across two; alias-expanded matching; correct exclusion
of non-followed authors and of self).

**Status:** DONE

Implementation notes:
- post.shelf {author, tag?}: tagged path = ticket 01's
  ListByAuthorAndTag; untagged = ListByAuthor + module kind filter
  (same shape as handleFeed's author branch). Literal tag only - no
  alias expansion. attachEngagement attached so a shelf renders with
  the feed's compass/repost counts.
- post.related {tags, postId?}: literal + trusted-alias-expanded
  matching, scoped to FollowGraph.Following(self), ranked by the MAX
  per-tag wot.GetScore across matched request tags (max-not-average),
  excludes non-followed + self + postId. Returns RelatedPost{Post,
  Score}.
- FollowGraph seam: narrow private followsHost interface (Follows()
  *social.FollowGraph) rather than adding to relay.Host - every
  existing fake host (feedHost in post/wiki/topic tests) satisfies it
  unchanged; only production-flavoured hosts opt in. Captured at
  Provision alongside conn/view; nil graph => related returns empty
  (optional-by-design).
- Alias seam: narrow aliasQuerier (QueryAliasesFor) resolved from the
  rating module at Provision via ctx.Module + assert - the wiki
  module's TrustApplier pattern; post never imports rating. rating
  exposes QueryAliasesFor returning raw TagAlias rows (declarer and
  all) - weighting stays the caller's. Nil aliases => literal match.
- Alias trust rule v1 (as the ticket prescribes): a declaration counts
  only when GetScore("", declarer) > 0 - author-level person trust, off
  any tag axis. Recorded here per the ticket's instruction.
- Scoring uses a per-call rehydrated wot engine from p.wotStore (the
  getContext path's shape), NOT rating.averageTrust - per the ticket.
- related returns empty on no-input / no-follows / no-store / no-err -
  never an error for the shaping-degenerate cases.
- Tests (7, related_test.go): shelf ordering + literal-tag filter +
  kind scoping; max-not-average ranking (0.9-max beats 0.4/0.4); alias
  expansion surfaced under the request's own tag; stranger-declared
  alias ignored; postId/self excluded; no-follow-graph => empty.
- apidoc (frontend BACKEND_API.{md,json}) regenerated; apidoc freshness
  gate green (also repaired the pre-existing stale pkg/v3/API.md that
  ticket 02's regen had left behind).
